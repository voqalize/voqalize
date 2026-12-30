# The shared parity bench. Run these in sdk/parity. See AGENTS.md and CONTRACT.md.
#
#   make venv             .venv with the pinned Python SDK (PIN, python/requirements.txt)
#   make python           regenerate what Python writes: surface/python.json, golden/frames.json, stage/expected/,
#                         python/contract_digests.json
#   make corpora          regenerate corpora/ (python/corpora.py)
#   make python-results   run Python on every shared case -> results/python/{frames,stage,contract}.json
#   make check-data       fail if a committed Python file is stale, or Python fails a case; first the runners' own tests
#   make test             the judge's own tests
#   make selfcheck        the judge finds Python the same as itself, and finds every spoiled copy
#                         (needs python-results)
#   make check-go GO_SDK=PATH
#                         this judge and the Go SDK's own judge agree on Go, item by item
#                         (needs python-results; PATH is a checkout of voqalize-go, only read)

UV     ?= uv
PYTHON ?= 3.12
PY     := .venv/bin/python

export PYTHONDONTWRITEBYTECODE = 1
# The repo's go.work does not list this module.
export GOWORK = off

.PHONY: venv python corpora python-results check-data test selfcheck check-go

# Rebuilt when the pinned requirements change.
.venv/.installed: python/requirements.txt PIN
	$(UV) venv --allow-existing --python $(PYTHON) .venv
	$(UV) pip install --python $(PY) -r python/requirements.txt
	touch $@

venv: .venv/.installed

python: venv
	$(PY) python/surface.py
	$(PY) python/golden.py
	$(PY) -I python/stage_gen.py
	$(PY) -I python/contract_runner.py --record

corpora: venv
	$(PY) python/corpora.py

# What Python did, never a verdict: the judge compares it with each case.
python-results: venv
	$(PY) python/cases_runner.py --write
	$(PY) -I python/stage_runner.py --write
	$(PY) -I python/contract_runner.py --write

# Without --write the two case runners fail on a case Python does not pass.
check-data: venv
	$(PY) -I python/test_runners.py
	$(PY) python/surface.py --check
	$(PY) python/golden.py --check
	$(PY) -I python/stage_gen.py --check
	$(PY) python/corpora.py --check
	$(PY) python/cases_runner.py
	$(PY) -I python/stage_runner.py
	$(PY) -I python/contract_runner.py --check

test:
	test -z "$$(gofmt -l cmd internal)"
	go vet ./...
	go test ./...

selfcheck:
	go run ./cmd/selfcheck

check-go:
	test -n "$(GO_SDK)"
	go run ./cmd/checkgo -go "$(GO_SDK)"
