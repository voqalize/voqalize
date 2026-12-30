// Package strictjson reads the bench's JSON files so that nothing in one can
// go unread. encoding/json alone takes a key in other letters, lets the last
// of two equal keys win, stops at the end of the first document and turns
// text it cannot hold into U+FFFD; each is an error here.
package strictjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Decode reads b, exactly one JSON document, into v. An unknown or repeated
// key is an error at any depth, and a key must be spelled as the field's tag
// is. Numbers keep their text. A type with its own UnmarshalJSON checks its
// keys itself; repeated ones are found here all the same.
func Decode(b []byte, v any) error {
	if !utf8.Valid(b) {
		return errors.New("not valid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := check(dec, reflect.TypeOf(v), ""); err != nil {
		if errors.Is(err, io.EOF) {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("trailing data after the JSON document")
	}
	dec = json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// Text is Decode for a file no Python string with half of a surrogate pair is
// in: such an escape is an error too, since Go would read it as U+FFFD and
// find it equal to one.
func Text(b []byte, v any) error {
	if err := Decode(b, v); err != nil {
		return err
	}
	if at := LoneSurrogate(b); at >= 0 {
		return fmt.Errorf("offset %d: half of a surrogate pair (%s)", at, b[at:at+6])
	}
	return nil
}

// LoneSurrogate finds the first \uXXXX escape in valid JSON that is half of a
// surrogate pair; -1 when there is none.
func LoneSurrogate(b []byte) int {
	unit := func(at int) rune {
		if at+6 > len(b) || b[at] != '\\' || b[at+1] != 'u' {
			return 0
		}
		n, _ := strconv.ParseUint(string(b[at+2:at+6]), 16, 16)
		return rune(n)
	}
	for i := 0; i < len(b); i++ {
		if b[i] != '\\' {
			continue
		}
		u := unit(i)
		switch {
		case !utf16.IsSurrogate(u):
			i++ // the escaped character: it may be a backslash
		case utf16.DecodeRune(u, unit(i+6)) == utf8.RuneError:
			return i
		default:
			i += 11
		}
	}
	return -1
}

var unmarshaler = reflect.TypeFor[json.Unmarshaler]()

// check walks one value, against the type it will be read into (nil: any).
func check(dec *json.Decoder, t reflect.Type, at string) error {
	for t != nil && t.Kind() == reflect.Pointer && !t.Implements(unmarshaler) {
		t = t.Elem()
	}
	if t != nil && (t.Implements(unmarshaler) || reflect.PointerTo(t).Implements(unmarshaler) || t.Kind() == reflect.Interface) {
		t = nil
	}
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	switch tok {
	case json.Delim('{'):
		var fields map[string]reflect.Type
		var each reflect.Type
		if t != nil && t.Kind() == reflect.Struct {
			fields = fieldsOf(t)
		} else if t != nil && t.Kind() == reflect.Map {
			each = t.Elem()
		}
		seen := map[string]bool{}
		for dec.More() {
			tok, err := dec.Token()
			if err != nil {
				return err
			}
			k := tok.(string)
			if seen[k] {
				return fmt.Errorf("repeated key %q%s", k, in(at))
			}
			seen[k] = true
			of := each
			if fields != nil {
				known := false
				if of, known = fields[k]; !known {
					return fmt.Errorf("unknown field %q%s", k, in(at))
				}
			}
			if err := check(dec, of, at+"."+k); err != nil {
				return err
			}
		}
	case json.Delim('['):
		var each reflect.Type
		if t != nil && (t.Kind() == reflect.Slice || t.Kind() == reflect.Array) {
			each = t.Elem()
		}
		for i := 0; dec.More(); i++ {
			if err := check(dec, each, fmt.Sprintf("%s[%d]", at, i)); err != nil {
				return err
			}
		}
	default:
		return nil
	}
	_, err = dec.Token() // the closing bracket
	return err
}

func in(at string) string {
	if at == "" {
		return ""
	}
	return " in " + strings.TrimPrefix(at, ".")
}

// fieldsOf are the keys of a struct type (the bench embeds none).
func fieldsOf(t reflect.Type) map[string]reflect.Type {
	fields := map[string]reflect.Type{}
	for i := range t.NumField() {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if f.IsExported() && name != "-" {
			if name == "" {
				name = f.Name
			}
			fields[name] = f.Type
		}
	}
	return fields
}

// Files lists the .json files of a folder that may hold nothing else, sorted.
// A folder that is not there holds none.
func Files(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			return nil, fmt.Errorf("%s: only .json files belong here", filepath.Join(dir, e.Name()))
		}
		paths = append(paths, filepath.Join(dir, e.Name()))
	}
	return paths, nil
}

// Only reports the first entry of a folder that is not one of names. A folder
// that is not there holds none; git's own marker files may be in any.
func Only(dir string, names ...string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	names = append(names, ".gitkeep", ".gitignore")
	for _, e := range entries {
		if !slices.Contains(names, e.Name()) {
			return fmt.Errorf("%s: nothing reads this (want one of %s)", filepath.Join(dir, e.Name()), strings.Join(names[:len(names)-2], ", "))
		}
	}
	return nil
}
