package kit

import "testing"

func TestRupeesMatchPython(t *testing.T) {
	rows := table[[]struct {
		N    value
		Said string
	}](t, "rupees")
	atLeast(t, "rupees", rows, 300)
	for _, row := range rows {
		var n float64
		switch v := row.N.v.(type) {
		case int:
			n = float64(v)
		case float64:
			n = v
		}
		if got := Rupees(n); got != row.Said {
			t.Errorf("Rupees(%v) = %s, want %s", n, got, row.Said)
		}
	}
}
