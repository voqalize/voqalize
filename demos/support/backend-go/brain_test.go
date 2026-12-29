package support

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

var demo = demotest.Demo{Brain: Brain, Model: scripted.NewGemini}

func TestConformance(t *testing.T) { demo.Conformance(t) }

const photo = "data:image/png;base64,iVBORw0KGgo="

// sends has the page tell the brain of an event, and does not wait for it.
func sends(c *demotest.Call, name string, payload map[string]any) {
	c.Message(wire.RTVITypeUIEvent, map[string]any{"event": name, "payload": payload})
}

// shows has the shopper upload a photo of an item, and waits for the brain to have it.
func shows(c *demotest.Call, item string) demotest.Turn {
	sends(c, "photo_uploaded", map[string]any{"image": photo, "item_id": item})
	return c.Settle()
}

func startReturn(item string) scripted.Reply {
	return demotest.Calls("start_return", map[string]any{"order_id": "VQ-10588", "item_id": item, "reason": "Dead."})
}

func TestTheBrainAddsNothingWhenTheModelSpoke(t *testing.T) {
	spoke := demotest.Calls("open_orders", nil)
	spoke.Text = "These are yours."
	c := demo.Dial(t, spoke)
	if got := c.Says("My orders?"); !slices.Equal(got.Spoken, []string{spoke.Text}) || len(got.Shown) != 1 {
		t.Errorf("the turn was %+v", got)
	}
}

// A model that reads its own turn say the brain's line learns to leave it the saying.
func TestTheBrainsLineIsNotTheModels(t *testing.T) {
	c := demo.Dial(t, demotest.Calls("open_orders", nil), demotest.Reply("Anytime."))
	said := c.Says("My orders?").Spoken
	if !slices.Equal(said, []string{"Here are your orders."}) {
		t.Fatalf("the brain said %q", said)
	}
	c.Says("Thanks.")
	if strings.Contains(demotest.Conversation(c.Requests()[1]), said[0]) {
		t.Errorf("the model reads %q", said[0])
	}
}

// The model is shown the photo itself, before the words that say what to look for.
func TestTheModelSeesThePhoto(t *testing.T) {
	c := demo.Dial(t, demotest.Reply("I see it."))
	if got := shows(c, "bt-mic-pro"); len(got.Spoken)+len(got.Shown) != 0 {
		t.Errorf("a photo took the floor: %+v", got)
	}
	c.Idle(1)
	contents := c.Requests()[0].Body["contents"].([]any)
	last, _ := json.Marshal(contents[len(contents)-1])
	var got struct {
		Role  string
		Parts []struct {
			Text       string
			InlineData *struct {
				Data     []byte
				MimeType string
			}
		}
	}
	if err := json.Unmarshal(last, &got); err != nil {
		t.Fatal(err)
	}
	if got.Role != "user" || len(got.Parts) != 2 || got.Parts[0].InlineData == nil {
		t.Fatalf("the model is shown %s", last)
	}
	if p := got.Parts[0].InlineData; p.MimeType != "image/png" || string(p.Data) != "\x89PNG\r\n\x1a\n" {
		t.Errorf("the photo is %+v", p)
	}
	if want := verifyPhoto("AudioPro Clip Wireless Lavalier Mic"); got.Parts[1].Text != want {
		t.Errorf("the model is asked %q", got.Parts[1].Text)
	}
}

// The shopper takes the photo while the assistant still talks. It finishes, and answers
// the photo when they are quiet.
func TestAPhotoDuringATurnWaitsForSilence(t *testing.T) {
	ask := startReturn("buds-sonic")
	ask.Chunks, ask.Hold = []string{"One photo, ", "with the box."}, scripted.NewHold(1)
	c := demo.Dial(t, ask, demotest.Reply("That is them."))
	c.Begin("The buds.")
	c.Hears(ask.Chunks[0])
	sends(c, "photo_uploaded", map[string]any{"image": photo, "item_id": "buds-sonic"})
	close(ask.Hold.Release)
	if got := c.Settle(); !slices.Equal(got.Spoken, []string{"One photo, with the box."}) {
		t.Errorf("the turn was %+v", got)
	}
	if got := c.Idle(1); !slices.Equal(got.Spoken, []string{"That is them."}) {
		t.Errorf("the silence was answered with %+v", got)
	}
	if got := c.Idle(2); len(got.Spoken) != 0 {
		t.Errorf("the photo was answered again: %+v", got)
	}
}

// What is returned, and what is owed, is this call's own.
func TestTheReturnIsTheCallsOwn(t *testing.T) {
	one := demo.Dial(t, startReturn("bt-mic-pro"), demotest.Reply("I see the mic."))
	two := demo.Dial(t, demotest.Reply("What is it?"))
	one.Says("Send the mic back.")
	shows(one, "")
	if got := two.Idle(1); len(got.Spoken) != 0 {
		t.Errorf("the other call's photo is answered: %+v", got)
	}
	shows(two, "")
	one.Idle(1)
	two.Idle(1)
	if got := demotest.Conversation(two.Requests()[0]); !strings.Contains(got, "the return of the item being returned.") {
		t.Errorf("the other call's photo is of %q", got)
	}
}

