package spoken

import (
	"encoding/json"
	"errors"
	"flag"
	"math"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	voqalize "github.com/voqalize/voqalize-go"
	"golang.org/x/text/unicode/norm"
)

// Another table that ../testdata/phrases.py wrote can be tried in place of the committed one.
var tableFile = flag.String("table", "../testdata/phrases.json", "what Python answers")

// python is a table: what spoken.py answered. ../testdata/phrases.py says what is in a row.
type python struct {
	WordChars  [][2]rune `json:"word_chars"`
	Spaces     [][2]rune
	Zeros      []rune
	Text       []row
	Amounts    []row
	Reconciled []row
	Contact    []row
	Speaker    []row
}

type row []json.RawMessage

func load(t *testing.T) python {
	t.Helper()
	data, err := os.ReadFile(*tableFile)
	if err != nil {
		t.Fatal(err)
	}
	var p python
	if err := json.Unmarshal(data, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// check runs one test for the rows of a table, which must be at least so many, and stops
// after ten that fail.
func check(t *testing.T, rows []row, atLeast int, test func(t *testing.T, r row)) {
	t.Helper()
	if len(rows) < atLeast {
		t.Fatalf("%d rows, want at least %d", len(rows), atLeast)
	}
	failed := 0
	for _, r := range rows {
		if !t.Run("", func(t *testing.T) { test(t, r) }) {
			if failed++; failed == 10 {
				t.Fatal("and maybe more")
			}
		}
	}
}

// read is a cell of a row. A null is T's zero value.
func read[T any](t *testing.T, cell json.RawMessage) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(cell, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestText(t *testing.T) {
	check(t, load(t).Text, 5000, func(t *testing.T, r row) {
		in := read[string](t, r[0])
		for i, lang := range []string{"en", "hi"} {
			want := in
			if said := read[*string](t, r[i+1]); said != nil {
				want = *said
			}
			if got := Text(in, lang); got != want {
				t.Errorf("Text(%+q, %s)\n got %+q\nwant %+q", in, lang, got, want)
			}
		}
	})
}

func TestAmounts(t *testing.T) {
	check(t, load(t).Amounts, 5000, func(t *testing.T, r row) {
		in := read[string](t, r[0])
		if got, want := Note(in), read[string](t, r[1]); got != want {
			t.Errorf("Note(%+q)\n got %+q\nwant %+q", in, got, want)
		}
		var want []amount
		for _, a := range read[[]row](t, r[2]) {
			low := read[*string](t, a[1])
			w := amount{value: float(t, read[string](t, a[0])), isRange: low != nil,
				said: read[string](t, a[2]), scaled: read[bool](t, a[3]), approx: read[bool](t, a[4])}
			if low != nil {
				w.low = float(t, *low)
			}
			want = append(want, w)
		}
		if got := amounts(in); !slices.Equal(got, want) {
			t.Errorf("amounts(%+q)\n got %+v\nwant %+v", in, got, want)
		}
	})
}

func float(t *testing.T, s string) float64 {
	t.Helper()
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestReconcile(t *testing.T) {
	check(t, load(t).Reconciled, 1000, func(t *testing.T, r row) {
		value, heard := read[int](t, r[0]), read[[]string](t, r[1])
		if f := float(t, string(r[2])); f >= math.MaxInt64 {
			t.Skip("Python's int has no limit, see TestAmountsTooLargeForAnInt")
		}
		want, wantNote := read[int](t, r[2]), read[string](t, r[3])
		if got, note := Reconcile(value, heard); got != want || note != wantNote {
			t.Errorf("Reconcile(%d, %+q)\n got %d, %q\nwant %d, %q", value, heard, got, note, want, wantNote)
		}
	})
}

func TestHasContact(t *testing.T) {
	check(t, load(t).Contact, 1000, func(t *testing.T, r row) {
		in, want := read[string](t, r[0]), read[bool](t, r[1])
		if got := HasContact(in); got != want {
			t.Errorf("HasContact(%+q) = %v", in, got)
		}
	})
}

// heardUnits is a Speaker that keeps the pieces of each unit.
type heardUnits struct {
	units [][]string
	open  bool
	err   error // What Chunk returns.
}

func (h *heardUnits) Start() (int64, error) {
	h.units, h.open = append(h.units, []string{}), true
	return int64(len(h.units)), nil
}

func (h *heardUnits) Chunk(text string) error {
	if h.err != nil {
		return h.err
	}
	h.units[len(h.units)-1] = append(h.units[len(h.units)-1], text)
	return nil
}

func (h *heardUnits) End() error {
	h.open = false
	return nil
}

var _ voqalize.Speaker = (*heardUnits)(nil)

func TestSpeaker(t *testing.T) {
	check(t, load(t).Speaker, 1000, func(t *testing.T, r row) {
		langs, units, want := read[[]string](t, r[0]), read[[][]string](t, r[1]), read[[][]string](t, r[2])
		asked := 0
		var out heardUnits
		speaker := Speaker(&out, func() string {
			asked++
			return langs[(asked-1)%len(langs)]
		})
		for i, unit := range units {
			if id, err := speaker.Start(); id != int64(i+1) || err != nil {
				t.Fatalf("Start() = %d, %v", id, err)
			}
			for _, piece := range unit {
				if err := speaker.Chunk(piece); err != nil {
					t.Fatal(err)
				}
			}
			if err := speaker.End(); err != nil || out.open {
				t.Fatalf("End() = %v, open %v", err, out.open)
			}
		}
		if !reflect.DeepEqual(out.units, want) {
			t.Errorf("%v %+q\n got %+q\nwant %+q", langs, units, out.units, want)
		}
	})
}

// A turn that was cut says so through Chunk and through End, which may be the first to
// pass anything on.
func TestSpeakerReturnsTheError(t *testing.T) {
	cut := errors.New("cut")
	speaker := Speaker(&heardUnits{err: cut}, func() string { return "en" })
	if err := speaker.Chunk("₹5"); err != nil {
		t.Errorf("Chunk that only holds back: %v", err)
	}
	if err := speaker.End(); !errors.Is(err, cut) {
		t.Errorf("End: %v", err)
	}
	if err := speaker.Chunk("hello there"); !errors.Is(err, cut) {
		t.Errorf("Chunk: %v", err)
	}
}

// An amount that no int holds is not one the model misread: what it passed stands. Python
// records the large number, or raises if a float cannot hold it.
func TestAmountsTooLargeForAnInt(t *testing.T) {
	for _, nines := range []int{12, 310} {
		heard := []string{strings.Repeat("9", nines) + " crore"}
		if got, note := Reconcile(9, heard); got != 9 || note != "" {
			t.Errorf("%d digits: %d, %q", nines, got, note)
		}
	}
}

// Python raises for these, so they are not in the table.
func TestNumbersTooLongForPython(t *testing.T) {
	long := strings.Repeat("9", 400)
	if got, want := Text("₹"+long+".1 lakh", "hi"), "₹"+long+".1 लाख"; got != want {
		t.Errorf("400 digits in Hindi: %q", got)
	}
	got := Text("1"+strings.Repeat("0", 4900)+" lakh", "en")
	if want := "one" + strings.Repeat(" crore", 700) + " lakh"; got != want {
		t.Errorf("4,901 digits in English: %q", got)
	}
}

// The classes of characters are package unicode's, of the Unicode version of the Go
// release: 15.0 is Python 3.12's too. A newer Go that knows more letters fails here.
func TestCharacterClasses(t *testing.T) {
	p := load(t)
	set := func(ranges [][2]rune) map[rune]bool {
		in := map[rune]bool{}
		for _, run := range ranges {
			for r := run[0]; r <= run[1]; r++ {
				in[r] = true
			}
		}
		return in
	}
	word, digit := set(p.WordChars), map[rune]rune{}
	for _, zero := range p.Zeros {
		for i := range rune(10) {
			digit[zero+i] = i
		}
	}
	var all []rune
	for r := range rune(unicode.MaxRune + 1) {
		all = append(all, r)
		if isWordChar(r) != word[r] {
			t.Errorf("isWordChar(%U) = %v", r, isWordChar(r))
		}
		value, isDigit := digit[r]
		if unicode.IsDigit(r) != isDigit || isDigit && digitValue(r) != value {
			t.Errorf("%U is a digit: %v, of value %d, want %d", r, unicode.IsDigit(r), digitValue(r), value)
		}
	}
	var found [][2]rune
	for _, run := range spaces.FindAllString(string(all), -1) {
		r := []rune(run)
		found = append(found, [2]rune{r[0], r[len(r)-1]})
	}
	if !slices.Equal(found, p.Spaces) {
		t.Errorf("spaces are %U, want %U", found, p.Spaces)
	}
}

// An editor may write a nukta the other way, and the word would never be found.
func TestWordsAreInNFC(t *testing.T) {
	check := func(w string) {
		if !norm.NFC.IsNormalString(w) {
			t.Errorf("%+q is not in NFC", w)
		}
	}
	for _, table := range []map[string]float64{hindiWords, scales, wholeFractions, prefixFractions} {
		for w := range table {
			check(w)
		}
	}
	for w := range approxWords {
		check(w)
	}
}
