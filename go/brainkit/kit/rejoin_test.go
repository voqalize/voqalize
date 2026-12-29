package kit

import (
	"sync"
	"testing"
	"time"
)

func TestRejoinMatchesPython(t *testing.T) {
	runs := table[[][][5]any](t, "rejoin")
	atLeast(t, "rejoin", runs, 100)
	found := 0
	for i, run := range runs {
		now := time.Unix(1, 0)
		calls := Rejoin[*int]{now: func() time.Time { return now }}
		brains := [4]*int{new(0), new(1), new(2), new(3)}
		for j, step := range run {
			now = now.Add(time.Duration(step[0].(float64)) * time.Second)
			id, brain := step[2].(string), brains[int(step[3].(float64))]
			switch step[1] {
			case "hold":
				calls.Hold(id, brain)
			case "dropped":
				calls.Dropped(id, brain)
			case "take":
				var got any
				if b, ok := calls.Take(id); ok {
					got = float64(*b)
					found++
				}
				if got != step[4] {
					t.Errorf("run %d step %d: take gave %v, want %v", i, j, got, step[4])
				}
			}
		}
	}
	if found < 100 {
		t.Errorf("only %d brains were found again", found)
	}
}

// The sockets of a process begin and end beside each other.
func TestRejoinFromSeveralGoroutines(t *testing.T) {
	var calls Rejoin[*int]
	var sockets sync.WaitGroup
	for range 8 {
		sockets.Go(func() {
			for _, id := range []string{"a", "b", "a"} {
				calls.Take(id)
				b := new(0)
				calls.Hold(id, b)
				calls.Dropped(id, b)
			}
		})
	}
	sockets.Wait()
	if _, ok := calls.Take("a"); !ok {
		t.Error("the last brain is not held")
	}
}
