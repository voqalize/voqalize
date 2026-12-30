# sdk/parity

The shared bench that holds every other Voqalize SDK to the Python one: the cases, Python's results and the judge.
**`CONTRACT.md` is the specification.** Read the section of the layer you touch.

## Rules

- **Python is the reference.** Its release is pinned in `PIN`. A case that Python fails is a wrong case. Never change a
  case to make another language pass.
- **Nothing here belongs to one language.** No results, no accepted differences, no runners. Those are in each SDK's repo:
  its overlay (`differs.yaml`), its pins, its interface map and its runners. What is about one language here is only its
  kind table in `cmd/report/languages.go` and the notes in brackets in `CONTRACT.md`.
- **Runners record, the judge decides.** A case that did not run is an error, unless the overlay marks the whole layer
  pending.
- A change to a case or a format reaches the other SDKs when they move their pin of this folder. Python pull requests are
  never held up by another language's results.
- When you change the judge, break something on purpose: a test, `make selfcheck` or `make check-go` must fail.
- Ruff settings for this folder are in `ruff.toml` here. The repo's checks (`ruff`, `pyright`) cover these files too.

## Before you push

`make check-data`, `make test`, `make python-results selfcheck`. After a change to the judge or the cases also
`make check-go GO_SDK=<a checkout of voqalize-go>`. The workflow `.github/workflows/parity.yml` runs all four.

## Add a case

Write the JSON in the layer's format. Fill `expect` from Python: `.venv/bin/python python/cases_runner.py --record`, or
`python/stage_runner.py --record`. Read what it recorded against what the case claims. A contract script
holds claims instead: write them, then `.venv/bin/python -I python/contract_runner.py --record` for its digests. Then
`make check-data`.

## Move to a new Python release

Change `PIN` and `python/requirements.txt`, then `make python corpora`, `--record` both runners and read every change.
`internal/contract/retry.txt` holds the SDK's retry note; a test fails when it is out of date.

## Add a language

1. Add its kinds and name to `languages.go`, with tests like `node_test.go`, and to the table in `CONTRACT.md`.
2. In its own repo: a lister, a map, an overlay with every layer pending, then one runner at a time.
3. Run the judge from a checkout of this folder at a fixed commit.

## What stayed in the Go repo

This bench comes from `parity/` of voqalize/voqalize-go, which still has its own copy. It kept everything that tests Go:
the runners, the lister `gosurface`, the Go brains, Go's surface, map, results and pins, two generators of Go tables, and
`cmd/calls`, which runs whole calls for Go. Which program does that for the next language is not decided; `cmd/relay`,
the recorder it needs, is here.

Layer 6 (tool schemas) has a name and no content yet.
