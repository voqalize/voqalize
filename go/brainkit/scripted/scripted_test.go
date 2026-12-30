package scripted_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"runtime"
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
	"github.com/voqalize/voqalize-go/wire"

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

// turnOver is the last thing a brain sends on a turn that ran to its end. The
// socket keeps the order, so once the driver has it, it has everything the turn said.
type turnOver struct{}

// ended files how a turn's model loop went, says the brain's own line, and marks
// the turn as over.
func (b *shop) ended(ctx context.Context, s *voqalize.Session, err error, say func(string) error) error {
	b.mu.Lock()
	b.turns = append(b.turns, err)
	after := b.after
	b.mu.Unlock()
	if ctx.Err() != nil {
		return nil // cut by a barge-in
	}
	if after != "" {
		if err := say(after); err != nil {
			return err
		}
	}
	return s.Dispatch(turnOver{})
}

type geminiShop struct {
	*gemini.GeminiBrain
	shop *shop
}

func (b geminiShop) OnUserMessage(ctx context.Context, s *voqalize.Session, m voqalize.UserMessage, out voqalize.Speaker) error {
	return b.shop.ended(ctx, s, b.GeminiBrain.OnUserMessage(ctx, s, m, out), func(line string) error {
		return b.SayLine(out, line, voice.SayLineOptions{})
	})
}

type openaiShop struct {
	*openai.OpenAIBrain
	shop *shop
}

