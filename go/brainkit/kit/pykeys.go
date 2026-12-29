package kit

import (
	"math"
	"math/big"
	"unicode/utf8"
)

// mustHash panics on what Python raises TypeError for as a dict key: a list or a
// dict, also inside a tuple.
func mustHash(key any) {
	switch key := plain(key).(type) {
	case []any:
		panic("kit: unhashable type: 'list'")
	case Dict:
		panic("kit: unhashable type: 'dict'")
	case Tuple:
		for _, item := range key {
			mustHash(item)
		}
	}
}

// sameKey is Python's a == b for two values that can be keys.
func sameKey(a, b any) bool {
	a, b = plain(a), plain(b)
	switch a := a.(type) {
	case nil:
		return b == nil
	case string:
		b, ok := b.(string)
		return ok && sameStr(a, b)
	case Tuple:
		b, ok := b.(Tuple)
		if !ok || len(a) != len(b) {
			return false
		}
		for i := range a {
			if !sameKey(a[i], b[i]) {
				return false
			}
		}
		return true
	}
	x, xInt := number(a)
	y, yInt := number(b)
	switch {
	case xInt != nil && yInt != nil:
		return xInt.Cmp(yInt) == 0
	case xInt == nil && yInt == nil:
		return x == y // NaN, which what is not a number reads as, equals nothing
	}
	return false
}

// number is a bool, an int or a float as a number: an int when its value is whole,
// else a float. What is not a number is NaN.
func number(v any) (float64, *big.Int) {
	switch v := v.(type) {
	case bool:
		if v {
			return 0, big.NewInt(1)
		}
		return 0, new(big.Int)
	case *big.Int:
		return 0, v
	case float64:
		if v == math.Trunc(v) && !math.IsInf(v, 0) {
			whole, _ := big.NewFloat(v).Int(nil) // exact
			return 0, whole
		}
		return v, nil
	}
	return math.NaN(), nil
}

// sameStr compares two strings as Python holds them. Only a lone surrogate has two
// forms here (see decodeRune), and repr writes both alike.
func sameStr(a, b string) bool {
	return a == b || !utf8.ValidString(a) && !utf8.ValidString(b) && PyRepr(a) == PyRepr(b)
}
