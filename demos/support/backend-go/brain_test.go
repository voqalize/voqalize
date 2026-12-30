package support

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

var demo = demotest.Demo{Brain: Brain, Model: scripted.NewGemini}

func TestConformance(t *testing.T) { demo.Conformance(t) }

func TestASilentTurnGetsOneLine(t *testing.T) {
	demo.FallbackLine(t, demotest.Calls("open_orders", nil), "Here are your orders.")
}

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

// The page keeps the form it was sent last, and a photo has to be held against that item.
// Between the turns that begin a return, others look: each has the page say what the brain
// believes.
func TestReturnsAtOnceLeaveOneItem(t *testing.T) {
	const believed = "believed"
	c, _ := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) []func() {
		look := func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			if b.returning != "" {
				_ = s.Dispatch(StartReturn{ItemID: b.returning, Reason: believed})
			}
		}
		work := []func(){demotest.Contend(&b.mu)}
		for _, it := range items {
			work = append(work, func() {
				_, _ = b.startReturn(ctx, s, StartReturn{OrderID: orders[0].ID, ItemID: it.ID})
			}, look, func() {
				_, _ = b.startDiagnostics(ctx, s, StartDiagnostics{OrderID: orders[0].ID, ItemID: it.ID, Steps: []string{"Charged"}})
			}, look)
		}
		return work
	})
	var last any
	for range 20 {
		for _, action := range c.Says("Go.").Shown {
			item := action.Payload["item_id"]
			if action.Payload["reason"] == believed && item != last {
				t.Fatalf("the page shows %v, and the brain believes %v", last, item)
			}
			last = item
		}
	}
	if last == nil {
		t.Error("nothing was shown")
	}
}

// What the model reads and what the brain owes for it change together.
func TestTheContextChangesUnderTheLock(t *testing.T) {
	b := &brain{returning: "bt-mic-pro"}
	for _, owed := range []bool{true, false} {
		err := b.tell(owed, func(returning string) error {
			if b.mu.TryLock() {
				b.mu.Unlock()
				t.Error("the context is added to without the lock")
			}
			if returning != "bt-mic-pro" {
				t.Errorf("the return is for %q", returning)
			}
			return nil
		})
		if err != nil || b.owed != owed {
			t.Errorf("owed %v, want %v (%v)", b.owed, owed, err)
		}
	}
}

// busy is a brain whose turn hears the shopper and the page many times at once, and then
// asks the model. owed is whether it still owed them a word when it did.
type busy struct {
	*brain
	owed bool
}

func (b *busy) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	page := func(event string) {
		_ = b.OnRTVI(ctx, s, voqalize.RTVIMessage{Type: wire.RTVITypeUIEvent, Data: wire.JSON(event)})
	}
	hear := func() { _ = b.tell(false, b.note(msg.Text)) }
	work := []func(){hear, hear, hear, hear,
		func() { page(`{"event": "photo_uploaded", "payload": {"image": "` + photo + `"}}`) },
		func() { page(`{"event": "return_submitted", "payload": {"rma": "R1"}}`) }}
	rand.Shuffle(len(work), func(i, j int) { work[i], work[j] = work[j], work[i] })
	var all sync.WaitGroup
	start := make(chan struct{})
	for _, do := range work {
		all.Go(func() { <-start; do() })
	}
	close(start)
	all.Wait()
	b.mu.Lock()
	b.owed = b.brain.owed
	b.mu.Unlock()
	return b.Respond(ctx, s, out)
}

// What the page says after the shopper's last words has yet to be answered, and what it said
// before them has been, by the same reply. So the brain owes a word for the one and not for
// the other, whatever comes at once.
func TestAWordIsOwedForWhatCameAfterTheLastWords(t *testing.T) {
	const words = "Is that all?"
	const calls, rounds = 20, 10 // the wrong order is rare, and a long call is slow
	var b *busy
	busier := demotest.Inside(demo, func(made *brain) voqalize.Brain {
		b = &busy{brain: made}
		return b
	})
	owed := 0
	var c *demotest.Call
	for i := range calls * rounds {
		if i %= rounds; i == 0 {
			c = busier.Dial(t, slices.Repeat([]scripted.Reply{demotest.Reply("Let me see.")}, rounds)...)
		}
		c.Says(words)
		read := demotest.Read(c.Requests()[i])
		if last := read[len(read)-1]; b.owed == (last == words) {
			t.Fatalf("round %d: a word is owed: %v, and the last the model reads is %q", i, b.owed, last)
		}
		if b.owed {
			owed++
		}
	}
	if owed == 0 || owed == calls*rounds {
		t.Errorf("a word was owed %d times of %d: too few to tell", owed, calls*rounds)
	}
}