// rushed is a brain whose turn starts the return of every item many times at once, as
// turns that overlap may.
type rushed struct{ *brain }

func (r rushed) OnUserMessage(ctx context.Context, s *voqalize.Session, _ voqalize.UserMessage, _ voqalize.Speaker) error {
	var starts sync.WaitGroup
	for range 5 {
		for _, it := range items {
			starts.Go(func() {
				_, _ = r.startReturn(ctx, s, StartReturn{OrderID: orders[0].ID, ItemID: it.ID})
			})
			starts.Go(func() {
				_, _ = r.startDiagnostics(ctx, s, StartDiagnostics{OrderID: orders[0].ID, ItemID: it.ID, Steps: []string{"Charged"}})
			})
		}
	}
	starts.Wait()
	return nil
}

// The page keeps the form it was sent last, and a photo has to be held against that item.
func TestReturnsAtOnceLeaveOneItem(t *testing.T) {
	var b *brain
	d := demotest.Demo{Model: scripted.NewGemini}
	d.Brain = host.Brain{Name: "rushed", New: func(ctx context.Context, deps *host.Deps, id voqalize.Identity) (voqalize.Brain, error) {
		made, err := newBrain(ctx, deps, id)
		if err != nil {
			return nil, err
		}
		b = made.(*brain)
		return rushed{b}, nil
	}}
	c := d.Dial(t)
	for range 100 { // the wrong order is rare
		shown := c.Says("Go.").Shown
		if len(shown) != 10*len(items) {
			t.Fatalf("%d actions, want %d", len(shown), 10*len(items))
		}
		b.mu.Lock()
		believed := b.returning
		b.mu.Unlock()
		if last := shown[len(shown)-1].Payload["item_id"]; last != believed {
			t.Fatalf("the page shows %v, and the brain believes %s", last, believed)
		}
	}
}

// Logs are kept for months. Nothing in them may say what the shopper or the assistant
// said, what is in the form, or what the page sent.
func TestTheLogHoldsNoWords(t *testing.T) {
	const name, number = "Marigold Pennyfeather", "555-0142-7788"
	private := name + " on " + number
	var log bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(before)

	text := func(tool string, args map[string]any) scripted.Reply {
		r := demotest.Calls(tool, args)
		r.Text = "Noted for " + private + "."
		return r
	}
	item := func(id string) map[string]any {
		return map[string]any{"order_id": "VQ-10588", "item_id": id, "reason": private}
	}
	replies := []scripted.Reply{
		text("open_order", map[string]any{"order_id": private}),
		text("highlight_item", map[string]any{"order_id": private, "item_id": private}),
		text("start_diagnostics", map[string]any{"order_id": "VQ-10588", "item_id": "bt-mic-pro", "steps": []any{private}}),
		text("start_diagnostics", map[string]any{"order_id": private, "item_id": private, "steps": []any{private}}),
		text("record_diagnostic", map[string]any{"step": 1, "summary": private}),
		text("complete_diagnostics", map[string]any{"resolved": false, "reason": private}),
		text("start_return", item("bt-mic-pro")),
		text("start_return", item(private)),
		text("set_photo_check", map[string]any{"matches": true, "box_present": true, "note": private}),
		text("fill_return_form", map[string]any{"reason": private, "condition": private, "notes": private}),
		demotest.Calls("fill_return_form", map[string]any{"reason": private}), // the brain's own line
	}
	c := demo.Dial(t, append(slices.Clone(replies), demotest.Reply("Thank you, "+private+"."))...)
	for range replies {
		c.Says("This is " + private + ".")
	}
	sends(c, "photo_uploaded", map[string]any{"image": "data:" + private + ";base64,iVBORw0KGgo=", "item_id": private})
	sends(c, "photo_uploaded", map[string]any{"image": private + "," + private + "é"})
	sends(c, "return_submitted", map[string]any{"order_id": private, "item_id": private, "rma": private})
	c.Settle()
	c.Idle(1)
	for _, said := range []string{"photo received", "photo not read", "return submitted", "fill return form"} {
		if !strings.Contains(log.String(), "support: "+said) {
			t.Errorf("the log misses %q", said)
		}
	}
	for _, word := range append(strings.Fields(name), number) {
		if strings.Contains(log.String(), word) {
			t.Errorf("the log holds %q:\n%s", word, log.String())
		}
	}
}

func TestACallWithoutAKeyFails(t *testing.T) {
	if _, err := Brain.New(t.Context(), host.NewDeps(host.Config{}), voqalize.Identity{}); err == nil {
		t.Error("no error without a Gemini key")
	}
}
