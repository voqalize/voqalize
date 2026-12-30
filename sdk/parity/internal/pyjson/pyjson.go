// Package pyjson reads and writes the JSON of Stage results as Python does
// where encoding/json would lose something: a lone surrogate (an \udXXX
// escape that pairs with nothing) is a character a Python str can hold and a
// Go string cannot, so encoding/json reads it, and U+FFFD, both as U+FFFD
// and two different results would compare equal.
//
// Values are an ordered tree: nil, bool, Number, string, []any and Object.
// Strings are UTF-8, except that a lone surrogate is stored as its three-byte
// generalized UTF-8 form (WTF-8: 0xED 0xA0-0xBF 0x80-0xBF), which no valid
// UTF-8 text contains; Dump writes it back as its \udXXX escape.
package pyjson

import (
	"errors"
	"fmt"
	"unicode/utf8"
)

// MaxDepth is how deeply arrays and objects may nest.
const MaxDepth = 9993

// Number is a JSON number as written (or NaN, Infinity, -Infinity, which
// json.loads takes).
type Number string

// Member is one key of an Object, with its value.
type Member struct {
	Key   string
	Value any
}

// Object is a JSON object: its members in order, each key once.
type Object []Member

// Parse reads text as Python's json.loads does and returns the value tree.
// Text json.loads refuses is an error.
func Parse(text []byte) (any, error) {
	if !utf8.Valid(text) {
		return nil, errors.New("pyjson: text is not valid UTF-8")
	}
	if len(text) >= 3 && text[0] == 0xEF && text[1] == 0xBB && text[2] == 0xBF {
		// json.loads's own text, at char 0.
		return nil, errors.New("pyjson: Unexpected UTF-8 BOM (decode using utf-8-sig): char 0")
	}
	p := &parser{s: text}
	p.skipSpace()
	v, err := p.value()
	if err != nil {
		return nil, err
	}
	p.skipSpace()
	if p.i != len(p.s) {
		return nil, p.errorf("Extra data")
	}
	return v, nil
}

// ─── Reading ─────────────────────────────────────────────────────────────────

type parser struct {
	s     []byte
	i     int
	depth int
}

func (p *parser) errorf(msg string) error {
	return fmt.Errorf("pyjson: %s: char %d", msg, p.i)
}

func (p *parser) skipSpace() {
	for p.i < len(p.s) {
		switch p.s[p.i] {
		case ' ', '\t', '\n', '\r':
			p.i++
		default:
			return
		}
	}
}

func (p *parser) hasPrefix(lit string) bool {
	return len(p.s)-p.i >= len(lit) && string(p.s[p.i:p.i+len(lit)]) == lit
}

func (p *parser) value() (any, error) {
	if p.i >= len(p.s) {
		return nil, p.errorf("Expecting value")
	}
	switch c := p.s[p.i]; {
	case c == '"':
		p.i++
		return p.str()
	case c == '{':
		return p.object()
	case c == '[':
		return p.array()
	case c == 'n' && p.hasPrefix("null"):
		p.i += 4
		return nil, nil
	case c == 't' && p.hasPrefix("true"):
		p.i += 4
		return true, nil
	case c == 'f' && p.hasPrefix("false"):
		p.i += 5
		return false, nil
	case c == 'N' && p.hasPrefix("NaN"):
		p.i += 3
		return Number("NaN"), nil
	case c == 'I' && p.hasPrefix("Infinity"):
		p.i += 8
		return Number("Infinity"), nil
	case c == '-' && p.hasPrefix("-Infinity"):
		p.i += 9
		return Number("-Infinity"), nil
	}
	start := p.i
	if !p.matchNumber() {
		return nil, p.errorf("Expecting value")
	}
	return Number(p.s[start:p.i]), nil
}

// matchNumber consumes -?(0|[1-9]\d*)(\.\d+)?([eE][-+]?\d+)? as CPython's
// scanner does: a fraction or exponent without digits is left unconsumed.
func (p *parser) matchNumber() bool {
	s, i := p.s, p.i
	digit := func(j int) bool { return j < len(s) && s[j] >= '0' && s[j] <= '9' }
	if i < len(s) && s[i] == '-' {
		i++
	}
	switch {
	case i < len(s) && s[i] == '0':
		i++
	case i < len(s) && s[i] >= '1' && s[i] <= '9':
		for digit(i) {
			i++
		}
	default:
		return false
	}
	if i < len(s) && s[i] == '.' && digit(i+1) {
		i++
		for digit(i) {
			i++
		}
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			j++
		}
		if digit(j) {
			for digit(j) {
				j++
			}
			i = j
		}
	}
	p.i = i
	return true
}

