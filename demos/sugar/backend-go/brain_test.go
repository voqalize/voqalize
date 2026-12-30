package sugar

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/kit"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

var demo = demotest.Demo{Brain: Brain, Model: scripted.NewGemini}

func TestConformance(t *testing.T) { demo.Conformance(t) }

func TestASilentTurnGetsOneLine(t *testing.T) {
	demo.FallbackLine(t, demotest.Calls("show_glucose", nil), "Here it is.")
}

// day is demo with a call that starts with these in the patient's day.
func day(today map[string]any) demotest.Demo {
	d := demo
	d.Init = map[string]any{"language": "English", "scenario": map[string]any{"today": today}}
	return d
}

var oneDose = map[string]any{"medications": []any{map[string]any{"name": "Metformin", "status": "pending"}}}

func take() scripted.Reply {
	return demotest.Calls("mark_medication", map[string]any{"name": "Metformin", "status": "taken"})
}

func meal(items ...any) scripted.Reply {
	return demotest.Calls("log_meal", map[string]any{"meal_type": "lunch", "time_label": "1 PM", "items": items})
}

var roti = map[string]any{"name": "Roti", "quantity": "2", "calories": 180}

// taps has the page say what the patient did, and does not wait for the brain.
func taps(c *demotest.Call, event string) {
	c.Message(wire.RTVITypeUIEvent, map[string]any{"event": event, "payload": map[string]any{}})
}

// listening is a brain that says when it has heard the page: during a turn a test has no
// other way to know.
type listening struct {
	*brain
	heard chan struct{}
}

func (l listening) OnRTVI(ctx context.Context, s *voqalize.Session, msg voqalize.RTVIMessage) error {
	defer func() { l.heard <- struct{}{} }()
	return l.brain.OnRTVI(ctx, s, msg)
}

// screens are what read_screen gave the model over the whole call, the newest last.
func screens(c *demotest.Call) (all []string) {
	requests := c.Requests()
	for _, r := range demotest.Results(requests[len(requests)-1]) {
		if text, ok := r.(string); ok && strings.HasPrefix(text, "The patient is on") {
			all = append(all, text)
		}
	}
	return all
}

// A call that cannot be carried out shows nothing, and the model is told why. The log says
// which tool it was, and nothing of what the patient ate or took: the SDK would log every
// argument with an error.
func TestARefusedCallIsNotInTheLog(t *testing.T) {
	long := map[string]any{"name": "Gulab jamun", "quantity": "2", "calories": "plenty"}
	for name, c := range map[string]struct {
		today map[string]any
		call  scripted.Reply
		why   string
	}{
		"no food":              {nil, meal(), "items"},
		"calories in words":    {nil, meal(long), "calories"},
		"no such meal":         {nil, demotest.Calls("log_meal", map[string]any{"meal_type": "Gulab jamun", "time_label": "", "items": []any{roti}}), "meal_type"},
		"no such status":       {nil, demotest.Calls("mark_medication", map[string]any{"name": "Gulab jamun", "status": "forgot"}), "status"},
		"no lines":             {nil, demotest.Calls("show_summary", map[string]any{"lines": []any{}, "flagged": "Gulab jamun"}), "lines"},
		"meals are a text":     {map[string]any{"logged_meals": "Gulab jamun"}, meal(roti), errNotRows.Error()},
		"a meal is a text":     {map[string]any{"logged_meals": []any{"Gulab jamun"}}, meal(roti), errNotRows.Error()},
		"activity is a text":   {map[string]any{"logged_activity": "Gulab jamun"}, demotest.Calls("log_activity", map[string]any{"kind": "Gulab jamun", "duration_min": 5, "time_label": "now"}), errNotRows.Error()},
		"medicines are a map":  {map[string]any{"medications": map[string]any{"Gulab jamun": 1}}, take(), errNotRows.Error()},
		"a medicine is a text": {map[string]any{"medications": []any{"Gulab jamun"}}, take(), errNotRows.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			var log bytes.Buffer
			was := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
			defer slog.SetDefault(was)
			call := day(c.today).Dial(t, c.call, demotest.Reply("Sorry."))
			if got := call.Says("Log it."); len(got.Shown)+len(got.Spoken) != 0 {
				t.Errorf("the turn was %+v", got)
			}
			call.Says("And?")
			results := demotest.Results(call.Requests()[1])
			if len(results) != 1 || !strings.HasPrefix(fmt.Sprint(results[0]), "error: ") || !strings.Contains(fmt.Sprint(results[0]), c.why) {
				t.Errorf("the model is told %v, want why: %s", results, c.why)
			}
			if !strings.Contains(log.String(), `msg="sugar: a tool call failed" tool=`+c.call.Calls[0].Name) {
				t.Errorf("the log does not name the tool:\n%s", &log)
			}
			for _, word := range []string{"jamun", "Roti", "Metformin", "plenty", "forgot"} {
				if strings.Contains(log.String(), word) {
					t.Errorf("the log holds %q:\n%s", word, &log)
				}
			}
		})
	}
}

