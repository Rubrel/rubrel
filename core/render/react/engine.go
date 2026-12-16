// Package react is the React engine (ADR 0039): a small pool of Node processes, supervised by the
// binary, that render a theme's server bundle. Go talks to each over its standard input and output,
// one JSON line per message, under the Node permission model and with an explicit environment.
package react

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rubrel/rubrel/core/render"
)

// Settings of the engine.
const (
	// Protocol is the version of the messages between Go and the renderer.
	Protocol = 1
	// NodeMajor is the Node version the renderer is tested on; it must match .nvmrc (a test checks).
	NodeMajor        = 26
	DefaultProcesses = 2
	// DefaultQueue bounds the renders waiting for a process (ADR 0039): a few hundred still finish well
	// inside the deadline, and past it a request is refused at once.
	DefaultQueue = 256
	// DefaultMaxRenders recycles a process after this many renders, to bound leaks.
	DefaultMaxRenders = 10_000
	defaultPingEvery  = 10 * time.Second
	defaultBackoff    = 100 * time.Millisecond
	defaultHandshake  = 5 * time.Second
	maxBackoff        = 30 * time.Second
	maxBundle         = 64 << 20
)

// nodeFlags are the V8 flags every renderer starts with. They are tuning, not permissions. Lite mode
// (no optimizing compiler) and a 2 MB semi-space hold a busy process at about 46 MB where the defaults
// let it grow past 62 MB on Linux, against the 64 MB budget; the 200-block page still renders in about
// a millisecond, 50 times under its budget (render benchmark, ADR 0039).
var nodeFlags = []string{"--max-semi-space-size=2", "--lite-mode"}

// Config configures an Engine. Zero values take the defaults above.
type Config struct {
	// Node is the absolute path of the node binary (see FindNode).
	Node string
	// Bundle is the theme's server bundle. It is copied into a private folder, and only that copy can
	// be read by the renderer.
	Bundle string
	Theme  render.ThemeRef

	Processes  int
	Queue      int
	MaxRenders int
	// Deadline caps one render; past it the process is killed (ADR 0039).
	Deadline  time.Duration
	PingEvery time.Duration
	// HandshakeTimeout and RestartBackoff (the first delay; it doubles up to 30 s) default to 5 s and
	// 100 ms.
	HandshakeTimeout time.Duration
	RestartBackoff   time.Duration
	Logger           *slog.Logger
}

// Engine implements render.Engine over the pool.
type Engine struct {
	cfg    Config
	dir    string
	script string
	log    *slog.Logger

	idle    chan *process
	idleMu  sync.Mutex
	live    sync.Map      // *process, while it runs: for memory measurements
	slots   chan struct{} // renders in flight or queued: Processes + Queue
	healthy atomic.Int32
	nextID  atomic.Int64
	// Restarts counts processes that ended by themselves (crashes), not those Go ended.
	restarts atomic.Int64
	spawns   atomic.Int64
	stop     chan struct{}
	wg       sync.WaitGroup
	closed   atomic.Bool
}

// Status is the state of the pool, for /ready and metrics.
type Status struct {
	Healthy, Total int
	Restarts       int64
}

// Start copies the bundle, starts every process and waits for their handshake. A theme whose
// renderer cannot start stops the server here rather than at the first request.
func Start(ctx context.Context, cfg Config) (*Engine, error) {
	cfg = withDefaults(cfg)
	if !filepath.IsAbs(cfg.Node) {
		return nil, fmt.Errorf("node path %q must be absolute", cfg.Node)
	}
	code, err := readBundle(cfg.Bundle)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "rubrel-render-")
	if err != nil {
		return nil, err
	}
	// The permission model checks resolved paths: /var is a link to /private/var on macOS.
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		return nil, err
	}
	script := filepath.Join(dir, filepath.Base(cfg.Bundle))
	if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // G302: a folder needs the search bit; 0700 is owner-only
		return nil, err
	}
	if err := os.WriteFile(script, code, 0o400); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	e := &Engine{
		cfg: cfg, dir: dir, script: script, log: cfg.Logger.With("engine", "react", "theme", cfg.Theme.Name),
		idle: make(chan *process, cfg.Processes*4), slots: make(chan struct{}, cfg.Processes+cfg.Queue), stop: make(chan struct{}),
	}
	first := make([]*process, cfg.Processes)
	for i := range first {
		if first[i], err = e.spawn(ctx); err != nil {
			for _, p := range first[:i] {
				p.kill("startup failed")
			}
			_ = os.RemoveAll(dir)
			return nil, fmt.Errorf("starting the renderer: %w", err)
		}
	}
	background := context.WithoutCancel(ctx) // the pool outlives the context that started it, until Close
	for _, p := range first {
		e.register(p) // before Start returns, so the first request finds a healthy pool
		e.wg.Add(1)
		go e.supervise(background, p)
	}
	e.wg.Add(1)
	go e.pingLoop(background)
	return e, nil
}