func (p *parser) enter() error {
	p.depth++
	if p.depth > MaxDepth {
		return p.errorf("maximum nesting depth exceeded")
	}
	return nil
}

func (p *parser) object() (any, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer func() { p.depth-- }()
	p.i++ // '{'
	obj := Object{}
	var index map[string]int
	p.skipSpace()
	if p.i < len(p.s) && p.s[p.i] == '}' {
		p.i++
		return obj, nil
	}
	for {
		if p.i >= len(p.s) || p.s[p.i] != '"' {
			return nil, p.errorf("Expecting property name enclosed in double quotes")
		}
		p.i++
		key, err := p.str()
		if err != nil {
			return nil, err
		}
		p.skipSpace()
		if p.i >= len(p.s) || p.s[p.i] != ':' {
			return nil, p.errorf("Expecting ':' delimiter")
		}
		p.i++
		p.skipSpace()
		val, err := p.value()
		if err != nil {
			return nil, err
		}
		if index == nil {
			index = map[string]int{}
		}
		if at, dup := index[key]; dup {
			obj[at].Value = val // Python's dict: first position, last value
		} else {
			index[key] = len(obj)
			obj = append(obj, Member{Key: key, Value: val})
		}
		p.skipSpace()
		if p.i >= len(p.s) {
			return nil, p.errorf("Expecting ',' delimiter")
		}
		switch p.s[p.i] {
		case '}':
			p.i++
			return obj, nil
		case ',':
			p.i++
			p.skipSpace()
		default:
			return nil, p.errorf("Expecting ',' delimiter")
		}
	}
}

func (p *parser) array() (any, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer func() { p.depth-- }()
	p.i++ // '['
	arr := []any{}
	p.skipSpace()
	if p.i < len(p.s) && p.s[p.i] == ']' {
		p.i++
		return arr, nil
	}
	for {
		val, err := p.value()
		if err != nil {
			return nil, err
		}
		arr = append(arr, val)
		p.skipSpace()
		if p.i >= len(p.s) {
			return nil, p.errorf("Expecting ',' delimiter")
		}
		switch p.s[p.i] {
		case ']':
			p.i++
			return arr, nil
		case ',':
			p.i++
			p.skipSpace()
		default:
			return nil, p.errorf("Expecting ',' delimiter")
		}
	}
}

// str reads a string body after its opening quote, as CPython's scanstring
// does with strict=True.
func (p *parser) str() (string, error) {
	var b []byte
	for {
		start := p.i
		for p.i < len(p.s) && p.s[p.i] != '"' && p.s[p.i] != '\\' && p.s[p.i] >= 0x20 {
			p.i++
		}
		b = append(b, p.s[start:p.i]...)
		if p.i >= len(p.s) {
			return "", p.errorf("Unterminated string")
		}
		c := p.s[p.i]
		if c == '"' {
			p.i++
			return string(b), nil
		}
		if c < 0x20 {
			return "", p.errorf("Invalid control character")
		}
		// A backslash.
		p.i++
		if p.i >= len(p.s) {
			return "", p.errorf("Unterminated string")
		}
		esc := p.s[p.i]
		p.i++
		switch esc {
		case '"', '\\', '/':
			b = append(b, esc)
		case 'b':
			b = append(b, '\b')
		case 'f':
			b = append(b, '\f')
		case 'n':
			b = append(b, '\n')
		case 'r':
			b = append(b, '\r')
		case 't':
			b = append(b, '\t')
		case 'u':
			cp, ok := p.hex4(p.i)
			if !ok {
				return "", p.errorf("Invalid \\uXXXX escape")
			}
			p.i += 4
			if cp >= 0xD800 && cp <= 0xDBFF && p.hasPrefix(`\u`) {
				lo, ok := p.hex4(p.i + 2)
				if !ok {
					return "", p.errorf("Invalid \\uXXXX escape")
				}
				if lo >= 0xDC00 && lo <= 0xDFFF {
					cp = 0x10000 + (cp-0xD800)<<10 + (lo - 0xDC00)
					p.i += 6
				}
			}
			b = appendCodePoint(b, cp)
		default:
			p.i--
			return "", p.errorf("Invalid \\escape")
		}
	}
}

