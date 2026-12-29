# Go demo brains: the rules for a port

A Go demo is a port of the Python brain in `demos/<name>/backend/`. The recording in `demos/parity` decides
whether it is right, not opinion. The orchestrator owns this file.

- **Where:** `demos/<name>/backend-go/`, package `<name>` (underscores removed), one module for all Go demos at
  `demos/go.mod` (`github.com/voqalize/voqalize/demos`), which uses `go/brainkit` through `go.work` locally and
  a `replace` in `demos/go.mod`. `node_modules` and `dist` are listed in go.mod's `ignore`.
- **Each package exports** `var Brain = host.Brain{Name: "<name>", New: ...}`. `demos/cmd/brains-go/main.go`
  lists every brain by hand; a test fails when the list and the `backend-go` folders differ.
- **Same data:** read the Python demo's own data files with `go:embed` where they are files; where the data is
  Python code, port it and prove it equal with a generated comparison, never by eye.
- **Same words:** prompts, tool names, tool descriptions, schemas, tool results, spoken lines and action payloads
  are byte-equal to Python's. The one known difference is Gemini's `args` parameter name.
- **Same frontend:** `actions.gen.ts` made from the Go brain equals the committed file apart from its header line.
- **Written as Go:** another agent will learn from it. Short files by purpose (`brain.go`, `prompt.go`,
  `tools.go`, `catalog.go`), doc comments that say why, no Python habits. Shared state behind a mutex, since
  app messages and finalizes run beside a turn. Background work only through `kit.Go`.
- **Tests:** ordinary Go tests with `brainkit/scripted` for the brain's own logic, the SDK conformance suite, and
  `parity check <name> --impl go` with zero differences.
