package main

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/voqalize/voqalize/sdk/parity/internal/cases"
	"github.com/voqalize/voqalize/sdk/parity/internal/contract"
	"github.com/voqalize/voqalize/sdk/parity/internal/pyjson"
	"github.com/voqalize/voqalize/sdk/parity/internal/stagecases"
)

const ruleReason = "an approved difference of a fixture"

// field writes a length-delimited protobuf field.
func field(number uint64, value string) string {
	b := binary.AppendUvarint(nil, number<<3|2)
	return string(binary.AppendUvarint(b, uint64(len(value)))) + value
}

// start is a SessionStart envelope whose init is text.
func start(text string) string {
	return field(1, field(1, "s1")+"\x10\x07"+field(3, text)+"\x20\x03")
}

func rtvi(text string) string { return field(11, "\x08\x01"+field(2, text)) }

func TestJSONTextByValue(t *testing.T) {
	const python = `{"b": "\u00e9 \ud83d\ude00", "10": 1.0, "a": [null, true, 1e+16], "2": {}}`
	const node = `{"2":{},"10":1,"b":"é 😀","a":[null,true,10000000000000000]}`
	long := strings.Repeat("x", 200)
	for _, tc := range []struct {
		name, got, want string
		same            bool
	}{
		{"spacing, escapes, numbers and whole-number keys", start(node), start(python), true},
		{"in RTVI data", rtvi(node), rtvi(python), true},
		{"a length that takes another byte", start(`["` + long[:120] + `"]`), start(`[ "` + long[:120] + `" ]`), true},
		{"a lone surrogate, escaped alike", start(`"\ud800"`), start(` "\uD800"`), true},

		{"another value", start(strings.Replace(node, "null", "0", 1)), start(python), false},
		{"another string", start(strings.Replace(node, "é", "e", 1)), start(python), false},
		{"a lone surrogate replaced", start(`"�"`), start(`"\ud800"`), false},
		{"a rounded number", start(`{"n":9007199254740992}`), start(`{"n": 9007199254740993}`), false},
		{"a number written as a string", start(`{"n":"1"}`), start(`{"n": 1}`), false},
		{"a key missing", start(`{"a":1}`), start(`{"a": 1, "b": null}`), false},
		{"a whole-number key missing", start(`{"a":1}`), start(`{"a": 1, "7": null}`), false},
		{"named keys in another order", start(`{"b":1,"a":2}`), start(`{"a": 2, "b": 1}`), false},
		{"an array in another order", start(`[1,2]`), start(`[2, 1]`), false},
		{"null for NaN", start(`null`), start(`NaN`), false},
		{"text that is not JSON", start(`{`), start(`{}`), false},
		{"text cut from both", start(`{`), start(`{ `), false},

		{"another turn id", strings.Replace(start(node), "\x10\x07", "\x10\x08", 1), start(python), false},
		{"another session id", strings.Replace(start(node), "s1", "s2", 1), start(python), false},
		{"a field after it changed", strings.Replace(start(node), "\x20\x03", "\x20\x02", 1), start(python), false},
		{"a field left out", field(1, field(1, "s1")+field(3, node)+"\x20\x03"), start(python), false},
		{"fields in another order", field(1, "\x10\x07"+field(1, "s1")+field(3, node)+"\x20\x03"), start(python), false},
		{"a field more at the end", start(node) + "\x78\x01", start(python), false},
		{"another body", rtvi(node), start(python), false},
		{"no text at all", field(1, field(1, "s1")+"\x10\x07\x20\x03"), start(python), false},
		{"the text twice", field(1, field(1, "s1")+"\x10\x07"+field(3, node)+field(3, node)+"\x20\x03"), start(python), false},
		{"cut short", start(node)[:20], start(python), false},
		{"a body with no JSON in it", field(8, field(2, "[1]")), field(8, field(2, "[ 1 ]")), false},
		{"empty", "", start(python), false},
	} {
		if got := sameButJSONText([]byte(tc.got), []byte(tc.want)); got != tc.same {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.same)
		}
	}
	// A length spelled in more bytes than it needs is another encoding.
	text := `{"a":1}`
	padded := field(1, field(1, "s1")+"\x1a"+string([]byte{byte(len(text)) | 0x80, 0})+text)
	if sameButJSONText([]byte(padded), []byte(field(1, field(1, "s1")+field(3, `{"a": 1}`)))) {
		t.Error("a padded length passes")
	}
}

