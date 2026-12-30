package host

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/conformance"
	"github.com/voqalize/voqalize-go/wire"
)

// TestConformance runs the SDK's whole suite through a Server.
func TestConformance(t *testing.T) {
	t.Parallel()
	s := serve(t, Config{PublicKeys: []string{keys().PublicPEM}}, Brain{
		Name:   "reference",
		Agents: []string{"agent_conformance"},
		New: func(ctx context.Context, _ *Deps, id voqalize.Identity) (voqalize.Brain, error) {
			return conformance.NewConformanceBrain(ctx, id)
		},
	})
	yes := true
	report := conformance.Run(t, s.ws("/reference"), conformance.SuiteOptions{
		PrivateKeyPEM: keys().PrivatePEM, IncludeReference: &yes, FailOnSkip: true,
	})
	if report.Passed() != len(conformance.Catalog) {
		t.Fatalf("%d of %d scenarios passed", report.Passed(), len(conformance.Catalog))
	}
}

// How today's Python demo host (demos/voqalize_demos/session.py under uvicorn)
// ends each of these calls, from running it on 2026-12-29:
//
//	the call                                    Python        this server
//	clean End, or Cancel                        1000          1000
//	the factory raises, a missing key included  1011          1011
//	the factory returns no brain                1000 [a]      1011
//	on_session_start raises                     1000 [b]      1000
//	greet raises                                1000 [b]      1000
//	a turn, on_rtvi or on_session_end raises    1000 [c]      1000
//	the session itself fails (a lane overflow)  1011          1011
//	the peer vanishes, or closes                no close [d]  no close
//	a rejected token                            4000          4000
//	no session_id                               HTTP 403 [e]  1008
//	an empty session_id                         4000 [e]      1008
//
// [a] Python hands the missing brain on and stays silent until Voqalize gives
// up; refused here, as a failed New. [b] The brain sends a fatal ErrorFrame,
// then End: the peer knows, and the call ends cleanly. [c] Logged; the call goes
// on. [d] Not an error, and not logged as one. [e] The contract takes the SDK's
// code here.
//
// After an End, Python closes only when the socket next delivers a message, so
// the 1000s were read after sending it an empty one.

// parityCase is one way a call can go. Its expected end is written down, and
// voqalize.Handler must give the same end and the same frames. Where it does not,
// the case names the SDK's end in sdkWant; that is for a failed call alone.
type parityCase struct {
	name       string
	query      string // "?session_id=s1" when empty
	newBrain   voqalize.BrainFactory
	unverified bool
	token      func(t *testing.T) string
	drive      func(c *client)
	want       string
	sdkWant    string // want when empty
}

func startFrame() wire.Frame {
	return &wire.SessionStartFrame{SessionID: "s1", TurnID: 1, WireVersion: wire.WireVersion}
}

