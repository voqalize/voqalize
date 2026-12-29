package kit

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestConstants(t *testing.T) {
	want := table[struct {
		Patience         int                                `json:"patience"`
		LatamSpanish     string                             `json:"latam_spanish"`
		EnglishSentences int                                `json:"english_sentences"`
		HeldNote         string                             `json:"held_note"`
		Phrases          map[string]map[PhraseKind][]string `json:"phrases"`
	}](t, "constants")
	if Patience != want.Patience || LatamSpanish != want.LatamSpanish ||
		EnglishSentences != want.EnglishSentences || HeldNote != want.HeldNote {
		t.Errorf("constants differ from Python's %+v", want)
	}
	if !reflect.DeepEqual(Phrases, want.Phrases) {
		t.Errorf("Phrases = %v\nPython: %v", Phrases, want.Phrases)
	}
}

func TestPhrase(t *testing.T) {
	kinds := []PhraseKind{Done, OverToYou, Shown, Thanks}
	for lang, row := range Phrases {
		if got := slices.Sorted(maps.Keys(row)); !slices.Equal(got, kinds) {
			t.Errorf("%s has %v", lang, got)
		}
		for what, lines := range row {
			got := Phrase(lang, what)
			if len(got) == 0 || !slices.Equal(got, lines) {
				t.Errorf("Phrase(%s, %s) = %q", lang, what, got)
			}
			got[0] = "changed"
			if row[what][0] == "changed" {
				t.Fatalf("Phrase(%s, %s) hands out the table itself", lang, what)
			}
		}
	}
	for _, miss := range [][2]string{{"fr", "shown"}, {"en", "goodbye"}, {"en-IN", "shown"}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Phrase(%q) did not panic, Python raises KeyError", miss)
				}
			}()
			Phrase(miss[0], PhraseKind(miss[1]))
		}()
	}
}

func TestHelloFor(t *testing.T) {
	want := table[struct {
		Cases  [][2]string       `json:"cases"`
		Lowers map[string]string `json:"lowers_to_ascii"`
	}](t, "hello")
	atLeast(t, "hello", want.Cases, 300)
	for _, c := range want.Cases {
		if got := HelloFor(c[0]); got != c[1] {
			t.Errorf("HelloFor(%q) = %q, Python %q", c[0], got, c[1])
		}
	}
	// Every character str.lower() turns into ASCII, and no other.
	found := 0
	for r := range rune(0x110000) {
		got := lowerASCII(r)
		if got == r {
			continue
		}
		found++
		if lower := want.Lowers[strconv.FormatInt(int64(r), 16)]; lower != string(got) {
			t.Errorf("lowerASCII(%U) = %q, Python %q", r, got, lower)
		}
	}
	if found != len(want.Lowers) {
		t.Errorf("lowerASCII changes %d characters, Python %d", found, len(want.Lowers))
	}
}

func TestSpeechLocale(t *testing.T) {
	cases := table[[][2]string](t, "locale")
	atLeast(t, "locale", cases, 12)
	for _, c := range cases {
		if got := SpeechLocale(c[0]); got != c[1] {
			t.Errorf("SpeechLocale(%q) = %q, Python %q", c[0], got, c[1])
		}
	}
}

type state struct {
	readTool, actor string
	steps           [][4]any // what was called, with what, what came back, the version after
}

func (s *state) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, &[]any{&s.readTool, &s.actor, &s.steps})
}

// Each method takes the lock: the race detector sees one that does not, and a lost
// change shows in the version.
func TestScreenStateFromSeveralGoroutines(t *testing.T) {
	const n = 50
	s := NewScreenState("read_screen", "")
	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, f := range []func(){
		func() { s.Moved("moved") }, func() { s.Happened("It moved.") }, s.Read, func() { s.Stale() }, func() { s.Version() },
	} {
		for range n {
			wg.Go(func() { <-start; f() })
		}
	}
	close(start)
	wg.Wait()
	if got := s.Version(); got != 2*n {
		t.Errorf("%d changes counted as %d", 2*n, got)
	}
}

type prose struct {
	where value
	actor string
	want  value
}

func (p *prose) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, &[]any{&p.where, &p.actor, &p.want})
}

