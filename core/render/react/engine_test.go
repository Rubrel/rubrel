package react

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/render"
)

// Spec: ADR-0039 (supervised Node pool over stdio), ADR-0038 (error mapping). The fixture renderers
// in testdata run under the same permission flags as the real bundle.

func nodeBinary(t testing.TB) string {
	t.Helper()
	node, err := FindNode(os.Getenv("RUBREL_NODE"))
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("Node is required in CI: %v", err)
		}
		t.Skipf("no usable Node: %v", err)
	}
	return node
}

var fixtureTheme = render.ThemeRef{Name: "fixture", Version: "1.0.0"}

func startEngine(t *testing.T, mutate func(*Config)) *Engine {
	t.Helper()
	cfg := Config{Node: nodeBinary(t), Bundle: "testdata/renderer.cjs", Theme: fixtureTheme, Processes: 1, Deadline: 2 * time.Second, Logger: slog.New(slog.DiscardHandler)}
	if mutate != nil {
		mutate(&cfg)
	}
	e, err := Start(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	return e
}

func view(template string) render.View {
	return render.View{Template: template, Locale: "en", Entry: &render.EntryView{Slug: "hello"}}
}

// lockedBuffer collects log lines written from the process goroutines.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func TestRendersAPage(t *testing.T) {
	logs := &lockedBuffer{}
	e := startEngine(t, func(c *Config) { c.Logger = slog.New(slog.NewTextHandler(logs, nil)) })
	page, err := e.Render(t.Context(), view("entry"))
	if err != nil || string(page.Body) != "<p>1</p>" || page.Head.Title != "hello" || len(page.Head.Meta) != 1 || page.Head.Meta[0].Content != "d" || page.Status != 0 {
		t.Fatalf("%+v, %v", page, err)
	}
	if page, err := e.Render(t.Context(), render.View{Template: "entry", Locale: "gone"}); err != nil || page.Status != 410 || string(page.Body) != "<p>2</p>" {
		t.Errorf("the page sets its status: %+v, %v", page, err)
	}
	if _, err := e.Render(t.Context(), view("log")); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { return strings.Contains(logs.String(), "a log line from the renderer") }) // standard error goes to the logger
	if s := e.Status(); s.Healthy != 1 || s.Total != 1 || e.Ready(t.Context()) != "ok" {
		t.Errorf("status %+v", s)
	}
}

func TestTheRendererGetsAnExplicitEnvironmentAndNoPrivileges(t *testing.T) {
	t.Setenv("RUBREL_CANARY_SECRET", "must-not-reach-node")
	e := startEngine(t, nil)
	page, err := e.Render(t.Context(), view("env"))
	// macOS's libc adds __CF_USER_TEXT_ENCODING to every process; nothing of ours comes through.
	if err != nil || strings.ReplaceAll(string(page.Body), ",__CF_USER_TEXT_ENCODING", "") != "LANG,NODE_ENV,TZ" {
		t.Fatalf("environment %q, %v", page.Body, err)
	}
	page, err = e.Render(t.Context(), view("fs"))
	if err != nil {
		t.Fatal(err)
	}
	var tried map[string]string
	if err := json.Unmarshal(page.Body, &tried); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"read", "write", "spawn", "net"} {
		if tried[name] != "ERR_ACCESS_DENIED" {
			t.Errorf("%s: %q, want ERR_ACCESS_DENIED (%v)", name, tried[name], tried)
		}
	}
	if tried["eval"] != "EvalError" {
		t.Errorf("code generation from strings: %q", tried["eval"])
	}
	if _, err := os.Stat("rubrel-should-not-exist"); err == nil {
		t.Error("the renderer wrote a file")
	}
}

func TestAStuckRenderIsKilledAndTheEngineRecovers(t *testing.T) {
	e := startEngine(t, func(c *Config) { c.Deadline = 300 * time.Millisecond })
	began := time.Now()
	_, err := e.Render(t.Context(), view("loop"))
	if !errors.Is(err, render.ErrTimeout) || time.Since(began) > 2*time.Second {
		t.Fatalf("stuck render: %v after %s", err, time.Since(began))
	}
	eventually(t, func() bool {
		page, err := e.Render(t.Context(), view("entry"))
		return err == nil && string(page.Body) == "<p>1</p>" // a fresh process
	})
	if e.Status().Restarts != 0 {
		t.Error("a kill on deadline is not a crash")
	}
}

