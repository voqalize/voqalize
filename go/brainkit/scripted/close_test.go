package scripted

import (
	"errors"
	"net"
	"runtime"
	"testing"
	"time"
)

// Close stops the listening itself: http.Server knows the listener only once
// Serve has begun, and on one processor the goroutine that calls Serve has not
// run by the time a test that closes at once does. Asking the listener, not
// dialling it, neither lets that goroutine run nor meets another process that
// was given the port since.
func TestCloseStopsListeningBeforeServeBegins(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	for range 20 {
		s := NewOpenAI(nil)
		s.Close()
		if err := s.ln.(*net.TCPListener).SetDeadline(time.Now()); !errors.Is(err, net.ErrClosed) {
			t.Fatalf("still listening: %v", err)
		}
	}
}
