package host

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/conformance"
	"github.com/voqalize/voqalize-go/wire"
)

// failsafe turns a hang into a failure. Nothing waits for it to pass.
const failsafe = 20 * time.Second

// keys is one keypair for the whole package (a new one takes a while).
var keys = sync.OnceValue(func() conformance.Keypair {
	kp, err := conformance.GenerateKeypair()
	if err != nil {
		panic(err)
	}
	return kp
})

func token(t *testing.T, sessionID, agentID string) string {
	t.Helper()
	tok, err := conformance.MintVoqalizeToken(keys().PrivatePEM, sessionID, agentID, 0)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// logs is where the package's default logger writes during tests: the real
// handler, so a test can look for its own session's lines.
var logs logBuffer

type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

// text is everything logged so far. Every slog call in the process waits on mu,
// and the buffer grows with -count, so it is read outside the lock.
func (l *logBuffer) text() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

type logLine struct {
	Level     string         `json:"level"`
	Message   string         `json:"message"`
	Service   string         `json:"service"`
	SessionID string         `json:"session_id"`
	AgentID   string         `json:"agent_id"`
	Fields    map[string]any `json:"fields"`
}

var sessions atomic.Int64

// newID makes a session id no other run (-count) of a test has logged.
func newID(name string) string { return fmt.Sprintf("%s-%d", name, sessions.Add(1)) }

// find returns the lines of one session with this message.
func (l *logBuffer) find(t *testing.T, sessionID, message string) []logLine {
	t.Helper()
	var out []logLine
	for raw := range strings.Lines(l.text()) {
		if !strings.Contains(raw, message) || !strings.Contains(raw, sessionID) {
			continue // parse only likely lines
		}
		var line logLine
		if err := json.Unmarshal([]byte(raw), &line); err != nil {
			t.Fatalf("not a JSON line: %s", raw)
		}
		if line.SessionID == sessionID && line.Message == message {
			out = append(out, line)
		}
	}
	return out
}

func TestMain(m *testing.M) {
	if mode := os.Getenv("HOST_TEST_CHILD"); mode != "" {
		child(mode)
		return
	}
	slog.SetDefault(slog.New(voqalize.NewLogHandler(&logs, voqalize.LogOptions{JSON: true})))
	os.Exit(m.Run())
}

// fnBrain is a brain made of functions; a nil one does nothing.
type fnBrain struct {
	greet     string
	onMessage func(ctx context.Context, s *voqalize.Session, m voqalize.UserMessage, out voqalize.Speaker) error
	onEnd     func(ctx context.Context) error
	onError   func()
	startErr  error
	greetErr  error
}

func (b *fnBrain) OnSessionStart(context.Context, *voqalize.Session) error { return b.startErr }

func (b *fnBrain) OnError(context.Context, *voqalize.Session, voqalize.Error) error {
	if b.onError != nil {
		b.onError()
	}
	return nil
}

func (b *fnBrain) Greet(context.Context, *voqalize.Session) (string, error) {
	return b.greet, b.greetErr
}

func (b *fnBrain) OnUserMessage(ctx context.Context, s *voqalize.Session, m voqalize.UserMessage, out voqalize.Speaker) error {
	if b.onMessage == nil {
		return say(out, "echo: "+m.Text)
	}
	return b.onMessage(ctx, s, m, out)
}

func (b *fnBrain) OnSessionEnd(ctx context.Context, _ *voqalize.Session) error {
	if b.onEnd == nil {
		return nil
	}
	return b.onEnd(ctx)
}

func say(out voqalize.Speaker, text string) error {
	if _, err := out.Start(); err != nil {
		return err
	}
	if err := out.Chunk(text); err != nil {
		return err
	}
	return out.End()
}

func always(b voqalize.Brain) func(context.Context, *Deps, voqalize.Identity) (voqalize.Brain, error) {
	return func(context.Context, *Deps, voqalize.Identity) (voqalize.Brain, error) { return b, nil }
}

func hello(context.Context, *Deps, voqalize.Identity) (voqalize.Brain, error) {
	return &fnBrain{greet: "hi there"}, nil
}

// served is a Server listening on localhost.
type served struct {
	*Server
	http string // http://127.0.0.1:port
}

func (s served) ws(path string) string { return "ws" + strings.TrimPrefix(s.http, "http") + path }

// serve runs brains, unverified unless cfg has keys, and cuts what is left
// when the test ends.
func serve(t *testing.T, cfg Config, brains ...Brain) served {
	t.Helper()
	if cfg.PublicKeys == nil {
		cfg.AllowUnverified = true
	}
	s, err := New(cfg, brains...)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Serve(ln) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_ = s.Drain(ctx)
		_ = s.Close()
		if err := await(t, done, "Serve to return"); err != nil {
			t.Errorf("Serve: %v", err)
		}
	})
	return served{s, "http://" + ln.Addr().String()}
}