func TestACrashingWorkerCostsOneRenderAndRestarts(t *testing.T) {
	e := startEngine(t, func(c *Config) { c.RestartBackoff = 400 * time.Millisecond })
	_, err := e.Render(t.Context(), view("exit"))
	if !errors.Is(err, render.ErrUnavailable) {
		t.Fatalf("crash: %v", err)
	}
	eventually(t, func() bool { return e.Status().Restarts == 1 })
	// While the pool is empty the engine says so, at once.
	if _, err := e.Render(t.Context(), view("entry")); !errors.Is(err, render.ErrUnavailable) || e.Ready(t.Context()) != "degraded" {
		t.Errorf("degraded: %v, %s", err, e.Ready(t.Context()))
	}
	eventually(t, func() bool { _, err := e.Render(t.Context(), view("entry")); return err == nil })
	if e.Ready(t.Context()) != "ok" {
		t.Error("ready again")
	}
}

func TestBadLinesKillTheProcess(t *testing.T) {
	e := startEngine(t, nil)
	for _, template := range []string{"garbage", "huge"} {
		if _, err := e.Render(t.Context(), view(template)); !errors.Is(err, render.ErrUnavailable) {
			t.Errorf("%s: %v", template, err)
		}
		eventually(t, func() bool { _, err := e.Render(t.Context(), view("entry")); return err == nil })
	}
}

func TestEngineErrorsMapToTheRenderErrors(t *testing.T) {
	e := startEngine(t, nil)
	if _, err := e.Render(t.Context(), view("missing")); !errors.Is(err, render.ErrNoTemplate) {
		t.Errorf("missing: %v", err)
	}
	var block *render.BlockError
	if _, err := e.Render(t.Context(), view("block")); !errors.As(err, &block) || block.BlockID != "b1" || block.BlockType != "hero" {
		t.Errorf("block: %v", err)
	}
	for _, template := range []string{"bug", "nothing"} {
		_, err := e.Render(t.Context(), view(template))
		if err == nil || errors.Is(err, render.ErrUnavailable) || errors.Is(err, render.ErrTimeout) {
			t.Errorf("%s: %v", template, err)
		}
	}
	// None of these ended the process.
	if page, err := e.Render(t.Context(), view("stale")); err != nil || string(page.Body) != "fresh" {
		t.Errorf("a late answer with another id is dropped: %+v %v", page, err)
	}
}

func TestTheQueueIsBounded(t *testing.T) {
	e := startEngine(t, func(c *Config) { c.Queue = 1; c.Deadline = time.Second })
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 { // one holds the process, one waits behind it
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.Render(t.Context(), view("silent"))
			results <- err
		}()
	}
	eventually(t, func() bool { return len(e.slots) == 2 })
	began := time.Now()
	if _, err := e.Render(t.Context(), view("entry")); !errors.Is(err, render.ErrUnavailable) || time.Since(began) > 200*time.Millisecond {
		t.Errorf("a full queue answers at once: %v after %s", err, time.Since(began))
	}
	wg.Wait()
	close(results)
	for err := range results {
		if !errors.Is(err, render.ErrTimeout) {
			t.Errorf("both waiters time out: %v", err)
		}
	}
}

func TestACancelledRequestStopsWaiting(t *testing.T) {
	e := startEngine(t, func(c *Config) { c.Queue = 2; c.Deadline = 5 * time.Second })
	go func() { _, _ = e.Render(t.Context(), view("silent")) }()
	eventually(t, func() bool { return len(e.slots) == 1 })
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := e.Render(ctx, view("entry")); !errors.Is(err, render.ErrTimeout) {
		t.Errorf("%v", err)
	}
}

func TestProcessesAreRecycled(t *testing.T) {
	e := startEngine(t, func(c *Config) { c.MaxRenders = 2 })
	var bodies []string
	for range 5 {
		eventually(t, func() bool {
			page, err := e.Render(t.Context(), view("entry"))
			if err == nil {
				bodies = append(bodies, string(page.Body))
			}
			return err == nil
		})
	}
	if strings.Join(bodies, "") != "<p>1</p><p>2</p><p>1</p><p>2</p><p>1</p>" || e.Status().Restarts != 0 {
		t.Errorf("%v, restarts %d", bodies, e.Status().Restarts)
	}
}

