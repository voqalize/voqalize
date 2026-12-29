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
- **Same frontend:** `actions.gen.ts` made from the Go brain means the same as the committed file, but is not the
  same text. The header differs, and a closed set of strings that Python writes in place is a named type in Go's. The
  shared check (`demotest.Generated`, run by `cmd/brains-go`) leaves out the header and writes the named sets in place
  first; after that every byte must be equal. Do not commit Go's output over the page's file.
- **State and its screen command are one step.** Where a brain changes something of its own and tells the page the
  result (a count, a cart, a form, a step), hold the lock over the check, the change and the `Dispatch`:

  ```go
  b.mu.Lock()
  defer b.mu.Unlock()
  b.ids = append(b.ids, id)
  return len(b.ids), show(len(b.ids)) // show only dispatches
  ```

  Turns overlap: one the user talked over can still be in a tool when the next one's runs. Let go of the lock between
  the change and the `Dispatch`, and the newer count can go out first and the older one last. The page keeps the last it
  is sent, so it stays wrong. Python has no `await` there, so it cannot happen in Python, and the bench, which plays one
  turn at a time, does not see it. The first shopping port did this in 94 of 600 sequences. Pattern: `basket.add` in
  shopping, and `overlap_test.go`, which holds one tool half-way without a sleep.
  - `Dispatch`, `SendRTVI` and `End` are safe under a lock. They put a frame in the session's queue in memory and
    return: they do not wait for the socket, however slow the other side, and do not call the brain back.
  - Nothing else is. Never hold the lock over a `Speaker` call, `Configure`, `CancelSpeech`, a model or network call,
    or a log line, and take no second lock under it. On Stage, `kit.StageTurn.With` is a lock too: take it first and
    the brain's inside it, everywhere.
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
   `PARITY_GO_CMD=<brains-go binary> uv run python -m parity check <name> --impl go`. Build that binary to a path only
   you use (`go build -o <your own folder>/brains-go ./cmd/brains-go`): the bench starts it anew for each scenario, and
   in a shared folder another agent once overwrote it in the middle of a check. Break the brain in five places
   and see a test fail for each.

## What is shared

| For | Use |
|---|---|
| Tests | `brainkit/demotest`, `brainkit/scripted`, `bin/pytable.py` |
| What tools return | `kit.PyRepr`, `kit.Dict` |
| `session.Init()` in a prompt or kept as the page's state | `kit.ParseJSON`, `kit.Truthy`, `kit.Strip` |
| Searching and comparing words | `kit.Lower`, `kit.Casefold`, `kit.Strip`, `kit.Fields` |
| The date | `kit.Now`, never `time.Now`: the bench stops it |
| A silent turn, a language switch, a mirrored screen | `kit.FallbackLine`, `kit.ConfigureSoon`, `kit.ScreenState` |
| Stage in a call | `kit.StageTurn`, `kit.Rejoin` |

## Traps in the SDK

- **A field optional for the model and always sent to the page** needs two types: `omitempty` does both. **Do not
  copy shopping's `openFaqTool`,** a second type of the same name inside a function with an embedded interface. It is a
  stopgap: the SDK is getting a `default:"null"` tag (its branch `feat/schema-parity`), with which one struct does. If
  your port needs this before the tag is in, tell the orchestrator.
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
- **`OnRTVI` runs beside a turn,** so the rule above on state and its screen command holds for it too, stale check
  included.
- **After a redial, units nobody finalized stay in the old brain's queue** and the next finalize goes to the wrong
  one. Before the old brain goes on, call its embedded `OnFinalize` for each with the whole text.
- **`strings.ToLower`, `TrimSpace` and `Fields` are not Python's `lower()`, `strip()` and `split()`.** Go does not take
  U+001C to U+001F for spaces, turns `İ` into a plain `i` (so `İphone` finds iPhones, and in Python nothing), and never
  writes the final sigma `ς`. `strings.EqualFold` is not `casefold()`: it does not know that `ß` is `ss`. Use `kit.Lower`,
  `kit.Strip`, `kit.Fields` and `kit.Casefold`, which are held to Python for every code point.
- **`regexp` has no lookaround,** and `\d \w \s \b` are ASCII. `kit.Dict` is for `PyRepr`, not for `json.Marshal`.

**Known limits, left as they are:** whole numbers from the model that no price reaches. Above 2^53 Google's Go client
rounds them (9007199254740993 arrives as 9007199254740992), and above 2^63, such as 1e20, one does not fit Go's `int`,
so the tool refuses a number Python takes when it is written out in digits. Do not work around either.

**Open, to be settled before the ports that need it:** defaults and limits in tool schemas (all but shopping,
lead_qual and interview_bot), and whether the bench may ignore the order of a `configure` and a tool's `turn_step`.

## Never log what a person said or typed

Log ids, counts, lengths and tool names. Not the words, search text, names, numbers or form values, not what the agent
said, and not an error whose text may quote them. Python demos sometimes do; do not copy that. Logs are kept for
months, and a read-back of someone's phone number is personal data. Add a test that runs a call with a made-up name and
number and finds neither in the log.
