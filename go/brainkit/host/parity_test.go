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

// parityCase is one way a call can go. Its expected end is written down, and
// voqalize.Handler must give the same end and the same frames.
type parityCase struct {
	name       string
	query      string // "?session_id=s1" when empty
	newBrain   voqalize.BrainFactory
	unverified bool
	token      func(t *testing.T) string
	drive      func(c *client)
	want       string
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
		{name: "New fails", token: good, newBrain: fixed(nil, errors.New("no")), want: `1000 ""`},
		{name: "New returns nil", token: good, newBrain: fixed(nil, nil), want: `1000 ""`},
		{name: "greeting fails", token: good, newBrain: fixed(&fnBrain{greetErr: errors.New("no")}, nil), want: `1000 ""`,
			drive: func(c *client) { c.send(startFrame()); c.send(&wire.EndFrame{}) }},
		{name: "text message is skipped", token: good, newBrain: greeter, want: `1000 ""`, drive: func(c *client) {
			if err := c.conn.Write(context.Background(), websocket.MessageText, []byte("hello?")); err != nil {
				c.t.Fatal(err)
			}
			c.send(startFrame())
			c.until("hi there")
			c.send(&wire.EndFrame{})
		}},
		{name: "largest message", token: good, newBrain: greeter, want: `1000 ""`, drive: func(c *client) {
			c.send(startFrame())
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
			if end != tc.want || sdkEnd != tc.want {
				t.Errorf("closed with %s, the SDK with %s, want %s", end, sdkEnd, tc.want)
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

// The peer vanishing ends the session on both.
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
		c := start(t, url, "s1", "")
		_ = c.conn.CloseNow()
		await(t, ended, "OnSessionEnd after a hang-up")
	}
}