// The patient confirms the order by hand while the coach talks. She goes on, and what she
// aims at the screen after that is refused until she has read it.
func TestATapDuringATurn(t *testing.T) {
	ask := take()
	ask.Chunks, ask.Hold = []string{"And the ", "tablet?"}, scripted.NewHold(1)
	heard := make(chan struct{}, 1)
	d := demotest.Inside(day(oneDose), func(b *brain) voqalize.Brain { return listening{b, heard} })
	c := d.Dial(t, ask, demotest.Calls("read_screen", nil), take(), demotest.Reply("All done."))
	c.Begin("I walked.")
	c.Hears(ask.Chunks[0])
	taps(c, "sensor_order_confirmed")
	<-heard
	close(ask.Hold.Release)
	if got := c.Settle(); !slices.Equal(got.Spoken, []string{"And the tablet?"}) || len(got.Shown) != 0 {
		t.Errorf("the turn was %+v", got)
	}
	if got := c.Says("Taken."); len(got.Shown) != 1 || got.Shown[0].Command != "mark_medication" {
		t.Errorf("after the screen was read: %+v", got)
	}
	c.Says("Thanks.")
	if got := demotest.Conversation(c.Requests()[1]); strings.Count(got, "confirmed the sensor order by tapping the card") != 1 {
		t.Errorf("the model reads %q", got)
	}
	if got := screens(c); len(got) != 1 || !strings.Contains(got[0], "the sensor order: ordered") {
		t.Errorf("the screen is read as %q", got)
	}
}

// The patient talks over a turn whose tool has run. The phone shows the meal, so the brain
// has it too.
func TestAMealOutlivesABargeIn(t *testing.T) {
	log := meal(roti)
	log.Text, log.Hold = "Got it, lunch.", scripted.NewHoldAfterCalls(1)
	c := demo.Dial(t, log, demotest.Calls("read_screen", nil), demotest.Reply("Two rotis."))
	c.Begin("Two rotis for lunch.")
	c.Sees("log_meal")
	c.Interrupt("Got it")
	c.Settle()
	c.Says("What did you log?")
	if got := screens(c); len(got) != 1 || !strings.Contains(got[0], "Roti × 2") {
		t.Errorf("the screen is read as %q", got)
	}
}

// A dropped socket begins the call again: a new brain, with the day the page sent.
func TestARedialBeginsWithThePagesDay(t *testing.T) {
	c := day(oneDose).Dial(t, take(), demotest.Calls("read_screen", nil), demotest.Reply("Pending."))
	c.Says("Took it.")
	c.Redial()
	c.Says("What is ticked?")
	if got := screens(c); len(got) != 1 || !strings.Contains(got[0], "status: pending") {
		t.Errorf("the screen is read as %q", got)
	}
}

// What is logged, and what language a call is in, is that call's own.
func TestTheDayIsTheCallsOwn(t *testing.T) {
	d := day(oneDose)
	one := d.Dial(t, demotest.Calls("switch_language", map[string]any{"language": "Hindi"}), take(), meal(roti))
	two := d.Dial(t, demotest.Calls("read_screen", nil), demotest.Reply("Nothing yet."), take())
	one.Says("Hindi please.")
	if got := one.Says("Took it."); len(got.Spoken) != 1 || !slices.Contains(kit.Phrases["hi"][kit.Done], got.Spoken[0]) {
		t.Errorf("the first call says %q", got.Spoken)
	}
	one.Says("Two rotis.")
	two.Says("What is there?")
	if got := screens(two); len(got) != 1 || !strings.Contains(got[0], "status: pending") || strings.Contains(got[0], "Roti") {
		t.Errorf("the second call reads %q", got)
	}
	taps(one, "video_closed")
	one.Settle()
	if got := two.Says("Took it."); len(got.Shown) != 1 {
		t.Errorf("the first patient's tap holds up the second call: %+v", got)
	} else if len(got.Spoken) != 1 || !slices.Contains(kit.Phrases["en"][kit.Done], got.Spoken[0]) {
		t.Errorf("the second call says %q", got.Spoken)
	}
}

// Turns that overlap may move the phone at once. It stays as it was moved last, and the
// brain has to take it for that. Between the turns others look: each has the page say what the
// brain believes.
func TestMovesAtOnceLeaveOnePhone(t *testing.T) {
	const believed = "believed"
	c, b := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) []func() {
		look := func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			if commitment, ok := b.phone.commitment.(kit.Dict); ok {
				text, _ := commitment.Get("text")
				_ = s.Dispatch(SetCommitment{Text: text.(string), When: believed})
			}
		}
		work := []func(){demotest.Contend(&b.mu)}
		for i := range 10 {
			work = append(work, look,
				func() { _, _ = b.setCommitment(ctx, s, SetCommitment{Text: fmt.Sprint("walk ", i)}) }, look,
				func() { _, _ = b.switchLanguage(ctx, s, SwitchLanguage{[]LanguageName{English, Hindi}[i%2]}) },
			)
		}
		return work
	})
	var last any
	for range 20 {
		got := c.Says("Go.")
		for _, action := range got.Shown {
			text := action.Payload["text"]
			if action.Payload["when"] == believed && text != last {
				t.Fatalf("the phone shows %v, and the brain believes %v", last, text)
			}
			last = text
		}
		if len(got.Configured) != 10 {
			t.Fatalf("%d languages, want 10", len(got.Configured))
		}
		b.mu.Lock()
		language := spoken[b.language]
		b.mu.Unlock()
		if last := *got.Configured[9].TTS.Language; last != language {
			t.Fatalf("the call is in %s, and the brain believes %s", last, language)
		}
	}
	if last == nil {
		t.Error("nothing was shown")
	}
}

