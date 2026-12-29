package kit

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Dict is a Python dict: keys and values in the order they were put in, which a Go
// map does not keep.
//
//	kit.PyRepr(kit.Dict{{"status", "shown"}, {"count", 3}}) // {'status': 'shown', 'count': 3}
//
// Give each key once in a literal. [Dict.Get] and [Dict.Set] find a key as Python
// does, by what it is in Python and not by its Go type: 1, int64(1), 1.0 and true are
// one key, and so are a string and a named string type. Like Python, they refuse a
// list or a dict as a key: they panic. A NaN is found by no key.
type Dict []struct{ Key, Value any }

// Get returns the value of key, and whether the dict has it.
func (d Dict) Get(key any) (any, bool) {
	if i := d.find(key); i >= 0 {
		return d[i].Value, true
	}
	return nil, false
}

// Set gives key a value: a new key goes last, one already there keeps its place and
// its first spelling, as Python's d[key] = value does.
func (d *Dict) Set(key, value any) {
	if i := d.find(key); i >= 0 {
		(*d)[i].Value = value
		return
	}
	*d = append(*d, struct{ Key, Value any }{key, value})
}

func (d Dict) find(key any) int {
	mustHash(key)
	for i, item := range d {
		if sameKey(item.Key, key) {
			return i
		}
	}
	return -1
}

// Tuple is a Python tuple. Any other slice is a list.
type Tuple []any

// PyRepr is Python's repr(v), which for a dict is also its str(v): what the demos'
// tools return to the model.
//
// nil and a nil pointer are None; bools, integers of any size (*big.Int too),
// floats and strings are themselves, whatever their named type; [Dict] is a dict,
// [Tuple] a tuple, any other slice or array a list (a nil slice an empty one); a
// pointer is what it points to; a json.Number is an int or a float by how it is
// written. A Go int is an int and a float64 a float: 3.0 is written 3.0, so do not
// pass a whole number decoded from JSON as a float64.
//
// It panics on anything else, which has no Python value to match: a map above all,
// because Python keeps the order of its keys. Use Dict.
func PyRepr(v any) string {
	var b strings.Builder
	writeRepr(&b, v)
	return b.String()
}

// PyStr is Python's str(v), and so what an f-string writes for {v}: a string as it
// is, everything else as [PyRepr].
func PyStr(v any) string {
	if v := plain(v); v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return PyRepr(v)
}

// plain follows pointers and drops a value's named type: it is one of nil, bool,
// string, *big.Int, float64, Dict, Tuple or []any.
func plain(v any) any {
	switch v := v.(type) {
	case nil, bool, string, float64, Dict, Tuple, []any:
		return v
	case int:
		return big.NewInt(int64(v))
	case *big.Int:
		if v == nil {
			return nil
		}
		return v
	case json.Number:
		return jsonNumber(v)
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer:
		if rv.IsNil() {
			return nil
		}
		return plain(rv.Elem().Interface())
	case reflect.Bool:
		return rv.Bool()
	case reflect.String:
		return rv.String()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return big.NewInt(rv.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return new(big.Int).SetUint64(rv.Uint())
	case reflect.Float32, reflect.Float64:
		return rv.Float()
	case reflect.Slice, reflect.Array:
		if rv.Type().Elem().Kind() == reflect.Uint8 {
			break // bytes, or a list of ints: ask for the one that is meant
		}
		list := make([]any, rv.Len())
		for i := range list {
			list[i] = rv.Index(i).Interface()
		}
		return list
	case reflect.Map:
		panic(fmt.Sprintf("kit: %T has no key order, which Python keeps: use kit.Dict", v))
	}
	panic(fmt.Sprintf("kit: %T has no Python value", v))
}

// jsonNumber is what Python's json.loads makes of n.
func jsonNumber(n json.Number) any {
	if !strings.ContainsAny(string(n), ".eE") {
		if i, ok := new(big.Int).SetString(string(n), 10); ok {
			return i
		}
	} else if f, err := n.Float64(); err == nil || math.IsInf(f, 0) {
		return f // out of range is inf, in Python too
	}
	panic(fmt.Sprintf("kit: json.Number %q is not a number", string(n)))
}

func writeRepr(b *strings.Builder, v any) {
	switch v := plain(v).(type) {
	case nil:
		b.WriteString("None")
	case bool:
		if v {
			b.WriteString("True")
		} else {
			b.WriteString("False")
		}
	case *big.Int:
		b.WriteString(v.String())
	case float64:
		b.WriteString(floatRepr(v))
	case string:
		writeStrRepr(b, v)
	case Dict:
		b.WriteByte('{')
		for i, item := range v {
			if i > 0 {
				b.WriteString(", ")
			}
			writeRepr(b, item.Key)
			b.WriteString(": ")
			writeRepr(b, item.Value)
		}
		b.WriteByte('}')
	case Tuple:
		b.WriteByte('(')
		writeItems(b, v)
		if len(v) == 1 {
			b.WriteByte(',')
		}
		b.WriteByte(')')
	case []any:
		b.WriteByte('[')
		writeItems(b, v)
		b.WriteByte(']')
	}
}

func writeItems(b *strings.Builder, items []any) {
	for i, item := range items {
		if i > 0 {
			b.WriteString(", ")
		}
		writeRepr(b, item)
	}
}

// floatRepr is repr of a float: the shortest digits that read back as f, with an
// exponent below 1e-4 and from 1e16 on.
func floatRepr(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	}
	exp := strconv.FormatFloat(f, 'e', -1, 64)
	if n, _ := strconv.Atoi(exp[strings.IndexByte(exp, 'e')+1:]); n < -4 || n >= 16 {
		return exp
	}
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// writeStrRepr is repr of a str: single quotes, unless the text holds a single
// quote and no double one.
func writeStrRepr(b *strings.Builder, s string) {
	quote := '\''
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		quote = '"'
	}
	b.WriteRune(quote)
	for len(s) > 0 {
		r, size := decodeRune(s)
		s = s[size:]
		switch {
		case r == quote || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case isPrintable(r):
			b.WriteRune(r)
		case r <= 0xff:
			fmt.Fprintf(b, `\x%02x`, r)
		case r <= 0xffff:
			fmt.Fprintf(b, `\u%04x`, r)
		default:
			fmt.Fprintf(b, `\U%08x`, r)
		}
	}
	b.WriteRune(quote)
}

// decodeRune is utf8.DecodeRuneInString for a string that may hold what a Python
// str can and UTF-8 cannot: a lone surrogate, in the three bytes it would take
// (as the SDK keeps one it received). Any other stray byte reads as the surrogate
// Python's surrogateescape gives it.
func decodeRune(s string) (rune, int) {
	r, size := utf8.DecodeRuneInString(s)
	if r != utf8.RuneError || size != 1 {
		return r, size
	}
	if len(s) >= 3 && s[0] == 0xed && s[1]&0xe0 == 0xa0 && s[2]&0xc0 == 0x80 {
		return 0xd000 | rune(s[1]&0x3f)<<6 | rune(s[2]&0x3f), 3
	}
	return 0xdc00 | rune(s[0]), 1
}

// truthy is Python's bool(v).
func truthy(v any) bool {
	switch v := plain(v).(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case *big.Int:
		return v.Sign() != 0
	case float64:
		return v != 0
	case Dict:
		return len(v) > 0
	case Tuple:
		return len(v) > 0
	case []any:
		return len(v) > 0
	}
	return true
}
