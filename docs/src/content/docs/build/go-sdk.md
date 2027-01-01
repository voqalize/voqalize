---
title: Write the brain in Go
description: The Go SDK, voqalize-go, runs a brain on a little over a third of the CPU that Python needs per call and starts in milliseconds; choose it when you host many live calls at once
---

`voqalize-go` is the Go SDK for brains. It speaks the same
[wire](/reference/wire/) as the Python SDK and offers the same callbacks,
actions, Stage and test harness, so everything in these docs about how a brain
behaves holds in Go. What changes is the cost of hosting it: one core carries
more live calls, and a new instance is ready almost at once.

## When to choose Go

| Choose | When |
|---|---|
| **Go** | You host hundreds of live calls, pay for CPU per instance, scale from few instances to many, or your backend is already in Go |
| **Python** | You want the shortest path to a first agent, use `LiteLLMBrain`, or build on a Python agent framework |
| **[Node.js](/build/node-sdk/)** | Your backend or your team is already in TypeScript |

**Go does not make the model faster.** Most of the wait before a reply is your
model's time to first token, and it is the same in both languages. On a host
with CPU to spare, a user cannot hear the difference. On a busy host they can,
because a Python process that runs out of its core delays every call on it.

## What we measured

The same `OpenAIBrain` in both SDKs, each held to one CPU core:

| | Go | Python |
|---|---|---|
| Start to accepting connections | 6 ms | 680 ms |
| Memory with no calls | 16 MiB | 83 MiB |
| Memory at 500 calls | 82 MiB | 130 MiB |
| CPU at 200 calls | 11% of the core | 31% |
| CPU at 500 calls | 30% | 80% |
| Time the brain adds before the first word, 500 calls | 0.7 ms median, 1.7 ms p95 | 6 ms median, 17 ms p95 |
| The same, near the limit | 1 ms median, 31 ms p95 at 1,000 calls (52% CPU) | 73 ms median, 210 ms p95 at 700 calls (core full) |

- **How:** `voqalize-go` v0.3.0 behind `net/http`, and `voqalize-agent-sdk`
  0.18.0 behind FastAPI and uvicorn with uvloop, on an Intel Core Ultra 7 155H
  on 2026-12-29. Every call took a turn each 6 seconds. A local stand-in for the
  model streamed 40 pieces of text per reply, 20 ms apart, with no wait of its own.