func TestAnIdleProcessThatStopsAnsweringIsReplaced(t *testing.T) {
	e := startEngine(t, func(c *Config) { c.Bundle = "testdata/deaf.cjs"; c.PingEvery = 50 * time.Millisecond })
	eventually(t, func() bool { return e.spawns.Load() >= 2 })
}

func TestPoolsOfSeveralProcesses(t *testing.T) {
	e := startEngine(t, func(c *Config) { c.Processes = 3; c.PingEvery = 20 * time.Millisecond })
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := e.Render(t.Context(), view("entry")); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	time.Sleep(100 * time.Millisecond) // pings take processes in turn
	if s := e.Status(); s.Healthy != 3 {
		t.Errorf("%+v", s)
	}
}

func TestStartRefusesWhatCannotRun(t *testing.T) {
	node := nodeBinary(t)
	cases := map[string]Config{
		"wrong theme":       {Node: node, Bundle: "testdata/wrong-theme.cjs", Theme: fixtureTheme},
		"crash at start":    {Node: node, Bundle: "testdata/crash-at-start.cjs", Theme: fixtureTheme},
		"silent":            {Node: node, Bundle: "testdata/mute.cjs", Theme: fixtureTheme, HandshakeTimeout: 200 * time.Millisecond},
		"missing bundle":    {Node: node, Bundle: "testdata/nothing.cjs", Theme: fixtureTheme},
		"bundle is a dir":   {Node: node, Bundle: "testdata", Theme: fixtureTheme},
		"relative node":     {Node: "node", Bundle: "testdata/renderer.cjs", Theme: fixtureTheme},
		"node is not node":  {Node: "/bin/echo", Bundle: "testdata/renderer.cjs", Theme: fixtureTheme},
		"node is not there": {Node: "/nonexistent/node", Bundle: "testdata/renderer.cjs", Theme: fixtureTheme},
	}
	for name, cfg := range cases {
		cfg.Logger = slog.New(slog.DiscardHandler)
		if e, err := Start(t.Context(), cfg); err == nil {
			_ = e.Close()
			t.Errorf("%s: started", name)
		}
	}
}

func TestCloseStopsEverything(t *testing.T) {
	e := startEngine(t, nil)
	dir := e.dir
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("private folder left behind: %v", err)
	}
	if _, err := e.Render(t.Context(), view("entry")); !errors.Is(err, render.ErrUnavailable) {
		t.Errorf("after close: %v", err)
	}
	if err := e.Close(); err != nil {
		t.Errorf("closing twice: %v", err)
	}
}

func TestPrivateFolderIsPrivate(t *testing.T) {
	e := startEngine(t, nil)
	info, err := os.Stat(e.dir)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("folder: %v %v", info, err)
	}
	if info, err := os.Stat(e.script); err != nil || info.Mode().Perm() != 0o400 {
		t.Errorf("script: %v %v", info, err)
	}
}

func TestFindNode(t *testing.T) {
	good := nodeBinary(t)
	if got, err := FindNode(good); err != nil || got != good {
		t.Errorf("%q, %v", got, err)
	}
	old := filepath.Join(t.TempDir(), "node")
	if err := os.WriteFile(old, []byte("#!/bin/sh\necho v1.2.3\n"), 0o700); err != nil { //nolint:gosec // G306: a fake node that must be executable
		t.Fatal(err)
	}
	if _, err := FindNode(old); err == nil || !strings.Contains(err.Error(), "needs Node 26") {
		t.Errorf("old node: %v", err)
	}
	if _, err := FindNode(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("missing node")
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := FindNode(""); err == nil || !strings.Contains(err.Error(), "RUBREL_NODE") {
		t.Errorf("no node on PATH: %v", err)
	}
}

func TestNodeMajorMatchesNvmrc(t *testing.T) {
	raw, err := os.ReadFile("../../../.nvmrc")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(raw)); got != "26" {
		t.Errorf(".nvmrc is %q but NodeMajor is %d", got, NodeMajor)
	}
}

