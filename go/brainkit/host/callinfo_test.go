package host

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/conformance"
	"github.com/voqalize/voqalize-go/wire"
)

// signed is a token for agent "a" with these claims too, which the SDK's
// MintVoqalizeToken cannot vary. It has no key id, so every key is tried.
func signed(t *testing.T, privatePEM []byte, sessionID string, more map[string]any) string {
	t.Helper()
	claims := map[string]any{"iss": "pygato", "aud": voqalize.BrainAudience, "sub": sessionID,
		"exp": time.Now().Add(time.Minute).Unix(), "agent_id": "a"}
	for name, value := range more {
		claims[name] = value
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(privatePEM)
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	text := encode([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + encode(payload)
	digest := sha256.Sum256([]byte(text))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key.(*rsa.PrivateKey), crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return text + "." + encode(signature)
}

// askingBrain reports what CallFrom says in each hook.
type askingBrain struct {
	fnBrain
	saw func(where string, ctx context.Context)
}

func (b *askingBrain) OnSessionStart(ctx context.Context, _ *voqalize.Session) error {
	b.saw("OnSessionStart", ctx)
	return nil
}

func (b *askingBrain) Greet(ctx context.Context, _ *voqalize.Session) (string, error) {
	b.saw("Greet", ctx)
	return "hi there", nil
}

func (b *askingBrain) OnUserMessage(ctx context.Context, s *voqalize.Session, m voqalize.UserMessage, out voqalize.Speaker) error {
	b.saw("OnUserMessage", ctx)
	return b.fnBrain.OnUserMessage(ctx, s, m, out)
}

func (b *askingBrain) OnSessionEnd(ctx context.Context, _ *voqalize.Session) error {
	b.saw("OnSessionEnd", ctx)
	return nil
}

// asked plays one call and returns what CallFrom said, by hook.
func asked(t *testing.T, cfg Config, sessionID, tok string) map[string]CallInfo {
	t.Helper()
	var mu sync.Mutex
	got := map[string]CallInfo{}
	saw := func(where string, ctx context.Context) {
		mu.Lock()
		defer mu.Unlock()
		info, ok := CallFrom(ctx)
		if !ok {
			t.Errorf("no call in the ctx of %s", where)
		}
		got[where] = info
	}
	s := serve(t, cfg, Brain{Name: "b", New: func(ctx context.Context, _ *Deps, _ voqalize.Identity) (voqalize.Brain, error) {
		saw("New", ctx)
		return &askingBrain{saw: saw}, nil
	}})
	c := start(t, s.ws("/b"), sessionID, tok)
	c.send(&wire.UserMessageFrame{TurnID: 2, Text: "x"})
	c.until("echo: x")
	c.send(&wire.EndFrame{})
	c.wantClose(`1000 ""`)
	mu.Lock()
	defer mu.Unlock()
	return got
}

func TestCallFrom(t *testing.T) {
	t.Parallel()
	verified := Config{PublicKeys: []string{keys().PublicPEM}}
	unverified := Config{AllowUnverified: true}
	id := strings.Repeat("s", maxCallerValue) // the longest there is
	odd := "org-é?????"                       // question marks need a character that only base64url has
	mine := func(t *testing.T, more map[string]any) string { return signed(t, keys().PrivatePEM, id, more) }
	for _, tc := range []struct {
		name string
		cfg  Config
		tok  func(t *testing.T) string
		want CallInfo
	}{
		{"present", verified, func(t *testing.T) string { return mine(t, map[string]any{"organization_id": odd}) },
			CallInfo{id, "a", odd}},
		{"absent", verified, func(t *testing.T) string { return mine(t, nil) }, CallInfo{id, "a", ""}},
		{"a number", verified, func(t *testing.T) string { return mine(t, map[string]any{"organization_id": 7}) }, CallInfo{id, "a", ""}},
		{"null", verified, func(t *testing.T) string { return mine(t, map[string]any{"organization_id": nil}) }, CallInfo{id, "a", ""}},
		{"a list", verified, func(t *testing.T) string { return mine(t, map[string]any{"organization_id": []string{"org"}}) },
			CallInfo{id, "a", ""}},
		{"in another case", verified, func(t *testing.T) string { return mine(t, map[string]any{"Organization_ID": "org"}) },
			CallInfo{id, "a", ""}},
		{"unverified, no token", unverified, func(*testing.T) string { return "" }, CallInfo{id, "", ""}},
		{"unverified, not a token", unverified, func(*testing.T) string { return "a.b" }, CallInfo{id, "", ""}},
		{"unverified, not JSON", unverified, func(*testing.T) string { return "a.bm8.c" }, CallInfo{id, "", ""}},
		{"unverified, a token", unverified, func(t *testing.T) string { return mine(t, map[string]any{"organization_id": "org"}) },
			CallInfo{id, "", "org"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := asked(t, tc.cfg, id, tc.tok(t))
			for _, where := range []string{"New", "OnSessionStart", "Greet", "OnUserMessage", "OnSessionEnd"} {
				if got[where] != tc.want {
					t.Errorf("%s: %+v, want %+v", where, got[where], tc.want)
				}
			}
		})
	}
}

// Both calls are in their hook at the moment each asks.
func TestCallsAtOnceSeeTheirOwn(t *testing.T) {
	t.Parallel()
	var both sync.WaitGroup
	both.Add(2)
	met := make(chan struct{})
	go func() { both.Wait(); close(met) }()
	s := serve(t, Config{PublicKeys: []string{keys().PublicPEM}}, Brain{Name: "b", New: always(&fnBrain{greet: "hi there",
		onMessage: func(ctx context.Context, _ *voqalize.Session, _ voqalize.UserMessage, out voqalize.Speaker) error {
			both.Done()
			select {
			case <-met:
			case <-ctx.Done():
			}
			info, _ := CallFrom(ctx)
			return say(out, info.SessionID+" of "+info.OrganizationID)
		}})})
	var cs []*client
	for _, id := range []string{"one", "two"} {
		c := start(t, s.ws("/b"), id, signed(t, keys().PrivatePEM, id, map[string]any{"organization_id": "org-" + id}))
		c.send(&wire.UserMessageFrame{TurnID: 2, Text: "x"})
		cs = append(cs, c)
	}
	cs[0].until("one of org-one")
	cs[1].until("two of org-two")
}

// callWatcher notes the call in the ctx of every line logged.
type callWatcher struct {
	slog.Handler
	mu  sync.Mutex
	saw []CallInfo
}

func (w *callWatcher) Handle(ctx context.Context, r slog.Record) error {
	if info, ok := CallFrom(ctx); ok {
		w.mu.Lock()
		w.saw = append(w.saw, info)
		w.mu.Unlock()
	}
	return w.Handler.Handle(ctx, r)
}

// What a refused token claims reaches nobody: not New, and not a log handler that
// writes the organization on each line. Not parallel: it changes the logger.
func TestNoOrganizationBeforeTheCheck(t *testing.T) {
	was := slog.Default()
	defer slog.SetDefault(was)
	w := &callWatcher{Handler: was.Handler()}
	slog.SetDefault(slog.New(w))

	other, err := conformance.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	s := serve(t, Config{PublicKeys: []string{keys().PublicPEM}}, Brain{Name: "b", Agents: []string{"a"},
		New: func(context.Context, *Deps, voqalize.Identity) (voqalize.Brain, error) {
			t.Error("New was called")
			return nil, errors.New("no")
		}})
	for _, tok := range []string{
		signed(t, other.PrivatePEM, "forged", map[string]any{"organization_id": "theirs"}),
		signed(t, keys().PrivatePEM, "forged", map[string]any{"organization_id": "theirs", "agent_id": "z"}),
		signed(t, keys().PrivatePEM, "another", map[string]any{"organization_id": "theirs"}),
	} {
		dial(t, s.ws("/b?session_id=forged"), tok).wantClose(`4000 "unauthorized"`)
	}
	if err := s.Drain(context.Background()); err != nil { // so that every line is written
		t.Fatal(err)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.saw) > 0 {
		t.Errorf("a line of a refused call carries %+v", w.saw)
	}
}

func TestWithCall(t *testing.T) {
	t.Parallel()
	if info, ok := CallFrom(t.Context()); ok || info != (CallInfo{}) {
		t.Errorf("a ctx of no call: %+v, %v", info, ok)
	}
	want := CallInfo{SessionID: "s", AgentID: "a", OrganizationID: "o"}
	if info, ok := CallFrom(WithCall(t.Context(), want)); !ok || info != want {
		t.Errorf("%+v, %v", info, ok)
	}
}

// A brain refuses a call for good with the SDK's own error. Every other error is
// a failure, after which a new try may do better.
func TestNewChoosesTheCloseCode(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"rejected":         {voqalize.ErrSessionRejected, `4000 "unauthorized"`},
		"wraps rejected":   {fmt.Errorf("no such site: %w", voqalize.ErrSessionRejected), `4000 "unauthorized"`},
		"any other":        {errors.New("no such site"), `1011 ""`},
		"only the wording": {errors.New(voqalize.ErrSessionRejected.Error()), `1011 ""`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := serve(t, Config{}, Brain{Name: "b", New: func(context.Context, *Deps, voqalize.Identity) (voqalize.Brain, error) {
				return nil, tc.err
			}})
			dial(t, s.ws("/b?session_id=s"), "").wantClose(tc.want)
		})
	}
}
