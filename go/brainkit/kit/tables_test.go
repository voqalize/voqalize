package kit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// The tables in testdata are what the Python helpers gave (testdata/gen/gen.py).

func table[T any](t *testing.T, name string) T {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var out T
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return out
}

// atLeast fails a table that lost its rows, which would otherwise pass.
func atLeast[T any](t *testing.T, name string, rows []T, n int) {
	t.Helper()
	if len(rows) < n {
		t.Fatalf("%s has %d rows, want at least %d", name, len(rows), n)
	}
}

// value is a Python value read back from its tagged form.
type value struct{ v any }

func (v *value) UnmarshalJSON(data []byte) error {
	var plain any
	if err := json.Unmarshal(data, &plain); err != nil {
		return err
	}
	v.v = untag(plain)
	return nil
}

func untag(x any) any {
	tagged, ok := x.([]any)
	if !ok {
		return x // null, true, false
	}
	rest := tagged[1:]
	switch tagged[0] {
	case "i":
		n, ok := new(big.Int).SetString(rest[0].(string), 10)
		if !ok {
			panic(rest[0])
		}
		if n.IsInt64() && int64(int(n.Int64())) == n.Int64() {
			return int(n.Int64())
		}
		return n
	case "f":
		f, err := strconv.ParseFloat(rest[0].(string), 64) // reads nan and inf too
		if err != nil {
			panic(err)
		}
		return f
	case "s":
		return rest[0]
	case "x":
		raw, err := hex.DecodeString(rest[0].(string))
		if err != nil {
			panic(err)
		}
		return string(raw)
	case "l":
		out := []any{}
		for _, item := range rest {
			out = append(out, untag(item))
		}
		return out
	case "t":
		out := Tuple{}
		for _, item := range rest {
			out = append(out, untag(item))
		}
		return out
	case "d":
		out := Dict{}
		for _, item := range rest {
			pair := item.([]any)
			out = append(out, struct{ Key, Value any }{untag(pair[0]), untag(pair[1])})
		}
		return out
	}
	panic(tagged[0])
}

// scanned are the scans of every code point this process has made. They are of
// functions with no state, and slow under the race detector, so -count repeats none.
var scanned sync.Map

// eachBlock compares answer for every code point, a block at a time, with the
// digests Python made. A surrogate is given to answer as the three bytes it would
// take in UTF-8. The race detector makes this slow and has nothing to find in it, so
// under it only some blocks are compared: run the tests without -race too.
func eachBlock(t *testing.T, want []string, answer func(ch string) string) {
	t.Helper()
	const block = 0x1000
	if _, before := scanned.LoadOrStore(t.Name(), true); before {
		return
	}
	if len(want) != 0x110000/block {
		t.Fatalf("%d blocks", len(want))
	}
	var all strings.Builder
	for i, digest := range want {
		if underRace && i > 3 && i%32 != 0 {
			continue
		}
		all.Reset()
		for at := range block {
			if at > 0 {
				all.WriteByte('\n')
			}
			all.WriteString(answer(char(rune(i*block + at))))
		}
		sum := sha256.Sum256([]byte(all.String()))
		if got := hex.EncodeToString(sum[:])[:16]; got != digest {
			t.Errorf("a code point in U+%04X..U+%04X differs from Python", i*block, (i+1)*block-1)
		}
	}
}

func char(r rune) string {
	if 0xd800 <= r && r < 0xe000 {
		return string([]byte{0xed, 0x80 | byte(r>>6)&0x3f, 0x80 | byte(r)&0x3f})
	}
	return string(r)
}

// TestTablesAreCurrent runs the generator and wants the committed files back, byte
// for byte. It needs uv and the demos' Python packages, so it runs when asked:
//
//	KIT_REGEN=1 go test -run TestTablesAreCurrent ./kit
func TestTablesAreCurrent(t *testing.T) {
	if os.Getenv("KIT_REGEN") != "1" {
		t.Skip("set KIT_REGEN=1 to run the Python generator")
	}
	here, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	cmd := exec.Command("uv", "run", "--frozen", "--python", "3.12", "python",
		filepath.Join(here, "testdata", "gen", "gen.py"), "--out", out)
	cmd.Dir = filepath.Join(here, "..", "..", "..", "demos")
	cmd.Env = append(os.Environ(), "UV_PROJECT_ENVIRONMENT="+filepath.Join(t.TempDir(), "venv"))
	if log, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	committed, err := filepath.Glob("testdata/*.json")
	if err != nil {
		t.Fatal(err)
	}
	made, err := filepath.Glob(filepath.Join(out, "testdata", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(made) != len(committed) || len(made) == 0 {
		t.Errorf("the generator wrote %d tables, %d are committed", len(made), len(committed))
	}
	for _, name := range append(committed, "pytables.go") {
		want, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Error(err)
		} else if !bytes.Equal(got, want) {
			t.Errorf("%s is not what the generator writes now", name)
		}
	}
}
