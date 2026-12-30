# brainkit: the frozen contracts

These are the interfaces the packages here and the brains that use them agree on. Builders do not
change this file or an exported name in it; a needed change goes to the orchestrator.

`brainkit` is what every Go brain we host shares. It is used by the public demos (`demos/`) and by
the private client brains (`voqalize/brains`). It is not part of the SDK: `voqalize-go` mirrors the
Python SDK and starts no server.

## 1. `host`: one server, many brains

One process serves many brains. They share the server code and never a connection: Voqalize opens one
WebSocket per call, and each call gets a fresh brain.

- `host.Brain` describes one brain; `host.New(cfg, brains...)` returns a server or an error.
  Refused at start: no brains, an empty or duplicate name or path, a nil `New`, a path not starting `/`,
  the reserved path `/_healthz`.
- The WebSocket route is `Brain.Path` (default `/` + Name), dialled as `?session_id=…`.
- Tokens: `Config.PublicKeys` is passed to `voqalize.HandlerOptions`; nil means the SDK's embedded keys.
  Close codes are the SDK's: no session id 1008, rejected token 4000, clean end 1000. One difference from the
  SDK's Go Handler: when `Brain.New` or the session returns any other error, the server closes 1011, as the
  Python demo host does today, so a failed call never looks like a normal end.
- `Brain.Agents` becomes `ExpectAgent`. Empty means any agent (the demos, as in Python today). With
  `Config.RequireAgents`, a brain without agents is refused at start (client brains).
- Model clients come from `Deps`, built once, on first use. A missing key fails that call, not the start.
- openai-go refuses to send a key over plain HTTP. When `OpenAIBaseURL` is `http://` on a loopback host, `host`
  adds `option.WithUnsafeAllowHTTP()`; `http://` to any other host is refused.
- `GET /_healthz` answers 200 with keys `ok`, `git_sha`, `demos` (sorted names; the key keeps the name the
  deploy gate reads), `active` (object: name -> live calls, every brain listed) and `draining`.
- Dead peers: the server pings every 20 s and drops a peer that has not answered within 20 s, as uvicorn does for
  the Python host today. A write that cannot finish within 10 s ends the call; with a peer that
  pings us, as gato does every 5 s, it can be from 5 s on, because the WebSocket library gives a pong 5 s. A peer that
  hangs up frees its place as soon as the hang-up is seen, also while `New` or a hook still runs. Either frees the call's place
  at once and closes 1011 where a close can still be sent.
- Plain HTTP: header, body and idle timeouts are set and never apply to an upgraded call.
- A `session_id` over 256 bytes is refused with 1008. No log line carries a token, a key, or more than 256 bytes
  of a value a caller chose.
- `Brain.MaxCalls` (0 = no limit): a call over it is refused with HTTP 503 before the upgrade.
- Drain: `Server.Drain(ctx)` makes new calls get 503 and `/_healthz` answer 503 with `ok:false,
  draining:true`; live calls go on. It returns nil when none are left. When ctx ends first it closes the
  remaining sockets with 1012, waits up to `Config.CloseGrace` (0 = 10 s), and returns ctx's error.
- `host.CallFrom(ctx)` returns the call's `CallInfo{SessionID, AgentID, OrganizationID}`, in `Brain.New` and in every
  hook. The organization is the `organization_id` claim, read after the SDK has verified that token; "" when the claim
  is absent or not a string, which the brain judges. With `AllowUnverified` it is what the token says, unchecked, or "",
  and `AgentID` is "". `host.WithCall(ctx, info)` is for a test of one brain. The raw token is never handed out.
- `Deps.Finish(ctx, name, work)` runs work that outlives its call, such as a report. Its ctx keeps the values of ctx,
  not its cancellation, and ends after 30 s. A panic in it is logged. `Drain` returns nil only when no such work is left
  either; past Drain's ctx the work has `CloseGrace`, as the calls do, then its ctx is cancelled and it is logged as
  unfinished. Call it before the hook, `New` or work it belongs to returns. `/_healthz` and `MaxCalls` do not count it.
- A `Brain.New` whose error wraps `voqalize.ErrSessionRejected` closes 4000, which is permanent; any other error 1011.
- `host.MainWith(edit, brains...)` is `Main` with a chance to change the Config; client brains use it to set
  `RequireAgents`. `NewDeps(cfg)` builds Deps for a test of one brain.
- `host.New` also refuses blank or damaged public keys, empty agent ids, a negative `MaxCalls` and an unclean path.
- The Gemini client is pinned to API version `v1beta`, as the Python client uses.
- `host.Main` runs a server from the environment and drains on SIGTERM/SIGINT.
- A panic in one brain, in a hook or in work started with `kit.Go`, never ends the process or
  another call.

