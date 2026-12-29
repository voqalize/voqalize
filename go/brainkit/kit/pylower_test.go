package kit

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

type lowerCase struct {
	in, lower, casefold string
	split               []string
}

func (c *lowerCase) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, &[]any{&c.in, &c.lower, &c.casefold, &c.split})
}

func TestLowerCasefoldAndFieldsMatchPython(t *testing.T) {
	want := table[struct {
		Texts                         []lowerCase
		Lower, Sigma, Casefold, Split []string
	}](t, "lower")
	atLeast(t, "lower", want.Texts, 1800)
	for _, c := range want.Texts {
		if got := Lower(c.in); got != c.lower {
			t.Errorf("Lower(%+q) = %+q, want %+q", c.in, got, c.lower)
		}
		if got := Casefold(c.in); got != c.casefold {
			t.Errorf("Casefold(%+q) = %+q, want %+q", c.in, got, c.casefold)
		}
		if got := Fields(c.in); !slices.Equal(got, c.split) {
			t.Errorf("Fields(%+q) = %+q, want %+q", c.in, got, c.split)
		}
	}
	// Every code point there is.
	for name, scan := range map[string]struct {
		want   []string
		answer func(ch string) string
	}{
		"lower":    {want.Lower, Lower},
		"casefold": {want.Casefold, Casefold},
		"sigma": {want.Sigma, func(ch string) string {
			return Lower(strings.Join([]string{ch + "Σ", "A" + ch + "Σ", "AΣ" + ch, "AΣ" + ch + "A"}, "|"))
		}},
		"split": {want.Split, func(ch string) string {
			return strings.Join(Fields(ch+"x"+ch+ch+"y"), "|")
		}},
	} {
		t.Run(name, func(t *testing.T) { eachBlock(t, scan.want, scan.answer) })
	}
}
