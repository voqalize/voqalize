# Go demo brains: the rules for a port

A Go demo is a port of the Python brain in `demos/<name>/backend/`. The recording in `demos/parity` decides
whether it is right, not opinion. The orchestrator owns this file.

- **Where:** `demos/<name>/backend-go/`, package `<name>` (underscores removed), one module for all Go demos at
  `demos/go.mod` (`github.com/voqalize/voqalize/demos`), which uses `go/brainkit` through `go.work` locally and
  a `replace` in `demos/go.mod`. `node_modules` and `dist` are listed in go.mod's `ignore`.
- **Each package exports** `var Brain = host.Brain{Name: "<name>", New: ...}`. `demos/cmd/brains-go/main.go`
  lists every brain by hand; a test fails when the list and the `backend-go` folders differ.
- **Same data:** read the Python demo's own data files with `go:embed` where they are files. `go:embed` cannot
  reach `../data`, so a small Go file in `demos/<name>/` embeds them for the brain. Where the data is Python code,
  port it and prove it equal with a generated comparison, never by eye.
- **Same words:** prompts, tool names, tool descriptions, schemas, tool results, spoken lines and action payloads
  are byte-equal to Python's. The one known difference is Gemini's `args` parameter name.
- **Same frontend:** `actions.gen.ts` made from the Go brain equals the committed file apart from its header line.
- **Written as Go:** another agent will learn from it. Short files by purpose (`brain.go`, `prompt.go`,
  `tools.go`, `catalog.go`), doc comments that say why, no Python habits. Shared state behind a mutex, since
  app messages and finalizes run beside a turn. Background work only through `kit.Go`.
- **Tests:** `brainkit/demotest` for the replay of Python's answers, the conformance suite and the brain's own
  logic, and `parity check <name> --impl go` with zero differences.

## The steps, in order

`demos/shopping/backend-go` is the pattern. Commands run in `demos/`.

1. **Read** the Python brain and its scenarios (`parity/scenarios/<name>`, `parity/covers`).
2. **Ask Python first.** Write `backend-go/testdata/inputs.py`: every tool with each kind of argument it tells
   apart, each app message, idle level and language, the inits that change the call, and `tables()` for data and
   pure functions. Then `uv run --frozen --python 3.12 python bin/pytable.py <name>` writes `python.json`. Leave out
   arguments Python refuses, but for one of a kind: only that both refuse is compared.
3. **Actions:** `actions.go`. On Stage also
   `go tool voqalize stage gen <name>/frontend/src/stage/scene.json --go-package scene --go <name>/backend-go/scene/scene.go`,
   a package of its own because it exports names like `Go`, `Set` and `Line`.
4. **The brain:** `catalog.go`, `prompt.go`, `tools.go`, `brain.go`, with long texts and data written from Python by
   a script.
5. **Tests:** `demotest.Demo{Brain, Model}`, `python.Replay(t, demo)`, `demo.Conformance(t)`, and your own for what a
   table cannot hold: talking over a turn (`Begin`, `Hears`, `Interrupt`), a message during one, a redial with speech
   still playing, state that two turns share. Reuse the demo's `*_cases.json`.
6. **Serve it:** add it to `cmd/brains-go/main.go`. The tests there then check `actions.gen.ts`, `scene.gen.ts` and
   `scene.go`.
7. **Check:** `gofmt`, `go vet`, `go test -race -count=20`, then
   `PARITY_GO_CMD=<brains-go binary> uv run python -m parity check <name> --impl go`. Break the brain in five places
   and see a test fail for each.

## What is shared

| For | Use |
|---|---|
| Tests | `brainkit/demotest`, `brainkit/scripted`, `bin/pytable.py` |
| What tools return | `kit.PyRepr`, `kit.Dict` |
| `session.Init()` in a prompt or kept as the page's state | `kit.ParseJSON`, `kit.Truthy`, `kit.Strip` |
| The date | `kit.Now`, never `time.Now`: the bench stops it |
| A silent turn, a language switch, a mirrored screen | `kit.FallbackLine`, `kit.ConfigureSoon`, `kit.ScreenState` |
| Stage in a call | `kit.StageTurn`, `kit.Rejoin` |

## Traps in the SDK

- **A field optional for the model and always sent to the page** needs two types: `omitempty` does both. A second
  type of the same name, local to a function, keeps the schema's title (shopping's `openFaqTool`).
- **Defaults:** a schema can only state Go's zero value. A Python default such as `"other"` or `1`, `ge`/`le`,
  `min_length`, and a list from `default_factory` all come out different, and the brain has to apply them itself.
  An optional or titled Literal is titled by its Go type in an OpenAI tool. See the open question below.
- **Doc comments on an action or its fields are copied into the page's file.** Put a note for Go readers apart from
  the declaration.
- **A field's description is written twice:** the model reads the `jsonschema` tag, the page's file the comment.
- **A tag cannot be computed.** Write out the list, and hold it to the data with a test.
- **`voqalize types` finds an action** by its `ActionName` method or a direct `Dispatch`, not through a helper. Give
  every action the method. Events come out in the order they are declared.
- **An app event's closed set is not checked** by `AppEvents.Parse`: `"tab": "zzz"` arrives. Python drops it. Check it.
- **`StageEvent.By` is empty** when the page leaves it out, where Python says `visitor`.
- **Only the `*Session` a hook was handed knows its turn.** A stored one sends actions without it.
- **`OnRTVI` runs beside a turn.** Python's tool bodies have no `await`, so there nothing comes between a check and a
  change. Hold one lock over stale check, change and dispatch.
- **After a redial, units nobody finalized stay in the old brain's queue** and the next finalize goes to the wrong
  one. Before the old brain goes on, call its embedded `OnFinalize` for each with the whole text.
- **`regexp` has no lookaround,** and `\d \w \s \b` are ASCII. `kit.Dict` is for `PyRepr`, not for `json.Marshal`.

**Open, to be settled before the ports that need it:** defaults and limits in tool schemas (all but shopping,
lead_qual and interview_bot), and whether the bench may ignore the order of a `configure` and a tool's `turn_step`.
