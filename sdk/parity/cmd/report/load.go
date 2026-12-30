package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"

	"gopkg.in/yaml.v3"

	"github.com/voqalize/voqalize/sdk/parity/internal/calltrace"
	"github.com/voqalize/voqalize/sdk/parity/internal/cases"
	"github.com/voqalize/voqalize/sdk/parity/internal/contract"
	"github.com/voqalize/voqalize/sdk/parity/internal/stagecases"
	"github.com/voqalize/voqalize/sdk/parity/internal/strictjson"
)

// Surface is python.json or a language's own (see CONTRACT.md, "Surface JSON").
type Surface struct {
	Language string        `json:"language"`
	Source   string        `json:"source"`
	Items    []SurfaceItem `json:"items"`
}

// SurfaceItem is one public name of an SDK.
type SurfaceItem struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Parent    *string  `json:"parent"`
	Signature string   `json:"signature"`
	Value     *string  `json:"value,omitempty"`
	Aliases   []string `json:"aliases,omitempty"`
	// Stub: the name is there but its body only says "not implemented"
	// (never on a Python item).
	Stub bool `json:"stub,omitempty"`
}

// SurfaceMap is a language's interface map (its parity/surface.yaml). In the
// file the target key is the language's id and Only is <id>_only.
type SurfaceMap struct {
	Python string
	Items  map[string]Entry
	Only   map[string]OnlyEntry
}

// Entry is one item of the map: how a Python name maps to the language.
type Entry struct {
	Status string
	Phase  *int
	Target string // yaml: the language's id
	Reason string
	KindOK string // why a kind mismatch is right
	// ValueOK is why the value of a same constant cannot be compared.
	ValueOK string
}

// OnlyEntry is a name with no Python counterpart. With a Phase it is not
// finished: missing, a stub, or holding one.
type OnlyEntry struct {
	Reason string
	Phase  *int
}

// Golden is golden/frames.json.
type Golden struct {
	Source string       `json:"source"`
	Cases  []GoldenCase `json:"cases"`
}

// GoldenCase is one wire frame encoded by Python's WireSerializer, or, when
// DecodeOnly, bytes Python only decodes (with what it decodes them to).
type GoldenCase struct {
	Name      string          `json:"name"`
	Direction string          `json:"direction"`
	Frame     string          `json:"frame"`
	Fields    json.RawMessage `json:"fields"`
	Hex       string          `json:"hex"`

	// Decoded is, on a round-trip case, what strict deserialize returns for
	// hex, in the expect convention.
	Decoded json.RawMessage `json:"decoded"`

	// Decode-only cases (see CONTRACT.md, "Golden frames").
	DecodeOnly         bool            `json:"decode_only"`
	Expect             json.RawMessage `json:"expect"`
	ExpectError        *string         `json:"expect_error"`
	ExpectLenient      json.RawMessage `json:"expect_lenient"`
	ExpectLenientError *string         `json:"expect_lenient_error"`
}

// WireResults is a language's wire.json.
type WireResults struct {
	Source string       `json:"source"`
	Cases  []WireResult `json:"cases"`

	// Schema lists what is wrong with the file's top-level object (an
	// unknown key, a repeated one). It is a golden schema error, not a
	// load failure, so the report is still written.
	Schema []string `json:"-"`
}

// WireResult is what the language's codec did with one golden case. It holds no
// verdict: the report compares it with frames.json. A nil RawMessage means
// the key is absent; "null" means it is present with value null.
type WireResult struct {
	Name           string          `json:"name"`
	Hex            *string         `json:"hex"`             // its encoding (round-trip cases)
	Decoded        json.RawMessage `json:"decoded"`         // its strict decode; null = none
	Error          *string         `json:"error"`           // its strict decode error
	DecodedLenient json.RawMessage `json:"decoded_lenient"` // null = skipped
	ErrorLenient   *string         `json:"error_lenient"`

	// Schema lists unknown and repeated keys of this case's object: golden
	// schema errors (the case is then not compared), not load failures.
	Schema []string `json:"-"`
}

// wireResultKeys are the keys a wire.json case may have.
var wireResultKeys = map[string]bool{
	"name": true, "hex": true, "decoded": true, "error": true, "decoded_lenient": true, "error_lenient": true,
}

// UnmarshalJSON decodes the file's object, recording unknown and repeated
// keys in Schema instead of failing.
func (r *WireResults) UnmarshalJSON(b []byte) error {
	type fields WireResults
	var f fields
	if err := json.Unmarshal(b, &f); err != nil {
		return err
	}
	keys, err := objectKeys(b)
	if err != nil {
		return err
	}
	f.Schema = keyProblems(keys, map[string]bool{"source": true, "cases": true})
	*r = WireResults(f)
	return nil
}

// UnmarshalJSON decodes one case, recording unknown and repeated keys in
// Schema instead of failing.
func (g *WireResult) UnmarshalJSON(b []byte) error {
	type fields WireResult
	var f fields
	if err := json.Unmarshal(b, &f); err != nil {
		return err
	}
	keys, err := objectKeys(b)
	if err != nil {
		return err
	}
	f.Schema = keyProblems(keys, wireResultKeys)
	*g = WireResult(f)
	return nil
}

