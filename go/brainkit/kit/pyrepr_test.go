package kit

import (
	"encoding/json"
	"math"
	"math/big"
	"reflect"
	"testing"
)

type reprCase struct {
	in   value
	repr string
	str  value
}

func (c *reprCase) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, &[]any{&c.in, &c.repr, &c.str})
}

func TestPyReprMatchesPython(t *testing.T) {
	want := table[struct {
		Real       []reprCase `json:"real"`
		Edge       []reprCase `json:"edge"`
		Fuzz       []reprCase `json:"fuzz"`
		CodePoints []string   `json:"code_points"`
	}](t, "repr")
	atLeast(t, "real", want.Real, 10)
	atLeast(t, "edge", want.Edge, 100)
	atLeast(t, "fuzz", want.Fuzz, 6000)
	for name, cases := range map[string][]reprCase{"real": want.Real, "edge": want.Edge, "fuzz": want.Fuzz} {
		for i, c := range cases {
			if got := PyRepr(c.in.v); got != c.repr {
				t.Errorf("%s %d:\n got %s\nwant %s", name, i, got, c.repr)
			}
		}
	}
	for i, c := range want.Edge {
		if got := PyStr(c.in.v); got != c.str.v {
			t.Errorf("edge %d: PyStr = %q, Python %q", i, got, c.str.v)
		}
	}
	eachBlock(t, want.CodePoints, func(ch string) string { return PyRepr(ch) })
}

// How a Go value of each kind reads. The Python side is what the same value is in
// Python.
func TestPyReprOfGoValues(t *testing.T) {
	type name string
	type count int
	type ok bool
	type phones []name
	three, none := 3, (*int)(nil)
	list := []string{"a"}
	for _, c := range []struct {
		in   any
		want string
	}{
		{name("it's"), `"it's"`}, {count(3), "3"}, {ok(true), "True"}, {phones{"a", "b"}, "['a', 'b']"},
		{int8(-3), "-3"}, {uint64(math.MaxUint64), "18446744073709551615"}, {uint8(200), "200"},
		{float32(0.5), "0.5"}, {3.0, "3.0"}, {'a', "97"},
		{&three, "3"}, {none, "None"}, {(*big.Int)(nil), "None"}, {&list, "['a']"},
		{[]string(nil), "[]"}, {[2]int{1, 2}, "[1, 2]"}, {[]int{}, "[]"}, {Dict(nil), "{}"}, {Tuple(nil), "()"},
		{[]Dict{{{"a", nil}}, {}}, "[{'a': None}, {}]"}, {&Dict{{"a", none}}, "{'a': None}"},
		{json.Number("3"), "3"}, {json.Number("3.0"), "3.0"}, {json.Number("-0"), "0"}, {json.Number("1e2"), "100.0"},
		{json.Number("1e400"), "inf"}, {json.Number("123456789012345678901"), "123456789012345678901"},
		{"\xff", `'\udcff'`}, {"\xed\xa0", `'\udced\udca0'`}, {"\ufffd", "'\ufffd'"},
	} {
		if got := PyRepr(c.in); got != c.want {
			t.Errorf("PyRepr(%T %v) = %s, want %s", c.in, c.in, got, c.want)
		}
	}
	if got := PyStr(name("it's")); got != "it's" {
		t.Errorf("PyStr of a named string = %s", got)
	}
}

func TestPyReprRefusesWhatPythonCannotMatch(t *testing.T) {
	for _, v := range []any{
		map[string]any{"a": 1}, struct{ A int }{1}, []byte("a"), func() {}, 1i, json.Number("x"), json.Number("1.x"),
		Dict{{"nested", map[string]int{}}},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("PyRepr(%T) did not panic", v)
				}
			}()
			PyRepr(v)
		}()
	}
}

func TestDict(t *testing.T) {
	var d Dict
	d.Set("b", 1)
	d.Set("a", 2)
	d.Set(1, "one")
	d.Set("b", 3)
	if got, want := PyRepr(d), "{'b': 3, 'a': 2, 1: 'one'}"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if v, ok := d.Get("a"); !ok || !reflect.DeepEqual(v, 2) {
		t.Errorf("Get(a) = %v, %v", v, ok)
	}
	if v, ok := d.Get("c"); ok || v != nil {
		t.Errorf("Get(c) = %v, %v", v, ok)
	}
}
