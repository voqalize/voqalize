package scripted_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	openaisdk "github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
	"google.golang.org/genai"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/conformance"
	"github.com/voqalize/voqalize-go/gemini"
	"github.com/voqalize/voqalize-go/openai"
	"github.com/voqalize/voqalize-go/voice"

	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

// ─── The brains ──────────────────────────────────────────────────────────────

type product struct {
	ProductID string `json:"product_id"`
}

type noArgs struct{}

// shop is what both brains share: two tools that record their calls, and what
// each turn ended with.
type shop struct {
	mu    sync.Mutex
	calls []string
	turns []error
	// after, when set, is a line the brain writes itself at the end of a turn,
	// so a turn in which the model said nothing still ends in speech.
	after string
}

func (b *shop) record(call string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.calls = append(b.calls, call)
}

func (b *shop) called() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.calls)
}

// turnErr is what the model loop of the i-th turn returned.
func (b *shop) turnErr(t *testing.T, i int) error {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	if i >= len(b.turns) {
		t.Fatalf("%d turns ended, want turn %d", len(b.turns), i)
	}
	return b.turns[i]
}

func (b *shop) tools() []voice.Tool {
	return []voice.Tool{
		voice.NewTool("open_product", "Open a product.", func(_ context.Context, _ *voqalize.Session, p product) (string, error) {
			b.record("open_product " + p.ProductID)
			return "opened", nil
		}),
		voice.NeedsResultNow(voice.NewTool("read_cart", "Read the cart.", func(context.Context, *voqalize.Session, noArgs) (string, error) {
			b.record("read_cart")
			return "two phones", nil
		})),
	}
}

// ended files how a turn's model loop went, then says the brain's own line.
func (b *shop) ended(ctx context.Context, err error, say func(string) error) error {
	b.mu.Lock()
	b.turns = append(b.turns, err)
	after := b.after
	b.mu.Unlock()
	if after == "" || ctx.Err() != nil {
		return nil
	}
	return say(after)
}

type geminiShop struct {
	*gemini.GeminiBrain
	shop *shop
}

func (b geminiShop) OnUserMessage(ctx context.Context, s *voqalize.Session, m voqalize.UserMessage, out voqalize.Speaker) error {
	return b.shop.ended(ctx, b.GeminiBrain.OnUserMessage(ctx, s, m, out), func(line string) error {
		return b.SayLine(out, line, voice.SayLineOptions{})
	})
}

type openaiShop struct {
	*openai.OpenAIBrain
	shop *shop
}

func (b openaiShop) OnUserMessage(ctx context.Context, s *voqalize.Session, m voqalize.UserMessage, out voqalize.Speaker) error {
	return b.shop.ended(ctx, b.OpenAIBrain.OnUserMessage(ctx, s, m, out), func(line string) error {
		return b.SayLine(out, line, voice.SayLineOptions{})
	})
}

// ─── The rig ─────────────────────────────────────────────────────────────────

func geminiModels(t *testing.T, baseURL string) *genai.Models {
	t.Helper()
	client, err := genai.NewClient(t.Context(), &genai.ClientConfig{
		APIKey: "test", Backend: genai.BackendGeminiAPI, HTTPOptions: genai.HTTPOptions{BaseURL: baseURL},
	})
	if err != nil {
		t.Fatal(err)
	}
	return client.Models
}

func openaiClient(baseURL string) openaisdk.Client {
	return openaisdk.NewClient(option.WithAPIKey("test"), option.WithBaseURL(baseURL), option.WithUnsafeAllowHTTP())
}

// provider is one half of every test: a server and a brain on its real client.
type provider struct {
	name  string
	serve func(scripted.Script) *scripted.Server
	brain func(t *testing.T, url string, s *shop, maxHops int) voqalize.Brain
}

var providers = []provider{
	{"gemini", scripted.NewGemini, func(t *testing.T, url string, s *shop, maxHops int) voqalize.Brain {
		return geminiShop{gemini.New(geminiModels(t, url), gemini.Options{
			SystemInstruction: "You sell phones.", Model: "gemini-test", Tools: s.tools, MaxToolHops: maxHops,
		}), s}
	}},
	{"openai", scripted.NewOpenAI, func(_ *testing.T, url string, s *shop, maxHops int) voqalize.Brain {
		client := openaiClient(url)
		return openaiShop{openai.New(&client.Responses, openai.Options{
			SystemInstruction: "You sell phones.", Model: "gpt-test", Tools: s.tools, MaxToolHops: maxHops,
		}), s}
	}},
}