// Every byte of a real case outside its JSON text still counts.
func TestJSONTextHidesNoOtherByte(t *testing.T) {
	g, err := loadGolden(filepath.Join(sharedDir(), "golden", "frames.json"))
	if err != nil {
		t.Fatal(err)
	}
	checked, bodies := 0, map[string]bool{}
	for _, c := range g.Cases {
		b, err := hex.DecodeString(c.Hex)
		if err != nil {
			t.Fatal(err)
		}
		s, ok := splitEnvelope(b)
		if !ok {
			if !c.DecodeOnly && c.Frame == "SessionStartFrame" {
				t.Errorf("%s: its JSON text was not found", c.Name)
			}
			continue
		}
		if !json.Valid(s.text) || c.DecodeOnly {
			continue
		}
		bodies[c.Frame] = true
		at := len(b) - len(s.tail) - len(s.after) - len(s.text)
		for i := range b {
			if i >= at && i < at+len(s.text) {
				continue
			}
			checked++
			changed := slices.Clone(b)
			for x := 1; x < 256; x++ {
				changed[i] = b[i] ^ byte(x)
				if sameButJSONText(changed, b) {
					t.Fatalf("%s: byte %d is 0x%02x for 0x%02x and nobody noticed", c.Name, i, changed[i], b[i])
				}
			}
		}
	}
	if checked < 500 || !bodies["SessionStartFrame"] || !bodies["RTVIFrame"] {
		t.Fatalf("only %d bytes checked, in %v", checked, bodies)
	}
}

// The rule is off unless the overlay turns it on, and on it makes a case the
// same, not exempt.
func TestJSONTextRuleIsASwitch(t *testing.T) {
	in := loadClean(t)
	setCase(in, "session_start", func(c *GoldenCase) { c.Hex = hex.EncodeToString([]byte(start(`{"a": 1}`))) })
	setResult(in, "session_start", func(gr *WireResult) { gr.Hex = ptr(hex.EncodeToString([]byte(start(`{"a":1}`)))) })
	if r := analyze(in); len(r.Problems) != 1 || r.Problems[0].Class != ClassGoldenDiffers {
		t.Fatalf("without the rule: %s", problemsText(r))
	}
	in.Overlay.Rules = map[string]Accepted{RuleJSONText: {ruleReason}}
	r := analyze(in)
	if !r.OK() || r.Verdicts["wire"]["session_start"] != GoldenSame || r.JSONTextCases != 1 {
		t.Fatalf("with the rule: %v, %d cases:\n%s", r.Verdicts["wire"], r.JSONTextCases, problemsText(r))
	}
	var md strings.Builder
	writeMarkdown(&md, r)
	for _, want := range []string{"Rule `json_text_by_value`: " + ruleReason, "1 case differs from Python only in how the JSON text inside it is spelled"} {
		if !strings.Contains(md.String(), want) {
			t.Errorf("report lacks %q:\n%s", want, md.String())
		}
	}
}

func TestSpokenTextRuleIsASwitch(t *testing.T) {
	const spoken, plain = "INFO stage: c1 move core.show {'target': 'x'} (now)", "INFO stage: cart.add queued behind core.page (c1)"
	run := func(rule bool, lines ...string) *Result {
		in := loadClean(t)
		for i := range in.Stage {
			if in.Stage[i].Name == "later" {
				in.Stage[i].Steps[0].Expect.Log = []string{spoken, plain}
			}
		}
		set := func(res *stagecases.Results, log []string) {
			for i := range res.Cases {
				if res.Cases[i].Name == "later" {
					res.Cases[i].Steps[0].Log = log
				}
			}
		}
		set(in.StagePython, []string{spoken, plain})
		set(in.StageTarget, lines)
		if rule {
			in.Overlay.Rules = map[string]Accepted{RuleSpokenText: {ruleReason}}
		}
		return analyze(in)
	}
	debug := func(line string) string { return "DEBUG" + strings.TrimPrefix(line, "INFO") }
	for _, tc := range []struct {
		name string
		rule bool
		log  []string
		same bool
	}{
		{"off, as Python", false, []string{spoken, plain}, true},
		{"off, at DEBUG", false, []string{debug(spoken), plain}, false},
		{"on, at DEBUG", true, []string{debug(spoken), plain}, true},
		{"on, still at INFO", true, []string{spoken, plain}, false},
		{"on, at another level", true, []string{"WARNING" + strings.TrimPrefix(spoken, "INFO"), plain}, false},
		{"on, other words", true, []string{debug(spoken) + "!", plain}, false},
		{"on, a line that holds none at DEBUG too", true, []string{debug(spoken), debug(plain)}, false},
		{"on, the line left out", true, []string{plain}, false},
	} {
		if r := run(tc.rule, tc.log...); r.OK() != tc.same || len(r.Problems) > 1 {
			t.Errorf("%s: same = %v, want %v\n%s", tc.name, r.OK(), tc.same, problemsText(r))
		}
	}
}

