package strictjson

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type file struct {
	Source string           `json:"source"`
	Items  []item           `json:"items,omitempty"`
	ByName map[string]*item `json:"by_name,omitempty"`
	Any    any              `json:"any,omitempty"`
	Raw    json.RawMessage  `json:"raw,omitempty"`
	Hidden string           `json:"-"`
}

type item struct {
	Name string `json:"name"`
}

func TestDecode(t *testing.T) {
	for name, text := range map[string]string{
		"every key":  `{"source": "a", "items": [{"name": "b"}], "by_name": {"X": {"name": "b"}}, "any": {"X": 1}, "raw": {"X": 1}}`,
		"emoji pair": `{"source": "\ud83d\ude00 \\ud83d"}`,
	} {
		var f file
		if err := Text([]byte(text), &f); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, text := range map[string]string{
		"nothing":                   ``,
		"cut short":                 `{"source": "a"`,
		"a second document":         `{"source": "a"}{"source": "b"}`,
		"a merge conflict's end":    "{\"source\": \"a\"}\n>>>>>>> branch",
		"a repeated key":            `{"source": "a", "source": "b"}`,
		"a repeated key in a list":  `{"items": [{"name": "a", "name": "b"}]}`,
		"a repeated key in any":     `{"any": {"a": 1, "a": 2}}`,
		"a repeated key in raw":     `{"raw": [{"a": 1, "a": 2}]}`,
		"a key in capitals":         `{"SOURCE": "a"}`,
		"a key in capitals, deeper": `{"by_name": {"x": {"Name": "a"}}}`,
		"an unknown key":            `{"sources": "a"}`,
		"a hidden field":            `{"Hidden": "a"}`,
		"another type":              `{"source": 1}`,
		"bytes that are not text":   "{\"source\": \"\xff\"}",
		"half of a pair":            `{"source": "\ud83d"}`,
		"the other half":            `{"source": "\ude00\ud83d"}`,
	} {
		var f file
		if Text([]byte(text), &f) == nil {
			t.Errorf("%s is read", name)
		}
	}
}

func TestFolders(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	at("a.json")
	if paths, err := Files(dir); err != nil || len(paths) != 1 {
		t.Errorf("Files = %v, %v", paths, err)
	}
	at(".gitkeep")
	if err := Only(dir, "a.json"); err != nil {
		t.Error(err)
	}
	if Only(dir, "b.json") == nil {
		t.Error("a file nothing reads passes")
	}
	at("a.jsn")
	if _, err := Files(dir); err == nil {
		t.Error("a file with another extension passes")
	}
	if paths, err := Files(filepath.Join(dir, "gone")); err != nil || paths != nil {
		t.Errorf("no folder: %v, %v", paths, err)
	}
}
