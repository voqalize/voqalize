package shopping

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/conformance"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

func TestOpening(t *testing.T) {
	c := dial(t)
	if want := []string{python.Greeting}; !slices.Equal(c.opening.spoken, want) {
		t.Errorf("it opens with %q, want %q", c.opening.spoken, want)
	}
	if len(c.opening.configured) != 1 {
		t.Fatalf("%d configurations, want 1", len(c.opening.configured))
	}
	got := c.opening.configured[0]
	if *got.TTS.Voice != "aurivox-1/aditya" || *got.TTS.Language != "en" || *got.STT.Language != "en" || *got.STT.Patience != 3 {
		t.Errorf("it configures tts %+v, stt %+v", got.TTS, got.STT)
	}
}

// Every tool, on one call, with every kind of argument it tells apart: what it shows,
// what the brain says when the model did not, and what the model reads back.
//
// The model is silent in every turn, so the script also says which tools hold the
// turn: a search makes a second request, and nothing else does.
func TestToolsDoWhatPythonsDo(t *testing.T) {
	var script []scripted.Reply
	for _, want := range python.Calls {
		call := calls(want.Tool, want.Args)
		call.Match = want.Tool // what the shopper says in that turn
		script = append(script, call)
		if want.Tool == "search_products" {
			script = append(script, scripted.Reply{})
		}
	}
	script = append(script, reply("Bye."))
	c := dial(t, script...)

	said := ""
	for _, want := range python.Calls {
		got := c.says(want.Tool)
		if len(got.shown)+len(want.Shown) > 0 && !reflect.DeepEqual(got.shown, want.Shown) {
			t.Errorf("%s %v shows %v, want %v", want.Tool, want.Args, got.shown, want.Shown)
		}
		// The first line of the two, unless it was the last thing said.
		var line []string
		if len(want.Landed) > 0 {
			line = want.Landed[:1]
			if line[0] == said {
				line = want.Landed[1:2]
			}
			said = line[0]
		}
		if !slices.Equal(got.spoken, line) {
			t.Errorf("%s %v is followed by %q, want %q", want.Tool, want.Args, got.spoken, line)
		}
	}

	c.says("Goodbye.")
	results := toolResults(t, c.requests())
	if len(results) != len(python.Calls) {
		t.Fatalf("the model read %d results, want %d", len(results), len(python.Calls))
	}
	for i, want := range python.Calls {
		diff(t, "the result of "+want.Tool, results[i], want.Result)
	}
}

// toolResults are the results in the last request, which holds the whole call.
func toolResults(t *testing.T, requests []scripted.Request) (results []string) {
	t.Helper()
	raw, err := json.Marshal(requests[len(requests)-1].Body)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Contents []struct {
			Parts []struct {
				FunctionResponse *struct{ Response map[string]string }
			}
		}
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	for _, content := range body.Contents {
		for _, part := range content.Parts {
			if part.FunctionResponse != nil {
				results = append(results, part.FunctionResponse.Response["result"])
			}
		}
	}
	return results
}

func TestTheBrainAddsNothingWhenTheModelSpoke(t *testing.T) {
	spoke := calls("open_product", map[string]any{"product_id": "pixel-8"})
	spoke.Text = "Here it is."
	c := dial(t, spoke)
	if got := c.says("Open the Pixel 8."); !slices.Equal(got.spoken, []string{"Here it is."}) || len(got.shown) != 1 {
		t.Errorf("the turn was %+v", got)
	}
}

// A model that reads its own turn say the brain's line learns to leave it the saying.
func TestTheBrainsLineIsNotTheModels(t *testing.T) {
	c := dial(t, calls("go_home", nil), reply("Anytime."))
	said := c.says("Home.").spoken
	if len(said) != 1 {
		t.Fatalf("the brain said %q, want one line", said)
	}
	c.says("Thanks.")
	context, err := json.Marshal(c.requests()[1].Body["contents"])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(context), said[0]) {
		t.Errorf("the model reads %q", said[0])
	}
}

// Turns overlap when the shopper talks over one, so two can add at once.
func TestBasketCountsEachPhoneOnce(t *testing.T) {
	var b basket
	var adds sync.WaitGroup
	for range 4 {
		for _, id := range ids(catalog) {
			adds.Go(func() { b.add(id) })
		}
	}
	adds.Wait()
	if got := b.add(catalog[0].ID); got != len(catalog) {
		t.Errorf("%d phones, want %d", got, len(catalog))
	}
}

func TestACallWithoutAKeyFails(t *testing.T) {
	if _, err := Brain.New(t.Context(), host.NewDeps(host.Config{}), voqalize.Identity{}); err == nil {
		t.Error("no error without a Gemini key")
	}
}

// The scenarios any brain must pass. The others need the reference brain's own words.
func TestConformance(t *testing.T) {
	model := scripted.NewGemini(slices.Repeat([]scripted.Reply{reply("We have sixteen phones.")}, 3))
	defer model.Close()
	deps := host.NewDeps(host.Config{GeminiAPIKey: "test", GeminiBaseURL: model.URL()})
	keys, err := conformance.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	server, err := conformance.StartBrainServer(t.Context(), func(ctx context.Context, id voqalize.Identity) (voqalize.Brain, error) {
		return Brain.New(ctx, deps, id)
	}, conformance.BrainServerOptions{PublicKeys: []string{keys.PublicPEM}})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	report := conformance.Run(t, server.URL(), conformance.SuiteOptions{PrivateKeyPEM: keys.PrivatePEM, IncludeReference: new(false)})
	if report.Passed() != 4 {
		t.Errorf("%d scenarios passed, want 4", report.Passed())
	}
	if err := model.Err(); err != nil {
		t.Error(err)
	}
}
