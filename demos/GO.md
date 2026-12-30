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
- **Same words:** prompts, tool names, parameter names, tool descriptions, schemas, tool results, spoken lines and
  action payloads are byte-equal to Python's.
- **Same frontend:** `actions.gen.ts` made from the Go brain means the same as the committed file, but is not the
  same text. The header differs, and a closed set of strings that Python writes in place is a named type in Go's. The
  shared check (`demotest.Generated`, run by `cmd/brains-go`) leaves out the header and writes the named sets in place
  first; after that every byte must be equal. Do not commit Go's output over the page's file.
- **What the brain believes, what the page is told and what the model is told change in one step.** Hold the brain's
  lock over the check, the change, and the `Dispatch` or `AppendNote` that says it:

  ```go
  b.mu.Lock()
  defer b.mu.Unlock()
  b.AppendNote(submitted) // the model will read it
  b.owed = true           // and the next silence answers it
  return s.Dispatch(ShowThanks{})
  ```

  Turns overlap: one the user talked over can still be in a tool when the next one's runs, and `OnRTVI` runs beside
  both. Let go of the lock in between, and the newer count can reach the page first and the older one last, where it
  stays; or a photo is answered twice. Python has no `await` there, so it cannot happen in Python, and the bench, which
  plays one turn at a time, does not see it. Test it with `demotest.AtOnce` and `demotest.HoldLog`. Patterns:
  `basket.add` in shopping, `brain.tell` in support.
  - **Allowed under the lock:** `Dispatch`, `SendRTVI`, `End`, `kit.ConfigureSoon`, `AppendNote`, `AppendToContext` and
    `SetSystemInstruction`. They change memory and return: none waits for the socket or calls the brain back. The SDK
    has a lock of its own for the context, and never holds it while it calls a tool, a hook, `Tools` or a `Speaker`,
    so the order is always the brain's lock and then the SDK's, and they cannot deadlock.
  - **Nothing else is:** no `Speaker` call, `Respond`, `SayLine`, `Configure`, `CancelSpeech`, model or network call, or
    log line, and no second lock of your own. On Stage, `kit.StageTurn.With` is a lock too: take it first and the
    brain's inside it, everywhere.
  - The model's request is made later, in `Respond`. What the page says between your `AppendNote` and that is read by
    this turn too.
- **Written as Go:** another agent will learn from it. Short files by purpose (`brain.go`, `prompt.go`,
  `tools.go`, `catalog.go`), doc comments that say why, no Python habits. Shared state behind a mutex, since
  app messages and finalizes run beside a turn. Background work only through `kit.Go`.
- **Tests:** `brainkit/demotest` for the replay of Python's answers, the conformance suite and the brain's own
  logic, and `parity check <name> --impl go` with zero differences.

## The steps, in order

`demos/shopping/backend-go` is the pattern. Commands run in `demos/`.

**Other agents work beside you.** Make a folder of your own in the scratchpad for every script, binary, log and Python
environment, and write nothing beside it: names like `env.sh` have been overwritten there. Stop a process by the id you
started it with, never by name (`pkill`, `killall`): that has stopped another agent's run.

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
5. **Tests:** `python.Replay(t, demo)`, `python.LogsNoWords(t, demo, …)`, `demo.Conformance(t)` and, with a
   `kit.FallbackLine`, `demo.FallbackLine(t, …)`. Then your own for what a table cannot hold: talking over a turn or a
   silence (`Begin`, `BeginIdle`, `Hears`, `Interrupt`), also when its tool has run (`scripted.NewHoldAfterCalls`,
   `Sees`), a message during one, a redial with speech still playing, state that two turns share (`AtOnce`).
   Reuse the demo's `*_cases.json`.
6. **Prove the edges:** see "The edges" below. The replay and the bench prove only the paths they take.
7. **Serve it:** add it to `cmd/brains-go/main.go`. The tests there then check `actions.gen.ts`, `scene.gen.ts` and
   `scene.go`.
8. **Check:** `gofmt`, `go vet`, `go test -race -count=20`, then
   `PARITY_GO_CMD=<brains-go binary> uv run python -m parity check <name> --impl go`. Build that binary into
   your own folder (`go build -o <your folder>/brains-go ./cmd/brains-go`): the bench starts it anew for each scenario.
   Break the brain in five places and see a test fail for each, and none of them where the replay already looks.