- **What it leaves out:** your tools, prompts, data and real model. Measure
  your own brain before you size a host: [Size your brain's host](/rules/size-the-host/).
- **Memory per call is about the same.** Each call added roughly 0.1 MiB in
  either language; Go's saving is the smaller process around them. If history or
  prefetched data fills your memory, Go will not shrink it.
- **One Go process uses every core you give it.** A Python process uses one, so
  a larger Python host runs several workers.

## Install

You need Go 1.26 or later.

```bash
go mod init example.com/concierge
go get github.com/voqalize/voqalize-go@v0.4.0
```

Pin the version: releases before 1.0 may change the API. The Go SDK has its own
version numbers; v0.3.0 matches `voqalize-agent-sdk` 0.18.0.

## Write the brain

Only `OnUserMessage` is required. Each other callback is an optional method the
SDK finds on your type, such as `Greet` here.

```go
// brain.go
package main

import (
	"context"

	"github.com/voqalize/voqalize-go"
)

type Concierge struct{}

// newBrain runs once per session, so each call gets its own brain.
func newBrain(ctx context.Context, id voqalize.Identity) (voqalize.Brain, error) {
	return &Concierge{}, nil
}

func (b *Concierge) Greet(ctx context.Context, s *voqalize.Session) (string, error) {
	return "Hi, I'm the concierge. What can I do for you?", nil
}

func (b *Concierge) OnUserMessage(ctx context.Context, s *voqalize.Session, msg voqalize.UserMessage, out voqalize.Speaker) error {
	if _, err := out.Start(); err != nil {
		return err
	}
	if err := out.Chunk("You said: " + msg.Text); err != nil {
		return err
	}
	return out.End()
}
```

Where Python yields `SpeechStart`, `SpeechChunk` and `SpeechEnd`, Go calls
`Start`, `Chunk` and `End` on the `Speaker` it is handed. Call `Chunk` for each
piece your model streams, and return any error: after an interruption, these
calls fail, and that is your signal to stop.

## Host it

**In production, serve an inbound route.** `voqalize.Handler` is an
`http.Handler`, so it mounts on the server you already run. It reads
`session_id`, verifies the [brain-connection token](/build/hosting/#the-brain-connection-token)
and runs one session per connection.

```go
// main.go
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/voqalize/voqalize-go"
)

func main() {
	agentID := os.Getenv("VOQALIZE_AGENT_ID")
	if agentID == "" {
		log.Fatal("set VOQALIZE_AGENT_ID to the agent this route serves")
	}
	http.Handle("/voice", voqalize.Handler(newBrain, voqalize.HandlerOptions{
		ExpectAgent: []string{agentID},
	}))
	log.Fatal(http.ListenAndServe(":8080", nil))
}
```

Put it behind your TLS and load balancer, and set the agent's `brain_url` to the
public `wss://` address of the route. If you use another WebSocket library, pass
its connection to `voqalize.RunSession` instead.

**On a laptop, dial out through Cortex.** This `main` needs no tunnel. Get both
values from [`create_agent_credentials`](/build/hosting/#a-brain-that-dials-out).

```go
// cortex.go
package main

import (
	"context"
	"log"
	"os"

	"github.com/voqalize/voqalize-go"
)

func main() {
	log.Fatal(voqalize.Serve(context.Background(), newBrain, voqalize.ServeOptions{
		Version:   "0.1.0",
		CortexURL: os.Getenv("VOQALIZE_CORTEX_URL"),
		APIKey:    os.Getenv("VOQALIZE_AGENT_SECRET"),
	}))
}
```

Keep one of the two `main` files, then start the brain with `go run .`.

[Deploy the brain](/build/hosting/) covers the rest, and it is the same for every
language: `brain_url`, timeouts, concurrency and warm instances.

### Redeploy without ending calls

With [redial](/build/hosting/#surviving-a-redeploy) on, Voqalize dials again when
a socket drops. Turn it on in `OnSessionStart`, and keep the call's state in a
store every instance can read:

```go
// redial.go
package main

import (
	"context"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/wire"
)

func (b *Concierge) OnSessionStart(ctx context.Context, s *voqalize.Session) error {
	if !s.CanRedial() {
		return nil
	}
	return s.Configure(ctx, wire.Config{Redial: &wire.RedialConfig{Enabled: new(true)}})
}
```

**Let the process exit on `SIGTERM`.** Its sockets then drop with no close frame,
and Voqalize redials. `Handler` closes with `1000`, a hang-up, whenever a session
finishes on your side, so a shutdown that cancels the sessions' context ends
their calls. To drain with `1012`, own the socket and use `RunSession`.

## Use a model

`openai.New` and `gemini.New` build the same `OpenAIBrain` and `GeminiBrain` as
Python's: they stream speech, run tools and keep history as the user heard it.
Embed one in your type and define the methods you want to change. This file
replaces `brain.go`:

```go
// model.go
package main

import (
	"context"

	openaisdk "github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/shared"
	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/openai"
	"github.com/voqalize/voqalize-go/voice"
)

// One client for the process: it reads OPENAI_API_KEY and reuses connections.
var client = openaisdk.NewClient()

type Concierge struct{ *openai.OpenAIBrain }

// OpenBooking is an action: the page receives it as open_booking.
type OpenBooking struct {
	Date string `json:"date" jsonschema:"The day to book, as YYYY-MM-DD"`
}

func newBrain(ctx context.Context, id voqalize.Identity) (voqalize.Brain, error) {
	b := &Concierge{}
	b.OpenAIBrain = openai.New(&client.Responses, openai.Options{
		Model:             "gpt-6.1-terra",
		Reasoning:         shared.ReasoningEffortMedium,
		SystemInstruction: "You are a hotel concierge. Answer in one or two short sentences.",
		Tools:             b.tools,
	})
	return b, nil
}

func (b *Concierge) Greet(ctx context.Context, s *voqalize.Session) (string, error) {
	return "Hi, I'm the concierge. What can I do for you?", nil
}

func (b *Concierge) tools() []voice.Tool {
	return []voice.Tool{
		voice.NewTool("open_booking", "Put the booking form on screen.", b.openBooking),
	}
}

func (b *Concierge) openBooking(ctx context.Context, s *voqalize.Session, args OpenBooking) (string, error) {
	return "The booking form is on screen.", s.Dispatch(args)
}
```

Run `go mod tidy` after adding it. Tools keep the [20 ms budget](/rules/tool-budget/),
and `voice.NeedsResultNow` marks one whose result the model must read before it
finishes its reply. There is no `LiteLLMBrain` in Go; for another model, stream it
from your own `OnUserMessage`.

## Test it

The `conformance` package is the [same harness](/build/testing/) for `go test`.
It hosts your brain on a real socket and drives it in text:

```go
// brain_test.go
package main

import (
	"strings"
	"testing"
	"time"

	"github.com/voqalize/voqalize-go/conformance"
)

func TestConcierge(t *testing.T) {
	ctx := t.Context()
	keys, err := conformance.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	srv, err := conformance.StartBrainServer(ctx, newBrain, conformance.BrainServerOptions{
		PublicKeys: []string{string(keys.PublicPEM)},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	// The built-in suite: one subtest per scenario.
	conformance.Run(t, srv.URL(), conformance.SuiteOptions{PrivateKeyPEM: keys.PrivatePEM})

	// A scenario of your own.
	token, err := conformance.MintVoqalizeToken(keys.PrivatePEM, "s1", "agent_test", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	d := conformance.NewVoqalizeDriver(conformance.NewDirectConnection(srv.URL(), "s1", token), "s1")
	if err := d.Open(ctx); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.StartSession(ctx, conformance.StartOptions{}); err != nil {
		t.Fatal(err)
	}
	turn, err := d.UserSays(ctx, "A table for two", conformance.TurnOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !turn.Completed || !strings.Contains(turn.Text(), "table for two") {
		t.Fatalf("got %q", turn.Text())
	}
}
```

As in Python, the suite skips the scenarios that need its reference brain.

## Python names in Go

These docs show Python. Read them with this table:

| Python | Go |
|---|---|
| `class MyBrain(Brain)` | A type with `OnUserMessage`; `voqalize.Brain` is an interface |
| `greet`, `on_session_start`, `on_session_end` | `Greet`, `OnSessionStart`, `OnSessionEnd` |
| `on_user_idle`, `on_rtvi`, `on_finalize`, `on_error` | `OnUserIdle`, `OnRTVI`, `OnFinalize`, `OnError` |
| `yield SpeechStart()`, `SpeechChunk(t)`, `SpeechEnd()` | `out.Start()`, `out.Chunk(t)`, `out.End()` |
| `session.dispatch(action)`, `session.end(reason=…)` | `s.Dispatch(action)`, `s.End(reason)` |
| `await session.configure(Config(…))` | `s.Configure(ctx, wire.Config{…})`, with pointer fields: nil leaves a setting alone |
| `session.id`, `session.init`, `session.agent_id` | `s.ID()`, `s.Init()`, `s.AgentID()` |
| `Action`, `AppEvent` (pydantic models) | Structs with `json` tags |
| `@needs_result_now` | `voice.NeedsResultNow(tool)` |
| `run_session`, `serve` | `voqalize.RunSession` or `voqalize.Handler`, `voqalize.Serve` |
| `voqalize.sdk.stage` | `github.com/voqalize/voqalize-go/stage` |
| `voqalize types`, `voqalize stage`, `python -m voqalize.conformance` | `voqalize types`, `voqalize stage`, `voqalize conformance` |

Install the Go command line with
`go install github.com/voqalize/voqalize-go/cmd/voqalize@v0.4.0`. Every signature is on
[pkg.go.dev](https://pkg.go.dev/github.com/voqalize/voqalize-go).

**What to watch for when you port a brain:**

- **Callbacks run on several goroutines.** `OnFinalize` and `OnRTVI` can run while
  a turn is still speaking. Guard state they share with a mutex; the model brains
  already guard their own history.
- **Stop when `ctx` is done.** Python cancels a turn's task for you. Go cancels
  `ctx` and waits, so a callback that ignores it keeps the session from closing.
  Pass `ctx` to every model, database and HTTP call.
- **The factory is told which agent the call is for.** `id.AgentID` is the verified
  agent, so one process can build a different brain for each. It is empty behind
  Cortex.

## Read next

- [Deploy the brain](/build/hosting/): the route, redial and serverless settings.
- [Size your brain's host](/rules/size-the-host/): measure memory and CPU per live session.
- [Rules for a voice brain](/rules/): they hold in every language.
- [`voqalize-go` on GitHub](https://github.com/voqalize/voqalize-go): source and releases.
