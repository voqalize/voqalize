package host

import (
	"context"
	"errors"
	"net"
	"net/url"
	"sync"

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

// NewDeps returns the clients cfg describes, built on first use and shared from
// then on. [New] makes one for its brains; a test of a single brain makes its
// own, with the base URLs of fake model servers.
func NewDeps(cfg Config) *Deps {
	return &Deps{
		gemini: sync.OnceValues(func() (*genai.Client, error) {
			if cfg.GeminiAPIKey == "" {
				return nil, errors.New("host: no Gemini API key (GEMINI_API_KEY)")
			}
			return genai.NewClient(context.Background(), &genai.ClientConfig{
				APIKey:      cfg.GeminiAPIKey,
				Backend:     genai.BackendGeminiAPI,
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
			opts = append(opts, option.WithAPIKey(cfg.OpenAIAPIKey))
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