Environment read by `host.ConfigFromEnv`: `PORT` (8080), `VOQALIZE_GIT_SHA` ("unknown"),
`VOQALIZE_BRAIN_PUBKEYS` (PEM bundle, several keys), `VOQALIZE_ALLOW_UNVERIFIED` ("1" only),
`GEMINI_API_KEY`, `OPENAI_API_KEY`, `GEMINI_BASE_URL`, `OPENAI_BASE_URL` (tests), `BRAINS_DRAIN_TIMEOUT`
(Go duration, 60m). Any `NAME_B64` is decoded into `NAME` first, as `demos/docker-entrypoint.sh` does.

## 2. `kit`: what the demos' Python helpers do

| Go | Python (`demos/voqalize_demos/`) |
|---|---|
| `kit.Patience` = 3, `kit.ConfigureSoon(ctx, s, cfg)` | `configure.py` |
| `kit.HelloFor(name)` | `greeting.py` |
| `kit.Phrase(lang, what)`, `kit.Phrases` | `silent_turn.py` |
| `kit.Landed(ctx, lines...)`, `kit.FallbackLine` | `silent_turn.py` |
| `kit.ScreenState`, `kit.ScreenProse` | `screen.py` |
| `kit.LanguageHold` | `language_hold.py` |
| `kit.SpeechLocale(lang)` | `speech_locale.py` |
| `kit.PyRepr(v)` | Python's `str({...})`, which tools return to the model |
| `kit.Takes(parameter, tool)` | the name of a tool method's one parameter |
| `kit.Go(ctx, name, fn)` | none: starts background work that recovers and logs a panic |
| `kit.ParseJSON`, `Truthy`, `Strip`, `Rejoin`, `Rupees` | Python's own behaviour that several demos rely on |
| `kit.Now()` | the clock a brain reads; stops at `PARITY_NOW` when set (tests only) |
| `kit.StageTurn` | one Stage turn |

Every helper gives the same output as Python for the same input, proven with a table generated by
running the Python code. Landed lines are per turn (Python's ContextVar), so they live in the ctx the
fallback passes down, never on the brain. `kit.PyRepr` takes an ordered map (`kit.Dict`), because Python
keeps key order.

With `BRAINKIT_DETERMINISTIC=1`, a random choice takes the first allowed item. The parity bench patches
Python's `random.choice` the same way. Nothing else changes behaviour under that variable.

## 3. `scripted`: fake model servers

Real HTTP servers speaking the Gemini `streamGenerateContent?alt=sse` and OpenAI `POST /responses`
streaming formats, so a brain runs with its real client and only the base URL changed. They take the
script format of `demos/parity/FORMAT.md` section 2, and record each request.
`scripted.NewGemini(script)` / `scripted.NewOpenAI(script)` return a server with `URL()`, `Requests()`,
`Unused()`, `Err()` and `Close()`. `Err()` reports every mismatch, undeclared tool and unused reply; a test
must check it. A reply's `Hold` stops the stream after n chunks (`NewHold`) or n tool calls
(`NewHoldAfterCalls`) until the test releases it. `Otherwise(answer)` answers requests the script has no reply for.

## 4. `demotest`: what a Go demo's tests start from

The rig that runs one brain with a scripted model, the replay of `testdata/python.json` (recorded from the Python
brain by `demos/bin/pytable.py`), the SDK conformance scenarios, and the checks of generated TypeScript. It checks
`scripted`'s `Err()` itself. See `demos/GO.md`.

- `Call`: `Says`, `Idle`, `Message`, `Redial`; `Begin`, `BeginIn`, `BeginIdle`, `Hears`, `Sees`, `Interrupt`, `Settle`.
- `Demo.Conformance`, also that a brain without a model's key fails; `Demo.FallbackLine(t, silent, line)`.
- `Python.Replay`, which compares parameter names and pictures too, and `Python.LogsNoWords(t, demo, known...)`, with the
  SDK's known lines as `SDKRefusedCall`, `SDKUnknownArgument`, `SDKNumberTooBig`, `SDKUnknownEvent`, `SDKRefusedEvent`.
- `AtOnce(t, demo, work)`, `Inside(demo, wrap)` and `HoldLog(t, message)`, for turns that overlap.

## Rules for every package

Go 1.26, `gofmt`, `go vet`, `go test -race`. Exported names have doc comments. Tests use
`testing/synctest` or channels, never sleeps. No dependency beyond what `voqalize-go` already brings, plus
the standard library. Every log line inside a call uses that call's ctx.
