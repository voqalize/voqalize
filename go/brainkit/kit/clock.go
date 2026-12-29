package kit

import (
	"os"
	"time"
)

// Now is the moment it is, for a brain that tells the model the date or works with
// it. The parity bench and the tests stop it with PARITY_NOW (RFC 3339), as they stop
// datetime.now in a Python backend. Timers and timeouts use package time.
func Now() time.Time {
	if at, err := time.Parse(time.RFC3339, os.Getenv("PARITY_NOW")); err == nil {
		return at
	}
	return time.Now()
}