func (p *parser) hex4(at int) (rune, bool) {
	if at+4 > len(p.s) {
		return 0, false
	}
	var r rune
	for _, c := range p.s[at : at+4] {
		r <<= 4
		switch {
		case c >= '0' && c <= '9':
			r |= rune(c - '0')
		case c >= 'a' && c <= 'f':
			r |= rune(c-'a') + 10
		case c >= 'A' && c <= 'F':
			r |= rune(c-'A') + 10
		default:
			return 0, false
		}
	}
	return r, true
}

// appendCodePoint appends cp as UTF-8, or a lone surrogate as WTF-8.
func appendCodePoint(b []byte, cp rune) []byte {
	if cp >= 0xD800 && cp <= 0xDFFF {
		return append(b, 0xE0|byte(cp>>12), 0x80|byte(cp>>6)&0x3F, 0x80|byte(cp)&0x3F)
	}
	return utf8.AppendRune(b, cp)
}

// ─── Writing ─────────────────────────────────────────────────────────────────

// Dump writes strings, lists and objects as Python's
// json.dumps(ensure_ascii=False) does; any other value is an error (a Stage
// result holds none).
func Dump(v any) ([]byte, error) { return appendValue(nil, v) }

func appendValue(b []byte, v any) ([]byte, error) {
	var err error
	switch x := v.(type) {
	case string:
		return appendString(b, x)
	case []any:
		b = append(b, '[')
		for i, e := range x {
			if i > 0 {
				b = append(b, ", "...)
			}
			if b, err = appendValue(b, e); err != nil {
				return nil, err
			}
		}
		return append(b, ']'), nil
	case Object:
		b = append(b, '{')
		for i, m := range x {
			if i > 0 {
				b = append(b, ", "...)
			}
			if b, err = appendString(b, m.Key); err != nil {
				return nil, err
			}
			b = append(b, ": "...)
			if b, err = appendValue(b, m.Value); err != nil {
				return nil, err
			}
		}
		return append(b, '}'), nil
	}
	return nil, fmt.Errorf("pyjson: cannot dump a %T", v)
}

// appendString appends s as json.dumps writes a str with
// ensure_ascii=False: only ", \, the short escapes and the other control
// characters below U+0020 (as \u00XX) are escaped; every other code point,
// DEL included, is written as itself. A WTF-8 lone surrogate is written as
// its \udXXX escape (Python would write the surrogate, which no UTF-8 text
// can hold); any other invalid UTF-8 is an error.
func appendString(b []byte, s string) ([]byte, error) {
	b = append(b, '"')
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			i++
			switch c {
			case '"':
				b = append(b, '\\', '"')
			case '\\':
				b = append(b, '\\', '\\')
			case '\n':
				b = append(b, '\\', 'n')
			case '\r':
				b = append(b, '\\', 'r')
			case '\t':
				b = append(b, '\\', 't')
			case '\b':
				b = append(b, '\\', 'b')
			case '\f':
				b = append(b, '\\', 'f')
			default:
				if c < 0x20 {
					b = appendU(b, rune(c))
				} else {
					b = append(b, c)
				}
			}
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			if i+3 <= len(s) && s[i] == 0xED && s[i+1] >= 0xA0 && s[i+1] <= 0xBF && s[i+2] >= 0x80 && s[i+2] <= 0xBF {
				b = appendU(b, 0xD000|rune(s[i+1]&0x3F)<<6|rune(s[i+2]&0x3F))
				i += 3
				continue
			}
			return nil, fmt.Errorf("pyjson: string is not valid UTF-8 at byte %d", i)
		}
		b = append(b, s[i:i+size]...)
		i += size
	}
	return append(b, '"'), nil
}

const hexDigits = "0123456789abcdef"

func appendU(b []byte, r rune) []byte {
	return append(b, '\\', 'u', hexDigits[r>>12&0xF], hexDigits[r>>8&0xF], hexDigits[r>>4&0xF], hexDigits[r&0xF])
}
