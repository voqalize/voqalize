package holidays

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/stage"
	"github.com/voqalize/voqalize-go/voice"
	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/holidays/backend-go/scene"
	"github.com/voqalize/voqalize/demos/holidays/backend-go/trip"
)

// row is a question and what Python answered: testdata/trips.py says what is in it.
type row []json.RawMessage

// rows are those of a table of trips.json, or of the file that HOLIDAYS_TRIPS names. There
// must be at least so many.
func rows(t *testing.T, table string, atLeast int) []row {
	t.Helper()
	data, err := os.ReadFile(cmp.Or(os.Getenv("HOLIDAYS_TRIPS"), "testdata/trips.json"))
	if err != nil {
		t.Fatal(err)
	}
	var tables map[string][]row
	if err := json.Unmarshal(data, &tables); err != nil {
		t.Fatal(err)
	}
	if n := len(tables[table]); n < atLeast {
		t.Fatalf("%s has %d rows, want at least %d", table, n, atLeast)
	}
	return tables[table]
}

// read is a cell of a row, the zero value for null.
func read[T any](t *testing.T, cell json.RawMessage) (v T) {
	t.Helper()
	if err := json.Unmarshal(cell, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// sentTrip is the trip of a row, as the page sends it.
func sentTrip(t *testing.T, cell json.RawMessage) trip.Trip {
	t.Helper()
	sent, err := kit.ParseJSON(cell)
	if err != nil {
		t.Fatal(err)
	}
	return tripFrom(asFields(sent))
}

func TestWhereFromAndWhereTo(t *testing.T) {
	for _, r := range rows(t, "origins", 1000) {
		said, got := read[string](t, r[0]), ""
		if o := originSaid(said); o != nil {
			got = o.ID
		}
		if want := read[string](t, r[1]); got != want {
			t.Errorf("from %q is %q, want %q", said, got, want)
		}
	}
	for _, r := range rows(t, "destinations", 1000) {
		said, got := read[string](t, r[0]), ""
		if d := destinationSaid(said); d != nil {
			got = d.ID
		}
		if want := read[string](t, r[1]); got != want {
			t.Errorf("to %q is %q, want %q", said, got, want)
		}
	}
}

func isoOrNone(d time.Time, ok bool) string {
	if !ok {
		return ""
	}
	return d.Format(time.DateOnly)
}

func TestDates(t *testing.T) {
	for _, r := range rows(t, "dates", 1500) {
		said, want := read[string](t, r[0]), read[string](t, r[1])
		if got := isoOrNone(trip.ParseDate(said)); got != want {
			t.Errorf("%q is %q, want %q", said, got, want)
		}
	}
	for _, r := range rows(t, "departures", 900) {
		said, want := read[string](t, r[0]), read[string](t, r[2])
		today, _ := trip.ParseDate(read[string](t, r[1]))
		day, ok, err := departureSaid(said, today)
		if got := isoOrNone(day, ok); err != nil || got != want {
			t.Errorf("%q said on %s is %q (%v), want %q", said, today, got, err, want)
		}
	}
}

func TestTheLineAtTheEndOfATurn(t *testing.T) {
	for _, r := range rows(t, "floors", 1000) {
		done := &turn{units: read[int](t, r[0]), debt: readDebt(t, r[2])}
		done.said.WriteString(read[string](t, r[1]))
		done.debt.units = read[int](t, r[3])
		want := read[*string](t, r[4])
		got, ok := done.owes()
		if ok != (want != nil) || ok && got != *want {
			t.Errorf("%s: owes %q, %v", r, got, ok)
		}
	}
}

func readDebt(t *testing.T, cell json.RawMessage) debt {
	d := read[row](t, cell)
	return debt{kind: debtKind(read[int](t, d[0])), line: read[string](t, d[1]), next: read[string](t, d[2]), cover: read[[]string](t, d[3])}
}

// What the model reads of a trip, and the prices, days and suggestions in it.
func TestTripsReadAsPythons(t *testing.T) {
	for _, r := range rows(t, "trips", 100) {
		at := sentTrip(t, r[0])
		same := func(what, got string, cell json.RawMessage) {
			t.Helper()
			demotest.Diff(t, what+" of "+string(r[0]), got, read[string](t, cell))
		}
		same("the note", tripNote(at), r[1])
		same("the package", packageNotes(at), r[2])
		same("the next step", nextNote(at), r[3])
		same("what is ahead", ahead(at, nil), r[4])
		for i, want := range read[row](t, r[5]) {
			same("what is ahead", ahead(at, at.Stops()[i].City), want)
		}
		same("the line after the brief", briefLine(at), r[6])
		same("the offer", offer(at), r[7])
		if at.Missing() == nil {
			at = at.Package()
		}
		same("the whole package", packageNotes(at), r[8])
		if t.Failed() {
			t.FailNow() // the rows are long
		}
	}
}

// did is what a step of a call did: see testdata/trips.py.
type did struct {
	Result string
	Moves  []move
	Soon   []string
	Debt   string
	Trip   string
	Page   string
}

type move struct {
	ID   string
	Args string // JSON: the order counts
}

// Whole calls: tools with random arguments, and changes made on the page between them.
func TestCallsGoAsPythons(t *testing.T) {
	table := rows(t, "calls", 40)
	var steps int
	c, _ := demotest.AtOnce(t, demo, func(ctx context.Context, b *brain, s *voqalize.Session) []func() {
		return []func(){func() {
			for _, r := range table {
				b.page, b.flightSort, b.owed, b.heard = "plan", scene.FlightsSortRecommended, "", nil
				b.today, _ = trip.ParseDate("2026-12-08")
				b.trip = sentTrip(t, r[0])
				var moves []move
				none := map[stage.MoveClass]time.Duration{}
				for class := range stage.ResultTimeouts {
					none[class] = 0 // no move waits for the one before
				}
				b.stage = stage.NewStage(func(a voqalize.Action) error {
					m := a.(stage.StageMove)
					args, err := json.Marshal(m.Args)
					moves = append(moves, move{m.Move, string(args)})
					return err
				}, scene.Moves, stage.StageOptions{Mirror: stage.NewMirror(scene.Spec), ResultTimeouts: none, Logger: slog.New(slog.DiscardHandler)})
				for _, step := range read[[]row](t, r[1]) {
					moves, b.owed = nil, ""
					b.stage.Expire()
					own := &turn{}
					var got did
					if name := read[string](t, step[1]); read[string](t, step[0]) == "page" {
						event := stage.StageEvent{Name: name, By: stage.By(read[string](t, step[2])), Data: read[map[string]wire.JSON](t, step[3])}
						folded, _ := b.stage.Handle(event).(stage.Folded)
						note, err := b.pageDid(ctx, s, event, folded.Note)
						if err != nil {
							t.Errorf("%s: %v", step[:4], err)
						}
						got.Result = note
					} else {
						result, err := toolOf(t, b.call, name)(context.WithValue(ctx, turnKey{}, own), s, step[3])
						if err != nil {
							t.Errorf("%s: %v", step[:4], err)
							return
						}
						got.Result = result.(string)
					}
					got.Moves, got.Page, got.Trip = moves, b.page, tripNote(b.trip)
					if b.owed != "" {
						got.Soon = []string{b.owed}
					}
					got.Debt = own.debt.text()
					want := did{Result: read[string](t, step[4]), Soon: read[[]string](t, step[6]), Debt: readDebt(t, step[7]).text(),
						Trip: read[string](t, step[8]), Page: read[string](t, step[9])}
					for _, m := range read[[]row](t, step[5]) {
						want.Moves = append(want.Moves, move{read[string](t, m[0]), string(m[1])})
					}
					steps++
					if g, w := asText(t, got), asText(t, want); g != w {
						demotest.Diff(t, string(r[0])+"\n"+string(step[1])+string(step[3]), g, w)
						return
					}
				}
			}
		}}
	})
	c.Says("Go.")
	if steps < 400 && !t.Failed() {
		t.Errorf("only %d steps", steps)
	}
}

func (d debt) text() string {
	return strings.Join([]string{string('0' + rune(d.kind)), d.line, d.next, strings.Join(d.cover, "|")}, "\n")
}

func asText(t *testing.T, d did) string {
	t.Helper()
	if len(d.Soon) == 0 {
		d.Soon = nil
	}
	b, err := json.MarshalIndent(d, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// toolOf is one of the brain's tools, as the model calls it.
func toolOf(t *testing.T, c *call, name string) func(context.Context, *voqalize.Session, json.RawMessage) (any, error) {
	t.Helper()
	tools := c.tools()
	i := slices.IndexFunc(tools, func(tool voice.Tool) bool { return tool.Name == name })
	if i < 0 {
		t.Fatalf("no tool %s", name)
	}
	return tools[i].Fn
}