// objectKeys returns the keys of the JSON object b, in order, repeats
// included.
func objectKeys(b []byte) ([]string, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	if tok, err := dec.Token(); err != nil {
		return nil, err
	} else if tok != json.Delim('{') {
		return nil, fmt.Errorf("want a JSON object, got %v", tok)
	}
	var keys []string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		keys = append(keys, tok.(string))
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return nil, err
		}
	}
	return keys, nil
}

// keyProblems describes the keys not in allowed, and the repeated ones.
func keyProblems(keys []string, allowed map[string]bool) []string {
	var out []string
	seen := map[string]bool{}
	for _, k := range keys {
		switch {
		case seen[k]:
			out = append(out, fmt.Sprintf("repeated key %q", k))
		case !allowed[k]:
			out = append(out, fmt.Sprintf("unknown key %q", k))
		}
		seen[k] = true
	}
	return out
}

// Inputs are all files the report reads.
type Inputs struct {
	Lang    language
	Overlay *Overlay
	Python  *Surface
	Target  *Surface
	Map     *SurfaceMap
	Golden  *Golden
	// WireResults is wire.json; nil when absent.
	WireResults *WireResults
	// WirePins are the pinned results of accepted differences, by case.
	WirePins map[string]WireResult
	// Cases are cases/*.json (layer 3); nil when not read.
	Cases []cases.Case
	// CasesPython and CasesTarget are the two frames.json; nil when absent.
	CasesPython, CasesTarget *cases.Results
	// CasesPins are the pinned results of accepted differences, by case.
	CasesPins map[string]cases.Result
	// Stage are stage/cases/*.json (layer 4); nil when not read.
	Stage []stagecases.Case
	// StagePython and StageTarget are the two stage.json; nil when absent.
	StagePython, StageTarget *stagecases.Results
	// StagePins are the pinned results of accepted differences, by case.
	StagePins map[string]stagecases.Result
	// Contract are contract/*.json (layer 5); nil when not read.
	Contract []contract.Script
	// ContractPython and ContractTarget are the two contract.json; nil when
	// absent.
	ContractPython, ContractTarget *contract.Results
	// ContractPins are the pinned runs of accepted differences, by
	// "<script>.<engine>".
	ContractPins map[string]contract.Run
	// SchemasFound: schemas.json exists (layer 6 has no format yet).
	SchemasFound bool
	// Calls is calls.json (layer 7); nil when absent.
	Calls *calltrace.Results
}

// Paths names the input files.
type Paths struct {
	Lang string
	// The shared bench: the folder that holds surface/, golden/, cases/,
	// stage/ and contract/.
	Shared string
	// PythonResults is the folder of Python's own results.
	PythonResults string
	// The language's own files.
	Overlay, Pins, Map, Surface string
	// Results is the folder of its results, one <layer>.json each.
	Results string
}

