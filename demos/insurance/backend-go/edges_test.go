package insurance

import (
	_ "embed"
	"reflect"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go"

	"github.com/voqalize/voqalize/go/brainkit/demotest"

	"github.com/voqalize/voqalize/demos/insurance/backend-go/amounts"
	"github.com/voqalize/voqalize/demos/insurance/backend-go/rating"
)

//go:embed testdata/edges.json
var edgesJSON []byte

// edges are what Python answers where its answer changes: edges() in testdata/inputs.py.
var edges struct{ Premiums, Today, Heard, Spoken []demotest.Case }

func init() { demotest.LoadEdges(edgesJSON, &edges) }

func TestPremiumsAtTheirEdges(t *testing.T) {
	for _, c := range edges.Premiums {
		var product string
		var answers map[string]string
		var addons []string
		var net, total int
		var refused *string
		var unavailable map[string]string
		c.Scan(t, &product, &answers, &addons, &net, &total, &refused, &unavailable)
		q, err := rating.ProductOf(product).Quote(answers, addons)
		if err != nil {
			t.Fatal(err)
		}
		why := map[string]string{}
		for _, u := range q.Unavailable {
			why[u.Addon.ID] = u.Why
		}
		if q.Net != net || q.Total != total || q.Refused != orEmpty(refused) || !reflect.DeepEqual(why, unavailable) {
			t.Errorf("%s %v comes to %d and %d, %q, without %v; want %s", product, answers, q.Net, q.Total, q.Refused, why, c)
		}
	}
}

// The day is India's, on both sides of midnight there and in UTC, and a claim is for
// something that has happened by it.
func TestTheDayAtItsEdges(t *testing.T) {
	for _, c := range edges.Today {
		var moment, day string
		var dated [][3]*string
		c.Scan(t, &moment, &day, &dated)
		demotest.At(t, moment)
		var today time.Time
		demotest.Inside(demo, func(b *brain) voqalize.Brain {
			today = b.today
			return b
		}).Dial(t)
		if got := today.Format(isoDay); got != day {
			t.Errorf("at %s it is %s, want %s", moment, got, day)
		}
		form := &claim{}
		form.start("motor", "")
		for _, d := range dated {
			value, why, err := form.read("incident_date", *d[0], today)
			if err != nil || value != orEmpty(d[1]) || why != orEmpty(d[2]) {
				t.Errorf("at %s, %s is %q, %q, %v; want %q, %q", moment, *d[0], value, why, err, orEmpty(d[1]), orEmpty(d[2]))
			}
		}
	}
}

func TestAmountsAtTheirEdges(t *testing.T) {
	for _, c := range edges.Heard {
		var said, why string
		var want []any
		var value *string
		c.Scan(t, &said, &want, &value, &why)
		amount, ok, err := amounts.Parse(said)
		var got []any
		if ok {
			got = []any{amount.Rupees, nil, amount.Approx}
			if amount.Range {
				got[1] = amount.Low
			}
		}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q is %v, %v; want %v", said, got, err, want)
		}
		if got, note, err := readMoney("claim_amount", said); err != nil || got != orEmpty(value) || note != why {
			t.Errorf("%q on the claim is %q, %q, %v; want %q, %q", said, got, note, err, orEmpty(value), why)
		}
	}
	for _, c := range edges.Spoken {
		var text, hindi, english string
		c.Scan(t, &text, &hindi, &english)
		for lang, want := range map[string]string{"hi": hindi, "en": english} {
			if got, err := amounts.Speakable(text, lang); err != nil || got != want {
				t.Errorf("%q in %s is %q, %v; want %q", text, lang, got, err, want)
			}
		}
	}
}

func orEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
