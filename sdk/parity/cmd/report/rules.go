package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/voqalize/voqalize/sdk/parity/internal/pyjson"
	"github.com/voqalize/voqalize/sdk/parity/internal/stagecases"
)

// A rule is one difference that touches many cases, so accepting it case by
// case would pin half a layer. An overlay turns it on by name, with a reason;
// a language that does not is held to Python exactly (CONTRACT.md, "Rules").
const (
	// RuleJSONText: the JSON text inside an envelope may be spelled in the
	// language's own way. Every byte around it is still compared.
	RuleJSONText = "json_text_by_value"
	// RuleSpokenText: Stage log lines that hold what was said, a move's
	// arguments or a value from the page are logged at DEBUG, not INFO.
	RuleSpokenText = "spoken_text_at_debug"
)

var ruleIDs = []string{RuleJSONText, RuleSpokenText}

// ClassRunner: a runner wrote that it was in trouble.
const ClassRunner = "runner trouble"

// runnerMark starts a log entry a runner writes about itself: an exception or
// a rejection nobody caught, a case it could not run.
const runnerMark = "[runner] "

// runnerTrouble returns the first such entry of a result, or "". A result
// that holds one never matches and is never accepted, whatever is pinned.
func runnerTrouble(result any) string {
	b, err := json.Marshal(result)
	if err != nil {
		return ""
	}
	v, err := pyjson.Parse(b)
	if err != nil {
		return ""
	}
	return findMark(v)
}

func findMark(v any) string {
	switch v := v.(type) {
	case string:
		if strings.HasPrefix(v, runnerMark) {
			return v
		}
	case []any:
		for _, it := range v {
			if s := findMark(it); s != "" {
				return s
			}
		}
	case pyjson.Object:
		for _, m := range v {
			if s := findMark(m.Value); s != "" {
				return s
			}
		}
	}
	return ""
}

// ─── json_text_by_value ──────────────────────────────────────────────────────

// jsonFields are the envelope's fields that hold JSON text, by body: the
// field numbers of frames.proto's SessionStart.init and RTVIFrame.data.
var jsonFields = map[uint64]uint64{1: 3, 11: 2}

// sameButJSONText says whether two envelopes differ only in how the JSON text
// inside them is spelled. It puts want's text into got and asks for want's
// bytes, so a difference anywhere else, lengths included, is still one.
func sameButJSONText(got, want []byte) bool {
	g, okG := splitEnvelope(got)
	w, okW := splitEnvelope(want)
	if !okG || !okW || !bytes.Equal(g.join(g.text), got) || !bytes.Equal(g.join(w.text), want) {
		return false
	}
	gv, errG := pyjson.Parse(g.text)
	wv, errW := pyjson.Parse(w.text)
	return errG == nil && errW == nil && sameJSON(gv, wv)
}

// split is an envelope cut around its JSON text.
type split struct {
	bodyTag, before, text, after, tail []byte
}

func (s split) join(text []byte) []byte {
	body := binary.AppendUvarint(slices.Clone(s.before), uint64(len(text)))
	body = append(append(body, text...), s.after...)
	out := binary.AppendUvarint(slices.Clone(s.bodyTag), uint64(len(body)))
	return append(append(out, body...), s.tail...)
}

// splitEnvelope finds the one JSON text of an envelope whose first field is a
// body that holds one.
func splitEnvelope(b []byte) (split, bool) {
	body, n, tag, ok := protoField(b)
	jsonField, has := jsonFields[tag>>3]
	if !ok || !has || tag&7 != 2 {
		return split{}, false
	}
	s := split{bodyTag: b[:uvarintLen(b)], tail: b[n:]}
	found := false
	for at := 0; at < len(body); {
		value, n, tag, ok := protoField(body[at:])
		if !ok {
			return split{}, false
		}
		if tag == jsonField<<3|2 {
			if found {
				return split{}, false
			}
			found = true
			s.before = body[:at+uvarintLen(body[at:])]
			s.text = value
			s.after = body[at+n:]
		}
		at += n
	}
	return s, found
}

// protoField reads the field at the start of b: its value (of a
// length-delimited one), its whole length and its tag.
func protoField(b []byte) (value []byte, n int, tag uint64, ok bool) {
	tag, n = binary.Uvarint(b)
	if n <= 0 {
		return nil, 0, 0, false
	}
	switch tag & 7 {
	case 0:
		m := uvarintLen(b[n:])
		return nil, n + m, tag, m > 0
	case 1:
		return nil, n + 8, tag, len(b) >= n+8
	case 5:
		return nil, n + 4, tag, len(b) >= n+4
	case 2:
		size, m := binary.Uvarint(b[n:])
		if m <= 0 || size > uint64(len(b)-n-m) {
			return nil, 0, 0, false
		}
		start := n + m
		end := start + int(size)
		return b[start:end], end, tag, true
	}
	return nil, 0, 0, false
}

func uvarintLen(b []byte) int {
	_, n := binary.Uvarint(b)
	return max(n, 0)
}

