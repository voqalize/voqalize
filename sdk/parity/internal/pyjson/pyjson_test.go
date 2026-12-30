package pyjson

import (
	"reflect"
	"testing"
)

// Strings survive a round trip exactly, a lone surrogate included, and
// U+FFFD stays apart from it.
func TestStringsRoundTrip(t *testing.T) {
	for in, want := range map[string]string{
		`"a"`:                   `"a"`,
		`"\u00e9\n\t\""`:        `"é\n\t\""`,
		`"\ud83d\ude00"`:        `"😀"`,
		`"\ud83d"`:              `"\ud83d"`,
		`"\ude00x"`:             `"\ude00x"`,
		`"\ud83d\u0041"`:        `"\ud83dA"`,
		`"\ufffd"`:              "\"\ufffd\"",
		`{"b": ["x"], "a": {}}`: `{"b": ["x"], "a": {}}`,
	} {
		v, err := Parse([]byte(in))
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		b, err := Dump(v)
		if err != nil || string(b) != want {
			t.Errorf("%s = %s (%v), want %s", in, b, err, want)
		}
	}
	a, _ := Parse([]byte(`"\ud83d"`))
	b, _ := Parse([]byte(`"\ufffd"`))
	if a == b {
		t.Error("a lone surrogate reads as U+FFFD")
	}
}

func TestParse(t *testing.T) {
	v, err := Parse([]byte(` {"a": 1.50, "b": [true, null, -Infinity], "a": "last"} `))
	want := Object{{"a", "last"}, {"b", []any{true, nil, Number("-Infinity")}}}
	if err != nil || !reflect.DeepEqual(v, want) {
		t.Errorf("got %#v, %v", v, err)
	}
	for _, bad := range []string{``, `{`, `[1,]`, `"\x"`, `"\u12"`, `"`, "\"\n\"", `1 2`, `{"a" 1}`, `{a: 1}`, `01`, "\xef\xbb\xbf1", "\"\xff\""} {
		if v, err := Parse([]byte(bad)); err == nil {
			t.Errorf("Parse(%q) = %#v, want an error", bad, v)
		}
	}
	if _, err := Dump(Number("1")); err == nil {
		t.Error("Dump takes a number")
	}
}