func eventually(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("condition not reached in 10 s")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// When a replacement cannot start (here: node itself is gone for a while), the supervisor logs it,
// backs off, and recovers once the binary is back.
func TestAReplacementThatCannotStartIsRetried(t *testing.T) {
	real := nodeBinary(t)
	wrapper := filepath.Join(t.TempDir(), "node")
	write := func(script string) {
		t.Helper()
		tmp := wrapper + ".tmp"
		if err := os.WriteFile(tmp, []byte(script), 0o700); err != nil { //nolint:gosec // G306: a wrapper that must be executable
			t.Fatal(err)
		}
		if err := os.Rename(tmp, wrapper); err != nil {
			t.Fatal(err)
		}
	}
	good := "#!/bin/sh\nexec " + real + " \"$@\"\n"
	write(good)
	logs := &lockedBuffer{}
	e := startEngine(t, func(c *Config) {
		c.Node = wrapper
		c.RestartBackoff = 20 * time.Millisecond
		c.Logger = slog.New(slog.NewTextHandler(logs, nil))
	})
	write("#!/bin/sh\nexit 1\n")
	if _, err := e.Render(t.Context(), view("exit")); !errors.Is(err, render.ErrUnavailable) {
		t.Fatalf("crash: %v", err)
	}
	eventually(t, func() bool { return strings.Contains(logs.String(), "did not start") })
	write(good)
	eventually(t, func() bool { _, err := e.Render(t.Context(), view("entry")); return err == nil })
}

func TestTheBackoffGrowsAndIsCapped(t *testing.T) {
	e := &Engine{cfg: Config{RestartBackoff: 100 * time.Millisecond}}
	b := time.Duration(0)
	var seen []time.Duration
	for range 12 {
		b = e.nextBackoff(b)
		seen = append(seen, b)
	}
	if seen[0] != 100*time.Millisecond || seen[1] != 200*time.Millisecond || seen[len(seen)-1] != maxBackoff {
		t.Errorf("backoff: %v", seen)
	}
}

func TestLogWriterSplitsLinesAndBoundsThem(t *testing.T) {
	logs := &lockedBuffer{}
	w := &logWriter{log: slog.New(slog.NewTextHandler(logs, nil))}
	if n, err := w.Write([]byte("one\ntw")); n != 6 || err != nil {
		t.Fatal(n, err)
	}
	_, _ = w.Write([]byte("o\n"))
	_, _ = w.Write([]byte(strings.Repeat("x", 5000))) // a line that never ends
	_, _ = w.Write([]byte(strings.Repeat("y", 3000) + "\n"))
	out := logs.String()
	if !strings.Contains(out, "line=one") || !strings.Contains(out, "line=two") || strings.Contains(out, strings.Repeat("y", 2100)) {
		t.Errorf("log: %.300s", out)
	}
}

func TestDefaultsFillTheConfig(t *testing.T) {
	c := withDefaults(Config{})
	if c.Processes != DefaultProcesses || c.Queue != DefaultQueue || c.MaxRenders != DefaultMaxRenders ||
		c.Deadline != render.DefaultDeadline || c.PingEvery <= 0 || c.HandshakeTimeout <= 0 || c.RestartBackoff <= 0 || c.Logger == nil {
		t.Errorf("%+v", c)
	}
	if c := withDefaults(Config{Processes: 3, Queue: 4}); c.Processes != 3 || c.Queue != 4 {
		t.Errorf("explicit values are kept: %+v", c)
	}
}

func TestAClosedEngineRefusesRenders(t *testing.T) {
	e := startEngine(t, nil)
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Render(t.Context(), view("entry")); !errors.Is(err, render.ErrUnavailable) {
		t.Errorf("closed: %v", err)
	}
	if e.Ready(t.Context()) != "degraded" {
		t.Error("a closed engine is not ready")
	}
}

// A node that starts once and then refuses: a wrapper script with a flag file.
func flakyNode(t *testing.T, failures int) string {
	t.Helper()
	real := nodeBinary(t)
	dir := t.TempDir()
	wrapper := filepath.Join(dir, "node")
	script := fmt.Sprintf("#!/bin/sh\nn=$(cat %[1]s/count 2>/dev/null || echo 0)\necho $((n+1)) > %[1]s/count\n[ \"$n\" -ge %[2]d ] && exit 1\nexec %[3]s \"$@\"\n", dir, failures, real)
	if err := os.WriteFile(wrapper, []byte(script), 0o700); err != nil { //nolint:gosec // G306: a wrapper that must be executable
		t.Fatal(err)
	}
	return wrapper
}

func TestAPoolThatCannotCompleteStopsStartup(t *testing.T) {
	node := flakyNode(t, 1) // the first process starts, the second does not
	_, err := Start(t.Context(), Config{Node: node, Bundle: "testdata/renderer.cjs", Theme: fixtureTheme, Processes: 2, Logger: slog.New(slog.DiscardHandler)})
	if err == nil {
		t.Fatal("a pool that cannot complete must not start")
	}
}

func TestCloseDuringRestartAttemptsAndBackoff(t *testing.T) {
	for name, node := range map[string]string{"backoff after a crash": "", "respawn failing": "flaky"} {
		t.Run(name, func(t *testing.T) {
			if node == "flaky" {
				node = flakyNode(t, 1) // the first start works, replacements do not
			} else {
				node = nodeBinary(t)
			}
			e := startEngine(t, func(c *Config) { c.Node = node; c.RestartBackoff = time.Hour })
			_, _ = e.Render(t.Context(), view("exit")) // crash: the supervisor now waits out a long backoff
			eventually(t, func() bool { return e.Status().Restarts == 1 })
			done := make(chan struct{})
			go func() { _ = e.Close(); close(done) }()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("Close must not wait for the backoff")
			}
		})
	}
}