func withDefaults(c Config) Config {
	c.Processes = cmpOr(c.Processes, DefaultProcesses)
	c.Queue = cmpOr(c.Queue, DefaultQueue)
	c.MaxRenders = cmpOr(c.MaxRenders, DefaultMaxRenders)
	if c.Deadline <= 0 {
		c.Deadline = render.DefaultDeadline
	}
	if c.PingEvery <= 0 {
		c.PingEvery = defaultPingEvery
	}
	if c.HandshakeTimeout <= 0 {
		c.HandshakeTimeout = defaultHandshake
	}
	if c.RestartBackoff <= 0 {
		c.RestartBackoff = defaultBackoff
	}
	if c.Logger == nil {
		c.Logger = slog.Default()
	}
	return c
}

func cmpOr(v, fallback int) int {
	if v <= 0 {
		return fallback
	}
	return v
}

func readBundle(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("theme server bundle: %w (build it with npm run build:server)", err)
	}
	if !info.Mode().IsRegular() || info.Size() > maxBundle {
		return nil, fmt.Errorf("theme server bundle %s must be a file under %d MB", path, maxBundle>>20)
	}
	return os.ReadFile(path) //nolint:gosec // G304: the operator's own theme bundle, resolved from the theme folder
}

// spawn starts one process and checks its handshake.
func (e *Engine) spawn(ctx context.Context) (*process, error) {
	// Node gets the bundle to read and nothing else: no network, no writes, no children, no workers,
	// no addons, no eval. Its environment is explicit: the parent's holds secrets.
	e.spawns.Add(1)
	cmd := exec.Command(e.cfg.Node, append(slices.Clone(nodeFlags), "--permission", "--allow-fs-read="+e.script, "--disallow-code-generation-from-strings", e.script)...) //nolint:gosec // G204: the binary is resolved at startup from the operator's configuration; the arguments are constants and our own private copy of the bundle
	cmd.Env = []string{"NODE_ENV=production", "LANG=C.UTF-8", "TZ=UTC"}
	cmd.Dir = e.dir
	p, err := start(cmd, e.log)
	if err != nil {
		return nil, err
	}
	if err := p.handshake(ctx, e.cfg.Theme.Name+"@"+e.cfg.Theme.Version, e.cfg.HandshakeTimeout); err != nil {
		p.kill("bad handshake")
		<-p.done
		return nil, err
	}
	return p, nil
}

// supervise keeps one slot of the pool alive: it hands the process to the pool, waits for it to end,
// and starts another, backing off after crashes.
func (e *Engine) supervise(ctx context.Context, p *process) {
	defer e.wg.Done()
	var backoff time.Duration
	for { // Start registered the first process
		if p == nil {
			if p, backoff = e.respawn(ctx, backoff); p == nil {
				if e.closed.Load() {
					return
				}
				continue
			}
			e.register(p)
		}
		if !e.await(p) {
			return
		}
		backoff = e.afterExit(p, backoff)
		p = nil
		if !e.sleep(backoff) {
			return
		}
	}
}

// respawn starts a replacement process. When it cannot it waits out the backoff and returns nil, and
// the supervisor tries again unless the engine is closing.
func (e *Engine) respawn(ctx context.Context, backoff time.Duration) (*process, time.Duration) {
	p, err := e.spawn(ctx)
	if err == nil {
		return p, backoff
	}
	e.log.Error("the renderer did not start", "error", err)
	backoff = e.nextBackoff(backoff)
	e.sleep(backoff)
	return nil, backoff
}

