package host

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"
)

// child is this test binary run again as a brain server (see TestMain).
func child(mode string) {
	b := Brain{Name: "b", Agents: []string{"agent-9"}, New: always(&fnBrain{
		greet: "hi there",
		onMessage: func(ctx context.Context, _ *voqalize.Session, m voqalize.UserMessage, out voqalize.Speaker) error {
			slog.InfoContext(ctx, "in the hook")
			if m.Text == "hang" {
				_ = say(out, "hanging")
				select {}
			}
			return say(out, "echo: "+m.Text)
		},
	}), Routes: func(mux *http.ServeMux, _ *Deps) {
		mux.HandleFunc("POST /stuck", func(_ http.ResponseWriter, r *http.Request) {
			slog.InfoContext(r.Context(), "stuck route")
			_, _ = io.Copy(io.Discard, r.Body)
		})
	}}
	switch mode {
	case "main":
		Main(b)
	case "short-grace":
		MainWith(func(cfg *Config) { cfg.CloseGrace = 50 * time.Millisecond; cfg.RequireAgents = true }, b)
	}
}

type process struct {
	t     *testing.T
	cmd   *exec.Cmd
	addr  string
	lines chan logLine // every line but the first few; closed at exit
	exit  chan error
}

func spawn(t *testing.T, mode string, env ...string) *process {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append([]string{"HOST_TEST_CHILD=" + mode, "PORT=0",
		"VOQALIZE_BRAIN_PUBKEYS_B64=" + base64.StdEncoding.EncodeToString([]byte(keys().PublicPEM))}, env...)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p := &process{t: t, cmd: cmd, lines: make(chan logLine, 1000), exit: make(chan error, 1)}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	go func() {
		sc := bufio.NewScanner(stderr)
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			var l logLine
			if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
				t.Errorf("not a JSON log line: %s", sc.Text())
			}
			p.lines <- l
		}
		_, _ = io.Copy(io.Discard, stderr)
		close(p.lines)
		p.exit <- cmd.Wait()
	}()
	return p
}

// line waits for a log line with this message.
func (p *process) line(message string) logLine {
	p.t.Helper()
	deadline := time.After(failsafe)
	for {
		select {
		case l, ok := <-p.lines:
			if !ok {
				p.t.Fatalf("the process ended before it logged %q", message)
			}
			if l.Message == message {
				return l
			}
		case <-deadline:
			p.t.Fatalf("no log line %q", message)
		}
	}
}

func (p *process) call(sessionID string) *client {
	p.t.Helper()
	addr, _ := p.line("host: serving").Fields["addr"].(string)
	p.addr = "127.0.0.1" + addr[strings.LastIndex(addr, ":"):]
	return start(p.t, "ws://"+p.addr+"/b", sessionID, token(p.t, sessionID, "agent-9"))
}

func (p *process) signal() { p.t.Helper(); p.send(syscall.SIGTERM) }

func (p *process) send(sig os.Signal) {
	p.t.Helper()
	if err := p.cmd.Process.Signal(sig); err != nil {
		p.t.Fatal(err)
	}
}

func TestMainDrainsOnSIGTERM(t *testing.T) {
	t.Parallel()
	p := spawn(t, "main", "VOQALIZE_GIT_SHA=cafe")
	c := p.call("proc-1")
	p.signal()
	p.line("host: draining")
	if status, h := getHealth(t, "http://"+p.addr); status != 503 || !*h.Draining || h.GitSHA != "cafe" || h.Active["b"] != 1 {
		t.Fatalf("%d %+v", status, h)
	}
	c.send(&wire.UserMessageFrame{TurnID: 2, Text: "ping"})
	c.until("echo: ping")
	if l := p.line("in the hook"); l.SessionID != "proc-1" || l.AgentID != "agent-9" || l.Service != "brain" {
		t.Errorf("the hook's line: %+v", l)
	}
	c.send(&wire.EndFrame{})
	c.wantClose(`1000 ""`)
	if err := await(t, p.exit, "the process to exit"); err != nil {
		t.Fatal(err)
	}
}

func TestMainDrainsOnSIGINT(t *testing.T) {
	t.Parallel()
	p := spawn(t, "main", "VOQALIZE_ALLOW_UNVERIFIED=1")
	p.line("host: tokens are NOT checked (AllowUnverified); for local development only")
	p.send(syscall.SIGINT)
	p.line("host: drained")
	if err := await(t, p.exit, "the process to exit"); err != nil {
		t.Fatal(err)
	}
}

// A drain that cut no call is clean, whatever a plain HTTP client does.
func TestMainExitsCleanlyPastAStuckRequest(t *testing.T) {
	t.Parallel()
	p := spawn(t, "short-grace")
	c := p.call("proc-4")
	conn, err := net.Dial("tcp", p.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = io.WriteString(conn, "POST /stuck HTTP/1.1\r\nHost: x\r\nContent-Length: 10\r\n\r\nx")
	p.line("stuck route")
	p.signal()
	p.line("host: draining")
	c.send(&wire.EndFrame{})
	c.wantClose(`1000 ""`)
	if err := await(t, p.exit, "the process to exit"); err != nil {
		t.Fatal(err)
	}
}

// The end of Run's ctx is a signal to drain, not the end of the drain.
func TestRunCtxStartsADrain(t *testing.T) {
	t.Parallel()
	s, err := New(Config{AllowUnverified: true}, Brain{Name: "b", New: hello})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.run(ctx, ln, nil) }()
	c := start(t, "ws://"+ln.Addr().String()+"/b", "runctx", "")
	cancel()
	awaitDraining(t, s)
	c.send(&wire.UserMessageFrame{TurnID: 2, Text: "ping"})
	c.until("echo: ping")
	c.send(&wire.EndFrame{})
	c.wantClose(`1000 ""`)
	if err := await(t, done, "run"); err != nil {
		t.Fatal(err)
	}
}

// A second signal cuts the drain short, and a stuck hook does not keep the
// process alive.
func TestMainSecondSignalEndsAStuckProcess(t *testing.T) {
	t.Parallel()
	p := spawn(t, "short-grace")
	c := p.call("proc-2")
	c.send(&wire.UserMessageFrame{TurnID: 2, Text: "hang"})
	c.until("hanging")
	p.signal()
	p.line("host: draining")
	p.signal()
	c.wantClose(restart)
	if err := await(t, p.exit, "the process to exit"); err == nil || p.cmd.ProcessState.ExitCode() != 1 {
		t.Fatalf("exit: %v", err)
	}
}

func TestMainDrainTimeout(t *testing.T) {
	t.Parallel()
	p := spawn(t, "main", "BRAINS_DRAIN_TIMEOUT=1ms")
	c := p.call("proc-3")
	p.signal()
	c.wantClose(restart)
	await(t, p.exit, "the process to exit")
	if code := p.cmd.ProcessState.ExitCode(); code != 1 {
		t.Fatalf("exit code %d", code)
	}
}

func TestMainRefusesABadEnvironment(t *testing.T) {
	t.Parallel()
	p := spawn(t, "main", "BRAINS_DRAIN_TIMEOUT=soon")
	if l := p.line("host: stopped"); !strings.Contains(l.Fields["err"].(string), "BRAINS_DRAIN_TIMEOUT") {
		t.Errorf("%+v", l)
	}
	await(t, p.exit, "the process to exit")
	if code := p.cmd.ProcessState.ExitCode(); code != 1 {
		t.Fatalf("exit code %d", code)
	}
}
