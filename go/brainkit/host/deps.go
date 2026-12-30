package host

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	openaisdk "github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
	"google.golang.org/genai"
)

// openaiBaseURL is OpenAI's own; it is always passed, so the client never
// reads a base URL from the environment behind Config's back.
const openaiBaseURL = "https://api.openai.com/v1/"

// geminiAPIVersion is what the Python demos call. The Go client defaults to v1,
// which lacks some models, context caching and other beta-only features.
const geminiAPIVersion = "v1beta"

// The connections to a provider are few and shared: with HTTP/2 every call of the process may
// be on one. When one dies without a word, as when a router forgets it, Go by default finds
// out only once TCP gives up, a quarter of an hour later, and until then sends it every new
// request too: a barge-in ends a request, not its connection. So a connection that has been
// silent for pingAfter is pinged, and closed when no pong comes. That ends what was waiting
// on it with an error, and the next request dials.
//
// It is no limit on the provider: one that thinks for a minute answers pings meanwhile.
const (
	pingAfter    = 5 * time.Second
	providerPong = 5 * time.Second
)

// providerTransport is Go's default transport, with those pings.
func providerTransport(pingAfter, pong time.Duration) *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.HTTP2 = &http.HTTP2Config{SendPingTimeout: pingAfter, PingTimeout: pong}
	return t
}

// NewDeps returns the clients cfg describes, built on first use and shared from
// then on. [New] makes one for its brains; a test of a single brain makes its
// own, with the base URLs of fake model servers.
func NewDeps(cfg Config) *Deps {
	provider := &http.Client{Transport: providerTransport(pingAfter, providerPong)}
	return &Deps{
		gemini: sync.OnceValues(func() (*genai.Client, error) {
			if cfg.GeminiAPIKey == "" {
				return nil, errors.New("host: no Gemini API key (GEMINI_API_KEY)")
			}
			return genai.NewClient(context.Background(), &genai.ClientConfig{
				APIKey:      cfg.GeminiAPIKey,
				Backend:     genai.BackendGeminiAPI,
				HTTPClient:  provider,
				HTTPOptions: genai.HTTPOptions{BaseURL: cfg.GeminiBaseURL, APIVersion: geminiAPIVersion},
			})
		}),
		openai: sync.OnceValues(func() (*openaisdk.Client, error) {
			if cfg.OpenAIAPIKey == "" {
				return nil, errors.New("host: no OpenAI API key (OPENAI_API_KEY)")
			}
			opts, err := openaiEndpoint(cfg.OpenAIBaseURL)
			if err != nil {
				return nil, err
			}
			opts = append(opts, option.WithAPIKey(cfg.OpenAIAPIKey), option.WithHTTPClient(provider))
			c := openaisdk.NewClient(opts...)
			return &c, nil
		}),
	}
}

// openaiEndpoint is the client options for a base URL ("" is OpenAI's own). The
// client sends no key over plain HTTP unless told to; it is told to for a fake
// server on this machine, and for nothing else.
func openaiEndpoint(base string) ([]option.RequestOption, error) {
	if base == "" {
		base = openaiBaseURL
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return nil, errors.New("host: the OpenAI base URL (OPENAI_BASE_URL) is not a URL")
	}
	opts := []option.RequestOption{option.WithBaseURL(base)}
	switch u.Scheme {
	case "https":
		return opts, nil
	case "http":
		if ip := net.ParseIP(u.Hostname()); u.Hostname() == "localhost" || ip != nil && ip.IsLoopback() {
			return append(opts, option.WithUnsafeAllowHTTP()), nil
		}
	}
	return nil, errors.New("host: the OpenAI base URL (OPENAI_BASE_URL) must be https, or http on a loopback host")
}
