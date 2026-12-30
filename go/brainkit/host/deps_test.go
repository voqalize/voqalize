package host

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A connection to the provider that died without a word must not take the turns after it.
func TestADeadProviderConnectionIsLeft(t *testing.T) {
	provider := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Proto)
	}))
	provider.EnableHTTP2 = true
	provider.StartTLS()
	defer provider.Close()
	road := newRoad(t, provider.Listener.Addr().String())

	transport := providerTransport(100*time.Millisecond, 100*time.Millisecond)
	transport.TLSClientConfig = provider.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport}
	ask := func(within time.Duration) (string, error) {
		ctx, cancel := context.WithTimeout(t.Context(), within)
		defer cancel()
		r, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+road.addr, strings.NewReader("{}"))
		resp, err := client.Do(r)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		return string(body), err
	}

	if got, err := ask(20 * time.Second); got != "HTTP/2.0" {
		t.Fatalf("the first turn: %q, %v", got, err)
	}
	road.lose()
	// The turn under way fails, by the ping or by the user who talks over the silence.
	if got, err := ask(20 * time.Second); err == nil {
		t.Fatalf("a request on a dead connection was answered: %q", got)
	} else if errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("the turn on the dead connection waited for ever: %v", err)
	}
	if got, err := ask(20 * time.Second); err != nil {
		t.Errorf("the turn after it: %q, %v", got, err)
	}
}

// The client a brain gets has that transport. OpenAI's takes the same one, and does not show it.
func TestGeminisClientPings(t *testing.T) {
	gemini, err := NewDeps(Config{GeminiAPIKey: "test"}).Gemini()
	if err != nil {
		t.Fatal(err)
	}
	transport, ok := gemini.ClientConfig().HTTPClient.Transport.(*http.Transport)
	if !ok || transport.HTTP2 == nil || transport.HTTP2.SendPingTimeout != pingAfter || transport.HTTP2.PingTimeout != providerPong {
		t.Errorf("Gemini's transport is %+v", transport)
	}
}

// road is the network between a client and a server, which can lose the connections it has.
type road struct {
	addr string
	mu   sync.Mutex
	lost []*atomic.Bool // of each connection
}

func newRoad(t *testing.T, to string) *road {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	r := &road{addr: ln.Addr().String()}
	go func() {
		for {
			near, err := ln.Accept()
			if err != nil {
				return
			}
			far, err := net.Dial("tcp", to)
			if err != nil {
				near.Close()
				return
			}
			t.Cleanup(func() { near.Close(); far.Close() })
			lost := new(atomic.Bool)
			r.mu.Lock()
			r.lost = append(r.lost, lost)
			r.mu.Unlock()
			go carry(near, far, lost)
			go carry(far, near, lost)
		}
	}()
	return r
}

// carry copies bytes until the connection is lost, and then drops them without a word.
func carry(to, from net.Conn, lost *atomic.Bool) {
	in, buf := bufio.NewReader(from), make([]byte, 32<<10)
	for {
		n, err := in.Read(buf)
		if err != nil {
			return // the other end is not told: it would be, were it not lost
		}
		if !lost.Load() {
			_, _ = to.Write(buf[:n])
		}
	}
}

func (r *road) lose() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, l := range r.lost {
		l.Store(true)
	}
}