func (b openaiShop) OnUserMessage(ctx context.Context, s *voqalize.Session, m voqalize.UserMessage, out voqalize.Speaker) error {
	return b.shop.ended(ctx, s, b.OpenAIBrain.OnUserMessage(ctx, s, m, out), func(line string) error {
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
	conn *conformance.DirectConnection
	t    *testing.T
	srv  *scripted.Server
	shop *shop
}

// bound ends a broken run; no test waits it out or depends on it.
const bound = time.Minute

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
	conn := conformance.NewDirectConnection(brains.URL(), "s1", "")
	d := conformance.NewVoqalizeDriver(conn, "s1")
	d.DefaultTimeout = bound
	if err := d.Open(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	// The brains greet with silence, which there is no event to wait for: this
	// sends the session's start and goes on.
	if _, err := d.StartSession(t.Context(), conformance.StartOptions{GreetingTimeout: time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	return rig{d, conn, t, srv, s}
}

func (r rig) send(f wire.Frame) {
	r.t.Helper()
	payload, err := wire.WireSerializer{}.Serialize(f)
	if err == nil {
		err = r.conn.SendPayload(r.t.Context(), payload)
	}
	if err != nil {
		r.t.Fatal(err)
	}
}

// says plays one user turn to its end, and reports everything the brain spoke
// as heard. The driver's own UserSays takes a turn as over when the brain has
// been quiet for a while, which a busy machine breaks; this waits for the
// brain's turnOver.
func (r rig) says(text string) conformance.TurnObs {
	r.t.Helper()
	over := len(r.UICommands()) + 1
	id := r.NextTurn()
	r.send(&wire.UserMessageFrame{TurnID: id, Text: text})
	if n := len(r.CollectUICommands(r.t.Context(), over, bound)); n != over {
		r.t.Fatalf("%q: %d turns ended, want %d (script: %v)", text, n, over, r.srv.Err())
	}
	turn := r.Turns()[id]
	for _, u := range turn.Units {
		r.send(&wire.FinalizeFrame{SpeechID: u.SpeechID, HeardText: u.Text()})
	}
	return turn
}

// heard checks the text of each speech unit of a turn.
func (r rig) heard(turn conformance.TurnObs, want ...string) {
	r.t.Helper()
	var got []string
	for _, u := range turn.Units {
		got = append(got, u.Text())
	}
	if !slices.Equal(got, want) {
		r.t.Fatalf("the brain said %q, want %q (script: %v)", got, want, r.srv.Err())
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
	case <-time.After(bound):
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
func chunks(t *testing.T, turn conformance.TurnObs) []string {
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
		r.heard(r.says("What is in my cart?"), "Let me look.", "Two phones.")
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
			if g.Code != 400 || g.Message != "the model is down" || g.Status != "INVALID_ARGUMENT" {
				t.Fatalf("Gemini error %+v", g)
			}
		case errors.As(err, &o):
			if o.StatusCode != 400 || o.Message != "the model is down" || o.Type != "invalid_request_error" {
				t.Fatalf("OpenAI error %d %q %q", o.StatusCode, o.Message, o.Type)
			}
		default:
			t.Fatalf("the turn ended with %v (%T), not a provider error", err, err)
		}
		// Not retried: the next reply is still there for the next turn.
		r.heard(r.says("Try again"), "Two.", "Sorry.")
		r.ok(2)
	})
}

func TestProviderErrorMidStream(t *testing.T) {
	each(t, func(t *testing.T, start func(*shop, scripted.Script) rig) {
		s := &shop{}
		r := start(s, scripted.Script{
			{Match: "camera", Chunks: []string{"The Pixel ", "is "}, Error: "the stream broke"},
			{Match: "price", Text: "It is ", Error: "the stream broke"},
			{Match: "there", Text: "Yes."},
		})
		r.heard(r.says("A good camera"), "The Pixel is ")
		r.heard(r.says("What price?"), "It is ")
		r.heard(r.says("Are you there?"), "Yes.")
		r.ok(3)
		for i := range 2 {
			err := s.turnErr(t, i)
			if g, ok := errors.AsType[genai.APIError](err); ok {
				if g.Code != 500 || g.Message != "the stream broke" || g.Status != "INTERNAL" {
					t.Fatalf("Gemini error %+v", g)
				}
			} else if err == nil || err.Error() != "OpenAI stream error: the stream broke" {
				t.Fatalf("turn %d ended with %v", i, err)
			}
		}
	})
}

// The quiet the driver waits for after its interruption only times the heard
// text it sends, which it took before: nothing here depends on it.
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
		r.heard(r.says("Which phones?"), "Two.", "Sorry.")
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
	if resp.StatusCode == 200 && resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("content type %q", resp.Header.Get("Content-Type"))
	}
	return resp.StatusCode, string(raw)
}

const geminiPath = "/v1beta/models/m:streamGenerateContent?alt=sse"

// The parameter name comes from each request's own declaration: Python's own
// name for it, Go's "args", or none.
func TestGeminiWrapsFieldsInTheDeclaredParameter(t *testing.T) {
	model := `{"type":"object","properties":{"id":{"type":"string"}}}`
	for name, tc := range map[string]struct{ declaration, want string }{
		"go":                  {`"parametersJsonSchema":{"type":"object","properties":{"args":` + model + `}}`, `{"args":{"id":"x"}}`},
		"python name":         {`"parametersJsonSchema":{"type":"object","properties":{"action":` + model + `}}`, `{"action":{"id":"x"}}`},
		"as Python spells it": {`"parameters_json_schema":{"type":"object","properties":{"action":` + model + `}}`, `{"action":{"id":"x"}}`},
		"allOf":               {`"parametersJsonSchema":{"properties":{"node":{"allOf":[` + model + `]}}}`, `{"node":{"id":"x"}}`},
		"endless $ref":        {`"parametersJsonSchema":{"properties":{"node":{"$ref":"#/$defs/N"}},"$defs":{"N":{"$ref":"#/$defs/N"}}}`, `{"id":"x"}`},
		"older Schema":        {`"parameters":{"type":"OBJECT","properties":{"action":{"type":"OBJECT"}}}`, `{"action":{"id":"x"}}`},
		"$ref":                {`"parametersJsonSchema":{"properties":{"node":{"$ref":"#/$defs/Node"}},"$defs":{"Node":` + model + `}}`, `{"node":{"id":"x"}}`},
		"optional":            {`"parametersJsonSchema":{"properties":{"node":{"anyOf":[` + model + `,{"type":"null"}]}}}`, `{"node":{"id":"x"}}`},
		"one flat field":      {`"parametersJsonSchema":{"type":"object","properties":{"id":{"type":"string"}}}`, `{"id":"x"}`},
		"flat fields":         {`"parametersJsonSchema":{"type":"object","properties":{"id":{"type":"object"},"n":{"type":"object"}}}`, `{"id":"x"}`},
		"no parameters":       {`"description":"d"`, `{"id":"x"}`},
	} {
		t.Run(name, func(t *testing.T) {
			srv := scripted.NewGemini(scripted.Script{{Calls: []scripted.Call{{Name: "f", Args: map[string]any{"id": "x"}}}}})
			defer srv.Close()
			status, got := post(t, srv.URL()+geminiPath, `{"contents":[],"tools":[{"functionDeclarations":[{"name":"f",`+tc.declaration+`}]}]}`)
			if status != 200 || !strings.Contains(got, `"args":`+tc.want+`,"id":"call_1"`) {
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
		if status != 200 || strings.Contains(got, `"name":"a"`) || !strings.Contains(got, `"name":"b"`) {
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
		srv := scripted.NewOpenAI(append(script, script...))
		defer srv.Close()
		const tools = `{"stream":true,"tools":[{"type":"function","name":"a"},{"type":"function","name":"b"}],"tool_choice":`
		status, got := post(t, srv.URL()+"/responses", tools+`{"type":"allowed_tools","mode":"auto","tools":[{"type":"function","name":"b"}]}}`)
		check(t, status, got)
		status, got = post(t, srv.URL()+"/responses", tools+`{"type":"function","name":"b"}}`)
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

// The streams byte for byte: what a client ignores, no other test would miss.
func TestTheWholeStream(t *testing.T) {
	script := scripted.Script{
		{Match: "one two", Chunks: []string{"Hi ", "there."}, Calls: []scripted.Call{{Name: "f", Args: map[string]any{"id": "x"}}, {Name: "f"}}},
		{Calls: []scripted.Call{{Name: "g"}}},
	}
	for name, tc := range map[string]struct {
		srv                   *scripted.Server
		path, request         string
		wantFirst, wantSecond []string
	}{
		"gemini": {scripted.NewGemini(script), geminiPath,
			`{"contents":[{"role":"user","parts":[{"text":"one "},{"text":"two"}]}],
			  "tools":[{"functionDeclarations":[{"name":"f"}]},{"functionDeclarations":[{"name":"g"}]}]}`,
			[]string{
				`data: {"candidates":[{"content":{"parts":[{"text":"Hi "}],"role":"model"}}]}`,
				`data: {"candidates":[{"content":{"parts":[{"text":"there."}],"role":"model"}}]}`,
				`data: {"candidates":[{"content":{"parts":[{"functionCall":{"args":{"id":"x"},"id":"call_1","name":"f"}}],"role":"model"}}]}`,
				`data: {"candidates":[{"content":{"parts":[{"functionCall":{"args":{},"id":"call_2","name":"f"}}],"role":"model"}}]}`,
				`data: {"candidates":[{"content":{"parts":[],"role":"model"},"finishReason":"STOP"}],"usageMetadata":{"candidatesTokenCount":10,"promptTokenCount":100,"totalTokenCount":110}}`,
			},
			[]string{
				`data: {"candidates":[{"content":{"parts":[{"functionCall":{"args":{},"id":"call_3","name":"g"}}],"role":"model"}}]}`,
				`data: {"candidates":[{"content":{"parts":[],"role":"model"},"finishReason":"STOP"}],"usageMetadata":{"candidatesTokenCount":10,"promptTokenCount":100,"totalTokenCount":110}}`,
			}},
		"openai": {scripted.NewOpenAI(script), "/responses",
			`{"stream":true,"model":"m","input":"one two","tools":[{"type":"function","name":"f"},{"type":"function","name":"g"}]}`,
			[]string{
				"event: response.created\n" + `data: {"response":{"created_at":0,"id":"resp_0","model":"m","object":"response","output":[],"parallel_tool_calls":true,"status":"in_progress","tool_choice":"auto","tools":[]},"sequence_number":0,"type":"response.created"}`,
				"event: response.output_item.added\n" + `data: {"item":{"content":[],"id":"msg_0","role":"assistant","status":"in_progress","type":"message"},"output_index":0,"sequence_number":1,"type":"response.output_item.added"}`,
				"event: response.content_part.added\n" + `data: {"content_index":0,"item_id":"msg_0","output_index":0,"part":{"annotations":[],"text":"","type":"output_text"},"sequence_number":2,"type":"response.content_part.added"}`,
				"event: response.output_text.delta\n" + `data: {"content_index":0,"delta":"Hi ","item_id":"msg_0","logprobs":[],"output_index":0,"sequence_number":3,"type":"response.output_text.delta"}`,
				"event: response.output_text.delta\n" + `data: {"content_index":0,"delta":"there.","item_id":"msg_0","logprobs":[],"output_index":0,"sequence_number":4,"type":"response.output_text.delta"}`,
				"event: response.output_item.done\n" + `data: {"item":{"arguments":"{\"id\":\"x\"}","call_id":"call_1","id":"fc_call_1","name":"f","status":"completed","type":"function_call"},"output_index":1,"sequence_number":5,"type":"response.output_item.done"}`,
				"event: response.output_item.done\n" + `data: {"item":{"arguments":"{}","call_id":"call_2","id":"fc_call_2","name":"f","status":"completed","type":"function_call"},"output_index":2,"sequence_number":6,"type":"response.output_item.done"}`,
				"event: response.completed\n" + `data: {"response":{"created_at":0,"id":"resp_0","model":"m","object":"response","output":[` +
					`{"content":[{"annotations":[],"text":"Hi there.","type":"output_text"}],"id":"msg_0","role":"assistant","status":"completed","type":"message"},` +
					`{"arguments":"{\"id\":\"x\"}","call_id":"call_1","id":"fc_call_1","name":"f","status":"completed","type":"function_call"},` +
					`{"arguments":"{}","call_id":"call_2","id":"fc_call_2","name":"f","status":"completed","type":"function_call"}],` +
					`"parallel_tool_calls":true,"status":"completed","tool_choice":"auto","tools":[],` + openaiUsage + `},"sequence_number":7,"type":"response.completed"}`,
			},
			[]string{
				"event: response.created\n" + `data: {"response":{"created_at":0,"id":"resp_0","model":"m","object":"response","output":[],"parallel_tool_calls":true,"status":"in_progress","tool_choice":"auto","tools":[]},"sequence_number":0,"type":"response.created"}`,
				"event: response.output_item.done\n" + `data: {"item":{"arguments":"{}","call_id":"call_3","id":"fc_call_3","name":"g","status":"completed","type":"function_call"},"output_index":0,"sequence_number":1,"type":"response.output_item.done"}`,
				"event: response.completed\n" + `data: {"response":{"created_at":0,"id":"resp_0","model":"m","object":"response","output":[` +
					`{"arguments":"{}","call_id":"call_3","id":"fc_call_3","name":"g","status":"completed","type":"function_call"}],` +
					`"parallel_tool_calls":true,"status":"completed","tool_choice":"auto","tools":[],` + openaiUsage + `},"sequence_number":2,"type":"response.completed"}`,
			}},
	} {
		t.Run(name, func(t *testing.T) {
			defer tc.srv.Close()
			for i, want := range [][]string{tc.wantFirst, tc.wantSecond} {
				status, got := post(t, tc.srv.URL()+tc.path, tc.request)
				if whole := strings.Join(want, "\n\n") + "\n\n"; status != 200 || got != whole {
					t.Fatalf("response %d: %d\n%s\nwant\n%s", i+1, status, got, whole)
				}
			}
		})
	}
}

// What was streamed before the break stays, and the error is the last event.
func TestTheWholeStreamThatBreaks(t *testing.T) {
	script := scripted.Script{{Text: "Hi.", Calls: []scripted.Call{{Name: "f"}}, Error: "the stream broke"}}
	for name, tc := range map[string]struct {
		srv           *scripted.Server
		path, request string
		want          []string
	}{
		"gemini": {scripted.NewGemini(script), geminiPath, `{"tools":[{"functionDeclarations":[{"name":"f"}]}]}`, []string{
			`data: {"candidates":[{"content":{"parts":[{"text":"Hi."}],"role":"model"}}]}`,
			`data: {"candidates":[{"content":{"parts":[{"functionCall":{"args":{},"id":"call_1","name":"f"}}],"role":"model"}}]}`,
			`data: {"error":{"code":500,"message":"the stream broke","status":"INTERNAL"}}`,
		}},
		"openai": {scripted.NewOpenAI(script), "/responses", `{"stream":true,"model":"m","tools":[{"type":"function","name":"f"}]}`, []string{
			"event: response.created\n" + `data: {"response":{"created_at":0,"id":"resp_0","model":"m","object":"response","output":[],"parallel_tool_calls":true,"status":"in_progress","tool_choice":"auto","tools":[]},"sequence_number":0,"type":"response.created"}`,
			"event: response.output_item.added\n" + `data: {"item":{"content":[],"id":"msg_0","role":"assistant","status":"in_progress","type":"message"},"output_index":0,"sequence_number":1,"type":"response.output_item.added"}`,
			"event: response.content_part.added\n" + `data: {"content_index":0,"item_id":"msg_0","output_index":0,"part":{"annotations":[],"text":"","type":"output_text"},"sequence_number":2,"type":"response.content_part.added"}`,
			"event: response.output_text.delta\n" + `data: {"content_index":0,"delta":"Hi.","item_id":"msg_0","logprobs":[],"output_index":0,"sequence_number":3,"type":"response.output_text.delta"}`,
			"event: response.output_item.done\n" + `data: {"item":{"arguments":"{}","call_id":"call_1","id":"fc_call_1","name":"f","status":"completed","type":"function_call"},"output_index":1,"sequence_number":4,"type":"response.output_item.done"}`,
			"event: error\n" + `data: {"code":"server_error","message":"the stream broke","param":null,"sequence_number":5,"type":"error"}`,
		}},
	} {
		t.Run(name, func(t *testing.T) {
			defer tc.srv.Close()
			status, got := post(t, tc.srv.URL()+tc.path, tc.request)
			if want := strings.Join(tc.want, "\n\n") + "\n\n"; status != 200 || got != want {
				t.Fatalf("%d\n%s\nwant\n%s", status, got, want)
			}
		})
	}
}

// The whole of a request that fails at once.
func TestTheWholeError(t *testing.T) {
	script := scripted.Script{{Error: "down"}}
	for name, tc := range map[string]struct {
		srv        *scripted.Server
		path, want string
	}{
		"gemini": {scripted.NewGemini(script), geminiPath, `{"error":{"code":400,"message":"down","status":"INVALID_ARGUMENT"}}`},
		"openai": {scripted.NewOpenAI(script), "/responses", `{"error":{"code":null,"message":"down","type":"invalid_request_error"}}`},
	} {
		t.Run(name, func(t *testing.T) {
			defer tc.srv.Close()
			if status, got := post(t, tc.srv.URL()+tc.path, `{"stream":true}`); status != 400 || got != tc.want+"\n" {
				t.Fatalf("%d %s", status, got)
			}
		})
	}
}

// Calls with nothing said count as output: the stream begins, then breaks.
func TestAnErrorAfterOnlyCallsBreaksTheStream(t *testing.T) {
	srv := scripted.NewGemini(scripted.Script{{Calls: []scripted.Call{{Name: "f"}}, Error: "down"}})
	defer srv.Close()
	status, got := post(t, srv.URL()+geminiPath, `{"tools":[{"functionDeclarations":[{"name":"f"}]}]}`)
	if status != 200 || !strings.Contains(got, "functionCall") || !strings.Contains(got, `"code":500`) {
		t.Fatalf("%d %s", status, got)
	}
}

func TestAllowedToolsNamesSeveral(t *testing.T) {
	srv := scripted.NewOpenAI(scripted.Script{{Calls: []scripted.Call{{Name: "a"}, {Name: "b"}, {Name: "c"}}}})
	defer srv.Close()
	_, got := post(t, srv.URL()+"/responses", `{"stream":true,"tools":[{"type":"function","name":"a"},{"type":"function","name":"b"},{"type":"function","name":"c"}],
		"tool_choice":{"type":"allowed_tools","mode":"auto","tools":[{"type":"function","name":"a"},{"type":"function","name":"c"}]}}`)
	for name, want := range map[string]bool{"a": true, "b": false, "c": true} {
		if strings.Contains(got, `"name":"`+name+`"`) != want {
			t.Errorf("call %s: want sent %v in %s", name, want, got)
		}
	}
}

const openaiUsage = `"usage":{"input_tokens":100,"input_tokens_details":{"cache_write_tokens":0,"cached_tokens":0},` +
	`"output_tokens":10,"output_tokens_details":{"reasoning_tokens":0},"total_tokens":110}`

// A tool of another kind is not a function the model can call.
func TestOnlyFunctionsAreDeclaredTools(t *testing.T) {
	srv := scripted.NewOpenAI(scripted.Script{{Calls: []scripted.Call{{Name: "f"}}}})
	defer srv.Close()
	status, got := post(t, srv.URL()+"/responses", `{"stream":true,"tools":[{"type":"custom","name":"f"}]}`)
	if status != 400 || !strings.Contains(got, "does not declare") {
		t.Fatalf("%d %s", status, got)
	}
}

func TestEveryUnusedReplyIsReported(t *testing.T) {
	srv := scripted.NewGemini(scripted.Script{{Match: "a"}, {Match: "b"}})
	defer srv.Close()
	want := "scripted: reply 1 (match \"a\") was not used\nscripted: reply 2 (match \"b\") was not used"
	if err := srv.Err(); err == nil || err.Error() != want {
		t.Fatalf("%v", err)
	}
}

func TestTheScriptIsTheServersOwn(t *testing.T) {
	script := scripted.Script{{Text: "before"}}
	srv := scripted.NewOpenAI(script)
	defer srv.Close()
	script[0] = scripted.Reply{Text: "after"}
	if _, got := post(t, srv.URL()+"/responses", `{"stream":true}`); !strings.Contains(got, "before") {
		t.Fatal(got)
	}
}

// Requests may overlap, and what they did may be read meanwhile. Each reader
// touches one method only, in a loop that yields: another method's lock would
// order the accesses and hide a missing one from -race, on one processor too.
func TestRequestsAtOnce(t *testing.T) {
	const n = 20
	srv := scripted.NewOpenAI(slices.Repeat(scripted.Script{{Text: "a"}}, n))
	defer srv.Close()
	var wg sync.WaitGroup
	for name, done := range map[string]func() bool{
		"Requests": func() bool { return len(srv.Requests()) == n },
		"Unused":   func() bool { return len(srv.Unused()) == 0 },
		"Err":      func() bool { return srv.Err() == nil },
	} {
		wg.Go(func() {
			for began := time.Now(); !done(); runtime.Gosched() {
				if time.Since(began) > bound {
					t.Errorf("%s never saw every request", name)
					return
				}
			}
		})
	}
	for range n {
		wg.Go(func() {
			resp, err := http.Post(srv.URL()+"/responses", "application/json", strings.NewReader(`{"stream":true}`))
			if err != nil {
				t.Error(err)
				return
			}
			_ = resp.Body.Close()
		})
	}
	wg.Wait()
}

// slowRequest opens a request whose body never arrives, and returns once the
// server is reading it.
func slowRequest(t *testing.T, srv *scripted.Server) *bufio.Reader {
	t.Helper()
	conn, err := net.Dial("tcp", strings.TrimPrefix(srv.URL(), "http://"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_, err = io.WriteString(conn, "POST /responses HTTP/1.1\r\nHost: x\r\nContent-Length: 5\r\nExpect: 100-continue\r\n\r\n")
	if err != nil {
		t.Fatal(err)
	}
	// net/http says Continue when the handler begins to read the body.
	r := bufio.NewReader(conn)
	if line, err := r.ReadString('\n'); err != nil || !strings.Contains(line, "100 Continue") {
		t.Fatalf("%q %v", line, err)
	}
	return r
}

func TestCloseDropsARequestStillArriving(t *testing.T) {
	srv := scripted.NewOpenAI(nil)
	conn := slowRequest(t, srv)
	srv.Close()
	dropped := make(chan struct{})
	go func() {
		defer close(dropped)
		_, _ = io.Copy(io.Discard, conn) // until the server closes it
	}()
	arrived(t, "the connection was closed", dropped)
}

// A request whose body is still arriving holds up nothing else.
func TestASlowBodyBlocksNoOther(t *testing.T) {
	srv := scripted.NewOpenAI(scripted.Script{{Text: "a"}})
	defer srv.Close()
	slowRequest(t, srv)
	other := make(chan struct{})
	go func() {
		defer close(other)
		srv.Requests()
		resp, err := http.Post(srv.URL()+"/responses", "application/json", strings.NewReader(`{"stream":true}`))
		if err != nil {
			t.Error(err)
			return
		}
		_ = resp.Body.Close()
	}()
	arrived(t, "another request was answered", other)
}

// The handler of a request that was already on its way when Close began takes
// no reply and holds nothing.
func TestARequestAfterCloseIsRefused(t *testing.T) {
	hold := scripted.NewHold(0)
	srv := scripted.NewOpenAI(scripted.Script{{Text: "a", Hold: hold}})
	srv.Close()
	defer func() {
		if r := recover(); r != http.ErrAbortHandler {
			t.Fatalf("recovered %v", r)
		}
		if len(srv.Unused()) != 1 || len(srv.Requests()) != 0 {
			t.Fatal("the request was taken")
		}
	}()
	srv.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/responses", strings.NewReader(`{"stream":true}`)))
	t.Fatal("the request was answered")
}

// A stream held on a connection Close did not see (one accepted as it ran) is
// broken off all the same: it does not hang, and does not look finished.
func TestCloseBreaksOffAHoldByItself(t *testing.T) {
	hold := scripted.NewHold(0)
	srv := scripted.NewOpenAI(scripted.Script{{Text: "a", Hold: hold}})
	ended := make(chan struct{})
	var how any
	go func() {
		defer close(ended)
		defer func() { how = recover() }()
		srv.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/responses", strings.NewReader(`{"stream":true}`)))
	}()
	arrived(t, "the hold was reached", hold.Reached)
	srv.Close()
	arrived(t, "the held request ended", ended)
	arrived(t, "the hold was abandoned", hold.Abandoned)
	if how != http.ErrAbortHandler {
		t.Fatalf("the request ended with %v", how)
	}
}

func TestAHoldPastTheEndStopsAfterTheLastChunk(t *testing.T) {
	hold := scripted.NewHold(9)
	srv := scripted.NewGemini(scripted.Script{{Text: "Hi.", Error: "the stream broke", Hold: hold}})
	defer srv.Close()
	resp, err := http.Post(srv.URL()+geminiPath, "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	arrived(t, "the hold was reached", hold.Reached)
	close(hold.Release)
	raw, err := io.ReadAll(resp.Body)
	if err != nil || !bytes.Contains(raw, []byte("Hi.")) || !bytes.Contains(raw, []byte("the stream broke")) {
		t.Fatalf("%q %v", raw, err)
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
	if raw, err := io.ReadAll(resp.Body); len(raw) != 0 || err == nil {
		t.Fatalf("sent %q while held, then %v", raw, err)
	}
	arrived(t, "the hold was abandoned", hold.Abandoned)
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

// With a hold after a call, the brain gets the call and not the end of the reply.
func TestHoldAfterACall(t *testing.T) {
	two := []scripted.Call{{Name: "f"}, {Name: "g"}}
	const mayNot = `,"toolConfig":{"functionCallingConfig":{"mode":"NONE"}}`
	for _, c := range []struct {
		name, more   string
		after        int
		before, then []string
	}{
		{"the first", "", 1, []string{"Hi.", `"f"`}, []string{`"g"`, "STOP"}},
		{"the last", "", 2, []string{"Hi.", `"f"`, `"g"`}, []string{"STOP"}},
		{"more than there are", "", 5, []string{"Hi.", `"f"`, `"g"`}, []string{"STOP"}},
		{"a request that may not call", mayNot, 1, []string{"Hi."}, []string{"STOP"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			hold := scripted.NewHoldAfterCalls(c.after)
			srv := scripted.NewGemini(scripted.Script{{Text: "Hi.", Calls: two, Hold: hold}})
			defer srv.Close()
			resp, err := http.Post(srv.URL()+geminiPath, "application/json",
				strings.NewReader(`{"tools":[{"functionDeclarations":[{"name":"f"},{"name":"g"}]}]`+c.more+`}`))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			arrived(t, "the hold was reached", hold.Reached)
			var got []byte
			for !bytes.Contains(got, []byte(c.before[len(c.before)-1])) {
				piece := make([]byte, 4096)
				n, err := resp.Body.Read(piece)
				if err != nil {
					t.Fatalf("before the release: %q %v", got, err)
				}
				got = append(got, piece[:n]...)
			}
			for _, text := range c.then {
				if bytes.Contains(got, []byte(text)) {
					t.Errorf("%s was sent before the release: %q", text, got)
				}
			}
			close(hold.Release)
			rest, err := io.ReadAll(resp.Body)
			for _, text := range c.then {
				if err != nil || !bytes.Contains(rest, []byte(text)) {
					t.Errorf("%s was not sent after the release: %q %v", text, rest, err)
				}
			}
		})
	}
}

// A test that cannot count the requests answers those the script has no reply for.
func TestOtherwiseAnswersWhatTheScriptDoesNot(t *testing.T) {
	each(t, func(t *testing.T, start func(*shop, scripted.Script) rig) {
		r := start(&shop{}, scripted.Script{{Match: "phones", Text: "These."}})
		more := 0
		r.srv.Otherwise(func(scripted.Request) scripted.Reply {
			more++
			return scripted.Reply{Text: fmt.Sprintf("More %d.", more)}
		})
		r.heard(r.says("Which phones do you have?"), "These.")
		r.heard(r.says("Thanks."), "More 1.")
		r.heard(r.says("Bye."), "More 2.")
		r.ok(3)
	})
}

func TestAScriptReadsFromAScenario(t *testing.T) {
	var got scripted.Script
	err := json.Unmarshal([]byte(`[{"match":"a","chunks":["c"],"calls":[{"name":"d","args":{"e":1}}]},{"match":"f","error":"g"}]`), &got)
	want := scripted.Script{
		{Match: "a", Chunks: []string{"c"}, Calls: []scripted.Call{{Name: "d", Args: map[string]any{"e": 1.0}}}},
		{Match: "f", Error: "g"},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestAScenarioWithAnUnknownKeyIsRefused(t *testing.T) {
	for _, text := range []string{`[{"txt":"b"}]`, `[{"calls":[{"name":"d","arguments":{}}]}]`} {
		var got scripted.Script
		if err := json.Unmarshal([]byte(text), &got); err == nil || !strings.Contains(err.Error(), "unknown field") {
			t.Fatalf("%s: %v", text, err)
		}
	}
}

func TestABadScriptPanicsAtOnce(t *testing.T) {
	hold := scripted.NewHold(0)
	for name, script := range map[string]scripted.Script{
		"text and chunks":                     {{Text: "a", Chunks: []string{"b"}}},
		"hold on an error":                    {{Error: "down", Hold: hold}},
		"hold after a call that is not there": {{Text: "a", Hold: scripted.NewHoldAfterCalls(1)}},
		"shared hold":                         {{Hold: hold}, {Hold: hold}},
		"not JSON":                            {{Calls: []scripted.Call{{Name: "f", Args: map[string]any{"c": make(chan int)}}}}},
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