func parityCases() []parityCase {
	good := func(t *testing.T) string { return token(t, "s1", "mine") }
	greeter := func(context.Context, voqalize.Identity) (voqalize.Brain, error) {
		return &fnBrain{greet: "hi there"}, nil
	}
	fixed := func(b voqalize.Brain, err error) voqalize.BrainFactory {
		return func(context.Context, voqalize.Identity) (voqalize.Brain, error) { return b, err }
	}
	return []parityCase{
		{name: "end after a turn", token: good, newBrain: greeter, want: `1000 ""`, drive: func(c *client) {
			c.send(startFrame())
			c.until("hi there")
			c.send(&wire.UserMessageFrame{TurnID: 2, Text: "ping"})
			c.until("echo: ping")
			c.send(&wire.EndFrame{})
		}},
		{name: "cancel", token: good, newBrain: greeter, want: `1000 ""`, drive: func(c *client) {
			c.send(startFrame())
			c.until("hi there")
			c.send(&wire.CancelFrame{})
		}},
		{name: "unverified", unverified: true, newBrain: greeter, want: `1000 ""`, drive: func(c *client) {
			c.send(startFrame())
			c.until("hi there")
			c.send(&wire.EndFrame{})
		}},
		{name: "no session id", query: "?", token: good, newBrain: greeter, want: `1008 "expected ?session_id="`},
		{name: "empty session id", query: "?session_id=", token: good, newBrain: greeter, want: `1008 "expected ?session_id="`},
		{name: "no token", newBrain: greeter, want: `4000 "unauthorized"`},
		{name: "forged token", newBrain: greeter, want: `4000 "unauthorized"`,
			token: func(*testing.T) string { return "not.a.jwt" }},
		{name: "another session's token", newBrain: greeter, want: `4000 "unauthorized"`,
			token: func(t *testing.T) string { return token(t, "s2", "mine") }},
		{name: "another agent's token", newBrain: greeter, want: `4000 "unauthorized"`,
			token: func(t *testing.T) string { return token(t, "s1", "theirs") }},
		{name: "expired token", newBrain: greeter, want: `4000 "unauthorized"`,
			token: func(t *testing.T) string {
				tok, err := conformance.MintVoqalizeToken(keys().PrivatePEM, "s1", "mine", -time.Minute)
				if err != nil {
					t.Fatal(err)
				}
				return tok
			}},
		{name: "New fails", token: good, newBrain: fixed(nil, errors.New("no")), want: `1011 ""`, sdkWant: `1000 ""`},
		{name: "New returns nil", token: good, newBrain: fixed(nil, nil), want: `1011 ""`, sdkWant: `1000 ""`},
		{name: "session start fails", token: good, newBrain: fixed(&fnBrain{startErr: errors.New("no")}, nil), want: `1000 ""`,
			drive: func(c *client) { c.send(startFrame()); c.untilFatal("no"); c.send(&wire.EndFrame{}) }},
		{name: "turn fails", token: good, want: `1000 ""`,
			newBrain: fixed(&fnBrain{greet: "hi there", onMessage: func(context.Context, *voqalize.Session, voqalize.UserMessage, voqalize.Speaker) error {
				return errors.New("no")
			}}, nil),
			drive: func(c *client) {
				c.send(startFrame())
				c.until("hi there")
				c.send(&wire.UserMessageFrame{TurnID: 2, Text: "x"})
				c.send(&wire.EndFrame{})
			}},
		{name: "session end fails", token: good, want: `1000 ""`,
			newBrain: fixed(&fnBrain{greet: "hi there", onEnd: func(context.Context) error { return errors.New("no") }}, nil),
			drive:    func(c *client) { c.send(startFrame()); c.until("hi there"); c.send(&wire.EndFrame{}) }},
		{name: "greeting fails", token: good, newBrain: fixed(&fnBrain{greetErr: errors.New("no")}, nil), want: `1000 ""`,
			drive: func(c *client) { c.send(startFrame()); c.untilFatal("greet failed: no"); c.send(&wire.EndFrame{}) }},
		{name: "text message is skipped", token: good, newBrain: greeter, want: `1000 ""`, drive: func(c *client) {
			c.send(startFrame())
			c.until("hi there")
			// An End, were it not sent as text.
			if err := c.conn.Write(context.Background(), websocket.MessageText, encode(c.t, &wire.EndFrame{})); err != nil {
				c.t.Fatal(err)
			}
			c.send(&wire.UserMessageFrame{TurnID: 2, Text: "ping"})
			c.until("echo: ping")
			c.send(&wire.EndFrame{})
		}},
		{name: "largest message", token: good, newBrain: greeter, want: `1000 ""`, drive: func(c *client) {
			c.send(startFrame())
			c.until("hi there")
			if err := c.conn.Write(context.Background(), websocket.MessageText, make([]byte, 1<<20)); err != nil {
				c.t.Fatal(err)
			}
			c.send(&wire.EndFrame{})
		}},
		{name: "message too big", token: good, newBrain: greeter, want: `1009 "read limited at 1048577 bytes"`, drive: func(c *client) {
			c.send(startFrame())
			c.until("hi there")
			_ = c.conn.Write(context.Background(), websocket.MessageBinary, make([]byte, 1<<20+1))
		}},
	}
}

func TestCloseCodesMatchTheSDK(t *testing.T) {
	t.Parallel()
	for _, tc := range parityCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := Config{PublicKeys: []string{keys().PublicPEM}, AllowUnverified: tc.unverified}
			sdk := httptest.NewServer(voqalize.Handler(tc.newBrain, voqalize.HandlerOptions{
				PublicKeys: cfg.PublicKeys, AllowUnverified: cfg.AllowUnverified, ExpectAgent: []string{"mine"},
			}))
			defer sdk.Close()
			ours := serve(t, cfg, Brain{Name: "b", Agents: []string{"mine"},
				New: func(ctx context.Context, _ *Deps, id voqalize.Identity) (voqalize.Brain, error) {
					return tc.newBrain(ctx, id)
				}})

			play := func(url string) (frames []string, end string) {
				query, tok := "?session_id=s1", ""
				if tc.query != "" {
					query = tc.query
				}
				if tc.token != nil {
					tok = tc.token(t)
				}
				c := dial(t, url+query, tok)
				if tc.drive != nil {
					tc.drive(c)
				}
				return c.closed()
			}
			sdkFrames, sdkEnd := play("ws" + strings.TrimPrefix(sdk.URL, "http") + "/")
			frames, end := play(ours.ws("/b"))
			sdkWant := tc.want
			if tc.sdkWant != "" {
				sdkWant = tc.sdkWant
			}
			if end != tc.want || sdkEnd != sdkWant {
				t.Errorf("closed with %s, want %s; the SDK with %s, want %s", end, tc.want, sdkEnd, sdkWant)
			}
			if !reflect.DeepEqual(frames, sdkFrames) {
				t.Errorf("frames:\n%s\nthe SDK's:\n%s", strings.Join(frames, "\n"), strings.Join(sdkFrames, "\n"))
			}
		})
	}
}

