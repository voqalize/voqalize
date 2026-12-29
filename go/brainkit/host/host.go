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
}

// Gemini returns the process's Gemini client.
func (d *Deps) Gemini() (*genai.Client, error) { return d.gemini() }

// OpenAI returns the process's OpenAI client.
func (d *Deps) OpenAI() (*openaisdk.Client, error) { return d.openai() }

// Config configures a [Server].
type Config struct {
	Addr            string
	GitSHA          string
	PublicKeys      []string
	AllowUnverified bool
	RequireAgents   bool
	GeminiAPIKey    string
	OpenAIAPIKey    string
	GeminiBaseURL   string
	OpenAIBaseURL   string
	DrainTimeout    time.Duration
	CloseGrace      time.Duration
}
