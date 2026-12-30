// Package phrases reads testdata/phrases.json and testdata/edges.json for the tests of the
// brain's packages: what the Python modules answered. testdata/phrases.py wrote the one and
// edges() in testdata/inputs.py the other, and they say what is in a row.
package phrases

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Row is a question and its answers.
type Row []json.RawMessage

// Rows are those of a table, which must have at least so many. The file is the committed
// one, or a larger one: BELMONTE_TABLE names it for phrases.json, BELMONTE_EDGES for
// edges.json.
func Rows(t *testing.T, file, table string, atLeast int) []Row {
	t.Helper()
	env := "BELMONTE_TABLE"
	if strings.HasSuffix(file, "edges.json") {
		env = "BELMONTE_EDGES"
	}
	if other := os.Getenv(env); other != "" {
		file = other
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var tables map[string][]Row
	if err := json.Unmarshal(data, &tables); err != nil {
		t.Fatal(err)
	}
	if n := len(tables[table]); n < atLeast {
		t.Fatalf("%s has %d rows, want at least %d", table, n, atLeast)
	}
	return tables[table]
}

// Read is a cell of a row, the zero value for null.
func Read[T any](t *testing.T, cell json.RawMessage) (v T) {
	t.Helper()
	if err := json.Unmarshal(cell, &v); err != nil {
		t.Fatal(err)
	}
	return v
}
