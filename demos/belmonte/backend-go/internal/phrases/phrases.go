// Package phrases reads testdata/phrases.json for the tests of the brain's packages: what
// the Python modules answered. testdata/phrases.py wrote it, and says what is in a row.
package phrases

import (
	"encoding/json"
	"os"
	"testing"
)

// Row is a question and its answers.
type Row []json.RawMessage

// Rows are those of a table, which must have at least so many. The file is the committed
// one, or the one that BELMONTE_TABLE names.
func Rows(t *testing.T, file, table string, atLeast int) []Row {
	t.Helper()
	if other := os.Getenv("BELMONTE_TABLE"); other != "" {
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