// Of the lines Python's Stage logs in the shared cases, the rule takes every
// one that quotes something, and leaves the ones known to quote only names.
func TestSpokenLines(t *testing.T) {
	all, err := stagecases.Load(filepath.Join(sharedDir(), "stage", "cases"))
	if err != nil {
		t.Fatal(err)
	}
	namesOnly := regexp.MustCompile(`^INFO stage: (\S+ \S+ -> \w+( \(late\))?( refused \[.*\])? \[|backstop cue '\w+' is not a move; dropped$)`)
	quotes := regexp.MustCompile(`['"{]`)
	hit := map[int]int{}
	for _, c := range all {
		for _, s := range c.Steps {
			for _, line := range s.Expect.Log {
				taken := holdsSpokenText(line)
				for i, re := range spokenLines {
					if re.MatchString(line) {
						hit[i]++
					}
				}
				if taken && !strings.HasPrefix(line, "INFO ") {
					t.Errorf("%s: takes a line that is not INFO: %q", c.Name, line)
				}
				if !taken && strings.HasPrefix(line, "INFO ") && quotes.MatchString(line) && !namesOnly.MatchString(line) {
					t.Errorf("%s: a line that quotes something is left at INFO: %q", c.Name, line)
				}
				if taken && namesOnly.MatchString(line) {
					t.Errorf("%s: a line of names only is taken: %q", c.Name, line)
				}
			}
		}
	}
	for i, re := range spokenLines {
		if hit[i] == 0 {
			t.Errorf("no shared case logs a line like %s", re)
		}
	}
}

func TestRulesSchema(t *testing.T) {
	in := loadClean(t)
	in.Overlay.Rules = map[string]Accepted{"round_numbers": {ruleReason}, RuleJSONText: {"why"}}
	r := analyze(in)
	if got := classes(r); len(r.Problems) != 2 || !slices.Equal(got[ClassStaleOverlay], []string{"round_numbers"}) || !slices.Equal(got[ClassOverlay], []string{RuleJSONText}) {
		t.Fatalf("problems:\n%s", problemsText(r))
	}
}

// What a runner says about its own trouble never matches, even when the
// difference is accepted and pinned with the same words.
func TestRunnerTrouble(t *testing.T) {
	const entry = "[runner] unhandledRejection: Error: nobody caught me"
	for _, accept := range []bool{false, true} {
		for layer, mutate := range map[string]func(in *Inputs){
			"frames": func(in *Inputs) {
				for i, c := range in.CasesTarget.Cases {
					if c.Name == "configure_later" {
						in.CasesTarget.Cases[i].Steps[0].Log = append(c.Steps[0].Log, entry)
						if accept {
							in.Overlay.Frames[c.Name] = Accepted{ruleReason}
							in.CasesPins = map[string]cases.Result{"overlap": in.CasesPins["overlap"], c.Name: in.CasesTarget.Cases[i]}
						}
					}
				}
			},
			"stage": func(in *Inputs) {
				for i, c := range in.StageTarget.Cases {
					if c.Name == "later" {
						in.StageTarget.Cases[i].Steps[0].Log = append(c.Steps[0].Log, entry)
						if accept {
							in.Overlay.Stage[c.Name] = Accepted{ruleReason}
							in.StagePins = map[string]stagecases.Result{"key_order": in.StagePins["key_order"], c.Name: in.StageTarget.Cases[i]}
						}
					}
				}
			},
			"contract": func(in *Inputs) {
				run := &in.ContractTarget.Runs[0]
				run.Ended = entry
				if accept {
					in.Overlay.Contract[run.Name] = map[string]Accepted{run.Engine: {ruleReason}}
					in.ContractPins = map[string]contract.Run{run.Key(): *run}
				}
			},
		} {
			in := loadClean(t)
			mutate(in)
			r := analyze(in)
			if len(r.Problems) != 1 || r.Problems[0].Class != ClassRunner || !strings.Contains(r.Problems[0].Msg, "nobody caught me") {
				t.Errorf("%s, accepted %v:\n%s", layer, accept, problemsText(r))
			}
		}
	}
}

// Pins of the wire layer are read strictly.
func TestLoadWirePins(t *testing.T) {
	for text, want := range map[string]string{
		`{"name": "a", "hex": "00"}`:               "",
		`{"name": "b", "hex": "00"}`:               "not the file name",
		`{"name": "a", "hex": "00", "verdict": 1}`: `unknown key "verdict"`,
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.json"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		pins, err := loadWirePins(dir)
		if want == "" && (err != nil || len(pins) != 1) || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v, %v", text, pins, err)
		}
	}
}

func TestJSONTextIsExact(t *testing.T) {
	if sameJSON(pyjson.Number("0"), pyjson.Number("-0.0")) {
		t.Error("0 for Python's -0.0 is the same")
	}
	if sameButJSONText([]byte(field(2, field(2, "[1]"))), []byte(field(2, field(2, "[ 1 ]")))) {
		t.Error("the rule covers what the user said")
	}
}
