// Package host serves many brains from one process: routing, the token check,
// the model clients, health, call limits and draining. See ../CONTRACT.md.
package host

import (
	"context"
	"net/http"
	"time"

	openaisdk "github.com/openai/openai-go/v4"
	"google.golang.org/genai"

	"github.com/voqalize/voqalize-go"
)

// Brain is one brain a [Server] serves.
type Brain struct {
	// Name identifies the brain in /_healthz and the logs.
	Name string
	// Path is the WebSocket route Voqalize dials; "" means "/" + Name.
	Path string
	// Agents are the agent ids this brain answers; empty means any.
	Agents []string
	// MaxCalls limits simultaneous calls; 0 means no limit.
	MaxCalls int
	// New builds a fresh brain for one call.
	New func(ctx context.Context, deps *Deps, id voqalize.Identity) (voqalize.Brain, error)
	// Routes adds HTTP routes of the brain's own; nil for none.
	Routes func(mux *http.ServeMux, deps *Deps)
}

// Deps is what a brain may use from its host. The clients are built once, on
// first use; a missing key is an error for that call only.
type Deps struct {
	gemini func() (*genai.Client, error)
	openai func() (*openaisdk.Client, error)

	finishing finishing // see Finish
}

// Gemini returns the process's Gemini client.
func (d *Deps) Gemini() (*genai.Client, error) { return d.gemini() }

// OpenAI returns the process's OpenAI client.
func (d *Deps) OpenAI() (*openaisdk.Client, error) { return d.openai() }

// Config configures a [Server]. The zero value serves on :8080 and checks tokens
// against the SDK's embedded keys.
type Config struct {
	// Addr is the TCP address to listen on; "" means ":8080".
	Addr string
	// GitSHA is the commit /_healthz reports; "" means "unknown".
	GitSHA string
	// PublicKeys are the PEM public keys a call's token is checked against, any
	// of which may have signed it; nil means the SDK's embedded keys. One that
	// does not load is refused by New.
	PublicKeys []string
	// AllowUnverified checks no token, and so no agent: local development only.
	AllowUnverified bool
	// RequireAgents makes New refuse a brain that names no Agents.
	RequireAgents bool
	// GeminiAPIKey is the key of Deps.Gemini; without it that call fails.
	GeminiAPIKey string
	// OpenAIAPIKey is the key of Deps.OpenAI; without it that call fails.
	OpenAIAPIKey string
	// GeminiBaseURL replaces Google's own; for a fake server in tests.
	GeminiBaseURL string
	// OpenAIBaseURL replaces OpenAI's own: https, or http on a loopback host
	// for a fake server in tests.
	OpenAIBaseURL string
	// DrainTimeout is how long Run lets live calls go on after a signal; 0
	// means 60 minutes. Server.Drain goes by its ctx instead.
	DrainTimeout time.Duration
	// CloseGrace is how long calls that were cut have to finish, and plain HTTP
	// requests once the server closes; 0 means 10 seconds.
	CloseGrace time.Duration
}