func TestScreen(t *testing.T) {
	want := table[struct {
		Prose  []prose `json:"prose"`
		States []state `json:"states"`
	}](t, "screen")
	atLeast(t, "prose", want.Prose, 1500)
	atLeast(t, "states", want.States, 200)
	for i, p := range want.Prose {
		for spelling := range 3 {
			where := slices.Clone(p.where.v.(Dict))
			for k := range where {
				where[k].Key = respell(where[k].Key, spelling)
			}
			if got := ScreenProse(where, p.actor); got != p.want.v {
				t.Errorf("prose %d: ScreenProse(%s, %q)\n got %q\nwant %q", i, PyRepr(where), p.actor, got, p.want.v)
			}
		}
	}
	for i, st := range want.States {
		s := NewScreenState(st.readTool, st.actor)
		for j, step := range st.steps {
			got := ""
			switch what := step[1].(string); step[0] {
			case "moved":
				got = s.Moved(what)
			case "happened":
				got = s.Happened(what)
			case "read":
				s.Read()
			case "stale":
				got = s.Stale()
			default:
				t.Fatalf("state %d has a step %v", i, step[0])
			}
			if got != step[2] || float64(s.Version()) != step[3] {
				t.Errorf("state %d, step %d %v: %q at version %d, Python %q at %v", i, j, step[0], got, s.Version(), step[2], step[3])
			}
		}
	}
}

func TestLanguageHold(t *testing.T) {
	want := table[struct {
		Cases []struct {
			Text      string            `json:"text"`
			Asks      bool              `json:"asks"`
			Sentences int               `json:"sentences"`
			Full      []string          `json:"full"`
			Plainly   bool              `json:"plainly"`
			Heard     map[string]string `json:"heard"`
			Holds     map[string]bool   `json:"holds"`
			May       map[string]bool   `json:"may"`
			Asked     [][3]any          `json:"asked"`
		} `json:"cases"`
		Asks      map[string][]string `json:"asks_code_points"`
		Sentences map[string][]string `json:"sentence_code_points"`
	}](t, "hold")
	atLeast(t, "hold", want.Cases, 2600)

	type question struct {
		text string
		sure bool
	}
	seen := map[string]int{}
	for _, c := range want.Cases {
		// The brain's own language_of, answering as it did in Python. A question
		// Python never asked means the text was cut or counted another way.
		answers := map[question]string{}
		for _, a := range c.Asked {
			answers[question{a[0].(string), a[1].(bool)}] = a[2].(string)
		}
		var full []string
		h := LanguageHold{Of: func(text string, sure bool) string {
			answer, ok := answers[question{text, sure}]
			if !ok {
				t.Errorf("%q: asked for the language of %q (sure %v), which Python did not", c.Text, text, sure)
			}
			if !sure {
				full = append(full, text)
			}
			return answer
		}}
		if got := h.CountEnglish(c.Text); got != c.Sentences || !slices.Equal(full, c.Full) {
			t.Errorf("CountEnglish(%q) = %d of %q, Python %d of %q", c.Text, got, full, c.Sentences, c.Full)
		}
		if got := AsksForEnglish(c.Text); got != c.Asks {
			t.Errorf("AsksForEnglish(%q) = %v", c.Text, got)
		}
		if got := h.PlainlyEnglish(c.Text); got != c.Plainly {
			t.Errorf("PlainlyEnglish(%q) = %v", c.Text, got)
		}
		for spoken := range c.Heard {
			if got := h.Heard(c.Text, spoken); got != c.Heard[spoken] {
				t.Errorf("Heard(%q, %q) = %q, Python %q", c.Text, spoken, got, c.Heard[spoken])
			}
			if got := h.HoldsSpanish(c.Text, spoken); got != c.Holds[spoken] {
				t.Errorf("HoldsSpanish(%q, %q) = %v", c.Text, spoken, got)
			}
			if got := h.MayWriteEnglish(c.Text, spoken); got != c.May[spoken] {
				t.Errorf("MayWriteEnglish(%q, %q) = %v", c.Text, spoken, got)
			}
		}
		for name, on := range map[string]bool{"asks": c.Asks, "plainly": c.Plainly, "holds": c.Holds["es"], "may": c.May["es"]} {
			if on {
				seen[name]++
			}
		}
	}
	for _, name := range []string{"asks", "plainly", "holds", "may"} {
		if n := seen[name]; n < 100 || n > len(want.Cases)-100 {
			t.Errorf("the table says yes to %q %d times in %d: too lopsided to show anything", name, n, len(want.Cases))
		}
	}

	if len(want.Asks) != 17 || len(want.Sentences) != 4 {
		t.Fatalf("%d and %d code point tables", len(want.Asks), len(want.Sentences))
	}
	for shape, blocks := range want.Asks {
		t.Run(shape, func(t *testing.T) {
			t.Parallel()
			eachBlock(t, blocks, func(ch string) string {
				if AsksForEnglish(replaceMark(shape, ch)) {
					return "1"
				}
				return "0"
			})
		})
	}
	english := LanguageHold{Of: func(string, bool) string { return "en" }}
	for shape, blocks := range want.Sentences {
		t.Run(shape, func(t *testing.T) {
			t.Parallel()
			eachBlock(t, blocks, func(ch string) string {
				return strconv.Itoa(english.CountEnglish(replaceMark(shape, ch)))
			})
		})
	}
}

func replaceMark(shape, ch string) string { return strings.ReplaceAll(shape, "#", ch) }