func await[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(failsafe):
		t.Fatalf("timed out waiting for %s", what)
		panic("unreachable")
	}
}

// client is the Voqalize side of a connection.
type client struct {
	t    *testing.T
	conn *websocket.Conn
}

// tryDial returns the HTTP status when the upgrade is refused.
func tryDial(url, tok string) (*websocket.Conn, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), failsafe)
	defer cancel()
	h := http.Header{"Origin": {"https://elsewhere.example"}}
	if tok != "" {
		h.Set("Authorization", "Bearer "+tok)
	}
	conn, resp, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: h})
	if err == nil {
		return conn, 101, nil
	}
	if resp != nil {
		return nil, resp.StatusCode, nil
	}
	return nil, 0, err
}

func dial(t *testing.T, url, tok string) *client {
	t.Helper()
	conn, status, err := tryDial(url, tok)
	if conn == nil {
		t.Fatalf("dial %s: status %d, %v", url, status, err)
	}
	t.Cleanup(func() { _ = conn.CloseNow() })
	return &client{t, conn}
}

// start dials a session and waits until its brain has greeted.
func start(t *testing.T, base, sessionID, tok string) *client {
	t.Helper()
	c := dial(t, base+"?session_id="+sessionID, tok)
	c.send(&wire.SessionStartFrame{SessionID: sessionID, TurnID: 1, WireVersion: wire.WireVersion})
	c.until("hi there")
	return c
}

func (c *client) send(f wire.Frame) {
	c.t.Helper()
	if err := c.conn.Write(context.Background(), websocket.MessageBinary, encode(c.t, f)); err != nil {
		c.t.Fatal(err)
	}
}

