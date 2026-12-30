package amounts

import (
	"encoding/json"
	"flag"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/voqalize/voqalize-go"
)

// Another table that ../testdata/phrases.py wrote can be tried in place of the committed one.
var tableFile = flag.String("table", "../testdata/phrases.json", "what Python answers")

// row is what was asked and then the answers: a text that begins with "!" is the error
// that Python raised.
type row []json.RawMessage

// check runs test for each row of a table, which must have at least so many. test returns
// what Go answers to the first cell, a value for each of the others.
func check[Q any](t *testing.T, table string, atLeast int, test func(asked Q) []any) {
	t.Helper()
	file, err := os.ReadFile(*tableFile)
	if err != nil {
		t.Fatal(err)
	}
	var tables map[string][]row
	if err := json.Unmarshal(file, &tables); err != nil {
		t.Fatal(err)
	}
	rows := tables[table]
	if len(rows) < atLeast {
		t.Fatalf("%d rows, want at least %d", len(rows), atLeast)
	}
	failed := 0
	for _, r := range rows {
		var asked Q
		if err := json.Unmarshal(r[0], &asked); err != nil {
			t.Fatal(err)
		}
		got := test(asked)
		if len(got) != len(r)-1 {
			t.Fatalf("%d answers, want %d", len(got), len(r)-1)
		}
		for i, g := range got {
			var want any
			_ = json.Unmarshal(r[i+1], &want)
			if g, w := shown(g), shown(want); g != w {
				t.Errorf("%s, answer %d\n got %s\nwant %s", shown(asked), i+1, g, w)
				failed++
			}
		}
		if failed >= 10 {
			t.Fatal("and maybe more")
		}
	}
}

// shown is a value on one line, with what cannot be seen escaped.
func shown(v any) string {
	raw, _ := json.Marshal(v)
	return strconv.QuoteToASCII(string(raw))
}

// or is what a function answered, or its error as the table has it.
func or(v any, err error) any {
	if err != nil {
		return "!" + err.Error()
	}
	return v
}

func whole(f float64) string { return strconv.FormatFloat(f, 'f', 0, 64) }

func TestParse(t *testing.T) {
	check(t, "heard", 4000, func(said string) []any {
		heard, ok, err := Parse(said)
		var answer any
		if ok {
			var low any
			if heard.Range {
				low = whole(heard.Low)
			}
			answer = []any{whole(heard.Rupees), heard.Approx, low}
		}
		return []any{or(answer, err)}
	})
}

func TestSpeakable(t *testing.T) {
	check(t, "written", 4000, func(text string) []any {
		english, errEnglish := Speakable(text, "en")
		hindi, errHindi := Speakable(text, "hi")
		return []any{or(english, errEnglish), or(hindi, errHindi)}
	})
}

func TestWords(t *testing.T) {
	check(t, "words", 2500, func(amount string) []any {
		n, _ := strconv.ParseFloat(amount, 64)
		en, errEn := Words(n, "en", true)
		hi, errHi := Words(n, "hi", true)
		bare, errBare := Words(n, "hi", false)
		return []any{or(en, errEn), or(hi, errHi), or(bare, errBare)}
	})
}

var _ voqalize.Speaker = (*voice)(nil)

// voice is a Speaker that keeps the pieces it is given.
type voice struct {
	pieces []string
	ended  bool
}

func (v *voice) Start() (int64, error)   { return 7, nil }
func (v *voice) Chunk(text string) error { v.pieces = append(v.pieces, text); return nil }
func (v *voice) End() error              { v.ended = true; return nil }

func TestSpeaker(t *testing.T) {
	check(t, "streamed", 800, func(pieces []string) (answers []any) {
		for _, lang := range []string{"en", "hi"} {
			// A piece that gives nothing yet is "" in Python, and is not sent.
			stream := func() (said []string, err error) {
				var out voice
				speaker := Speaker(&out, lang)
				give := func(err error) error {
					said = append(said, strings.Join(out.pieces, "|"))
					if slices.Contains(out.pieces, "") {
						t.Errorf("%q: an empty piece was sent", pieces)
					}
					out.pieces = nil
					return err
				}
				for _, piece := range pieces {
					if err := give(speaker.Chunk(piece)); err != nil {
						return nil, err
					}
				}
				if err := give(speaker.End()); err != nil {
					return nil, err
				}
				if !out.ended {
					t.Errorf("%q: the unit was not ended", pieces)
				}
				return said, nil
			}
			said, err := stream()
			answers = append(answers, or(said, err))
		}
		return answers
	})
}