// sameJSON compares two JSON values. Numbers are equal by their exact value,
// so 1.0 is 1 and a rounded number is not the number. An object's keys keep
// their order, except whole numbers: a JavaScript object always lists those
// first.
func sameJSON(a, b any) bool {
	switch a := a.(type) {
	case pyjson.Number:
		b, ok := b.(pyjson.Number)
		return ok && (a == b || sameNumber(string(a), string(b)))
	case []any:
		b, ok := b.([]any)
		return ok && slices.EqualFunc(a, b, sameJSON)
	case pyjson.Object:
		b, ok := b.(pyjson.Object)
		if !ok || len(a) != len(b) || !slices.Equal(namedKeys(a), namedKeys(b)) {
			return false
		}
		values := map[string]any{}
		for _, m := range b {
			values[m.Key] = m.Value
		}
		for _, m := range a {
			v, there := values[m.Key]
			if !there || !sameJSON(m.Value, v) {
				return false
			}
		}
		return true
	}
	return a == b // null, a bool or a string
}

// tooLong is an exponent no float has: not worth working out.
var tooLong = regexp.MustCompile(`[eE][+-]?\d{4,}$`)

func sameNumber(a, b string) bool {
	if tooLong.MatchString(a) || tooLong.MatchString(b) {
		return false
	}
	x, okA := new(big.Rat).SetString(a)
	y, okB := new(big.Rat).SetString(b)
	return okA && okB && x.Cmp(y) == 0
}

var wholeKey = regexp.MustCompile(`^(0|[1-9]\d*)$`)

func namedKeys(o pyjson.Object) []string {
	var keys []string
	for _, m := range o {
		if !wholeKey.MatchString(m.Key) {
			keys = append(keys, m.Key)
		}
	}
	return keys
}

// ─── spoken_text_at_debug ────────────────────────────────────────────────────

// spokenLines are the Stage's INFO lines that hold what was said, a move's
// arguments or a value from the page, each by its fixed words.
var spokenLines = []*regexp.Regexp{
	regexp.MustCompile(`(?s)^INFO stage: \S+ cue \{.* as \S+ .* before \d+( \(backstop\))? in `),
	regexp.MustCompile(`(?s)^INFO stage: \S+ move \S+ \{.*\} \([^()]*\)$`),
	regexp.MustCompile(`(?s)^INFO stage: \S+ \S+ landing line ['"]`),
	regexp.MustCompile(`(?s)^INFO stage: \S+ \S+ -> \w+( \(late\))?: `), // the page's own words
	regexp.MustCompile(`(?s)^INFO stage: unkept \S+: the turn said `),
	regexp.MustCompile(`(?s)^INFO stage: \S+ by the visitor; the agent may speak: `),
	regexp.MustCompile(`(?s)^INFO stage: dropped \{.*\} \(\w+\)( \(backstop\))? in `),
	regexp.MustCompile(`(?s)^INFO stage: ['"].* is not a move of this brain; dropped$`),
	regexp.MustCompile(`(?s)^INFO stage: backstop sentence \d+: `),
	regexp.MustCompile(`(?s)^INFO stage: hello from .* at `),
}

func holdsSpokenText(line string) bool {
	return slices.ContainsFunc(spokenLines, func(re *regexp.Regexp) bool { return re.MatchString(line) })
}

// spokenAtDebug is the case with those lines expected at DEBUG. At INFO they
// are then a difference, and so is any other line that changed its level.
func spokenAtDebug(c stagecases.Case) stagecases.Case {
	c.Steps = slices.Clone(c.Steps)
	for i := range c.Steps {
		log := slices.Clone(c.Steps[i].Expect.Log)
		for j, line := range log {
			if holdsSpokenText(line) {
				log[j] = "DEBUG" + strings.TrimPrefix(line, "INFO")
			}
		}
		c.Steps[i].Expect.Log = log
	}
	return c
}

// ─── Wire pins ───────────────────────────────────────────────────────────────

// loadWirePins reads pins/wire/<case>.json: each the case's entry of
// wire.json, as it was when its difference was accepted.
func loadWirePins(dir string) (map[string]WireResult, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	pins := map[string]WireResult{}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		var res WireResult
		if err := json.Unmarshal(b, &res); err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		if len(res.Schema) > 0 {
			return nil, fmt.Errorf("%s: %s", p, strings.Join(res.Schema, "; "))
		}
		if want := strings.TrimSuffix(filepath.Base(p), ".json"); res.Name != want {
			return nil, fmt.Errorf("%s: name %q is not the file name", p, res.Name)
		}
		pins[res.Name] = res
	}
	return pins, nil
}

// comparePin holds one part of a result to its pin: the same bytes, the same
// value, or a failure where the pin has one.
func comparePin(part string, got, pin *goldenGot) string {
	var out []string
	if part == PartEncode {
		if !bytes.Equal(got.hex, pin.hex) {
			out = append(out, fmt.Sprintf("hex: got %s, pinned %s", hex.EncodeToString(got.hex), hex.EncodeToString(pin.hex)))
		}
		return strings.Join(out, "; ")
	}
	for _, m := range []struct {
		mode            string
		gotErr, pinErr  *string
		gotVal, pinnedV any
	}{
		{"strict", got.err, pin.err, got.decoded, pin.decoded},
		{"lenient", got.lenientErr, pin.lenientErr, got.lenientVal, pin.lenientVal},
	} {
		if (m.gotErr != nil) != (m.pinErr != nil) {
			out = append(out, m.mode+": one of the result and its pin failed to decode")
		} else if d := diffJSON(m.gotVal, m.pinnedV); d != "" {
			out = append(out, m.mode+": "+d)
		}
	}
	return strings.Join(out, "; ")
}