func TestAViewThatCannotBeEncodedIsAnError(t *testing.T) {
	e := startEngine(t, nil)
	v := view("entry")
	v.Entry.Fields = []byte("{not json") // json.Marshal refuses it
	if _, err := e.Render(t.Context(), v); !errors.Is(err, render.ErrUnavailable) {
		t.Errorf("unencodable view: %v", err)
	}
	eventually(t, func() bool { _, err := e.Render(t.Context(), view("entry")); return err == nil }) // replaced
}
func TestMemoryOfARunningPool(t *testing.T) {
	e := startEngine(t, nil)
	sizes, err := e.MemoryKB(t.Context())
	if err != nil || len(sizes) != 1 || sizes[0] < 1024 {
		t.Errorf("memory: %v %v", sizes, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := e.MemoryKB(ctx); err == nil {
		t.Error("a cancelled context stops ps")
	}
}


func TestStartFailsWithoutAPrivateFolder(t *testing.T) {
	node := nodeBinary(t)
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	if _, err := Start(t.Context(), Config{Node: node, Bundle: "testdata/renderer.cjs", Theme: fixtureTheme, Logger: slog.New(slog.DiscardHandler)}); err == nil {
		t.Error("no place to copy the bundle to")
	}
}

func TestACloseReleasesRequestsWaitingForARenderer(t *testing.T) {
	e := startEngine(t, func(c *Config) { c.Deadline = 10 * time.Second })
	go func() { _, _ = e.Render(t.Context(), view("loop")) }() // holds the only process
	eventually(t, func() bool { return len(e.slots) == 1 })
	waiting := make(chan error, 1)
	go func() { _, err := e.Render(t.Context(), view("entry")); waiting <- err }()
	eventually(t, func() bool { return len(e.slots) == 2 })
	go func() { _ = e.Close() }()
	select {
	case err := <-waiting:
		if !errors.Is(err, render.ErrUnavailable) {
			t.Errorf("a waiting request when the engine closes: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a waiting request must not outlive Close")
	}
}

func TestADeadIdleProcessIsSkipped(t *testing.T) {
	e := startEngine(t, func(c *Config) { c.Processes = 2 })
	p := <-e.idle // one of the two idle processes dies on its own
	p.kill("test")
	<-p.done // really gone, still in the idle list
	e.idle <- p
	for range 4 {
		eventually(t, func() bool { _, err := e.Render(t.Context(), view("entry")); return err == nil })
	}
}

func TestAnIdleProcessWhoseInputBrokeIsReplaced(t *testing.T) {
	e := startEngine(t, func(c *Config) { c.PingEvery = 30 * time.Millisecond })
	p := <-e.idle
	_ = p.stdin.Close() // the next ping cannot be written
	e.idle <- p
	eventually(t, func() bool { return p.dead() })
	eventually(t, func() bool { _, err := e.Render(t.Context(), view("entry")); return err == nil })
}
