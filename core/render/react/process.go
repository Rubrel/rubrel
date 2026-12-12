package react

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"sync"
	"time"
)

// maxMessage bounds one line from the renderer: a longer one is a bug or an attack, and the process
// is killed rather than letting it fill the memory.
const maxMessage = 16 << 20

// message is every line the renderer writes: the handshake, a pong, a page or an error.
type message struct {
	ID       int64        `json:"id"`
	Ready    bool         `json:"ready"`
	Protocol int          `json:"protocol"`
	Theme    string       `json:"theme"`
	Pong     bool         `json:"pong"`
	Page     *pagePayload `json:"page"`
	Error    *errPayload  `json:"error"`
}

type pagePayload struct {
	Status int `json:"status"`
	Head   struct {
		Title string `json:"title"`
		Meta  []struct {
			Name    string `json:"name"`
			Content string `json:"content"`
		} `json:"meta"`
	} `json:"head"`
	Body string `json:"body"`
}

type errPayload struct {
	Kind      string `json:"kind"`
	Message   string `json:"message"`
	BlockID   string `json:"blockId"`
	BlockType string `json:"blockType"`
}

// process is one Node renderer. Go writes requests to its standard input and reads its standard
// output; a goroutine owns the reading and the reaping.
type process struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	out     chan message
	done    chan struct{} // closed once the process has exited and been reaped
	renders int
	log     *slog.Logger

	mu     sync.Mutex
	reason string // why Go ended it; empty means it ended by itself, which is a crash
}

func start(cmd *exec.Cmd, log *slog.Logger) (*process, error) {
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = &logWriter{log: log}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &process{cmd: cmd, stdin: stdin, out: make(chan message, 4), done: make(chan struct{}), log: log}
	go p.read(stdout)
	return p, nil
}

// read parses the lines until the process ends, then reaps it. Reading to the end before Wait is what
// os/exec requires.
func (p *process) read(stdout io.Reader) {
	defer close(p.done)
	r := bufio.NewReaderSize(stdout, 64<<10)
	for {
		line, err := readLine(r)
		if err != nil {
			if errors.Is(err, errTooLong) {
				p.kill("message too long")
			}
			break
		}
		var m message
		if json.Unmarshal(line, &m) != nil {
			p.log.Error("the renderer wrote a line that is not JSON")
			p.kill("garbage on standard output")
			break
		}
		select {
		case p.out <- m:
		default: // a late line nobody waits for: drop it
		}
	}
	_, _ = io.Copy(io.Discard, stdout)
	_ = p.cmd.Wait()
}

var errTooLong = errors.New("line too long")

// readLine reads one line of at most maxMessage bytes.
func readLine(r *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		chunk, err := r.ReadSlice('\n')
		line = append(line, chunk...)
		if len(line) > maxMessage {
			return nil, errTooLong
		}
		if err == nil {
			return bytes.TrimRight(line, "\r\n"), nil
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return nil, err
		}
	}
}

// kill ends the process with SIGKILL, once, and remembers why.
func (p *process) kill(reason string) {
	p.mu.Lock()
	if p.reason == "" {
		p.reason = reason
	}
	p.mu.Unlock()
	_ = p.cmd.Process.Kill()
}

// retire asks the process to exit by closing its input: it ends after the render in flight.
func (p *process) retire(reason string) {
	p.mu.Lock()
	if p.reason == "" {
		p.reason = reason
	}
	p.mu.Unlock()
	_ = p.stdin.Close()
}

func (p *process) endedOnPurpose() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.reason != ""
}

func (p *process) dead() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

// send writes one request line. A write that blocks (a process that stopped reading) is released
// when the deadline kills the process.
func (p *process) send(v any) error {
	line, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = p.stdin.Write(append(line, '\n'))
	return err
}

// await returns the message with this id, dropping any other, or the reason there is none.
func (p *process) await(ctx context.Context, id int64) (message, error) {
	for {
		select {
		case m := <-p.out:
			if m.ID == id {
				return m, nil
			}
		case <-p.done:
			return message{}, errExited
		case <-ctx.Done():
			return message{}, ctx.Err()
		}
	}
}

var errExited = errors.New("the renderer process ended")

// handshake waits for the first line and checks it names the expected protocol and theme.
func (p *process) handshake(ctx context.Context, theme string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		select {
		case m := <-p.out:
			if !m.Ready || m.Protocol != Protocol || m.Theme != theme {
				return fmt.Errorf("unexpected handshake: protocol %d, theme %q (want protocol %d, theme %q)", m.Protocol, m.Theme, Protocol, theme)
			}
			return nil
		case <-p.done:
			return errExited
		case <-ctx.Done():
			return fmt.Errorf("no handshake within %s", timeout)
		}
	}
}

// logWriter forwards the renderer's standard error to the logger, one line at a time, truncated.
type logWriter struct {
	log *slog.Logger
	buf []byte
}

func (w *logWriter) Write(b []byte) (int, error) {
	w.buf = append(w.buf, b...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		w.emit(w.buf[:i])
		w.buf = w.buf[i+1:]
	}
	if len(w.buf) > 4096 { // a line that never ends
		w.emit(w.buf)
		w.buf = nil
	}
	return len(b), nil
}

func (w *logWriter) emit(line []byte) {
	if len(line) > 2048 {
		line = line[:2048]
	}
	w.log.Info("renderer", "line", string(line))
}
