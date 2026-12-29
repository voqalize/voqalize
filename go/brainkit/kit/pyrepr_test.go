package kit

import (
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"strconv"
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

type dictCase struct {
	steps [][3]value
	repr  string
}

func (c *dictCase) UnmarshalJSON(data []byte) error {
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	var steps [][3]json.RawMessage
	if err := errors.Join(json.Unmarshal(raw[0], &steps), json.Unmarshal(raw[1], &c.repr)); err != nil {
		return err
	}
	for _, s := range steps {
		// The middle one is tagged, as a Python value; the others are plain JSON.
		var step [3]value
		if err := errors.Join(json.Unmarshal(s[0], &step[0].v), json.Unmarshal(s[1], &step[1]), json.Unmarshal(s[2], &step[2].v)); err != nil {
			return err
		}
		c.steps = append(c.steps, step)
	}
	return nil
}

type (
	namedStr   string
	namedInt   int64
	namedFloat float64
	namedBool  bool
)

// respell is v as another Go value for the same Python one.
func respell(v any, how int) any {
	switch v := v.(type) {
	case bool:
		return [...]any{v, namedBool(v), &v}[how%3]
	case string:
		return [...]any{v, namedStr(v), &v}[how%3]
	case float64:
		return [...]any{v, namedFloat(v), &v}[how%3]
	case int:
		return [...]any{v, namedInt(v), big.NewInt(int64(v)), int64(v), json.Number(strconv.Itoa(v)), &v}[how%6]
	case Tuple:
		out := Tuple{}
		for i, item := range v {
			out = append(out, respell(item, how+i))
		}
		return [...]any{out, &out}[how%2]
	}
	return v
}

func TestDictKeysMatchPython(t *testing.T) {
	cases := table[[]dictCase](t, "dict")
	atLeast(t, "dict", cases, 1500)
	replaced, refused := 0, 0
	for i, c := range cases {
		for spelling := range 7 {
			var d Dict
			for j, step := range c.steps {
				key, before := step[1].v, len(d)
				if spelling > 0 {
					key = respell(key, spelling+j)
				}
				var got any
				panicked := func() (p any) {
					defer func() { p = recover() }()
					if step[0].v == "set" || step[0].v == "refused" && j%2 == 0 {
						d.Set(key, step[2].v)
						got = step[2].v
					} else if v, ok := d.Get(key); ok {
						got = v
					} else {
						got = -1.0
					}
					return nil
				}()
				if (panicked != nil) != (step[0].v == "refused") {
					t.Errorf("dict %d, step %d %v %s: panicked with %v", i, j, step[0].v, PyRepr(key), panicked)
				} else if panicked != nil {
					refused++
				} else if got != step[2].v {
					t.Errorf("dict %d, step %d %v %s = %v, Python %v", i, j, step[0].v, PyRepr(key), got, step[2].v)
				} else if step[0].v == "set" && len(d) == before {
					replaced++
				}
			}
			for k := range d {
				d[k].Value = int(d[k].Value.(float64)) // the table's numbers are the steps', ints in Python
			}
			if got := PyRepr(d); got != c.repr {
				t.Errorf("dict %d, spelling %d:\n got %s\nwant %s", i, spelling, got, c.repr)
			}
		}
	}
	if replaced < 1000 || refused < 100 {
		t.Errorf("only %d keys met an equal one and %d were refused", replaced, refused)
	}
}

// A stray byte and the surrogate Python reads it as are one key; two stray bytes are
// two.
func TestDictKeysThatAreNotUTF8(t *testing.T) {
	var d Dict
	d.Set("\xff", 1)
	d.Set("\xed\xb3\xbf", 2) // U+DCFF
	d.Set("\xfe", 3)
	if got, want := PyRepr(d), `{'\udcff': 2, '\udcfe': 3}`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
