package payrollsite

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/stage"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"

	"github.com/voqalize/voqalize/demos/payroll_site/backend-go/scene"
)

//go:embed testdata/edges.json
var edgesJSON []byte

// edges are what Python answers where its answer changes: edges() in testdata/inputs.py.
var edges struct {
	Today, Days, Slots, Prices, Rupees, Pages, Tags, Cues, Answers, Tools []demotest.Case
}

func init() { demotest.LoadEdges(edgesJSON, &edges) }

// The day is India's, on both sides of midnight there and in UTC, and so are the days on
// the calendar and what the visitor calls them.
func TestTheDayAtItsEdges(t *testing.T) {
	for _, c := range edges.Today {
		var moment, label string
		var days []string
		c.Scan(t, &moment, &label, &days)
		demotest.At(t, moment)
		if got := today().Format("Mon 02 Jan 2006"); got != label {
			t.Errorf("at %s it is %s, want %s", moment, got, label)
		}
		iso := func(d time.Time) string { return d.Format(isoDay) }
		if got := ids(businessDays(today()), iso); !slices.Equal(got, days) {
			t.Errorf("at %s the calendar has %v, want %v", moment, got, days)
		}
	}
	for _, c := range edges.Days {
		var moment, said string
		var want *string
		c.Scan(t, &moment, &said, &want)
		demotest.At(t, moment)
		day, ok := findDay(businessDays(today()), said)
		if ok != (want != nil) || ok && day.Format(isoDay) != *want {
			t.Errorf("at %s %q is %v, %v; want %s", moment, said, day, ok, c[2])
		}
	}
}

func TestSlotsAtTheirEdges(t *testing.T) {
	for _, c := range edges.Slots {
		var said string
		var want *string
		c.Scan(t, &said, &want)
		if s, ok := parseSlot(said); ok != (want != nil) || ok && s.id != *want {
			t.Errorf("%q is the slot %q, %v; want %s", said, s.id, ok, c[1])
		}
	}
}

// Every price up to the largest plan in which a discount or a tax is half a rupee.
func TestPricesAtTheirEdges(t *testing.T) {
	for _, c := range edges.Prices {
		var headcount int
		var modules []string
		var billing Billing
		var filing bool
		var plan string
		var want []int
		c.Scan(t, &headcount, &modules, &billing, &filing, &plan, &want)
		q := newQuote(headcount, modules, billing, filing)
		got := []int{q.monthly, q.discount, q.monthlyNet, q.gst, q.monthlyTotal, q.setupGST, q.annualTotal}
		if q.plan != plan || !slices.Equal(got, want) {
			t.Errorf("%s: %s %v", c, q.plan, got)
		}
	}
	for _, c := range edges.Rupees {
		var amount float64
		var want string
		c.Scan(t, &amount, &want)
		if got := rupees(amount); got != want {
			t.Errorf("rupees(%v) = %s, want %s", amount, got, want)
		}
	}
}

func TestWordsAtTheirEdges(t *testing.T) {
	for _, c := range edges.Pages {
		var said, path, title, does string
		c.Scan(t, &said, &path, &title, &does)
		if got := canonical(said); got != path || pageTitle(got) != title || string(jobOf(got)) != does {
			t.Errorf("%q is %q, %q, %q; want %s", said, got, pageTitle(got), jobOf(got), c)
		}
	}
	for _, c := range edges.Tags {
		var said, want string
		c.Scan(t, &said, &want)
		if got := persona.tag(said); got != want {
			t.Errorf("%q is the language %s, want %s", said, got, want)
		}
	}
	show, _ := scene.Moves.Get(scene.ModulesShow.ID)
	for _, c := range edges.Cues {
		var said string
		var want []string
		c.Scan(t, &said, &want)
		if got, ok := resolve(show, []string{said}); ok != (want != nil) || !slices.Equal(got, want) {
			t.Errorf("{module: %q} rings %v, %v; want %v", said, got, ok, want)
		}
	}
	names := map[answer]string{yes: `"yes"`, no: `"no"`, unclear: "null"}
	for _, c := range edges.Answers {
		var said string
		c[:1].Scan(t, &said)
		if got := names[yesOrNo(said)]; got != string(c[1]) {
			t.Errorf("%q is %s, want %s", said, got, c[1])
		}
	}
}

// Each tool, called as the model calls it: what it returns, and the moves it makes.
func TestToolsAtTheirEdges(t *testing.T) {
	type asked struct {
		tool, result string
		heard        []string
		card, args   map[string]wire.JSON
		moves        []json.RawMessage
	}
	var all []asked
	for _, c := range edges.Tools {
		var a asked
		c.Scan(t, &a.tool, &a.heard, &a.card, &a.args, &a.result, &a.moves)
		all = append(all, a)
	}
	var results []string
	c := inside(demo, func(b *brain) voqalize.Brain {
		return rushed{b, func(ctx context.Context, s *voqalize.Session) {
			for _, a := range all {
				b.heard, b.booked = a.heard, map[string]bool{}
				var booked []string
				take(a.card, "booked", &booked)
				for _, id := range booked {
					b.booked[id] = true
				}
				b.lead = emptyLead()
				if _, err := b.changed(ctx, s, stage.StageEvent{Name: "lead.changed", Data: a.card}); err != nil {
					t.Error(err)
				}
				args, _ := json.Marshal(a.args)
				result, err := toolOf(t, b, a.tool)(ctx, s, args)
				if err != nil {
					result = err.Error()
				}
				results = append(results, fmt.Sprint(result))
				_ = s.Dispatch(LanguageChanged{}) // the end of its moves
			}
		}}
	})
	demotest.At(t, "2026-12-08T18:30:00Z")
	shown := c.Dial(t).Says("Go.").Shown
	for i, a := range all {
		what := fmt.Sprintf("%s after %q on %s with %s", a.tool, a.heard, plainJSON(a.card), plainJSON(a.args))
		demotest.Diff(t, what, results[i], a.result)
		n := slices.IndexFunc(shown, func(s demotest.Command) bool { return s.Command == LanguageChanged{}.ActionName() })
		var got []string
		for _, s := range shown[:n] {
			got = append(got, plainJSON([]any{s.Payload["move"], s.Payload["args"]}))
		}
		shown = shown[n+1:]
		demotest.Diff(t, what+": the moves", strings.Join(got, "\n"), strings.Join(ids(a.moves, func(m json.RawMessage) string { return plainJSON(m) }), "\n"))
	}
}

// plainJSON is v as JSON with its keys in order.
func plainJSON(v any) string {
	raw, _ := json.Marshal(v)
	var plain any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	_ = d.Decode(&plain)
	raw, _ = json.Marshal(plain)
	return string(raw)
}