// together runs all of work at once, with others that want b's lock: it is likelier then to
// change hands half-way.
func together(b *brain, work ...func()) {
	for range 4 {
		work = append(work, func() {
			for range 20 {
				b.mu.Lock()
				b.mu.Unlock() //nolint:staticcheck // held for nothing, on purpose
			}
		})
	}
	// On one processor the last one started runs first, every time.
	rand.Shuffle(len(work), func(i, j int) { work[i], work[j] = work[j], work[i] })
	var all sync.WaitGroup
	start := make(chan struct{})
	for _, do := range work {
		all.Go(func() { <-start; do() })
	}
	close(start)
	all.Wait()
}

// When the screen counts as read, the model has what is on it now, and what it aims there is
// refused once the patient has moved it. The patient taps while the model reads and moves.
func TestATapBesideAReadAndAMove(t *testing.T) {
	const rounds = 2000 // the wrong order is rare
	fresh := 0
	c, _ := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) []func() {
		tap := func() {
			_ = b.OnRTVI(ctx, s, voqalize.RTVIMessage{Type: wire.RTVITypeUIEvent, Data: wire.JSON(`{"event": "sensor_order_confirmed", "payload": {}}`)})
		}
		again := func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			b.phone = newPhone(nil)
			b.screen.Read()
		}
		aim := func() {
			_, _ = b.show(ctx, s, move{action: Highlight{Plan}, says: kit.Shown, aimed: true, change: func(p *phone) error {
				if p.sensor == ordered {
					t.Error("a move was made on a screen that the model had not read")
				}
				return nil
			}})
		}
		var prose string
		read := func() { prose, _ = b.readScreen(ctx, s, struct{}{}) }
		return []func(){func() {
			for range rounds {
				again()
				together(b, aim, tap, aim)
				again()
				together(b, tap, read)
				if b.screen.Stale() != "" {
					continue
				}
				fresh++
				if !strings.Contains(prose, "the sensor order: ordered") {
					t.Errorf("the screen counts as read, with the sensor ordered, and the model read\n%s", prose)
					return
				}
			}
		}}
	})
	c.Says("Go.")
	if fresh == 0 || fresh == rounds {
		t.Errorf("the read came last %d times of %d: too few or too many to tell", fresh, rounds)
	}
}

// What the patient did and what the model reads of it change together.
func TestATapIsOneStep(t *testing.T) {
	b := &brain{phone: newPhone(nil), screen: kit.NewScreenState("read_screen", "patient")}
	noted := ""
	b.moved("closed the video", func(p *phone) { p.sensor = ordered }, func(note string) {
		if b.mu.TryLock() {
			b.mu.Unlock()
			t.Error("the context is added to without the lock")
		}
		if b.phone.sensor != ordered || b.screen.Stale() == "" {
			t.Error("the model is told before the picture has changed")
		}
		noted = note
	})
	if want := "The patient closed the video. Call read_screen() before you act on anything on screen."; noted != want {
		t.Errorf("the model is told %q", noted)
	}
}

// A silent turn is answered in every language there is.
func TestEveryLanguageHasItsLines(t *testing.T) {
	for _, l := range LanguageName("").JSONSchemaEnum() {
		name := l.(LanguageName)
		if kit.Phrases[spoken[name]] == nil || greetings[name] == "" {
			t.Errorf("%s has no lines", name)
		}
	}
}

// answering is a brain that says when it is done with a turn.
type answering struct {
	*brain
	done chan struct{}
}

func (a answering) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	defer func() { a.done <- struct{}{} }()
	return a.brain.OnUserMessage(ctx, s, msg, out)
}

// A turn cut while its tool reads the screen never gives it to the model. So the next turn's
// move is refused, as one on a screen that the model has not read.
func TestAReadThatWasCutIsNoRead(t *testing.T) {
	h := demotest.HoldLog(t, "sugar: read screen")
	done := make(chan struct{}, 2)
	c := demotest.Inside(day(oneDose), func(b *brain) voqalize.Brain { return answering{b, done} }).Dial(t, demotest.Calls("read_screen", nil), take())
	taps(c, "sensor_order_confirmed")
	c.Settle()
	c.Begin("What is on my screen?")
	<-h.Reached
	c.Interrupt("")
	c.Begin("I took my Metformin.")
	<-done
	close(h.Release)
	if shown := c.Settle().Shown; len(shown) != 0 {
		t.Errorf("the dose is ticked, on a screen that the model never got: %+v", shown)
	}
}
