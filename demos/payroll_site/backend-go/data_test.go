package payrollsite

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// A language added to persona.json needs its row in every table, or a call in it has
// silent turns.
func TestEveryLanguageIsWritten(t *testing.T) {
	tables := map[string]map[string]string{
		"askLine": askLine, "bookingLine": bookingLine, "bookedLine": bookedLine, "failedLine": failedLine, "toggledLine": toggledLine,
	}
	for job, lines := range greetings {
		tables["the greeting of "+job.id()] = lines
	}
	for _, l := range persona.Languages {
		if persona.Voices[l.Code] == "" {
			t.Errorf("%s has no voice", l.Label)
		}
		for name, lines := range tables {
			if lines[l.Code] == "" {
				t.Errorf("%s has no %s", name, l.Label)
			}
		}
		for move, lines := range landedLines {
			if len(lines[l.Code]) == 0 {
				t.Errorf("the line of %s has no %s", move, l.Label)
			}
		}
	}
}

// The sets the model may choose from are written out in Go and are the files' own.
func TestSetsAreTheFiles(t *testing.T) {
	same := func(what string, set []any, file []string) {
		var got []string
		for _, v := range set {
			raw, _ := json.Marshal(v)
			var s string
			_ = json.Unmarshal(raw, &s)
			got = append(got, s)
		}
		if !slices.Equal(got, file) {
			t.Errorf("%s: %v, want %v", what, got, file)
		}
	}
	id := func(l labelled) string { return l.ID }
	same("current tools", Tool("").JSONSchemaEnum(), ids(site.Lead.CurrentTools, id))
	same("topics", Topic("").JSONSchemaEnum(), ids(site.BookPage.Topics, id))
}

// cases reads a fixture that the page's half is held to as well.
func cases(t *testing.T, name string, into any) {
	t.Helper()
	file, err := os.ReadFile(filepath.Join("..", "content", name))
	if err == nil {
		err = json.Unmarshal(file, into)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestPricesAreThePages(t *testing.T) {
	var file struct {
		Cases []struct {
			Input struct {
				Headcount int
				Modules   []string
				Billing   Billing
				Filing    bool
			}
			Expect map[string]any
			Lines  []string
		}
	}
	cases(t, "pricing_cases.json", &file)
	if len(file.Cases) == 0 {
		t.Fatal("no cases")
	}
	for _, c := range file.Cases {
		q := newQuote(c.Input.Headcount, c.Input.Modules, c.Input.Billing, c.Input.Filing)
		status := "ok"
		if q.plan == "" {
			status = "custom"
		}
		got := map[string]any{
			"status": status, "plan": q.plan, "base": q.base, "minimum_applies": q.minimumApplies,
			"subscription": q.subscription, "filing_fee": q.filingFee, "monthly": q.monthly,
			"discount": q.discount, "monthly_net": q.monthlyNet, "gst": q.gst,
			"monthly_total": q.monthlyTotal, "setup_due": q.setupDue, "setup_gst": q.setupGST,
			"annual_total": q.annualTotal,
		}
		for field, want := range c.Expect {
			g, _ := json.Marshal(got[field])
			w, _ := json.Marshal(want)
			if string(g) != string(w) {
				t.Errorf("%+v: %s is %s, want %s", c.Input, field, g, w)
			}
		}
		if keys := ids(q.lines, func(l line) string { return l.key }); !slices.Equal(keys, c.Lines) {
			t.Errorf("%+v: the lines are %v, want %v", c.Input, keys, c.Lines)
		}
	}
}

func TestSlotsAreThePages(t *testing.T) {
	var file struct {
		Example struct{ Slot, Reference string } `json:"reference_example"`
		Cases   []struct {
			Today string
			Days  []string
			Slots map[string][][3]any
		}
	}
	cases(t, "calendar_cases.json", &file)
	if len(file.Cases) == 0 {
		t.Fatal("no cases")
	}
	day := func(iso string) time.Time {
		d, err := time.Parse(isoDay, iso)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	for _, c := range file.Cases {
		if got := ids(businessDays(day(c.Today)), func(d time.Time) string { return d.Format(isoDay) }); !slices.Equal(got, c.Days) {
			t.Errorf("on %s the days are %v, want %v", c.Today, got, c.Days)
		}
		for iso, want := range c.Slots {
			got := slotsOn(day(iso))
			if len(got) != len(want) {
				t.Errorf("%s has %d slots, want %d", iso, len(got), len(want))
				continue
			}
			for i, s := range got {
				at := s.at.digits()
				if s := [3]any{at[:2] + ":" + at[2:], s.rep.ID, s.taken}; s != want[i] {
					t.Errorf("%s has %v, want %v", iso, s, want[i])
				}
			}
		}
	}
	if s, ok := parseSlot(file.Example.Slot); !ok || s.reference() != file.Example.Reference {
		t.Errorf("%s is known by %q, want %q", file.Example.Slot, s.reference(), file.Example.Reference)
	}
}