## The edges

A checker who had not seen the ports broke them in 25 places, as one does by mistake. The bench missed 10: it plays one
call at 10:30 in India, with sensible words and round sums. So ask Python about the rest too.

List every function and every rule that compares, rounds, cuts, sorts, formats or matches, and what holds each to Python.
For those that nothing does, write `edges()` in `testdata/inputs.py`. It asks the real Python functions, thousands of
cases with a fixed seed, and `pytable.py` writes the answers to `edges.json`, one a line. Aim at where the answer changes:
a random case in the middle proves nothing. Keep the file under some 300 KB: many cases to run, the telling ones to keep.

```python
def edges():
    rng = random.Random(7)
    words = texts(rng, ["ढ़ाई", "premium"], 2000)     # cases, NFC and NFD, odd spaces, digits and quotes
    out = {"tier": [[w, catalog.tier(w)] for w in words]}
    out["verdict"] = [[n, rules.verdict(n)] for n in around(3, 10_000)]  # each limit and what is beside it
    out["today"] = []
    for moment in MOMENTS:                          # 18:30 to 24:00 UTC, month and year ends, clock changes
        with at(moment):
            out["today"].append([moment, prompt.today()])
    return out
```

```go
//go:embed testdata/edges.json
var edgesJSON []byte

func TestTierAtItsEdges(t *testing.T) {
	for _, c := range edges.Tier { // var edges struct{ Tier, Verdict, Today []demotest.Case }, demotest.LoadEdges
		var word, want string
		c.Scan(t, &word, &want)
		if got := tier(word); got != want {
			t.Errorf("tier(%q) = %q, want %q", word, got, want)
		}
	}
}
```

A rule that sits inside a tool is asked in a call: `call(tool(…), at="2026-12-08T18:30:00+00:00")` begins it at another
moment, and the step `clock(…)` lets midnight pass during it. In a Go test, `demotest.At` sets the clock.

- [ ] **Dates:** in the demo's own zone, never UTC's or the machine's. At every one of `MOMENTS`.
- [ ] **Limits:** `>` or `>=`: the limit, one less, one more, and a hair (1e-9) to each side.
- [ ] **Money:** half a cent, sums of many small amounts, a guard such as `+ 1e-9`; Python's `round` takes a half to the
      even number, and `:.2f` rounds the binary value. Python's `sum` of floats corrects their error since 3.12, a
      loop does not. A float stays a float, a Decimal a decimal.
- [ ] **Numbers:** zero, negative, very large (12 digits and more), `2.0` beside `2`, and no overflow.
- [ ] **Text:** NFC and NFD of the same letter (`ढ़` is one character or two), case (`İ`, `ß`, `ς`), spaces beyond ASCII,
      digits of other scripts, empty, one character, thousands. Python counts and cuts characters, Go bytes.
- [ ] **Order:** ties stay as they were (`slices.SortStableFunc`), `max` and `min` take the first, and nothing comes out in
      the order of a Go map.
- [ ] **Quotes:** what Python writes with `repr`, `!r` or an f-string of a list goes through `kit.PyRepr`. Try `'`, `"`,
      both, a backslash and a line end.
- [ ] **Nothing there:** missing, `null`, `""`, `[]`, `0` and `False` are six things. See which ones Python's `or`, `is None`
      and `.get` tell apart.
- [ ] **Order of events:** the state changes before the page is told; no goroutine of a hook goes on after it unless
      Python's does; no lock is held over a `Configure`, but for the one below; what the model has read counts as read
      last, and not in a turn that was cut (`ctx.Err()`); and what follows a refused `Configure` is what Python does
      (`Demo.Refuse`). A step done in two halves hides from a test that compares only the end: use `demotest.Contend`
      and look in between, as in the example at `demotest.AtOnce`.
  - **The one exception:** `switching` in payroll_site, insurance and ethics is held while a change of language waits for
    Voqalize's answer. Two changes at once could else leave the brain in one language and the voice in the other. It
    guards nothing else, so only another change of language waits for it: a turn's, a tool's or the page's toggle.
    holidays has no such lock, since it only calls `kit.ConfigureSoon`.

Then break those places on purpose, one at a time, at least five that nothing proved before, and see a test fail for each.
A mistake that stays unseen is a missing case. A difference is Python's to decide, its bugs included: copy one and name it
in a comment.

## What is shared