func encode(t *testing.T, f wire.Frame) []byte {
	t.Helper()
	b, err := wire.WireSerializer{}.Serialize(f)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (c *client) recv() (wire.Frame, error) {
	ctx, cancel := context.WithTimeout(context.Background(), failsafe)
	defer cancel()
	_, b, err := c.conn.Read(ctx)
	if err != nil {
		return nil, err
	}
	return wire.WireSerializer{}.DeserializeMessage(b)
}

// until reads until the brain has said text, to the end of the unit it is in:
// an End or a message sent any earlier may overtake the unit's last frame.
func (c *client) until(text string) {
	c.t.Helper()
	for said := false; ; {
		f, err := c.recv()
		if err != nil {
			c.t.Fatalf("waiting for %q: %v", text, err)
		}
		switch f := f.(type) {
		case *wire.SpeechChunkFrame:
			said = said || strings.Contains(f.Text, text)
		case *wire.SpeechEndFrame:
			if said {
				return
			}
		}
	}
}

// untilFatal reads until the brain's fatal ErrorFrame.
func (c *client) untilFatal(text string) {
	c.t.Helper()
	for {
		f, err := c.recv()
		if err != nil {
			c.t.Fatalf("waiting for a fatal error: %v", err)
		}
		if e, ok := f.(*wire.ErrorFrame); ok && e.Fatal && strings.Contains(e.Message, text) {
			return
		}
	}
}

// closed reads to the end: every frame, then how the socket closed.
func (c *client) closed() (frames []string, end string) {
	for {
		f, err := c.recv()
		if err != nil {
			var ce websocket.CloseError
			if errors.As(err, &ce) {
				return frames, fmt.Sprintf("%d %q", ce.Code, ce.Reason)
			}
			return frames, "no close frame: " + err.Error()
		}
		body, _ := json.Marshal(f)
		frames = append(frames, fmt.Sprintf("%T %s", f, body))
	}
}

func (c *client) wantClose(want string) {
	c.t.Helper()
	if _, end := c.closed(); end != want {
		c.t.Fatalf("closed with %s, want %s", end, want)
	}
}

// rawClient is a peer that does only what it is told: unlike a WebSocket
// library it never answers a close frame.
type rawClient struct {
	t    *testing.T
	conn net.Conn
	r    *bufio.Reader
}

func rawDial(t *testing.T, s served, target string) *rawClient {
	t.Helper()
	conn, err := net.Dial("tcp", strings.TrimPrefix(s.http, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(failsafe))
	fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: x\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n"+
		"Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n", target)
	r := bufio.NewReader(conn)
	resp, err := http.ReadResponse(r, nil)
	if err != nil || resp.StatusCode != 101 {
		t.Fatalf("upgrade: %v %v", resp, err)
	}
	return &rawClient{t, conn, r}
}

func (c *rawClient) send(f wire.Frame) {
	c.t.Helper()
	b := encode(c.t, f)
	if len(b) > 125 {
		c.t.Fatal("frame too long for rawClient")
	}
	// FIN+binary, masked with a zero key.
	if _, err := c.conn.Write(append([]byte{0x82, 0x80 | byte(len(b)), 0, 0, 0, 0}, b...)); err != nil {
		c.t.Fatal(err)
	}
}

// closeCode reads up to the server's close frame.
func (c *rawClient) closeCode() int {
	c.t.Helper()
	for {
		var head [2]byte
		if _, err := io.ReadFull(c.r, head[:]); err != nil {
			c.t.Fatal(err)
		}
		n := int(head[1])
		if n == 126 {
			var ext [2]byte
			_, _ = io.ReadFull(c.r, ext[:])
			n = int(binary.BigEndian.Uint16(ext[:]))
		}
		body := make([]byte, n)
		if _, err := io.ReadFull(c.r, body); err != nil {
			c.t.Fatal(err)
		}
		if head[0]&0x0f == 8 {
			return int(binary.BigEndian.Uint16(body))
		}
	}
}

type health struct {
	OK       *bool          `json:"ok"`
	GitSHA   string         `json:"git_sha"`
	Demos    []string       `json:"demos"`
	Active   map[string]int `json:"active"`
	Draining *bool          `json:"draining"`
}

func getHealth(t *testing.T, base string) (int, health) {
	t.Helper()
	resp, err := http.Get(base + healthPath)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var h health
	dec := json.NewDecoder(resp.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&h); err != nil {
		t.Fatal(err)
	}
	if h.OK == nil || h.Draining == nil {
		t.Fatalf("a health key is missing: %+v", h)
	}
	return resp.StatusCode, h
}

// drain runs Drain in the background.
func drain(ctx context.Context, s *Server) <-chan error {
	done := make(chan error, 1)
	go func() { done <- s.Drain(ctx) }()
	return done
}

// awaitDraining returns once Drain has begun: healthz is the outside sign.
func awaitDraining(t *testing.T, s *Server) {
	t.Helper()
	deadline := time.Now().Add(failsafe)
	for {
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest("GET", healthPath, nil))
		if rec.Code == http.StatusServiceUnavailable {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("Drain did not begin")
		}
	}
}
