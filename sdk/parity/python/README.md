# Python side of the parity bench

The scripts here run the pinned Python SDK (`../PIN`, with its `gemini`,
`openai` and `litellm` extras) and write the files every other language is
measured against. Paths below are relative to `sdk/parity`:

| Script | Writes | What |
|---|---|---|
| `surface.py` | `surface/python.json` | every public module, class, member, function, constant, enum value, CLI command and flag, found by runtime introspection |
| `golden.py` | `golden/frames.json` | one case per wire frame shape: constructor fields as JSON and the hex bytes `WireSerializer` writes; every case must round-trip through the SDK's own deserializer or the script fails |
| `stage_gen.py` | `stage/expected/` | Python's own `voqalize stage gen`, `stage check`, `types --scene` and `stage schema` on every spec of `stage/specs/`, plus each spec's `model_dump` tree and canonical text, for other languages to compare byte for byte |
| `corpora.py` | `corpora/` | runs every generator in `corpora/` |
| `cases_runner.py` | `results/python/frames.json` (`--write`) | layer 3: runs every `cases/*.json` through `run_session` with the scripted brain (`brains/python/scripted.py`) on a virtual clock; `--record` fills a case's `expect` from what Python did (review the diff). Also a pytest module |
| `stage_runner.py` | `results/python/stage.json` (`--write`) | layer 4: runs every `stage/cases/*.json` through the Stage director (`voqalize.sdk.stage.Stage`) on a fake clock, recording speech, dispatches, callbacks, returns and log lines; `--record` as above |
| `contract_runner.py` | `results/python/contract.json` (`--write`) | layer 5: runs every `contract/*.json` through `GeminiBrain` and `OpenAIBrain` with a scripted client. `contract_digests.json` holds a digest of every run: `--record` writes it, `--check` compares |
| `test_runners.py` | nothing | tests of the three runners with made-up sessions: one that raises, one that hangs, results that are wrong in one place |

All are deterministic and hermetic: they delete every `VOQAL*` environment
variable before importing the SDK, so the same SDK gives byte-identical files
on any machine.

## Regenerate

From `sdk/parity`, with [uv](https://docs.astral.sh/uv/):

```sh
make venv            # .venv with the pinned SDK
make python          # surface/python.json, golden/frames.json, stage/expected/, python/contract_digests.json
make corpora         # corpora/
make python-results  # results/python/, not committed
```

`--check` on the first four scripts and `contract_runner.py` writes nothing and exits 1 when the committed file
is stale (`make check-data` and CI use this).

## Moving the pin

Edit `PIN`, then recompile the lock and regenerate everything:

```sh
echo "voqalize-agent-sdk[gemini,litellm,openai]==$(cut -d= -f3 PIN)" \
  | uv pip compile --python-version 3.12 --universal --generate-hashes \
      --custom-compile-command "see python/README.md" - -o python/requirements.txt
```

## Reading the output

`python.json` ids are the shortest public import path; other public paths of
the same object are in `aliases`. Members inherited from an SDK base class are
listed under each subclass too (inherited from stdlib, pydantic or `Enum`
bases are not). Properties and `self.x` attributes are kind `attribute`;
dataclass and pydantic fields are kind `field`. Beyond `__all__`, the surface
lists documented names (`DOCUMENTED`), every SDK class or alias reachable from
a listed signature, field, base or constant (printed as "listed by
reachability", with the functions a reached module's `__all__` exports),
container/operator dunders, `__str__`/`__repr__` written in SDK source,
`VoiceCore`'s provider-layer hooks, and the `voice` helpers provider layers
use (`VoiceCore._invoke_tool`, `voice._RETRY_TEXT`, ...). Class signatures name
generic bases with their arguments (`class(Brain, Generic[M, R])`). A class's `value` holds its Action/AppEvent wire name and pydantic
`model_config`; field constraints follow the type in brackets. The contract's
"What Python counts as public" has the full rules. CLI ids are the command line
as typed: `cli:voqalize stage gen --py`, `cli:python -m voqalize.conformance
--timeout`; a positional is `<dest>`. argparse's own `-h/--help` is left out.

In `frames.json`, `fields` are constructor keyword arguments (left out means
default). Enum fields (`code`, RTVI `type`, `capabilities`) hold the enum
value. In the config fields typed `Voice | str` and `Language | str`, a JSON
string is passed as a string and `{"enum": "Language", "value": "hi"}` is the
enum member: they encode differently (`tts.language` vs `tts.language_tag`).
`init` and RTVI `data` keep the key order written in the file, because the SDK
writes them with `json.dumps` defaults (insertion order, `", "`/`": "`
separators, `\uXXXX` escapes for non-ASCII) and that text is in the bytes.

Every round-trip case also has `decoded`: what the SDK's strict `deserialize`
returns for `hex`, every frame field, enums (`Voice`/`Language` too) as their
plain value. The script fails unless `decoded` re-encodes to `hex` (a
`Language` member on `tts`, which decodes to its plain tag, is put back as the
member for that check).

Cases named `decode_*` are decode-only (`"decode_only": true`): bytes built by
hand with the pb2 module for what a newer Voqalize may send. Their `expect` /
`expect_error` (strict `deserialize`) and `expect_lenient` /
`expect_lenient_error` (lenient `deserialize_message`, only when it differs)
are what the SDK returned when the script ran; see the contract's
"Decode-only cases".