| For | Use |
|---|---|
| Tests | `brainkit/demotest`, `brainkit/scripted`, `bin/pytable.py` |
| What a tool's parameter is called | `kit.Takes` |
| What tools return | `kit.PyRepr`, `kit.Dict` |
| `session.Init()` in a prompt or kept as the page's state | `kit.ParseJSON`, `kit.Truthy`, `kit.Strip` |
| Searching, comparing and splitting words (Python's `\s` too) | `kit.Lower`, `kit.Casefold`, `kit.Strip`, `kit.Fields` |
| The date | `kit.Now`, never `time.Now`: the bench stops it |
| A silent turn, a language switch, a mirrored screen | `kit.FallbackLine`, `kit.ConfigureSoon`, `kit.ScreenState` |
| Stage in a call | `kit.StageTurn`, `kit.Rejoin` |

## What the SDK's v0.4.0 says for you

- **Defaults and limits** are tags: `default:"1"`, `default:"null"`, `default_factory:"[]"`, `limits:"ge=1,le=20"`. The
  model may leave the field out, and the page is still always sent it, so an action that is also a tool's arguments is
  one struct. Do not add `omitempty` to it. A struct you build in Go starts at Go's zero values, not at these.
- **`kit.Takes("action", tool)`** (`Tool.Param`) gives a Gemini tool's parameter Python's name; `voice.FlatParams` is for
  a Python tool with plain parameters.
- **A closed set** is a type with a `JSONSchemaEnum` method. A tool and an app event both refuse any other value, `""`
  included.
- **A computed description** comes from `JSONSchemaFieldDescriptions()`. Use it also for a text with a backquote,
  which a tag in backquotes cannot hold.
- **`//voqalize:nodoc`** in a type's doc comment keeps its comments for Go readers. Without it, those on an action and its
  fields go into the page's file. That file never takes the `jsonschema` tag, so write such a description twice.
- **A redial that goes on with the old brain** calls its `ForgetUnfinalized(s)` in `OnSessionStart`: what the old socket
  spoke is then not mixed up with what the new one does.

## Traps in the SDK

- **`voqalize types` finds an action** by its `ActionName` method or a direct `Dispatch`, not through a helper. Give
  every action the method. Events come out in the order they are declared.
- **`StageEvent.By` is empty** when the page leaves it out, where Python says `visitor`.
- **Only the `*Session` a hook was handed knows its turn.** A stored one sends actions without it.
- **`strings.ToLower`, `TrimSpace` and `Fields` are not Python's `lower()`, `strip()` and `split()`.** Go does not take
  U+001C to U+001F for spaces, turns `İ` into a plain `i` (so `İphone` finds iPhones, and in Python nothing), and never
  writes the final sigma `ς`. `strings.EqualFold` is not `casefold()`: it does not know that `ß` is `ss`. Use `kit.Lower`,
  `kit.Strip`, `kit.Fields` and `kit.Casefold`, which are held to Python for every code point.
- **`regexp` has no lookaround,** and `\d \w \s \b` are ASCII. `kit.Dict` is for `PyRepr`, not for `json.Marshal`.

**Known limits, left as they are:** whole numbers from the model that no price reaches. Above 2^53 Google's Go client
rounds them (9007199254740993 arrives as 9007199254740992), and above 2^63, such as 1e20, one does not fit Go's `int`,
so the tool refuses a number Python takes when it is written out in digits. Do not work around either. In realty_crm,
input that its app does not send: `İ` or `ı` in a goodbye, `²` in a phone number, amounts such as 1e-9 rupees, a call's
time in another form than `YYYY-MM-DDTHH:MM:SS`, and an `origin` in `REALTY_CRM_MINT` that is no text.

**Open:** whether the bench may ignore the order of a `configure` and a tool's `turn_step`.

## Never log what a person said or typed

Log counts, lengths, tool names, and an id once you have found it in your own data: one the model wrote may be anything.
Not the words, search text, names, numbers or form values, not what the agent said, and not an error whose text may
quote them. Python demos sometimes do; do not copy that. Logs are kept for months, and a read-back of someone's phone
number is personal data.

`python.LogsNoWords(t, demo)` puts a made-up name and number in every value of the recording, refused ones too, and
looks for them in the log. The SDK still logs some of what it refuses: pass those lines, `demotest.SDK…`, and no line of
the brain's own.