// await blocks until the process ends; false means the engine is shutting down and ended it.
func (e *Engine) await(p *process) bool {
	select {
	case <-p.done:
		return true
	case <-e.stop:
		p.kill("shutdown")
		<-p.done
		e.healthy.Add(-1)
		return false
	}
}

// afterExit accounts for an ended process and returns the delay before its replacement: none when Go
// ended it, growing when it ended by itself.
func (e *Engine) afterExit(p *process, backoff time.Duration) time.Duration {
	e.live.Delete(p)
	e.healthy.Add(-1)
	if p.endedOnPurpose() {
		return 0
	}
	e.restarts.Add(1)
	backoff = e.nextBackoff(backoff)
	e.log.Error("the renderer ended unexpectedly; restarting", "after", backoff)
	return backoff
}

func (e *Engine) nextBackoff(b time.Duration) time.Duration {
	if b < e.cfg.RestartBackoff {
		return e.cfg.RestartBackoff
	}
	return min(b*2, max(maxBackoff, e.cfg.RestartBackoff))
}

func (e *Engine) sleep(d time.Duration) bool {
	if d == 0 {
		return !e.closed.Load()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-e.stop:
		return false
	}
}

func (e *Engine) register(p *process) {
	e.live.Store(p, struct{}{})
	e.healthy.Add(1)
	e.release(p)
}

// release returns a live process to the pool, dropping the dead ones that piled up while no request
// picked them. Renders take from the pool without the lock, so what is in it now may be gone by the
// time it is read: nothing here may wait for it.
func (e *Engine) release(p *process) {
	e.idleMu.Lock()
	defer e.idleMu.Unlock()
	live := []*process{p}
	for drained := false; !drained; {
		select {
		case q := <-e.idle:
			if !q.dead() {
				live = append(live, q)
			}
		default:
			drained = true
		}
	}
	for _, q := range live {
		e.idle <- q
	}
}

// pingLoop checks an idle process every few seconds; one that does not answer is killed and replaced.
func (e *Engine) pingLoop(ctx context.Context) {
	defer e.wg.Done()
	t := time.NewTicker(e.cfg.PingEvery)
	defer t.Stop()
	for {
		select {
		case <-e.stop:
			return
		case <-t.C:
			e.pingOne(ctx)
		}
	}
}

func (e *Engine) pingOne(ctx context.Context) {
	select {
	case p := <-e.idle:
		if p.dead() {
			return
		}
		ctx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		id := e.nextID.Add(1)
		if err := p.send(map[string]any{"id": id, "ping": true}); err != nil {
			p.kill("ping failed")
		} else if _, err := p.await(ctx, id); err != nil {
			p.kill("ping failed")
		}
		if !p.dead() {
			e.release(p)
		}
	default:
	}
}

// Render implements render.Engine. Failures map as follows (ADR 0038): a full queue or a process
// that crashed is ErrUnavailable, a deadline hit while waiting or rendering is ErrTimeout (the
// process is killed), a missing template is ErrNoTemplate, and a failing block is a *BlockError.
func (e *Engine) Render(ctx context.Context, v render.View) (render.Page, error) {
	if e.closed.Load() {
		return render.Page{}, fmt.Errorf("%w: the engine is closed", render.ErrUnavailable)
	}
	select {
	case e.slots <- struct{}{}:
		defer func() { <-e.slots }()
	default:
		return render.Page{}, fmt.Errorf("%w: the render queue is full", render.ErrUnavailable)
	}
	if e.healthy.Load() == 0 {
		return render.Page{}, fmt.Errorf("%w: no renderer process is running", render.ErrUnavailable)
	}
	ctx, cancel := context.WithTimeout(ctx, e.cfg.Deadline)
	defer cancel()
	for {
		select {
		case p := <-e.idle:
			if p.dead() {
				continue
			}
			return e.run(ctx, p, v)
		case <-ctx.Done():
			return render.Page{}, fmt.Errorf("%w: waiting for a renderer: %w", render.ErrTimeout, ctx.Err())
		case <-e.stop:
			return render.Page{}, fmt.Errorf("%w: the engine is closing", render.ErrUnavailable)
		}
	}
}

