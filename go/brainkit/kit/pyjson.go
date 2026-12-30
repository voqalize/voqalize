package kit

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// ParseJSON reads JSON as Python's json.loads does, for a brain that writes some of
// it into a prompt or a tool's result, or keeps it as its picture of the page:
// session.Init() above all. Package json would lose the order of the keys, and
// whether a number is an int.
//
// An object is a *[Dict], so that what one part of a brain sets in it every other part
// sees, as in Python. An array is a []any, a number a json.Number, and the rest is
// what package json makes of it. [PyRepr] and [PyStr] take all of them.
//
// It refuses NaN and Infinity, which Python takes and no page can send, and reads half
// of a surrogate pair as U+FFFD, where Python keeps it.
func ParseJSON(data []byte) (any, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	v, err := parseValue(d)
	if err != nil {
		return nil, err
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("kit: more than one JSON value")
	}
	return v, nil
}

func parseValue(d *json.Decoder) (any, error) {
	token, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch token {
	case json.Delim('{'):
		dict := &Dict{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return nil, err
			}
			value, err := parseValue(d)
			if err != nil {
				return nil, err
			}
			dict.Set(key, value)
		}
		_, err := d.Token()
		return dict, err
	case json.Delim('['):
		list := []any{}
		for d.More() {
			value, err := parseValue(d)
			if err != nil {
				return nil, err
			}
			list = append(list, value)
		}
		_, err := d.Token()
		return list, err
	}
	return token, nil
}

// Truthy is Python's bool(v), of the values [PyRepr] takes: false for nil, false, zero
// and whatever is empty. Python's a or b is a when Truthy(a), else b.
func Truthy(v any) bool { return truthy(v) }

// Strip is Python's s.strip(). strings.TrimSpace leaves U+001C to U+001F.
func Strip(s string) string { return strings.TrimFunc(s, isSpace) }