func loadInputs(p Paths) (*Inputs, error) {
	lang, ok := languages[p.Lang]
	if !ok {
		return nil, fmt.Errorf("no language %q (want one of %s)", p.Lang, languageIDs())
	}
	in := Inputs{Lang: lang}
	shared := func(elem ...string) string { return filepath.Join(append([]string{p.Shared}, elem...)...) }
	result := func(layer int) string { return filepath.Join(p.Results, layerKeys[layer]+".json") }
	python := func(layer int) string { return filepath.Join(p.PythonResults, layerKeys[layer]+".json") }
	pins := func(layer int) string { return filepath.Join(p.Pins, layerKeys[layer]) }
	if err := checkFolders(p); err != nil {
		return nil, err
	}
	var err error
	if in.Python, err = loadSurface(shared("surface", "python.json")); err != nil {
		return nil, err
	}
	if in.Overlay, err = loadOverlay(p.Overlay); err != nil {
		return nil, err
	}
	if in.Target, err = loadSurface(p.Surface); err != nil {
		return nil, err
	}
	if in.Map, err = loadSurfaceMap(lang, p.Map); err != nil {
		return nil, err
	}
	if in.Golden, err = loadGolden(shared("golden", "frames.json")); err != nil {
		return nil, err
	}
	if in.WireResults, err = loadWireResults(result(LayerWire)); err != nil {
		return nil, err
	}
	if in.WirePins, err = loadWirePins(pins(LayerWire)); err != nil {
		return nil, err
	}
	if in.Cases, err = cases.Load(shared("cases")); err != nil {
		return nil, err
	}
	if in.CasesPython, err = cases.LoadResults(python(LayerFrames)); err != nil {
		return nil, err
	}
	if in.CasesTarget, err = cases.LoadResults(result(LayerFrames)); err != nil {
		return nil, err
	}
	if in.CasesPins, err = cases.LoadPins(pins(LayerFrames)); err != nil {
		return nil, err
	}
	if in.Stage, err = stagecases.Load(shared("stage", "cases")); err != nil {
		return nil, err
	}
	if in.StagePython, err = stagecases.LoadResults(python(LayerStage)); err != nil {
		return nil, err
	}
	if in.StageTarget, err = stagecases.LoadResults(result(LayerStage)); err != nil {
		return nil, err
	}
	if in.StagePins, err = stagecases.LoadPins(pins(LayerStage)); err != nil {
		return nil, err
	}
	if in.Contract, err = contract.Load(shared("contract")); err != nil {
		return nil, err
	}
	if in.ContractPython, err = contract.LoadResults(python(LayerContract)); err != nil {
		return nil, err
	}
	if in.ContractTarget, err = contract.LoadResults(result(LayerContract)); err != nil {
		return nil, err
	}
	if in.ContractPins, err = contract.LoadPins(pins(LayerContract)); err != nil {
		return nil, err
	}
	if _, err := os.Stat(result(LayerSchemas)); err == nil {
		in.SchemasFound = true
	}
	in.Calls, err = calltrace.LoadResults(result(LayerCalls))
	if errors.Is(err, fs.ErrNotExist) {
		in.Calls, err = nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &in, nil
}

// pinnedLayers are the layers whose accepted differences are pinned.
var pinnedLayers = []int{LayerWire, LayerFrames, LayerStage, LayerContract}

// checkFolders makes sure that every file in the pins and results folders is
// one the judge reads: a misspelt name would otherwise pass unread.
func checkFolders(p Paths) error {
	var pins []string
	for _, l := range pinnedLayers {
		pins = append(pins, layerKeys[l])
	}
	python := []string{"frames.json", "stage.json", "contract.json"}
	return errors.Join(strictjson.Only(p.Pins, pins...), strictjson.Only(p.Results, sortedKeys(layerFiles())...), strictjson.Only(p.PythonResults, python...))
}

// layerFiles are the names a results folder may hold.
func layerFiles() map[string]bool {
	files := map[string]bool{}
	for _, k := range layerKeys {
		files[k+".json"] = true
	}
	return files
}

func decodeJSONFile(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := strictjson.Text(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func loadSurface(path string) (*Surface, error) {
	var s Surface
	if err := decodeJSONFile(path, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func loadGolden(path string) (*Golden, error) {
	var g Golden
	if err := decodeJSONFile(path, &g); err != nil {
		return nil, err
	}
	return &g, nil
}

func loadWireResults(path string) (*WireResults, error) {
	var r WireResults
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Its unknown and repeated keys are errors in the report (Schema), so they
	// do not stop it from being read; anything after the document does.
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &r, nil
}

func loadSurfaceMap(lang language, path string) (*SurfaceMap, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseSurfaceMap(lang, path, b)
}

// parseSurfaceMap decodes a language's surface.yaml strictly (decodeYAML).
// Its struct types are Entry's and SurfaceMap's with the language's own
// keys, so a key of another language is an unknown one.
func parseSurfaceMap(lang language, name string, b []byte) (*SurfaceMap, error) {
	tagged := func(t reflect.Type, keys ...string) reflect.Type {
		fields := make([]reflect.StructField, t.NumField())
		for i := range fields {
			fields[i] = t.Field(i)
			fields[i].Tag = reflect.StructTag(fmt.Sprintf("yaml:%q", keys[i]))
		}
		return reflect.StructOf(fields)
	}
	entry := tagged(reflect.TypeFor[Entry](), "status", "phase", lang.ID, "reason", "kind_ok", "value_ok")
	only := tagged(reflect.TypeFor[OnlyEntry](), "reason", "phase")
	file := reflect.New(reflect.StructOf([]reflect.StructField{
		{Name: "Python", Type: reflect.TypeFor[string](), Tag: `yaml:"python"`},
		{Name: "Items", Type: reflect.MapOf(reflect.TypeFor[string](), entry), Tag: `yaml:"items"`},
		{Name: "Only", Type: reflect.MapOf(reflect.TypeFor[string](), only), Tag: reflect.StructTag(fmt.Sprintf("yaml:%q", lang.Only()))},
	}))
	if err := decodeYAML(name, b, file.Interface()); err != nil {
		return nil, err
	}
	m := &SurfaceMap{Python: file.Elem().Field(0).String(), Items: map[string]Entry{}, Only: map[string]OnlyEntry{}}
	for it := file.Elem().Field(1).MapRange(); it.Next(); {
		m.Items[it.Key().String()] = it.Value().Convert(reflect.TypeFor[Entry]()).Interface().(Entry)
	}
	for it := file.Elem().Field(2).MapRange(); it.Next(); {
		m.Only[it.Key().String()] = it.Value().Convert(reflect.TypeFor[OnlyEntry]()).Interface().(OnlyEntry)
	}
	return m, nil
}

// decodeYAML decodes one YAML document strictly: unknown keys, duplicate
// keys and more than one document are errors.
func decodeYAML(name string, b []byte, v any) error {
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil {
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("%s: empty file", name)
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	var more yaml.Node
	if err := dec.Decode(&more); !errors.Is(err, io.EOF) {
		if err != nil {
			return fmt.Errorf("%s: after the first YAML document: %w", name, err)
		}
		return fmt.Errorf("%s: more than one YAML document (line %d); the file must be exactly one", name, more.Line)
	}
	return nil
}