type rig struct {
	*conformance.VoqalizeDriver
	t    *testing.T
	srv  *scripted.Server
	shop *shop
}

// each runs a test on both providers.
func each(t *testing.T, test func(t *testing.T, start func(s *shop, script scripted.Script) rig)) {
	for _, p := range providers {
		t.Run(p.name, func(t *testing.T) {
			test(t, func(s *shop, script scripted.Script) rig { return p.start(t, s, 0, script) })
		})
	}
}

// start hosts the brain on a real socket and opens a call to it.
func (p provider) start(t *testing.T, s *shop, maxHops int, script scripted.Script) rig {
	t.Helper()
	srv := p.serve(script)
	t.Cleanup(srv.Close)
	brains, err := conformance.StartBrainServer(t.Context(), func(context.Context, voqalize.Identity) (voqalize.Brain, error) {
		return p.brain(t, srv.URL(), s, maxHops), nil
	}, conformance.BrainServerOptions{AllowUnverified: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = brains.Close() })
	d := conformance.NewVoqalizeDriver(conformance.NewDirectConnection(brains.URL(), "s1", ""), "s1")
	d.DefaultTimeout = 10 * time.Second // a bound for a broken run, never waited out
	d.QuietFor = 20 * time.Millisecond
	if err := d.Open(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	if _, err := d.StartSession(t.Context(), conformance.StartOptions{GreetingTimeout: time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	return rig{d, t, srv, s}
}

func (r rig) says(text string) *conformance.Turn {
	r.t.Helper()
	turn, err := r.UserSays(r.t.Context(), text, conformance.TurnOptions{})
	if err != nil {
		r.t.Fatal(err)
	}
	return turn
}

func (r rig) heard(turn *conformance.Turn, want string) {
	r.t.Helper()
	if turn.Text() != want {
		r.t.Fatalf("the brain said %q, want %q (script: %v)", turn.Text(), want, r.srv.Err())
	}
}

func (r rig) ran(want ...string) {
	r.t.Helper()
	if got := r.shop.called(); !slices.Equal(got, want) {
		r.t.Fatalf("tools ran %q, want %q", got, want)
	}
}

// ok checks that the whole script played.
func (r rig) ok(requests int) {
	r.t.Helper()
	if err := r.srv.Err(); err != nil {
		r.t.Fatal(err)
	}
	if n := len(r.srv.Requests()); n != requests {
		r.t.Fatalf("%d model requests, want %d", n, requests)
	}
}

// failed checks that the script failed with exactly these messages.
func (r rig) failed(want ...string) {
	r.t.Helper()
	err := r.srv.Err()
	if err == nil {
		r.t.Fatal("the script did not fail")
	}
	got := strings.Split(err.Error(), "\n")
	if !slices.Equal(got, want) {
		r.t.Fatalf("the script failed with\n%s\nwant\n%s", err, strings.Join(want, "\n"))
	}
}

func arrived(t *testing.T, what string, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(20 * time.Second):
		t.Fatalf("never happened: %s", what)
	}
}

func openCall(id string) []scripted.Call {
	return []scripted.Call{{Name: "open_product", Args: map[string]any{"product_id": id}}}
}

// ─── A brain on the real client ──────────────────────────────────────────────

func TestText(t *testing.T) {
	each(t, func(t *testing.T, start func(*shop, scripted.Script) rig) {
		r := start(&shop{}, scripted.Script{{Match: "phones", Text: "We have <two> & more."}, {Match: "cheaper", Text: "The Pixel."}})
		r.heard(r.says("Which phones do you have?"), "We have <two> & more.")
		r.heard(r.says("Which is cheaper?"), "The Pixel.")
		r.ok(2)
		if u := r.srv.Unused(); len(u) != 0 {
			t.Fatalf("unused replies %v", u)
		}
	})
}

// chunks is the speech chunks the brain sent on a turn's one unit.
func chunks(t *testing.T, turn *conformance.Turn) []string {
	t.Helper()
	if len(turn.Units) != 1 {
		t.Fatalf("%d speech units, want 1", len(turn.Units))
	}
	return turn.Units[0].Texts
}

func TestChunkedText(t *testing.T) {
	each(t, func(t *testing.T, start func(*shop, scripted.Script) rig) {
		want := []string{"One, ", "two, ", "three."}
		r := start(&shop{}, scripted.Script{{Match: "count", Chunks: want}})
		if got := chunks(t, r.says("count to three")); !slices.Equal(got, want) {
			t.Fatalf("chunks %q, want %q", got, want)
		}
		r.ok(1)
	})
}

func TestTextWithACall(t *testing.T) {
	each(t, func(t *testing.T, start func(*shop, scripted.Script) rig) {
		r := start(&shop{}, scripted.Script{
			{Match: "Pixel", Text: "Pulling it up.", Calls: openCall("pixel-9")},
			{Match: "iPhone", Chunks: []string{"And ", "this."}, Calls: openCall("iphone-20")},
		})
		r.heard(r.says("Show me the Pixel"), "Pulling it up.")
		r.heard(r.says("And the iPhone"), "And this.")
		r.ran("open_product pixel-9", "open_product iphone-20")
		r.ok(2)
	})
}

func TestCallAlone(t *testing.T) {
	each(t, func(t *testing.T, start func(*shop, scripted.Script) rig) {
		r := start(&shop{after: "Done."}, scripted.Script{{Match: "Pixel", Calls: openCall("pixel-9")}})
		r.heard(r.says("Show me the Pixel"), "Done.")
		r.ran("open_product pixel-9")
		r.ok(1)
	})
}

// The second request's newest user message holds only the tool's result on
// Gemini, and the last user text is still what the user said.
func TestNeedsResultNowAsksAgain(t *testing.T) {
	each(t, func(t *testing.T, start func(*shop, scripted.Script) rig) {
		r := start(&shop{}, scripted.Script{
			{Match: "cart", Text: "Let me look.", Calls: []scripted.Call{{Name: "read_cart"}}},
			{Match: "cart", Text: "Two phones."},
		})
		r.heard(r.says("What is in my cart?"), "Let me look. Two phones.")
		r.ran("read_cart")
		r.ok(2)
		second, err := json.Marshal(r.srv.Requests()[1].Body)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(second, []byte("two phones")) {
			t.Fatalf("the second request does not carry the tool's result: %s", second)
		}
	})
}

// The brain's last request after MaxToolHops switches calls off, and a call
// scripted there is dropped.
func TestACallIsDroppedWhenTheRequestAllowsNone(t *testing.T) {
	read := []scripted.Call{{Name: "read_cart"}}
	for _, p := range providers {
		t.Run(p.name, func(t *testing.T) {
			r := p.start(t, &shop{}, 1, scripted.Script{
				{Match: "cart", Calls: read},
				{Match: "cart", Text: "Two phones.", Calls: read},
			})
			r.heard(r.says("What is in my cart?"), "Two phones.")
			r.ran("read_cart")
			r.ok(2)
		})
	}
}

func TestProviderError(t *testing.T) {
	each(t, func(t *testing.T, start func(*shop, scripted.Script) rig) {
		s := &shop{after: "Sorry."}
		r := start(s, scripted.Script{{Match: "phones", Error: "the model is down"}, {Match: "again", Text: "Two."}})
		r.heard(r.says("Which phones?"), "Sorry.")
		err := s.turnErr(t, 0)
		var g genai.APIError
		var o *openaisdk.Error
		switch {
		case errors.As(err, &g):
			if g.Code != 500 || g.Message != "the model is down" || g.Status != "INTERNAL" {
				t.Fatalf("Gemini error %+v", g)
			}
		case errors.As(err, &o):
			if o.StatusCode != 500 || o.Message != "the model is down" || o.Type != "server_error" {
				t.Fatalf("OpenAI error %d %q %q", o.StatusCode, o.Message, o.Type)
			}
		default:
			t.Fatalf("the turn ended with %v (%T), not a provider error", err, err)
		}
		// Not retried: the next reply is still there for the next turn.
		r.heard(r.says("Try again"), "Two. Sorry.")
		r.ok(2)
	})
}

func TestBargeInMidStream(t *testing.T) {
	each(t, func(t *testing.T, start func(*shop, scripted.Script) rig) {
		hold := scripted.NewHold(1)
		r := start(&shop{}, scripted.Script{
			{Match: "story", Chunks: []string{"Once upon a time ", "NEVER"}, Calls: openCall("never"), Hold: hold},
			{Match: "stop", Text: "Stopped."},
		})
		turn, err := r.BargeIn(t.Context(), "Tell me a story", conformance.BargeInOptions{SpeakDelay: -1})
		if err != nil {
			t.Fatal(err)
		}
		if turn.Heard == nil || *turn.Heard != "Once upon a time " {
			t.Fatalf("heard %v", turn.Heard)
		}
		arrived(t, "the brain dropped the model request", hold.Abandoned)
		r.heard(r.says("Please stop"), "Stopped.")
		r.ran()
		r.ok(2)
	})
}

func TestReleasedHoldPlaysTheRest(t *testing.T) {
	each(t, func(t *testing.T, start func(*shop, scripted.Script) rig) {
		hold := scripted.NewHold(1)
		r := start(&shop{}, scripted.Script{{Match: "count", Chunks: []string{"One, ", "two."}, Hold: hold}})
		done := make(chan struct{})
		go func() {
			defer close(done)
			<-hold.Reached
			hold.Release <- struct{}{}
		}()
		r.heard(r.says("count"), "One, two.")
		arrived(t, "the hold was released", done)
		r.ok(1)
	})
}

func TestMismatch(t *testing.T) {
	each(t, func(t *testing.T, start func(*shop, scripted.Script) rig) {
		r := start(&shop{after: "Sorry."}, scripted.Script{{Match: "phones", Text: "Two."}, {Match: "price", Text: "Ten."}})
		r.heard(r.says("Which phones?"), "Two. Sorry.")
		// "phones" is in the conversation, but not in the last user text.
		r.heard(r.says("Which colour?"), "Sorry.")
		r.failed(
			`scripted: request 2: the last user text is "Which colour?", but reply 2 matches "price"`,
			`scripted: reply 2 (match "price") was not used`,
		)
	})
}

func TestAnOldUserTextDoesNotMatch(t *testing.T) {
	each(t, func(t *testing.T, start func(*shop, scripted.Script) rig) {
		r := start(&shop{after: "Sorry."}, scripted.Script{{Match: "phones", Text: "Two."}, {Match: "phones", Text: "Again."}})
		r.says("Which phones?")
		r.heard(r.says("Which colour?"), "Sorry.")
		r.failed(
			`scripted: request 2: the last user text is "Which colour?", but reply 2 matches "phones"`,
			`scripted: reply 2 (match "phones") was not used`,
		)
	})
}

func TestNoReplyLeft(t *testing.T) {
	each(t, func(t *testing.T, start func(*shop, scripted.Script) rig) {
		r := start(&shop{after: "Sorry."}, scripted.Script{{Text: "Two."}})
		r.says("Which phones?")
		r.heard(r.says("Which colour?"), "Sorry.")
		r.failed(`scripted: request 2: no reply is left for "Which colour?"`)
	})
}

func TestUnusedReply(t *testing.T) {
	each(t, func(t *testing.T, start func(*shop, scripted.Script) rig) {
		r := start(&shop{}, scripted.Script{{Match: "phones", Text: "Two."}, {Match: "price", Text: "Ten."}})
		r.heard(r.says("Which phones?"), "Two.")
		if u := r.srv.Unused(); len(u) != 1 || u[0].Text != "Ten." {
			t.Fatalf("unused %+v", u)
		}
		r.failed(`scripted: reply 2 (match "price") was not used`)
	})
}

func TestUndeclaredTool(t *testing.T) {
	each(t, func(t *testing.T, start func(*shop, scripted.Script) rig) {
		r := start(&shop{after: "Sorry."}, scripted.Script{{Match: "pay", Text: "Paying.", Calls: []scripted.Call{{Name: "pay"}}}})
		r.heard(r.says("Let me pay"), "Sorry.")
		r.ran()
		r.failed(`scripted: request 1: reply 1 calls "pay", which the request does not declare`)
	})
}

func TestRequestsAreRecorded(t *testing.T) {
	each(t, func(t *testing.T, start func(*shop, scripted.Script) rig) {
		r := start(&shop{}, scripted.Script{{Match: "phones", Text: "Two."}})
		r.says("Which phones?")
		req := r.srv.Requests()[0]
		if req.Body["input"] != nil {
			if req.Path != "/responses" || req.Model != "gpt-test" || req.Body["instructions"] != "You sell phones." {
				t.Fatalf("request %+v", req)
			}
			return
		}
		prompt := map[string]any{"role": "user", "parts": []any{map[string]any{"text": "You sell phones."}}}
		if req.Path != "/v1/models/gemini-test:streamGenerateContent" || req.Model != "gemini-test" ||
			!reflect.DeepEqual(req.Body["systemInstruction"], prompt) {
			t.Fatalf("request %+v", req)
		}
	})
}

// ─── The server alone ────────────────────────────────────────────────────────

// post sends one request body and returns the status and the whole response.
func post(t *testing.T, url, body string) (int, string) {
	t.Helper()
	resp, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(raw)
}

const geminiPath = "/v1beta/models/m:streamGenerateContent?alt=sse"

// The parameter name comes from each request's own declaration: Python's own
// name for it, Go's "args", or none.
func TestGeminiWrapsFieldsInTheDeclaredParameter(t *testing.T) {
	model := `{"type":"object","properties":{"id":{"type":"string"}}}`
	for name, tc := range map[string]struct{ declaration, want string }{
		"go":             {`"parametersJsonSchema":{"type":"object","properties":{"args":` + model + `}}`, `{"args":{"id":"x"}}`},
		"python name":    {`"parametersJsonSchema":{"type":"object","properties":{"action":` + model + `}}`, `{"action":{"id":"x"}}`},
		"older Schema":   {`"parameters":{"type":"OBJECT","properties":{"action":{"type":"OBJECT"}}}`, `{"action":{"id":"x"}}`},
		"$ref":           {`"parametersJsonSchema":{"properties":{"node":{"$ref":"#/$defs/Node"}},"$defs":{"Node":` + model + `}}`, `{"node":{"id":"x"}}`},
		"optional":       {`"parametersJsonSchema":{"properties":{"node":{"anyOf":[` + model + `,{"type":"null"}]}}}`, `{"node":{"id":"x"}}`},
		"one flat field": {`"parametersJsonSchema":{"type":"object","properties":{"id":{"type":"string"}}}`, `{"id":"x"}`},
		"flat fields":    {`"parametersJsonSchema":{"type":"object","properties":{"id":{"type":"object"},"n":{"type":"object"}}}`, `{"id":"x"}`},
		"no parameters":  {`"description":"d"`, `{"id":"x"}`},
	} {
		t.Run(name, func(t *testing.T) {
			srv := scripted.NewGemini(scripted.Script{{Calls: []scripted.Call{{Name: "f", Args: map[string]any{"id": "x"}}}}})
			defer srv.Close()
			status, got := post(t, srv.URL()+geminiPath, `{"contents":[],"tools":[{"functionDeclarations":[{"name":"f",`+tc.declaration+`}]}]}`)
			if status != 200 || !strings.Contains(got, `"args":`+tc.want+`,"id":"call_0_f"`) {
				t.Fatalf("%d %s\nwant args %s", status, got, tc.want)
			}
		})
	}
}

// A request that names the tools it may call gets only the calls to those.
func TestNamedToolChoice(t *testing.T) {
	script := scripted.Script{{Calls: []scripted.Call{{Name: "a"}, {Name: "b"}}}}
	check := func(t *testing.T, status int, got string) {
		t.Helper()
		if status != 200 || strings.Contains(got, "call_0_a") || !strings.Contains(got, "call_0_b") {
			t.Fatalf("%d %s", status, got)
		}
	}
	t.Run("gemini", func(t *testing.T) {
		srv := scripted.NewGemini(script)
		defer srv.Close()
		status, got := post(t, srv.URL()+geminiPath, `{"tools":[{"functionDeclarations":[{"name":"a"},{"name":"b"}]}],
			"toolConfig":{"functionCallingConfig":{"mode":"ANY","allowedFunctionNames":["b"]}}}`)
		check(t, status, got)
	})
	t.Run("openai", func(t *testing.T) {
		srv := scripted.NewOpenAI(script)
		defer srv.Close()
		status, got := post(t, srv.URL()+"/responses", `{"stream":true,"tools":[{"type":"function","name":"a"},{"type":"function","name":"b"}],
			"tool_choice":{"type":"function","name":"b"}}`)
		check(t, status, got)
		// The API sends the arguments as JSON text, which openai-go does not insist on.
		if !strings.Contains(got, `"arguments":"{}"`) {
			t.Fatalf("arguments are not a string: %s", got)
		}
	})
}

func TestARequestThatIsNotAStreamIsAFailure(t *testing.T) {
	for name, tc := range map[string]struct {
		serve      func(scripted.Script) *scripted.Server
		path, body string
		want       string
	}{
		"gemini unary":      {scripted.NewGemini, "/v1beta/models/m:generateContent", `{}`, "is not POST"},
		"gemini not sse":    {scripted.NewGemini, "/v1beta/models/m:streamGenerateContent", `{}`, "alt=sse"},
		"openai unary":      {scripted.NewOpenAI, "/responses", `{}`, `does not set "stream": true`},
		"openai other path": {scripted.NewOpenAI, "/chat/completions", `{"stream":true}`, "is not POST"},
		"not JSON":          {scripted.NewOpenAI, "/responses", `nope`, "invalid character"},
	} {
		t.Run(name, func(t *testing.T) {
			srv := tc.serve(scripted.Script{{Text: "Never."}})
			defer srv.Close()
			if status, got := post(t, srv.URL()+tc.path, tc.body); status != 400 {
				t.Fatalf("%d %s", status, got)
			}
			if err := srv.Err(); !strings.Contains(err.Error(), tc.want) || len(srv.Requests()) != 1 || len(srv.Unused()) != 1 {
				t.Fatalf("err %v, %d requests", err, len(srv.Requests()))
			}
		})
	}
}

func TestHoldBeforeTheFirstChunk(t *testing.T) {
	hold := scripted.NewHold(0)
	srv := scripted.NewOpenAI(scripted.Script{{Text: "late", Hold: hold}})
	defer srv.Close()
	resp, err := http.Post(srv.URL()+"/responses", "application/json", strings.NewReader(`{"stream":true}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	arrived(t, "the hold was reached", hold.Reached)
	// Closing the server ends a held stream, with nothing sent.
	srv.Close()
	if raw, _ := io.ReadAll(resp.Body); len(raw) != 0 {
		t.Fatalf("sent %q while held", raw)
	}
}

// With a hold after the speech, the calls wait for the release.
func TestHoldBetweenTextAndCalls(t *testing.T) {
	hold := scripted.NewHold(1)
	srv := scripted.NewGemini(scripted.Script{{Text: "Hi.", Calls: []scripted.Call{{Name: "f"}}, Hold: hold}})
	defer srv.Close()
	resp, err := http.Post(srv.URL()+geminiPath, "application/json", strings.NewReader(`{"tools":[{"functionDeclarations":[{"name":"f"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	arrived(t, "the hold was reached", hold.Reached)
	first := make([]byte, 4096)
	n, err := resp.Body.Read(first)
	if err != nil || !bytes.Contains(first[:n], []byte("Hi.")) || bytes.Contains(first[:n], []byte("functionCall")) {
		t.Fatalf("before the release: %q %v", first[:n], err)
	}
	close(hold.Release)
	if rest, err := io.ReadAll(resp.Body); err != nil || !bytes.Contains(rest, []byte("functionCall")) {
		t.Fatalf("after the release: %q %v", rest, err)
	}
}

func TestAScriptReadsFromAScenario(t *testing.T) {
	var got scripted.Script
	err := json.Unmarshal([]byte(`[{"match":"a","text":"b","chunks":["c"],"calls":[{"name":"d","args":{"e":1}}]},{"match":"f","error":"g"}]`), &got)
	want := scripted.Script{
		{Match: "a", Text: "b", Chunks: []string{"c"}, Calls: []scripted.Call{{Name: "d", Args: map[string]any{"e": 1.0}}}},
		{Match: "f", Error: "g"},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestABadScriptPanicsAtOnce(t *testing.T) {
	hold := scripted.NewHold(0)
	for name, script := range map[string]scripted.Script{
		"shared hold": {{Hold: hold}, {Hold: hold}},
		"not JSON":    {{Calls: []scripted.Call{{Name: "f", Args: map[string]any{"c": make(chan int)}}}}},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("no panic")
				}
			}()
			scripted.NewGemini(script).Close()
		})
	}
}