// A request that is not a WebSocket upgrade gets the SDK's answer.
func TestPlainRequestMatchesTheSDK(t *testing.T) {
	t.Parallel()
	factory := func(context.Context, voqalize.Identity) (voqalize.Brain, error) { return &fnBrain{}, nil }
	sdk := httptest.NewRecorder()
	voqalize.Handler(factory, voqalize.HandlerOptions{AllowUnverified: true}).ServeHTTP(sdk, httptest.NewRequest("GET", "/b?session_id=s", nil))
	s := serve(t, Config{}, Brain{Name: "b", New: hello})
	ours := httptest.NewRecorder()
	s.Handler().ServeHTTP(ours, httptest.NewRequest("GET", "/b?session_id=s", nil))
	if ours.Code != sdk.Code || ours.Code != http.StatusUpgradeRequired || ours.Body.String() != sdk.Body.String() {
		t.Fatalf("%d %s, the SDK %d %s", ours.Code, ours.Body, sdk.Code, sdk.Body)
	}
	if n := s.Active()["b"]; n != 0 {
		t.Fatalf("%d calls counted", n)
	}
}

// A session that fails while it runs: a stalled brain, and more interruptions
// than the priority lane holds. The SDK says 1000 to that too.
func TestFailedSessionCloses1011(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{"the SDK": `1000 ""`, "ours": `1011 ""`} {
		stalled, release := make(chan struct{}), make(chan struct{})
		b := &fnBrain{greet: "hi there", onError: func() { close(stalled); <-release }}
		var url string
		if name == "ours" {
			url = serve(t, Config{}, Brain{Name: "b", New: always(b)}).ws("/b")
		} else {
			srv := httptest.NewServer(voqalize.Handler(func(context.Context, voqalize.Identity) (voqalize.Brain, error) { return b, nil },
				voqalize.HandlerOptions{AllowUnverified: true}))
			defer srv.Close()
			url = "ws" + strings.TrimPrefix(srv.URL, "http") + "/"
		}
		id := newID("overflow")
		c := start(t, url, id, "")
		c.send(&wire.ErrorFrame{Code: wire.ErrorCodeInternal, Message: "x"})
		await(t, stalled, "the brain to stall")
		for range 40 {
			c.send(&wire.InterruptionFrame{ThroughTurn: 1})
		}
		for deadline := time.Now().Add(failsafe); len(logs.find(t, id, "voqalize: session failed")) == 0; {
			if time.Now().After(deadline) {
				t.Fatal("the session did not fail")
			}
		}
		close(release)
		if _, end := c.closed(); end != want {
			t.Errorf("%s closed with %s, want %s", name, end, want)
		}
	}
}

// The peer vanishing ends the session on both, and is no failure.
func TestHangUpEndsTheSession(t *testing.T) {
	t.Parallel()
	ended := make(chan struct{}, 2)
	newBrain := func(context.Context, voqalize.Identity) (voqalize.Brain, error) {
		return &fnBrain{greet: "hi there", onEnd: func(context.Context) error { ended <- struct{}{}; return nil }}, nil
	}
	sdk := httptest.NewServer(voqalize.Handler(newBrain, voqalize.HandlerOptions{AllowUnverified: true}))
	defer sdk.Close()
	ours := serve(t, Config{}, Brain{Name: "b", New: func(ctx context.Context, _ *Deps, id voqalize.Identity) (voqalize.Brain, error) {
		return newBrain(ctx, id)
	}})
	for _, url := range []string{"ws" + strings.TrimPrefix(sdk.URL, "http") + "/", ours.ws("/b")} {
		id := newID("hangup")
		c := start(t, url, id, "")
		_ = c.conn.CloseNow()
		await(t, ended, "OnSessionEnd after a hang-up")
		if url != ours.ws("/b") {
			continue
		}
		if err := ours.Drain(context.Background()); err != nil { // the call is over, and logged
			t.Fatal(err)
		}
		if len(logs.find(t, id, "host: call ended")) != 1 || len(logs.find(t, id, "host: call failed")) != 0 {
			t.Error("a hang-up was not logged as a normal end")
		}
	}
}