func (e *Engine) run(ctx context.Context, p *process, v render.View) (render.Page, error) {
	id := e.nextID.Add(1)
	// Past the deadline the process is killed, which also releases a write that blocks.
	stop := context.AfterFunc(ctx, func() { p.kill("deadline") })
	defer stop()
	m, err := e.exchange(ctx, p, id, v)
	if err != nil {
		if ctx.Err() != nil {
			p.kill("deadline")
			return render.Page{}, fmt.Errorf("%w: %w", render.ErrTimeout, ctx.Err())
		}
		if !p.dead() { // one that already ended crashed: it keeps no reason, so the supervisor backs off
			p.kill("failed request")
		}
		return render.Page{}, fmt.Errorf("%w: %w", render.ErrUnavailable, err)
	}
	p.renders++
	if p.renders >= e.cfg.MaxRenders {
		p.retire("recycle")
	} else {
		e.release(p)
	}
	return pageOf(m)
}

func (e *Engine) exchange(ctx context.Context, p *process, id int64, v render.View) (message, error) {
	if err := p.send(map[string]any{"id": id, "view": v}); err != nil {
		return message{}, err
	}
	return p.await(ctx, id)
}

func pageOf(m message) (render.Page, error) {
	if m.Error != nil {
		return render.Page{}, errorOf(m.Error)
	}
	if m.Page == nil {
		return render.Page{}, errors.New("the renderer answered with neither a page nor an error")
	}
	page := render.Page{Status: m.Page.Status, Head: render.Head{Title: m.Page.Head.Title}, Body: []byte(m.Page.Body)}
	for _, meta := range m.Page.Head.Meta {
		page.Head.Meta = append(page.Head.Meta, render.Meta{Name: meta.Name, Content: meta.Content})
	}
	return page, nil
}

func errorOf(e *errPayload) error {
	switch e.Kind {
	case "template":
		return fmt.Errorf("%w: %s", render.ErrNoTemplate, e.Message)
	case "block":
		return &render.BlockError{BlockID: e.BlockID, BlockType: e.BlockType, Cause: errors.New(e.Message)}
	}
	return fmt.Errorf("the renderer failed (%s): %s", e.Kind, e.Message)
}

// Status reports the pool.
func (e *Engine) Status() Status {
	return Status{Healthy: int(e.healthy.Load()), Total: e.cfg.Processes, Restarts: e.restarts.Load()}
}

// MemoryKB returns the resident memory, in kilobytes, of each running renderer process (the Node
// budget of ADR 0039: 64 MB each, 128 MB for the default pool). It asks ps, which both macOS and Linux
// have.
func (e *Engine) MemoryKB(ctx context.Context) ([]int64, error) {
	var sizes []int64
	var err error
	e.live.Range(func(k, _ any) bool {
		pid := k.(*process).cmd.Process.Pid
		var out []byte
		out, err = exec.CommandContext(ctx, "ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output() //nolint:gosec // G204: ps with a pid of our own child
		if err != nil {
			return false
		}
		var kb int64
		if kb, err = strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64); err != nil {
			return false
		}
		sizes = append(sizes, kb)
		return true
	})
	return sizes, err
}

// Ready is "ok" while a process can render and "degraded" when none can: cached pages and the API
// keep working, uncached pages answer 503.
func (e *Engine) Ready(context.Context) string {
	if e.healthy.Load() == 0 {
		return "degraded"
	}
	return "ok"
}

// Close stops every process and removes the private folder.
func (e *Engine) Close() error {
	if !e.closed.CompareAndSwap(false, true) {
		return nil
	}
	close(e.stop)
	e.wg.Wait()
	return os.RemoveAll(e.dir)
}

// FindNode resolves the node binary: the configured path, else the first node on PATH. It checks the
// major version against NodeMajor, with an empty environment.
func FindNode(configured string) (string, error) {
	path := configured
	if path == "" {
		found, err := exec.LookPath("node")
		if err != nil {
			return "", errors.New("node was not found: install Node " + strconv.Itoa(NodeMajor) + " or set RUBREL_NODE")
		}
		path = found
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version") //nolint:gosec // G204: the operator's own node binary
	cmd.Env = []string{}
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("running %s --version: %w", path, err)
	}
	major, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(string(out)), "v"), ".")
	if major != strconv.Itoa(NodeMajor) {
		return "", fmt.Errorf("%s is Node %s: Rubrel's renderer needs Node %d (.nvmrc)", path, strings.TrimSpace(string(out)), NodeMajor)
	}
	return path, nil
}
