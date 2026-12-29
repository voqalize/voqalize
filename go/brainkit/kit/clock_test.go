package kit

import (
	"testing"
	"time"
)

func TestNow(t *testing.T) {
	t.Setenv("PARITY_NOW", "2026-12-08T05:00:00+00:00")
	if got, want := Now(), time.Date(2026, 12, 8, 5, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("a stopped clock says %v, want %v", got, want)
	}
	for _, unset := range []string{"", "tomorrow"} {
		t.Setenv("PARITY_NOW", unset)
		before := time.Now()
		if got := Now(); got.Before(before) || got.After(time.Now()) {
			t.Errorf("with PARITY_NOW=%q it is %v", unset, got)
		}
	}
}
