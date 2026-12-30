# Parity bench formats

The bench proves that another language's Voqalize SDK behaves as the Python SDK, which is always the reference. This
folder is the shared half: the cases, what Python does with them, and the judge. It holds no language's results, marks
or runners: each SDK keeps those in its own repo.

The Python release is pinned in `PIN` (`voqalize-agent-sdk==0.18.0`). The wire definition is
`proto/voqalize/frames/frames.proto` of this repo. Where a rule has a note in brackets such as "(Go: …)", it says how the
Go SDK's runner, the first one written, meets it; the runners are in voqalize/voqalize-go, `parity/`.

| Layer | Name | Shared data | Python's side | A language's result |
|---|---|---|---|---|
| 1 Interface | `surface` | `surface/python.json` | `python/surface.py` | its surface JSON and its map |
| 2 Wire | `wire` | `golden/frames.json` | `python/golden.py` | `wire.json` |
| 3 Frame behavior | `frames` | `cases/*.json` | `python/cases_runner.py`, `brains/python/scripted.py` | `frames.json` |
| 4 Stage | `stage` | `stage/cases/*.json`; code generator: `stage/specs` to `stage/expected` | `python/stage_runner.py`, `python/stage_gen.py` | `stage.json` |
| 5 Ready-made brains | `contract` | `contract/*.json` | `python/contract_runner.py` | `contract.json` |
| 6 Tool schemas | `schemas` | none yet | none yet | none yet |
| 7 Whole calls | `calls` | `brains/python/brain.py`, `cmd/relay` | the conformance kit | `calls.json` |

`corpora/` holds more Python-made data for a language's own unit tests, made by `python/corpora.py`; the judge does not
read it. `corpora/brainjwt` cannot be made twice (its keys are new each time), so its check asks the SDK again about the
committed tokens instead.

Python's own results for layers 3, 4 and 5 are written by `make python-results` to `results/python/` and are not
committed. A runner records what happened and never judges. A frame or Stage case holds what Python did as its `expect`;
a contract script holds only claims, so `python/contract_digests.json` has a digest of each of Python's runs, and
`make check-data` fails when one changes.

## Commands

| Command, in this folder | What it does |
|---|---|
| `make venv` | the pinned Python SDK in `.venv` |
| `make python`, `make corpora` | regenerate what Python writes |
| `make check-data` | fails when a committed Python file is stale or Python fails a case; first the runners' own tests |
| `make python-results` | Python's results, for the judge |
| `make test` | the judge's own tests |
| `make selfcheck` | Python's results as a made-up Node: all the same; then one thing spoiled at a time: always an error |
| `make check-go GO_SDK=PATH` | this judge and the Go SDK's own judge give Go the same verdict, item by item |

The folder is a Go module of its own. The repo has a `go.work` that does not list it, so run Go here with `GOWORK=off`.

## The judge (`cmd/report`)

```
report -lang node -overlay parity/differs.yaml -pins parity/pins -map parity/surface.yaml \
       -surface parity/surface/node.json -results parity/results
       [-out parity/report.md] [-verdicts FILE] [-shared DIR] [-python-results DIR]
```

- `-lang`: `go` or `node`. A language is a kind table, a name and a flag format in `cmd/report/languages.go`.
- `-results`: the folder with one `<name>.json` per layer.
- `-shared`: this folder; default, the one the judge was built from. `-python-results`: default `<shared>/results/python`.
- `-out`: the Markdown report. `-verdicts`: each item's verdict as JSON, by layer.
- Exit 0 only when there is no error. An unreadable or malformed input is an error too; the report is written whenever the
  inputs could be read. Output has no times and is sorted, so the same inputs give the same bytes.

The verdicts of a case:

| Verdict | Meaning | Error |
|---|---|---|
| `same` | as Python, or as an accepted rule says | no |
| `exempt` | different, accepted by the overlay, and exactly as pinned (or, on the wire, left out) | no |
| `n/a` | layer 5: the script is left out by the overlay | no |
| `pending` | the whole layer is marked pending | no |
| `differs` | anything else that is not Python's result | yes |
| `missing` | no result | yes |

**A case that did not run is an error.** A missing results file, a missing case, a file or script listed as pending inside
a results file, two results of one case and a result of no case are all errors. So is a result from another `source` than
the overlay's. Python must match every case itself: if it does not, the case or the pin is wrong.

**A runner in trouble is an error.** A runner writes what went wrong around a case (an exception or rejection nobody
caught, a case it could not run) as a text that starts with `[runner]`, in a log, as `ended`, or as a wire case's `error`. A result that holds one
is `differs`, whatever the overlay accepts or pins, and also where Python's decode fails: a codec that crashed has not
refused the bytes.

**Nothing in a file goes unread.** Every JSON file is one document in UTF-8, with no unknown key, no repeated key at any
depth and each key in its exact letters; else the judge stops at it. (In `wire.json` a wrong key is reported as an error
and the rest is judged.) Half of a surrogate pair is allowed only in Stage results, where Python's text can hold one. The
folders are held to the same: `<results>` holds only `wire`, `frames`, `stage`, `contract`, `schemas` and `calls`
`.json`, `<pins>` only the folders `wire`, `frames`, `stage` and `contract`, each with `.json` files only.
`.gitkeep` and `.gitignore` may be there.

**Numbers are compared by their exact value, everywhere.** `1`, `1.0` and `10e-1` are equal. `9007199254740993` is not
`9007199254740992`, though a float64 holds both as one. `-0.0` is not `0`.

**A source is a whole name.** It is the overlay's `source`, alone or followed by a space or `@` and a version:
`@voqalize/agent-sdk@1.0.0` is `@voqalize/agent-sdk`, `@voqalize/agent-sdk-go@1.0.0` is not.

## The overlay (a language's `differs.yaml`)

```yaml
language: node
source: "@voqalize/agent-sdk"          # the source of its surface and results (a version may follow)
layers:                                # a layer with no runner yet; anything not listed must have results
  stage: {pending: 2, reason: "Stage arrives in phase 2"}
rules:                                 # a difference that touches many cases
  json_text_by_value: {reason: "JSON.stringify writes the same values"}
wire:                                  # per golden case
  configure_tts_language_hi: {part: encode, status: left_out, reason: "there is no Language enum"}
  session_start_init_numbers: {part: both, status: differs, reason: "numbers are rounded"}
frames:                                # per case
  some_case: {reason: "why it may differ"}
stage: {}
contract:                              # per script: an engine, or left_out
  some_script: {gemini: {reason: "why it may differ"}}
  a_sync_tool_is_refused: {left_out: {reason: "there are no synchronous tools"}}
```

- Unknown keys, repeated keys and a second YAML document make the file unreadable. A name that is not in the bench is an
  error. Every reason has at least 8 visible characters.
- **`layers`**: `pending` is the phase, 1 to 4. The report lists the layer by name with its phase. Results for a pending
  layer are an error: remove the mark. The interface cannot be pending as a whole. Entries for a pending layer's cases are
  allowed.
- **An accepted difference is pinned.** `pins/<layer name>/<case>.json` is the language's own result of that case, as it
  stands in the results file (for `contract`, `<script>.<engine>.json`). The result must equal its pin by the layer's
  comparison (on the wire: the same bytes, the same decoded value). These are errors: no pin, another result than the pin,
  a pin that nothing accepts, and an accepted case that is now the same.
- **`wire`**: `part` is `encode`, `decode` (strict and lenient) or `both`. `left_out`: the SDK does not do this part, and
  its result must hold nothing for it. `differs`: pinned.

### Rules

A rule accepts one kind of difference everywhere. A language that does not turn it on is held to Python exactly.

- **`json_text_by_value`** (layer 2, encode): the JSON text in `SessionStart.init` and `RTVIFrame.data` may be spelled in
  another way: spaces, escapes, `1` for `1.0`. The values must be equal, numbers by their exact value. Named keys keep
  their order; whole-number keys (`"10"`) may move, since a JavaScript object lists those first. Every byte outside that
  text is compared, its length included. The report counts the cases this touched.
- **`spoken_text_at_debug`** (layer 4): the Stage's INFO lines that hold what was said, a move's arguments or a value from
  the page must be logged at DEBUG, with the same words. At INFO they are then a difference, and so is any other line that
  changed its level. The lines: a cue and its sentence, a move and its arguments, a landing line, an outcome with the
  page's own words after the colon, an unkept promise, what the agent may speak, a dropped cue, an unknown move, a
  backstop sentence, and hello with the page's address. `spokenLines` in `cmd/report/rules.go` is the list.

## Surface JSON (one schema for every language)

```json
{
  "language": "python",
  "source": "voqalize-agent-sdk 0.18.0",
  "items": [
    {"id": "voqalize.sdk.Brain.on_user_message",
     "kind": "method",
     "parent": "voqalize.sdk.Brain",
     "signature": "async (self, session: Session, message: UserMessage) -> AsyncIterator[Speech]"
    }
  ]
}
```

- `language`: `"python"`, or the language's id.
- `source`: `"voqalize-agent-sdk 0.18.0"` for Python; for another language
  its package, then its version (`"github.com/voqalize/voqalize-go@dev"`).
- Item fields:
  - `id` (string, unique).
  - `kind`: one of `module class interface struct function method field
    attribute constant enum enum_value exception type cli_command cli_flag`.
  - `parent`: id of the enclosing item, `null` at top level. When not null it
    must be another item's id.
  - `signature`: normalized text, `""` if n/a.
  - `value` (optional): enum/constant literal value as text; omitted otherwise.
  - `aliases` (optional, Python): other public import paths of the same name.
  - `stub` (optional, never in Python's): `true` when the item is there but not
    written: it only says that it is not implemented. Allowed on `function`,
    `method`, `field`, `attribute`, `class`, `constant`, `cli_command` and
    `cli_flag`.
- No other fields: the report decodes these files strictly.
- `items` must be non-empty (empty or missing is an **input** error).
- `items` sorted by `id`; output is deterministic (same input, byte-identical
  file), 2-space indent, trailing newline.
- Python ids are the dotted import path where the name is publicly exported
  (the shortest public path; a name re-exported in several public modules is
  listed once, at its canonical module, with the other paths in `aliases`).
  An alias is not an id: a map's keys must be the canonical id.
- Go ids: `<pkgpath-relative-to-module>.<Name>[.<Member>]`, root package
  written `voqalize`, e.g. `voqalize.Brain.OnUserMessage`, `voqalize/stage.Move`.
- A lister must fail when a listed item names a type that it does not list, and
  when it finds public API that it cannot read. How each language's lister does
  that is described in its own repo.

### What Python counts as public

Modules: `voqalize.sdk`, `voqalize.sdk.wire`, `voqalize.sdk.stage`,
`voqalize.sdk.voice`, `voqalize.sdk.gemini`, `voqalize.sdk.openai`,
`voqalize.sdk.litellm`, `voqalize.sdk.gemini_interactions`,
`voqalize.sdk.actions`, `voqalize.sdk.app_events`, `voqalize.sdk.events`,
`voqalize.sdk.session`, `voqalize.sdk.brain`, `voqalize.conformance`, plus any
other non-underscore submodule found by walking the package (each module
walked is listed as kind `module`).

- Module public names = `__all__` if defined, else names not starting with `_`
  that are defined in that module (not imported).
- Documented names: module-level names the public docs use in code although no
  `__all__` exports them are public too. They are an explicit, commented
  allowlist in `surface.py` (`DOCUMENTED`), each with its doc citation; today
  `voqalize.sdk.brain.REQUEST_TIMEOUT_S` (reference/brain.md:264,288).
- Reachability: every SDK class or type alias reachable from a listed item is
  listed too, even when no `__all__` exports it and even when it is private
  (`_`-prefixed class or module). Reachable means named in a listed signature
  (parameter or return type), field type, property type, base class, type
  alias value, or the type of a listed constant. It is a fixed-point walk:
  listing a class lists its members, which can reach more. Such an item's id is
  its defining module plus qualified name (`voqalize.sdk.stage.spec.Reaction`);
  its module is listed as kind `module` when it was not already, together with
  the functions that module's `__all__` exports and no other path lists
  (`voqalize.sdk._portable.declare`). A plain
  module-level alias (`Scalar = Literal[...]`) is found from the annotation
  source, since the runtime annotation holds only its expansion. `surface.py`
  prints what the walk added.
- Class members: public methods (incl. async, classmethod, staticmethod,
  properties), dataclass/pydantic fields with type and default, enum members
  with values. Exclude `_`-prefixed members and members inherited unchanged
  from stdlib/pydantic/Enum bases, except:
  - container and operator protocols an SDK class defines (`__getitem__`,
    `__contains__`, `__iter__`, `__len__`, `__add__`, `__call__`, context
    managers, ...; the set is `PROTOCOL_DUNDERS`), listed as kind `method`;
  - `__str__` and `__repr__` written in the SDK's own source (not those
    `dataclass` or pydantic generate), listed as kind `method`
    (`stage.check.Finding.__str__`);
  - provider-layer hooks: the `_`-prefixed methods `VoiceCore` defines under
    its "The provider layer" comment (sdk/voice.py), which a provider layer
    implements. All of them are listed under `VoiceCore`; under a subclass,
    those it or an SDK base below `VoiceCore` overrides;
  - provider-layer helpers: what a provider layer (an SDK module defining a
    `VoiceCore` subclass: sdk/gemini.py, sdk/_portable.py) uses of
    sdk/voice.py beyond the hooks. The `_`-prefixed `VoiceCore` methods its
    subclasses call on `self` are listed under `VoiceCore` only, kind `method`
    (`VoiceCore._invoke_tool`); the `_`-prefixed names it imports from
    `voqalize.sdk.voice` are listed under that module by their own kind
    (`voice._RETRY_TEXT` constant, `voice._require_async` function,
    `voice._Unit` class with its members).
- Exceptions: kind `exception`.
- CLI: the `voqalize` console script and `python -m voqalize.conformance`:
  every subcommand (`cli_command`) and flag (`cli_flag`, signature =
  metavar/type/default, value = first sentence of the help text), found by
  walking the argparse parsers.

  Another language lists its command-line tool as the same kinds, with ids
  `cli:<command>`, `cli:<command> --<longest name>` and, for a positional,
  `cli:<command> <name>` (angle brackets included). A flag's signature is
  `names=<-x,--name> type=<type> default=<literal>`: the types are Go's
  (`string`, `bool`, `int`, `int64`, `uint`, `uint64`, `float64`,
  `time.Duration`), strings are quoted, a float always has a decimal. A
  positional's signature is `""` for exactly one and `nargs=<nargs>` otherwise
  (`?`, `*`, `+` or an integer from 2). Every language uses this format, so
  that one normaliser reads them all.

  Report rule (**cli flag differs**, layer 1): a `same` entry whose Python
  and target items are both `cli_flag` must have equal names (dashes stripped,
  as a set) and equal type and default after normalisation; a signature
  that does not normalise is the same error. `differs` is not checked. A
  positional (a signature with no `names=`) normalises to `positional
  nargs=<nargs>` (`1` when absent): Python's may carry only `nargs`,
  `metavar` (ignored), `type=str` and `default=None` besides, and its
  nargs must be one the format above can say; a positional and a flag never
  match.
  Normalised form `<type>[ = <default>]`, default omitted when it is the
  zero/unset value of a `str` or `bool`:

  | Python (`surface.py`) | the language | normalised |
  |---|---|---|
  | `names=--x` (store, no type), `default=None`/`''`/absent | `type=string default=""` | `str` |
  | `default='AppEvent'` | `type=string default="AppEvent"` | `str = "AppEvent"` |
  | `action=storetrue nargs=0` (default `False`) | `type=bool default=false` | `bool` |
  | `action=storetrue nargs=0 default=True`, `action=storefalse nargs=0` | `type=bool default=true` | `bool = true` |
  | `type=int default=800` | `type=int`/`int64 default=800` | `int = 800` |
  | `type=int` with no default (`None`) | (none: the format has no unset int) | `int = None` |
  | — | `type=uint`/`uint64` | `uint = <n>` |
  | `type=float default=5.0` (or `5`) | `type=float64 default=5.0` | `float = 5.0` |
  | — | `type=time.Duration default=<n>` | `duration = <n>` |

  `metavar` is ignored (help display only). A Python `nargs` (other than
  `store_true`'s 0), `choices`, `required`, any other action (`count`,
  `append`, ...), another type, or no names (a positional) does not
  normalise: such a flag can only be `differs`.

How Python items read:

- Hermetic: `surface.py` and `golden.py` delete every `VOQAL*` environment
  variable before importing the SDK. A constant read from the environment
  (`NAME = os.environ.get("VAR", default)`) has signature `<type> (env VAR)`
  and the literal default as `value` (`gemini.DEFAULT_MODEL`).
- Annotations are resolved in their module (forward refs and quoted names
  included). An annotation written as source text (`from __future__ import
  annotations`) keeps the names the author wrote, with quotes removed;
  one held as an object is rendered from the object.
- Field constraints follow the type in brackets, sorted by name, strings as
  JSON strings: `str [pattern="^[a-z][a-z0-9_]*$"]`, `int [ge=1, le=100] = 20`.
- A class's signature names its bases as written, generic arguments included:
  `class(Brain, Generic[M, R]) (...)`, `class(VoiceCore[Content,
  GenerateContentConfig]) (...)`.
- A class's `value` is `; `-separated: first its wire name when it is an
  `Action` (`action=stage_cue`) or `AppEvent` (`event=stage_result`), then its
  pydantic `model_config` settings that change behaviour, in this order when
  set: `extra=<v>`, `frozen`, `populate_by_name`, `strict`,
  `validate_assignment`, `use_enum_values`, `arbitrary_types_allowed`.
  Example: `action=stage_cue; extra=forbid; populate_by_name`.
- A base whose `__init_subclass__` takes class keywords appends them to its
  signature: `pydantic(BaseModel) () subclass(*, name: str | None = None)`.
- Constant values: JSON when plain data; an `AppEvents` instance is
  `{"<wire name>": "<class>"}`; a pydantic instance is
  `Class(field=value, ...)` over the fields that were set only;
  `conformance.CATALOG` is `[{"name", "requires_reference", "tags"}]` in
  catalog order; `stage.KITS_DIR` is `{"<kit id>": {"sha256": "<hex of the kit
  file's bytes>", "version": "<version>"}}` of the kits shipped there. An
  `AppEvents` value (`StageEvents`) keeps registration order, the order
  iterating it gives (not sorted). A path is never a value.

## Golden frames (`golden/frames.json`)

```json
{"source": "voqalize-agent-sdk 0.18.0",
 "cases": [{"name": "session_start", "direction": "to_brain", "frame": "SessionStartFrame",
            "fields": {"session_id": "s1"}, "hex": "0a02…"}]}
```

- `source` must equal `python.json`'s `source`.
- `name` unique; `direction` is `to_brain` or `from_brain`; `frame` is the
  frame class name; `fields` are the constructor args as JSON; `hex` is the
  bytes from Python's `WireSerializer`.
- `decoded` (every round-trip case, never a decode-only one): what strict
  `WireSerializer.deserialize(hex)` returns, in the `expect` convention below
  (every field of the frame; enum members, `Voice` and `Language` included,
  as their plain value: `"hi"`, never `{"enum": ...}`). `fields` stays the
  constructor args. Computed by running the SDK; `golden.py` fails unless
  `decoded`, built back into a frame, re-encodes to `hex`. The one exception
  it allows: a `Language` member on `tts` decodes to its plain tag, which
  encodes to `tts.language_tag`; such a case must re-encode to `hex` once
  that value is the member again.
- Cases cover at least every frame type the SDK's serializer handles, plus edge
  cases (empty/None fields, unicode, every Config section alone and together,
  every RTVIType, every ErrorCode, every Language on `tts` and `stt`,
  capabilities).
- `cases` must be non-empty (empty or missing is a **golden schema** error).
- Sorted by `name`, deterministic.
- The three `*_number_like_keys` cases hold objects whose keys look like whole
  numbers: a JavaScript object does not keep the order they were written in.

### Decode-only cases

What a newer Voqalize may send that no frame encodes to: unknown bodies and
fields, enum numbers this build does not know, zero values, JSON text the SDK
reads (`""`, `NaN`/`Infinity`, duplicate or combining-sequence keys, not an
object, invalid), invalid UTF-8, truncated bytes; and what an older brain may
send in a Request: no op, the deprecated catalog enums (`tts.voice` by its
`OMNIVOICE` number, `tts.language`/`stt.language` numbers, known and
unknown) and the deprecated `stt.language_tag`, with and without a tts
language. Names start `decode_`; `direction` is the way such a frame travels
(`from_brain` for a Request, else `to_brain`).

```json
{"name": "decode_unknown_body", "direction": "to_brain", "frame": "Envelope",
 "fields": {}, "hex": "ba3e020801", "decode_only": true,
 "expect_error": "MalformedFrameError", "expect_lenient": null}
```

- `decode_only`: `true`. `hex` was built by hand with the pb2 module (plus raw
  unknown fields), not by the SDK's encoder: there is no encode check.
- `frame`: the frame class the bytes are about, or `"Envelope"` when they carry
  no known body.
- `fields`: informational only, the envelope as protobuf itself reads the bytes
  (`json_format.MessageToDict`, proto field names: int64 as strings, enums by
  name, unknown fields not shown; `{}` when protobuf cannot parse them).
- Exactly one of:
  - `expect`: what strict `WireSerializer.deserialize` returns, every field of
    the frame (nested config sections too, all their fields), as JSON: enum
    members as their plain value (`Voice`/`Language` too, `"hi"`),
    `capabilities` a sorted list, tuples as lists, `init`/`data` as decoded
    with their key order, `TurnStepFrame.counts` (a protobuf map) with its
    keys sorted by code point. A non-finite float, which JSON cannot hold, is
    `{"nonfinite": "NaN" | "Infinity" | "-Infinity"}`.
  - `expect_error`: the class name of the exception `deserialize` raises.
- When lenient `deserialize_message` behaves differently, exactly one of:
  - `expect_lenient`: what it returns, same convention; `null` means it
    skipped the envelope (returned `None`).
  - `expect_lenient_error`: the class name of the exception it raises.
  When neither is present, lenient decoding equals strict.
- Every `expect*` value is computed by running the SDK, never written by hand.
- Report rules: a decode-only case has exactly one of `expect`/`expect_error`
  and at most one of `expect_lenient`/`expect_lenient_error`, and no
  `decoded`; a case without `decode_only` has none of the four and has
  `decoded` (a JSON object). `hex` is lowercase. `expect` is a JSON object; `expect_lenient`
  is a JSON object or `null`; error names are non-blank. Breaking these rules
  is a **golden schema** error. These keys, and no others, are added; the
  report decodes strictly.

## Wire results (`wire.json`)

A language's runner puts every case of `frames.json` through its codec and
records what the codec did. It does **not** decide same or differs.

```json
{"source": "github.com/voqalize/voqalize-go@dev",
 "cases": [
  {"name": "session_start", "hex": "0a02…", "decoded": {"session_id": "s1", "…": "…"}},
  {"name": "decode_truncated", "error": "wire: unexpected EOF", "decoded_lenient": null},
  {"name": "tts_language_hi", "decoded": {"tts": {"language": "hi", "…": "…"}}}
]}
```

- `source`: the overlay's `source`, alone or with a version.
- `name`: a case name from `frames.json`, unique. A name not in `frames.json`
  is an error (**stale golden result**).
- `hex`: the SDK's encoding of the case's `fields`, lowercase hex. Required on a
  round-trip case, unless its encode part is `left_out` in the overlay, where it
  must be absent; never on a decode-only case.
- `decoded` / `error`: what the strict decode of the case's `hex` (the
  Python bytes) gave: `decoded` is the frame as a JSON object in the
  `expect` convention (every field; enum fields hold the plain value, e.g.
  `"hi"`; `capabilities` a sorted list; non-finite floats
  `{"nonfinite": …}`); `error` is the error's text when the decode failed.
  Exactly one is present (`"decoded": null` counts as absent), unless the
  decode part is `left_out` in the overlay, where neither may be.
- `decoded_lenient` / `error_lenient`: only on a decode-only case whose
  `frames.json` entry has `expect_lenient` or `expect_lenient_error`, and
  there exactly one is present: `decoded_lenient` is the lenient decode
  (`null` = skipped the envelope), `error_lenient` its error text.
- No other keys. Error texts are non-blank. JSON objects may not repeat a
  key. Breaking any of these is a **golden schema** error, and the case is
  then not compared (nor reported missing). An unknown or repeated key is
  reported, not a load failure, so the report is still written; a value of
  the wrong type still makes the file unreadable.
- Sorted by `name` (unsorted is an error), deterministic, 2-space indent,
  trailing newline.

How the judge compares (per case, per part):

- **encode** (round-trip cases): same when the bytes of `hex` equal the
  bytes of the `frames.json` `hex`, or when the rule `json_text_by_value` says so. Else differs; the detail names the first
  differing byte and both lengths.
- **decode**: same when the strict result matches, and, when the case has
  `expect_lenient*`, the lenient result matches too. A result matches when
  both decoded and their JSON is deep-equal (objects by key, in any order;
  arrays by position; numbers by exact value, so `1` equals `1.0` and `-0.0` is not `0`), or both
  failed. Error class names are not compared, only whether decoding failed.
  Expected values: round trip, the `frames.json` `decoded`; decode only,
  `expect` / `expect_error` and `expect_lenient` / `expect_lenient_error`
  (`expect_lenient: null` matches `decoded_lenient: null`). The detail of a
  difference lists every differing JSON path (`$.tts.language: got "en",
  want "hi"`, `$.init.b: missing, want 1`, `$.extra: got 1, not in
  Python`; at most 8, then "and N more").
- A part the overlay accepts is shown in the report with its reason, and a
  `differs` part with its detail.
- A case's result: **differs** if any part differs (an error), else
  **missing** if any part has no result (an error), else **exempt** if any
  part is, else **same**.

## The interface map (a language's `surface.yaml`)

```yaml
python: voqalize-agent-sdk 0.18.0
items:
  voqalize.sdk.Brain: {status: pending, phase: 1, node: voqalize.Brain}
  voqalize.sdk.litellm: {status: left_out, reason: "LiteLLM is a Python library"}
  voqalize.sdk.Brain.on_user_message: {status: differs, node: voqalize.Brain.onUserMessage, reason: "returns an async generator"}
node_only:
  voqalize.Turn: {phase: 1, reason: "a callback's third argument, with the signal of its turn"}
```

- The key of the target, and of the last section, is the language's id: `node` and `node_only`, `go` and `go_only`.
  Another language's key is an unknown key.
- `python` equals `python.json`'s `source`. `items` is keyed by Python id. No other keys; a repeated key or a second YAML
  document makes the file unreadable.
- Every reason, `kind_ok` and `value_ok` has at least 8 characters after removing Unicode white space and format characters.

| status | `phase` | target | `reason` | `kind_ok` | `value_ok` |
|---|---|---|---|---|---|
| `same` | not allowed | required; exists and is no stub | optional | optional | optional |
| `differs` | not allowed | required; exists and is no stub | required | optional | not allowed |
| `pending` | required, 1 to 4 | optional; missing, or a stub | optional | optional | optional, for when it is `same` |
| `left_out` | not allowed | not allowed | required | not allowed | not allowed |

- **Inheritance.** A Python item under a `left_out` one (by `parent`) is left out too and need not be listed. It may be
  listed only as `left_out`.
- **`<lang>_only`** is for names Python does not have, keyed by the language's id, with a `reason`. Items under such a name
  inherit it. The key may not be a module and may not be a target.
  - Without `phase` the name exists, and neither it nor anything under it is a stub.
  - With `phase` (1 to 4) it is not finished: it is missing, or it or something under it is a stub. A `phase` on a
    finished name is an error.
- An item of the language counts as listed when it is a target, of any status, or is a `<lang>_only` name or under one.
  Members of a class that is a target do not inherit: each needs its own entry.
- A `same` or `differs` target may not be, or be under, a `<lang>_only` name. One exception: a member of a `<lang>_only`
  **interface** may be a target (Go's `voice.Provider`, whose methods are Python's provider hooks).
- At most one entry may be `same` for a target; others that name it are `differs`.
- **Values.** Python's `constant` or `enum_value` with a `value`, marked `same`: the target is a `constant` or an
  `enum_value` too, has a `value`, and the two are equal (**value differs**): by value
  where both are JSON, so `45.0` is `45`, else to the letter. A target of
  another kind, or with no value recorded, is this error too, unless the entry has `value_ok` with the reason why the
  value cannot be compared (an object, which a lister cannot write as Python does). `value_ok` never excuses a recorded
  value that differs when Python's is JSON (a text, a number, a list), and it is an error where the values are equal.
  `differs` is not checked, with one exception: `voqalize.sdk.voice._RETRY_TEXT`, which the model reads, has Python's
  text under `same` and `differs` alike, and no `value_ok`.
- **Kinds.** The kinds of a `same` or `differs` entry fit by the language's table, or the entry has `kind_ok` with the
  reason why the mapping is right. `kind_ok` where the kinds fit is an error. A `pending` entry whose target is a stub is
  held to this too.

| Python kind | Go kinds | Node kinds |
|---|---|---|
| `module` | `module` | `module` |
| `class`, `struct`, `enum`, `exception`, `type`, `interface` | `struct`, `interface`, `type`, `exception`, `enum`; `attribute` whose type is not a func | `class`, `interface`, `type`, `enum`, `exception` |
| `method`, `function` | `method`, `function`; `field` whose type is a func; `interface` that is a method set | `method`, `function`; `field`, `attribute` or `constant` whose signature is a function |
| `field`, `attribute` | `field`, `method`, `attribute`, `constant` | `field`, `attribute`, `constant` |
| `constant`, `enum_value` | `constant`, `attribute` | `constant`, `enum_value`, `attribute` |
| `cli_command`, `cli_flag` | the same kind | the same kind |

In Go, a type is a func when it is a func literal, a named func type of the module or an alias of one, resolved through
`go.json`. In Node, a signature is a function when it reads `(…) => …`, with or without type parameters.

## Error classes

Layer 0 is the overlay itself.

| Layer | Classes |
|---|---|
| 0 | overlay; stale overlay key |
| 1 | unlisted; missing target; unlisted target item; stale yaml key; stale only key; conflict; pending but present; stub; schema; kind mismatch; cli flag differs; value differs; version mismatch; input |
| 2 | golden differs; stale wire result; missing wire result; exempt but present; stale golden key; golden schema; golden source; golden accepted without pin; golden differs from its pin; golden accepted but same; stale golden pin |
| 3 | case python fails; case differs; missing case result; stale case result; accepted but same; accepted without pin; case differs from its pin; stale pin; case source; invariant without case |
| 4 | layer 3's, with "stage"; stage case listed pending; stage topic without case |
| 5 | layer 3's, with "contract"; contract run listed pending; contract test without script; contract clause without script |
| 6 | layer without rules |
| 7 | call differs; conformance run; calls bench; missing call result; calls source |
| 2 to 7 | pending but has results; runner trouble (2, 3, 4, 5) |

## Layer 3: frame behavior

Layer 3 drives one session per case through each SDK's public entry point
with the same frames in, and checks that the same frames come out and the
brain's hooks see the same things. Python is the reference: every case must
pass on Python first, and a result that differs is a finding (reported, or
accepted in the overlay and pinned), never a reason to edit the case.

### The pieces

- `cases/<name>.json`: one case per file (below).
- The scripted test brain, in each language: `brains/python/scripted.py` here,
  the others with their runners. The case's `brain` says what each hook
  does; the brain does it and logs what it saw, in one format. They are
  line-for-line equivalents; a change to an action or the log is a change to
  every one of them and to this section.
- Runners. Python: `python/cases_runner.py` (a script, and a pytest
  module: `pytest python/cases_runner.py`), each case one
  `run_session(channel, brain=..., session_id="s", allow_unverified=True,
  inbound_queue_maxsize=...)` over an in-memory channel, on an event loop
  whose `time()` moves only when the runner moves it (the session's
  `time.monotonic` is that clock too). Go: each
  case one `voqalize.RunSession` over an in-memory `Channel` inside a
  `testing/synctest` bubble, whose clock is the fake clock.
- `internal/cases` holds the one comparison rule, which the judge applies to
  every language.

### A step, and "settled"

The runner starts the session, lets it settle, then runs the steps in order.
Each step does one thing as Voqalize would, lets the session settle, and
records what came out during it. *Settled* means no part of the session can
run without something from outside: Python, no callback is ready on the loop
(checked three times in a row); Go, `synctest.Wait()` (every goroutine of the
bubble durably blocked). A wait on a timer counts as blocked: time moves only
in an `advance_ms` step, or at the very end.

| Step key | What the runner does |
|---|---|
| `send` | sends one Envelope, given as protobuf JSON (the arm name and its fields, proto field names: `{"user_message": {"turn_id": 2, "text": "hi"}}`), encoded with the protobuf library (`json_format.ParseDict` / `protojson.Unmarshal`), not with the SDK |
| `send_hex` | sends these bytes as one message (unknown bodies, unknown fields, bytes that do not parse) |
| `open` | opens a gate a hook may be waiting on (`{"do": "gate"}`) |
| `advance_ms` | moves the clock that far, firing each timer due on the way at its own time and settling after each |
| `hold_writes` | `true`: the channel's `send` blocks (the socket takes no writes); `false`: it takes them again |
| `close` | the channel's `recv` fails from now on (the socket closed). Required, and only as the last step |

Exactly one of these per step; `note` (optional) is a comment. After the last
step the runner waits for `run_session` / `RunSession` to return, moving the
clock to the next timer whenever the session is settled; if it is settled
with no timer left, the session is `hung` (the runner then cancels it; what
the cancelling does is not recorded).

### Case files

```json
{
  "name": "inv_watermark_one_way",
  "about": "An Interruption cuts every turn through its watermark ...",
  "invariant": "watermark_one_way",
  "inbound_queue_size": 2,
  "brain": {"message": {"long": [{"do": "start"}, {"do": "await_cut"}]}},
  "steps": [
    {"send": {"user_message": {"turn_id": 2, "text": "long"}},
     "expect": {"frames": [{"speech_start": {"speech_id": "1", "turn_id": "2"}}],
                "log": ["[message long] called language=\"\"", "[message long] start -> 1"]}},
    {"close": true, "expect": {"log": ["[session_end] called"], "returned": true}}
  ],
  "ended": "ok"
}
```

- `name` (the file name without `.json`), `about` (non-blank), `brain` and
  `steps` are required; no other keys than these (an unknown key is an error).
- `invariant`: the wire.md invariant ("### Invariants") the case is the named
  test of, one of `session_start_first`, `brackets_balance`,
  `one_speech_id_per_unit`, `speech_names_its_turn`, `watermark_one_way`,
  `one_response_per_request`, `floor_free_outside_turn`,
  `heard_text_is_delivered_prefix`, `one_finalize_per_bracket`. Every one of
  the nine must be named by some case.
- `inbound_queue_size`: `inbound_queue_maxsize` / `InboundQueueSize`
  (absent: the default). In Python it bounds both directions' bulk lanes.
- A case holds no language's marks: an accepted difference is in that
  language's overlay.
- `ended`: how `run_session` / `RunSession` ended: `ok` (default: returned
  normally), `error` (raised / returned an error), `hung`.
- `expect` of each step: `frames` (what the brain wrote, in order, each the
  Envelope decoded by the protobuf library and rendered as protobuf JSON with
  proto field names: `json_format.MessageToDict(...,
  preserving_proto_field_name=True)` / `protojson` `UseProtoNames`; so 64-bit
  ids are strings, enums their names, zero values left out), `log` (the
  scripted brain's entries), `returned` (`true` when the session returned
  during this step). Absent keys mean empty / false.
- `expect` is recorded from Python (`cases_runner.py --record`) and then
  reviewed by a person against what the case claims; never written to make
  another language pass.

### The scripted brain

`brain` maps a hook to a table of key → actions; `"*"` is the fallback key.

| Hook | Key | Log stream | First log entry |
|---|---|---|---|
| `session_start` | `*` | `session_start` | `called init=<init as Python's json.dumps writes it> capabilities=<sorted values, JSON>` |
| `greet` | `*` | `greet` | `called` (returns the last `return` action's text; none or `""` = silent) |
| `message` | the message text | `message <text>` | `called language=<JSON string>` |
| `idle` | the level | `idle <level>` | `called idle_ms=<n>` |
| `rtvi` | the RTVI id (`-` for none) | `rtvi <id>` | `called type=<RTVI type> data=<data as JSON, keys sorted>` |
| `finalize` | the speech id | `finalize <id>` | `called heard=<JSON> generated=<JSON> interrupted=<bool>` |
| `error` | the error code value | `error <code>` | `called fatal=<bool> message=<JSON>` |
| `session_end` | `*` | `session_end` | `called` |

An entry is `[<stream>] <text>`. A speaking hook (`message`, `idle`) logs
`called` when its body starts running, so a turn the SDK never starts logs
nothing. JSON in the log is compact with sorted keys and non-ASCII kept
(Python `json.dumps(v, separators=(",", ":"), sort_keys=True,
ensure_ascii=False)`; Go `encoding/json` without HTML escaping); cases keep
texts ASCII.

Actions (`{"do": "<action>", ...}`):

| Action | Fields | What it does / logs |
|---|---|---|
| `start` | | opens a unit; logs `start -> <id>` |
| `chunk` | `text` | speaks text in the open unit |
| `end` | | closes the open unit |
| `say` | `text` | `start`, `chunk`, `end` |
| `raise` | `message` (default `boom`) | the hook fails with this message |
| `gate` | `name` | waits until a step opens the gate |
| `await_cut` | | waits until the hook is cancelled |
| `cancel_speech` | `id` (a number, or `"last"`: the last id `start` returned) | logs `cancel_speech <id> -> heard=… generated=… interrupted=…` or `cancel_speech <id> !<Kind>: <message>` |
| `send_rtvi` | `type` (RTVI name), `data` (any JSON, sent as written), `id` | logs only a refusal: `send_rtvi !<Kind>: <message>` |
| `dispatch` | `action`: `ShowItem` fields | dispatches `ShowItem{item_id: str, qty: int, note: str \| None = None}` |
| `end_session` | `reason` | `session.end(reason)` / `Session.End(reason)` |
| `return` | `text` | `greet` returns this text |
| `configure` | `config`: Python's constructor fields per section (`{"tts": {"voice": …, "language": …}, "stt": {"languages": […], "patience": …}, "idle": {"timeout_ms": …}, "ack": {…}, "redial": {…}, "late": {…}}`) | logs `configure -> accepted` or `configure !<Kind>: <message>` |
| `report_step` | `step`: `TurnStep` fields (`kind`, `name`, `duration_ms`, `provider`, `start_ms`, `first_output_ms`, `counts`); `turn_id` | logs only a refusal: `report_step !<Kind>: <message>` |
| `parse_app_event` | (only in `rtvi`) | parses the message with `AppEvents(QuantitySet, ItemRemoved)` (`QuantitySet{item_id: str, quantity: int}`, `ItemRemoved{item_id: str}` pinned as `item_gone`); logs `app_event <wire name> <fields as JSON>` or `app_event none` |

A hook cancelled while it waits (`gate`, `await_cut`, `cancel_speech`, a
`configure`) logs `cut` and stops. A speaking hook whose speech the SDK
refuses stops and logs `closed` (Python: the SDK closed the generator at the
refused `yield`; Go: a Speaker call returned an error while the turn was not
cut; a Speaker error on a cut turn is `cut`). `<Kind>` is `Unsupported`,
`RequestRejected(code=<JSON code or null>)`, `WireError`, `ConfigError`,
`Timeout` (Python `TimeoutError`, Go `context.DeadlineExceeded`) or `error`
(anything else); the message is `str(exc)` / `err.Error()`.

A runner whose brain lacks an action says so with a `[runner] ` entry, so the
case is an error and not left out. Adding an action: implement it in every
scripted brain exactly as the table says, with the error kinds.

### Results (`frames.json`)

```json
{"source": "voqalize-agent-sdk 0.18.0",
 "cases": [{"name": "inv_watermark_one_way",
            "steps": [{"frames": [...], "log": [...], "returned": true}],
            "ended": "ok"}]}
```

`source` is the pin (Python) or the language's own; one result per case, sorted
by name, one step result per step. No other keys. A pin has the form of one
case's result.

### Comparison

A result matches a case when, step by step: the frames are equal, in order
(JSON equality: objects by key, numbers by exact value); each log stream's entries
are equal and in order, while the order *between* streams is not compared
(two hooks running at once may log in either order; that is scheduling, not
behavior); `returned` is equal; and `ended` is equal. Frame order across
hooks running at once is compared, so a case keeps one hook speaking per step
(the steps, gates and settling make it so).

## Layer 4: Stage cases

Layer 4 drives the Stage director (`voqalize.sdk.stage.Stage`, Go
`stage.NewStage`) of each SDK with the same model text stream, the same page
answers and the same clock, and checks that everything observable comes out
the same: the speech passed on through the Cued speaker, every action
dispatched (payload bytes), every callback the director makes, what each
call returns (landing lines, drops, refusals, unkept promises, folds, notes,
timers and deadlines) and every log line of the stage package. Python is the
reference: every case must pass on Python, and a result that differs is a finding
(reported, or accepted in the overlay and pinned), never a reason to edit the
case. The director is synchronous, so unlike layer 3 there is no
settling and no scheduling: both orders (events and log) are compared.

### The pieces

- `stage/cases/<name>.json`: one case per file (below).
- Python runner `python/stage_runner.py` (`--write`, `--record`,
  `--case NAME`, `--show`): one `Stage(dispatch=…, moves=…, clock=…, …)` per
  case on a fake clock (a callable returning `1000.0 + ms / 1000`), its
  `cued` generator fed one event at a time, `watch` with a fake `sleep`.
- Another language's runner does the same with its own Stage: a fake clock, a
  recording speaker and a fake sleep. A panic or a crash inside the Stage is
  the step's last event (`panic <message>`) and ends the case.
- `internal/stagecases` holds the schema, the comparison rule and the pins;
  the judge applies them.

### Case files

```json
{
  "name": "serial_queue",
  "about": "Serial moves go one at a time ...",
  "topics": ["move_classes", "policy"],
  "moves": [{"id": "core.page", "verb": "page", "class": "navigate", "args": ["path"],
             "say": "", "claims": [], "objects": []},
            {"id": "cart.add", "class": "confirmed", "args": ["product"]}],
  "options": {"result_timeouts_ms": {"look": 1500}},
  "steps": [{"send": {"move": "core.page", "args": {"path": "/rooms"}},
             "expect": {"events": ["dispatch stage_move {...}", "return \"c1\""],
                        "log": ["INFO stage: c1 move core.page {'path': '/rooms'} (now)"]}}]
}
```

- Required: `name` (the file name), `about`, `topics` (non-empty, each one
  of `cue_streaming`, `unknown_verb`, `drops`, `resolve`, `backstop`,
  `move_classes`, `policy`, `refusals`, `result_timeouts`, `late`,
  `progress`, `abandon`, `holding`, `watch`, `landing`, `unkept`, `labels`,
  `mirror`, `notes`, `react`, `hello`, `dispatch_error`; every topic must be
  covered by some case), `steps`, and exactly one of `moves` (a move without
  `verb` is tool-only) and `spec` (a Stage Spec document, loaded with
  `load_spec(text)` / `stage.LoadSpec`; its moves; with `"mirror": true` the
  Stage gets `Mirror(spec)` / `NewMirror(spec)`). No other keys.
- `options` (all optional): `result_timeout_ms` (Python's one number, Go
  `ResultTimeout`) and/or `result_timeouts_ms` (by class; Python's mapping,
  Go `ResultTimeouts`). Both is a Go configuration (`ResultTimeouts`
  overrides `ResultTimeout` per class); Python gets the one mapping it
  amounts to: every class at the one number, then the by-class map.
  `resolve` (`{"rules": [{"move"?, "args"?,
  "to"}]}`: the first rule whose move id and exact arguments match decides;
  `to` is a list of arguments, `null` to drop the cue, or `"upper"`; none
  keeps them); `backstop` (rules `{"index"?, "contains"?, "placed"?:
  "none"|"some", "add": [[verb, [args]] or [verb, [args], offset]]}`: the
  first rule matching the sentence's index, text and whether the model
  placed cues in it returns its cues; none returns none); `on_landed` (move
  id → line or `null`: present means the Stage has an `on_landed`);
  `dispatch_fails` (1-based dispatch counts whose dispatch raises / returns
  the error `dispatch failed`); `reenter` (callback → a list of steps, or
  `null`, one per call of that callback, in order: the step runs from inside
  the callback, so the Stage is called back while it is in a call; calls
  past the list run none; callbacks: `dispatch`, `resolve`, `backstop`,
  `on_drop`, `on_progress`, `on_unkept`, `on_landed`, `fits`, `on_expired`
  (a watch's)). `on_drop`, `on_progress` and `on_unkept` are always set
  (they only record otherwise).
- **Time**: every `advance_ms`, timeout and `after_ms` is a multiple of 125
  ms, so every reading of Python's float clock is exact (multiples of 1/8 s)
  and a deadline that falls exactly on a step compares the same in both.
  `advance_us` (whole microseconds, any) steps off the grid, for what
  rounds to whole ms (1.6 ms logs 2): Python's clock reading is then
  inexact, so such a case keeps clear of a half-ms tie, where Python may
  round either way. Both runners render a duration as whole ms rounded to
  the nearest (exact on the grid).

Steps (exactly one action key, an optional `note`, and `expect`):

| Step | Value | What the runner does | Returns |
|---|---|---|---|
| `turn` | units: `[chunks]` (Start, the chunks, End) or `{"chunks": [...], "end": false}` (never ended) | one `cued` / `Cued` over a recording speaker for the whole turn; stops at an error | — |
| `page` | the RTVI `ui-event` data (`{"event": ..., "payload": ...}`), or that data's JSON text as a string (for `NaN` and `Infinity`, which Go's case reader refuses as values) | `StagePageEvents.parse` / `Parse` (its own logs are not recorded), then `handle` / `Handle` | what handle returned |
| `advance_ms` | ms | moves the clock | — |
| `advance_us` | µs | moves the clock off the 125 ms grid (see Time) | — |
| `send` | `{"move", "args"?, "when"?, "queue"?}` (an integer arg is an int / int64, above int64 a uint64, above that a `*big.Int`, which Go refuses; a float a float / float64; `args` as `[[name, value], ...]` pairs may repeat a name: Python gets `dict(pairs)`, Go the pairs as they are) | `send` / `Send` | the call_ref, `null` when queued, or an error object |
| `cue` | a RawCue's fields (`resolved` absent = None / nil) | `cue` / `Cue` | the call_ref or `null` |
| `landed` | `{"moves", "event"?, "call_ref"?, "fits"?: [call_refs]}` | `landed` / `Landed`, `fits` answering true for those call_refs | the line or `null` |
| `expire` | `true` | `expire` / `Expire` | the results |
| `abandon` | `{"call_ref", "detail"?}` | `abandon` / `Abandon` | the result or `null` |
| `holding` | `{"after_ms"?}` (absent: the default) | `holding` / `Holding(HoldingLine)` | the moves |
| `running` | `true` | `running` / `Running` | the moves |
| `take_lines` | `true` | `take_lines` / `TakeLines` | the lines |
| `reaction`, `take_reaction` | `true` | as named | the ask or `null` |
| `visitor_spoke`, `begin_turn` | `true` | as named | — |
| `end_turn` | `true` | `end_turn` / `EndTurn` | the unkept promises |
| `state` | `true` | reads `busy`, `queued`, `next_deadline` (ms after the clock's start), `lines_waiting`, `hello`, `timeout` of each class | an object |
| `move_of`, `shown` | a call_ref | as named | the move id or `null`; a bool |
| `mirror` | a slice id | reads the mirror: `slices`, `version` (only for a declared slice), `value` (its json.dumps text) and `read` | an object |
| `watch` | `{"sleeps": n, "poll_ms"?}` | `watch` / `Watch` with a fake sleep that records each wait, moves the clock by it, and ends the watch on call n+1 | — |
| `landed_ask` | a line | `landed_ask` / `LandedAsk` | the text |
| `match_label` | `{"want", "options"}` | `match_label` / `MatchLabel` | the option or `null` |

What a step records, in order, in `events` (each JSON value written as
Python's default `json.dumps` writes it: `pyjson.Dump` in Go):

- `in start`, `in chunk <text>`, `in end`: the turn's input, as it is fed;
  `speak start`, `speak chunk <text>`, `speak end`: what the director passed
  on; `error <message>`: the error that stopped a turn.
- `dispatch <action name> <payload>`: the action's payload bytes
  (`json.dumps(action.to_payload())` / `ActionPayload`).
- `resolve {"move", "args"} -> <args or null>`; `backstop {"sentence",
  "index", "placed"} -> [[verb, args, offset]]`; `on_drop {"cue", "why"}`;
  `on_progress <progress>`; `on_unkept {"move", "phrase", "sentence"}`;
  `on_landed <landing> -> <line or null>`; `fits <landing> -> <bool>`;
  `sleep <ms>`; `expired <result>`; `parsed <event name or none>`.
- `nested <step key>` then, when it returns something, `nested return
  <value>`: a step `options.reenter` ran from inside a callback, where the
  callback's own event stands.
- `raised <exception type> <message>` (Python only): an exception escaped
  the Stage; the step then returns nothing. Go returns errors rather than
  raising, so such a case is a Go difference to read; a Go panic is the
  step's last event, `panic <message>`, and ends the case.
- `return <value>` last, for a step that returns something.

Rendered values: a StageResult as `{call_ref, move, outcome, detail,
refused: [{arg, why, options}], moved, ms, fired, received_ms, queued_ms,
fired_ms, ringed_ms, lag_ms, late}` (every field, None/nil as `null`,
durations as whole ms); a StageProgress `{call_ref, move, phase, ms}`; a
Folded `{slice, version, note, changed, ask}` ("" as `null`); a RawCue
`{verb, args, at, before, unit, auto, resolved, sentence}`; a Running
`{move, call_ref, phase, elapsed_ms, shown}`; a Landing `{move, call_ref,
elapsed_ms, result, event, args (keys sorted), cue_args}`; what `handle`
returned as `{"result": …}`, `{"progress": …}`, `{"folded": …}` or `null`;
an error from `send` as `{"error": "refused", move, call_ref, why,
message}`, `{"error": "unknown_move"}` or `{"error": "error", message}`.

`log`: every line the stage package logged during the step, `<LEVEL>
<message>` with loguru's level names (Go: slog Debug/Info/Warn/Error as
DEBUG/INFO/WARNING/ERROR), from the Stage's logger, its parsers and the
Mirror (Go: `StageOptions.Logger` and `slog.Default()`).

`expect` is recorded from Python (`stage_runner.py --record`) and reviewed by
a person against what the case claims; never written to make
another language pass.

Case files and results are UTF-8 JSON (Python's `ensure_ascii=False`),
except that a lone surrogate, which Python's str holds and no UTF-8 text
can, is written as its `\udXXX` escape. The judge reads `events` and `log`
with `internal/pyjson`, which keeps a lone surrogate (WTF-8) rather than turning it
into U+FFFD as encoding/json does, so a U+FFFD never compares equal to
Python's surrogate.

### Results, pins, comparison (`stage.json`)

`{"source", "cases": [{"name", "steps": [{"events", "log"}]}]}`, sorted by
name. A result matches a case when, step by step, `events` and `log` are equal
and in order (the log as the rule `spoken_text_at_debug` says, where the overlay
turns it on). A pin has the form of one case's result; a result is compared with
its pin in the same way, without the rule.

### The code generator's fixtures

`stage/expected/` is what `voqalize-stage gen` writes for each spec in
`stage/specs/`, made by `python/stage_gen.py`. The judge does not read them: a
language's own tests compare its generator's output with them.

## Layer 5: ready-made brains

Layer 5 holds each SDK's model brains — GeminiBrain and OpenAIBrain — to
what every brain owes Voqalize: the nine clauses of the Python SDK's
`tests/contract/test_brain_contract.py` (21 tests, run there per engine by
`tests/contract/engines.py`), plus the scripts below them. Each clause is a
shared script of neutral hops; each script runs on each SDK's brains with a
scripted model client one level below the brain, through a real session, and
the bench records everything observable: the frames sent to Voqalize, every
tool invocation with its arguments, every model request (normalized, below),
the context after each step, how often the tools were read. Python is the
reference: its run must pass every assertion of its script, and another
language's run must equal Python's run (the comparison rule); one that differs is
a finding (reported, or accepted in the overlay and pinned), never a reason to
edit the script.

The nine clauses (`test_brain_contract.py`'s docstring), and `steps`:

1. A unit of speech opens lazily and always closes.
2. Every call is answered.
3. A tool that raises is answered with the failure, not dropped.
4. A turn ends (`max_tool_hops`).
5. The method is the declaration (name and description reach the model).
6. A tool runs in the turn, with the session (and, in Python, `async def`
   or refused).
7. `tools` is read once per turn.
8. Heard truth: cut off keeps the delivered prefix; heard by nobody drops
   the unit; finalizes match units first in, first out; a finalize with
   nothing awaiting is the greeting.
9. Every request extends the last.
- `steps`: every request reports a model TurnStep and every tool a tool
  TurnStep, with the API's usage counts (the plan's gate names TurnSteps;
  the Python suite does not).

### The pieces

- `contract/<name>.json`: one script per file (below). The 21 tests
  are the scripts whose `test` names them; the rest go beyond the suite
  where a clause was thin (several calls in one hop after speech, the
  answer-now request at `max_tool_hops`, `max_tool_hops=0`, the default
  `max_tool_hops`, a call written as text before and after speech began
  (in its own chunk or the speech's, twice in a row, after a malformed
  reply), a malformed reply, a stream that never finishes, fails, raises
  mid-speech, ends `response.incomplete` or `MAX_TOKENS`, barge-ins at
  every point of a turn (mid-unit, on a held opening, before a call runs,
  while an awaited or unawaited tool runs, during a follow-up), several
  parts in one Gemini chunk, an empty reply, an unknown tool, arguments
  the schema refuses or that are not an object, tool results of every
  JSON shape (large numbers, NaN and infinities, nested unicode, null),
  usage counts and tool steps, report steps off, reasoning parts and
  Gemini thought signatures carried back, `respond_with`, `say_line`,
  notes and the system instruction changed between and inside turns).
- Python runner `python/contract_runner.py` (`--write`, `--script
  NAME`, `--engine E`, `--show`): each script on each engine is one
  `run_session(channel, brain=..., session_id="s", allow_unverified=True)`
  over layer 3's in-memory channel and virtual clock (`cases_runner.py`),
  with `voqalize.sdk.brain.time` and `voqalize.sdk.voice.time` both reading
  that clock. Gemini: `GeminiBrain(client=…, system_instruction="be
  brief")` (the model is `DEFAULT_MODEL`; the runner clears `$VOQAL*`) over
  a fake `client.aio.models` that is `engines.py`'s `_GeminiModels` (one hop
  per request, one chunk per part, a final chunk with the finish reason;
  automatic function calling must be off). OpenAI (Python's contract suite
  has no OpenAI engine): `OpenAIBrain(client=…, system_instruction="be
  brief", model="gpt-x")` over a fake `client.responses.create` in
  `test_openai_brain.py`'s style, except that each event is the Responses
  API's JSON read by the openai package's own lenient constructor
  (`openai._models.construct_type`), so every language reads the same bytes.
  The brain is `engines.py`'s `Tools` mixed in front of the layer's class.
- Another language's runner does the same with its own brains and the same two
  scripted clients (Go: a struct embedding `*gemini.GeminiBrain` over a scripted
  `gemini.Models`, or `*openai.OpenAIBrain` over a scripted
  `openai.Responses`, inside layer 3's bubble).
- `internal/contract` holds the schema, the assertions, the comparison rule and
  the pins; the judge applies them.

The tools, in every runner (`engines.py`'s):

| Tool | Arguments | Marked needs-result-now | Returns |
|---|---|---|---|
| `show` "Put a section of the screen in front of the caller." | `_Section` "Which part of the screen to show.": `name`, one of `glucose`, `meals`, "Section to show." (Go: struct `_Section`, enum type `Name`, so titles match) | no | `"shown"` |
| `ping` "Say hello to nothing in particular." | none | yes | `"pong"` |
| `boom` "Fail." | none | yes | raises / returns the error `kaboom` |
| `slow` "Take a while." (only with `gated_tools`) | none | no | waits for the gate `tool` (or the turn's cancellation), then `"done"` |
| `lag` "Take a while, then answer." (only with `gated_tools`) | none | yes | waits for the gate `tool` (or the turn's cancellation), then `"late"` |

`show` returns the script's `show_returns` instead of `"shown"` when it has
one (Go: as `any`, so the declaration's result type stays the string's), and
appends `note_in_show` as a note while it runs when the script has one.

Each records `<name> <args as compact sorted JSON> session=<true|false>`
(whether the session was reachable from inside the tool).

### Script files

```json
{
  "name": "a_silent_tool_hop_is_never_reconciled",
  "about": "A hop that only called a tool awaits no finalize ...",
  "clause": "8",
  "test": "test_a_silent_tool_hop_is_never_reconciled",
  "engines": ["gemini"],
  "brain": {"max_tool_hops": 3, "greet": "hi", "no_report_steps": true, "reasoning": "low"},
  "hops": [[{"call": "ping"}], [{"say": ["there are three options this morning"]}]],
  "steps": [{"user": "hello"}, {"finalize": {"unit": 1, "heard": "there are three"}}],
  "assert": [{"check": "calls_in_context", "equals": ["call: ping{}"]},
             {"check": "said_last", "equals": "there are three"}]
}
```

- Required: `name` (the file name), `about`, `clause` (one of `1`…`9`,
  `steps`), `hops`, `steps` (non-empty), `assert` (non-empty). Each of the
  21 tests is some script's `test`, exactly once, and every clause has a
  script. No other keys.
- `engines`: absent is both. A script holds no language's marks: one that a
  language cannot run, or runs differently, is in that language's overlay.
- `brain`: `max_tool_hops` (absent: the default; 0 is Python's 0, Go's
  negative `MaxToolHops`), `no_report_steps` (Python `report_steps=False`,
  Go `NoReportSteps`), `greet` (what `greet` returns), `reasoning` (OpenAI
  only), `sync_tool` (a brain whose one tool is synchronous; Python only),
  and:
  - `respond_with`: `none`, `auto` or `only:<tool>`; each user turn then
    appends the user's text as a note and answers with
    `respond_with(tools=ToolChoice.NONE | AUTO | only(<tool>))` (Go
    `RespondWith` with `ToolChoiceNone`, `ToolChoiceAuto`,
    `ToolChoiceOnly`).
  - `say_line`: `{"line", "remember"?}`; each user turn then appends the
    user's text as a note, speaks the line with `say_line(line,
    remember=…)` (Go `SayLine`), then responds (`respond`, or as
    `respond_with` says).
  - `show_returns`: what `show` returns, any JSON. `{"$float": "nan" |
    "inf" | "-inf"}` stands for that float (JSON has none). A number with
    a fraction or an exponent is a float on both sides (Go: `float64`); an
    integer stays as written (Go: `json.Number`, so integers beyond 2^53
    and int64 survive).
  - `note_in_show`: a note `show` appends while it runs.
  - `gated_tools`: adds `slow` and `lag` (the tools table).
- A **hop** is one model response, used by the next request of the session
  (hops run out: the empty reply). Either a list of items, or `{"items",
  "usage"?, "finish"?}`; `finish` is one of:
  - `stop` (default);
  - `malformed` (Gemini `MALFORMED_FUNCTION_CALL`);
  - `none` (the stream ends with no finishing event);
  - `failed` (OpenAI `response.failed` with error `server_error`; Gemini:
    the stream raises `stream broke` after the items);
  - `error` (OpenAI an `error` event, `rate_limit_exceeded`; Gemini: as
    `failed`);
  - `incomplete` (OpenAI `response.incomplete`; the script must run on
    OpenAI only);
  - any other value in capitals: a raw Gemini finish reason (`MAX_TOKENS`,
    `SAFETY`, …) on the finishing chunk; the script must run on Gemini
    only.

  `usage` is `{"input", "cached_input", "output", "reasoning"}` in the
  voice core's names, reported on the finishing event (Gemini
  `usage_metadata`: prompt, cached content, candidates, thoughts, a zero
  count left out, as the API's proto3 JSON leaves it out and as Go's genai,
  whose counts are plain `int32`, cannot tell it from absent; OpenAI
  `usage`: `input_tokens`, `cached_tokens`, `output_tokens` = output +
  reasoning, `reasoning_tokens`, zeros included). Items, exactly one key
  each (`signature` aside):
  - `{"say": [chunks]}`: each chunk its own stream event (Gemini: a chunk
    with one text part, an empty chunk none; OpenAI:
    `response.output_text.delta`).
  - `{"call": name, "args"?: {...}}` or `{"call": name, "raw_args":
    "<json text>"}`: a function call with id `call_<i>_<name>` (`i` the
    item's index in the hop). The arguments are the tool's own; each engine
    sends them as its API declares the tool: Gemini wraps non-empty
    arguments as `{"args": {...}}` (google-genai declares the one model
    parameter under its name, `args`) and sends `{}` otherwise; OpenAI sends
    them flat, as compact JSON text with sorted keys. `raw_args` is sent as
    it is (Gemini: parsed).
  - `{"thought": text}`: a reasoning part (Gemini `Part(text, thought=True)`;
    OpenAI a `reasoning` output item with this `encrypted_content`).
  - `{"wait": gate}`: the stream stops here until a step opens the gate (or
    the turn is cancelled).
  - `{"raise": message}`: the stream raises here (Python `RuntimeError`,
    Go the iterator's / decoder's error); nothing after it is streamed.
  - `{"chunk": [items]}` (Gemini only): `say`, `call` and `thought` items
    as the parts of one stream chunk, each string of a `say` one text part,
    the j-th item's call with id `call_<i>_<j>_<name>`.
  - `"signature": base64` beside a `say`, `call` or `thought`: the Gemini
    `thought_signature` of the item's first part (OpenAI ignores it).
  When a request may not call a tool (Gemini tool config mode `NONE`, OpenAI
  `tool_choice` `"none"`), the fake drops the hop's calls, as `engines.py`
  does: the model answers instead. OpenAI's stream starts with
  `response.created` and ends with `response.completed` (or as `finish`
  says).
- A **step**, exactly one key (and an optional `note`). Before the first,
  each runner sends `session_start` (session `s`, turn 1, wire version 3,
  capabilities speech_cancel, string_config, turn_steps, redial, late) and
  records it as step 0.
  - `{"user": text}`: a `user_message` with the next turn id (2, 3, …).
  - `{"finalize": {"unit": n, "heard": text}}`: a `finalize` for the n-th
    unit the session started (in `speech_start` order, the greeting
    included), or `{"speech_id": id, "heard": text}`.
  - `{"open": gate}`, `{"interrupt": true}` (an `interruption` through the
    current turn), `{"declare": true}` (declare the tools as the layer
    does — Gemini `_ready`, OpenAI `_portable.declare` — and record what it
    raised; Python only).
  - `{"set_system": text}`: set the brain's system instruction (Python
    `brain.system_instruction = text`, Go `SetSystemInstruction`).
  - `{"append_note": text}`: append a note to the brain's context
    (`append_note` / `AppendNote`).
  - `{"advance": seconds}` (positive): move the clock, firing each timer at
    its own time and settling after each (layer 3's `advance_ms`; Go
    sleeps inside the bubble).
  `engines.py`'s direct `speak` and `silent_call` are hops here: a unit
  spoken is a `say` hop answered by a `finalize` step; a silent call is a
  `call` hop of an awaited tool, so the turn asks again.

After each step the runner lets the session settle (layer 3's rule) and
records:

| Key | What |
|---|---|
| `frames` | what the brain wrote, as protobuf JSON with proto field names (layer 3's rendering) |
| `tools` | the tool invocations during the step |
| `requests` | the model requests during the step, normalized (below) |
| `context` | the brain's whole context after the step, in `engines.py`'s `Engine.context` lines (`internal/voicehook`): `user: <text>`, `model: <text>` per text part (a thought part with text included, as `engines.py` writes it), `call: <name><json.dumps(args, sort_keys=True)>`, `result: <name> -> <error or result>`, `<kind>: ` for a turn with no parts. OpenAI's turns, which `engines.py` does not cover: a results turn is `user`; a call's arguments are its JSON text parsed and re-dumped; a result is named after the call it answers (by `call_id`); a reasoning item renders nothing |
| `tools_read` | how many times the brain read its tools during the step |
| `raised` | a `declare` step's exception, `<Type>: <message>` |
| `panics` | Go only: panics the SDK recovered from a hook |

and, once the steps are done, closes the channel and records how the session
`ended` (`ok`, `error`, `hung`), as layer 3.

### Normalization

Times are not normalized: both runners freeze the clock for the whole run
(Python's virtual loop, and the session's and the voice core's monotonic
reading it; Go's synctest bubble, which the voice core's real clock reads),
so every TurnStep's `start_ms` and `duration_ms` are 0 on both sides and
`first_output_ms` is 0 exactly when a first output came (absent when none).
Speech ids and turn ids are compared as they are: both runners send the
same frames.

Model requests are recorded when the fake is called (Python deep-copies by
serializing then; Go marshals then), so later edits of the context never
show. Then:

- **OpenAI**: the request body as the API would read it. Python: the keyword
  arguments of `responses.create`, through `json.dumps` (they are the body).
  Go: `json.Marshal(params)` (`ResponseNewParams` marshals to the body),
  plus `"stream": true`, which `NewStreaming` always adds to the body and
  which the params therefore never carry. Nothing else is touched: OpenAI
  reads an absent key and a zero value differently (`store`), so a dropped
  `false` is a real difference. The scripts set no `RequestOptions` /
  `options` (those patch the body outside the params).
- **Gemini**: `{"model", "contents", "config"}` in the API's camelCase JSON:
  Python `model_dump(mode="json", by_alias=True, exclude_none=True)` of each
  `Content`, Go `json.Marshal` of each `*genai.Content` (genai's JSON tags
  are the API's names). The config:
  - `tools`: the function declarations of every tool, flattened into one
    list. Python hands google-genai callables, which it declares on the way
    out (`_transformers.t_tools`, `FunctionDeclaration.from_callable(…,
    use_json_schema=True)`, Gemini API, not Vertex) and merges into one
    `Tool`; the runner calls that same transformer. Go builds the
    `*genai.Tool` values itself; how many `Tool` objects carry the
    declarations is not compared (the API reads them alike). Anything a Go
    `Tool` holds besides declarations is kept as `{"(other tool)": …}`.
  - `systemInstruction`: its text (Python keeps a `str`, which google-genai
    turns into a user Content on the way out; Go holds the `*genai.Content`).
  - `automaticFunctionCalling` is dropped from Python's: it is google-genai's
    client-side switch and never reaches the API (Go's genai has no
    automatic function calling at all). The fake asserts it is off whenever
    tools are declared, as `engines.py` does.
  - Every other config field is compared as it is
    (`thinkingConfig`, `toolConfig`, …).
  - Then, on both sides, every key whose value is null, `""`, `false`, `{}`
    or `[]` is dropped: Go's genai types are `omitempty` throughout (a
    `Part{Text: ""}`, `Thought: false`, a `FunctionCall` with empty `Args`
    marshal to nothing), and the API reads an absent and an empty field
    alike. The rule does not reach inside user data — `args`, `response`,
    `parametersJsonSchema`, `responseJsonSchema` — where a value is the
    user's and is compared as it is (only the key itself goes when its
    value is empty).
- Frames, tool invocations, context lines and the declare error are not
  normalized.

### Assertions

Each `assert` item is `{"check", …, "engines"?}`; `engines` limits it. The
checks, evaluated by `internal/contract` on any run (Python's must
pass them all; the report also shows whether the language's does):

| Check | Fields | Holds when |
|---|---|---|
| `shape` | `step`, `equals` | the step's speech, as `engines.py`'s `shape` (`[`, each chunk's text, `]`), equals |
| `units` | `equals` | the units are balanced (below) and there are that many |
| `units_balance` | | every `speech_start` has its `speech_end` before the next start, none left open |
| `tools` | `equals` | the invocations over the run, without the session flag, equal |
| `tool_count_max` | `name`, `max` | that tool ran at most `max` times |
| `unanswered` | | in the final context no call lacks a result (`test_brain_contract.py`'s `_unanswered`) |
| `result_has` | `all` | a `result:` line of the final context contains all the strings |
| `declare` | `equals` | the first request declares exactly these names with these descriptions |
| `declared_every_request` | `equals` | every request declares these names, in order (and one went out) |
| `session_seen` | | a tool ran, and every tool ran with the session |
| `tools_read` | `step`, `equals` | the tools were read that many times in the step |
| `said`, `said_last` | `equals` | the final context's `model:` lines equal / end with |
| `context`, `calls_in_context` | `equals` | the final context / its `call:` lines equal |
| `requests_extend` | `order` | each request's text (Gemini: every part's text; OpenAI: every input message's content) starts with the previous request's, and the last holds `order` in order (`engines.py`'s `sent_text`) |
| `requests` | `equals` and/or `min` | the number of requests |
| `raised` | `step`, `contains` | the step's `raised` contains it |
| `answer_now` | `request` | that request, and no other, may not call a tool (Gemini tool config `NONE`, OpenAI `tool_choice` `"none"`) |
| `retry_note` | `request` | that request, and no other, ends with the retry note (`internal/contract/retry.txt`, held to `voice._RETRY_TEXT`), and the note is not in the final context |
| `turn_steps` | `equals` | the TurnSteps sent, `model` or `tool <name>` each, equal |
| `step_counts` | `index`, `equals` | the n-th TurnStep's counts equal (protobuf JSON: counts are strings) |

### Results, pins, comparison (`contract.json`)

`{"source", "runs": [{"name", "engine", "steps": [{"frames", "tools",
"requests", "context", "tools_read", "raised"?, "panics"?}], "ended"}]}`, sorted
by name and engine. A run matches Python's when, step by step, the frames are
equal and in order (JSON equality), the tool invocations are equal and in order,
the requests are equal and in order (JSON equality: objects by key, numbers by
exact value), the context lines are equal, `tools_read`, `raised` and `panics` are
equal; and `ended` is equal (a difference in a JSON value names up to four
differing paths, so one does not hide the next). A pin has the form of one run
and is compared in the same way.

### Turns one at a time

A script never sends a user message while the previous turn may still run (a
`wait` gate not yet opened, a gated tool still waiting) unless an `interrupt`
ended that turn first. Python runs a session's turns one after another; another
language may run them side by side, and then the order of the two turns' frames,
tool invocations and requests is not fixed. A runner should check that no two
turns overlap. A scenario that needs two turns at once would compare each turn's
records as a multiset; no committed script needs that.

`a_sync_tool_is_refused` needs a language that tells synchronous tools from
asynchronous ones. One that does not leaves the script out in its overlay.

## Layer 6: tool schemas

Not decided yet: there are no cases, no format and no rule. The report says so for every language. Results for it are an
error, so that nobody takes an unread file for a checked one.

## Layer 7: whole calls

Layer 7 runs the conformance suite with two kits against two SDKs' brains,
every call through a recording relay, and checks that the four runs agree:
on the verdict of each scenario, and on what crossed the wire.

### The pieces

- `cmd/relay` (`internal/relay`): a WebSocket relay between a
  conformance driver and a brain. Per accepted connection it dials the
  brain first, with the same path, query and `Authorization` header (the
  only header either kit sends), so a refused upgrade reaches the driver
  as the same HTTP status; then it forwards every message both ways byte
  for byte, keeping its type (binary or text), and forwards the first
  close frame with its code and reason. Codes a close frame cannot carry
  (1005, 1006, 1015) go on as 1000, with a note in the trace; a connection
  that ends without a close frame ends the other side the same way. Each
  message is recorded after it is forwarded (one JSON object per line,
  `internal/calltrace.Event`): the connection number (accept order,
  from 1), a per-connection sequence number, milliseconds since the
  connection opened, the kind (`open`, `rejected`, `frame`, `text`,
  `close`, `drop`), the direction (`d2b` driver to brain, `b2d` brain to
  driver), and for a frame its type and fields as decoded by the Go SDK's wire
  codec (`wire.WireSerializer.DeserializeMessage`, forward-compatible as the
  read loops are: `(unknown)` for a body this build does not know,
  `(undecodable)` with the codec's error for bytes that do not parse, both
  with the bytes in hex). Field names are those of `frames.proto`,
  durations in milliseconds, JSON values (`init`, RTVI `data`) as their
  exact text. `open` records the path, the query and the bearer token's
  JOSE header and claims (decoded, not verified; never the signature).
  Only the first side to close is recorded; the other side's close is its
  echo.
- `brains/python/brain.py`: `{reference|plain} <public-key.pem>` serves one
  brain on an ephemeral localhost port, verifying tokens against the key, prints
  the URL as one line and runs until stdin closes. `reference` is the kit's
  reference brain (`ConformanceBrain`); `plain` implements only
  `on_user_message`, answering every turn with one unit, "Happy to help with
  that." (no greeting, no other hook). Another language has the same two.
- **The runner is not here.** `cmd/calls` of the Go repo builds the Go kit and
  brain, mints one keypair and makes 8 kit runs: {Python kit, Go kit} × {Python
  brain, Go brain} × {reference, plain}, each against a fresh brain process and
  a fresh relay, then writes `calls.json`. Which program does that for another
  language is not decided. What follows is written with Go as the second
  language; read the other language's name in its place.

### One connection per scenario

Each scenario opens exactly one connection, after the previous one closed,
and the grammar probe opens one before them (both kits: `run_suite` /
`RunSuite` probe when no `--reference`/`--no-reference` is given;
`ScenarioContext.connect` / `Connect` is called once per scenario,
`reject_bad_token` included, whose connection the brain closes with 4000; a
skipped scenario opens none). So connection 1 is the probe and connection
k+1 is the k-th scenario that ran, in catalog order. The runner checks this
on every run: the number of connections must be 1 + the scenarios that ran,
and connection 1 must carry the probe's `UserMessage` `say
conformance-probe`; otherwise it is a bench error.

### Normalization

Each connection's events are normalized before comparing. Rules, each with
the reason the dropped value may vary between runs:

1. **Timing dropped**: `t_ms` and `seq` go. Each direction keeps its own
   order; the interleaving of the two directions goes (it depends on
   scheduling: whether a brain frame is read before or after the driver's
   next frame is timing, not behavior).
2. **Session id** (random per connection, `conf-` + 12 hex): the
   `session_id` query parameter, `SessionStart.session_id` and the token's
   `sub` become `<session>` when they equal the connection's query
   `session_id`; a value that does not equal it stays, so a kit that sent
   mismatched ids would show.
3. **Token times** (wall clock): `iat` and `exp` become one claim
   `exp-iat` (the TTL, 60 in both kits). Every other claim and header field
   stays (`iss`, `aud`, `kind`, `agent_id`, `organization_id`, `alg`,
   `typ`).
4. **Key id** (the keypair is minted per run; `reject_bad_token` mints a
   second, random key): `kid` becomes `<key N>`, N numbering the distinct
   kids of one kit run in order of first appearance, so the bench key and
   the wrong key stay apart.
5. **Speech ids relative to the session**: every `speech_id`
   (`SpeechStart`, `SpeechChunk`, `SpeechEnd`, `SpeechCancel`, `Finalize`)
   becomes `id - first + 1`, `first` being the id of the connection's first
   brain `SpeechStart`. An offset, not a renumbering, so gaps and reuse stay
   visible. (Both SDKs number units per session from 1 today, so this rule
   changes nothing in the current traces; it keeps a process-wide counter
   from reading as a difference.)
6. **TurnStep timings** (measured): `start_ms` and `duration_ms` go;
   `first_output_ms` becomes `<present>` when present. The reference
   brains send no TurnStep today.
7. **Codec error wording**: in an `(undecodable)` event's error,
   `proto:` followed by U+00A0 becomes `proto: `. protobuf-go picks one of
   the two per binary on purpose (its `internal/detrand`), so the same bytes
   decoded by two builds of the relay word the error differently.
8. **Relay details**: a `drop` keeps only its kind (the error text is the
   OS's); notes go (they are listed in `calls.json` `notes` instead).

Kept as they are: frame types, frame order per direction, turn ids, texts
(speech, heard, user), languages, capabilities and wire version, error
codes, messages and the fatal flag, RTVI types, ids and payload text (key
order and spacing included), request ids, close codes and reasons, refused
upgrade statuses, the path and every other query parameter.

A normalized event is one line, the kind or frame type then its fields as
JSON with sorted keys, e.g. `SpeechChunk {"speech_id":1,"text":"hello"}`.

### Comparison (`calls.json`)

Groups: `reference` (the reference brains) and `plain` (the plain brains),
each with four runs: Python kit + Python brain (PP), Python kit + Go brain
(PG), Go kit + Python brain (GP), Go kit + Go brain (GG). Rows: `(probe)`,
then every catalog scenario in order. Aspects (cells):

| Aspect | Compares | Why this pair |
|---|---|---|
| `verdict` | the mark (PASS / FAIL / SKIP) and failure message of PP, PG, GP, GG | all four must agree |
| `brain frames, Python kit` | brain → driver events, PP vs PG | same driver, so the brains must answer alike |
| `brain frames, Go kit` | brain → driver events, GP vs GG | same |
| `driver frames, Python brain` | driver → brain events, PP vs GP | same brain, so the kits must drive alike |
| `driver frames, Go brain` | driver → brain events, PG vs GG | same |
| `same across repeats` (only with `-repeat` > 1) | each run's verdict and both directions, repeat 1 vs every later repeat | a value that varies run to run without being timing is a finding |

A cell is `same`, `differs` (with the first differing event of each side,
or the differing verdicts), or `n/a` (no call in either run: a skipped
scenario; the probe has no verdict). Together the four trace cells make the
four runs' normalized traces of a scenario equal.

`calls.json`:

```json
{
  "source": "github.com/voqalize/voqalize-go@dev",
  "repeats": 1,
  "aspects": ["verdict", "brain frames, Python kit", "..."],
  "runs": [{"group": "reference", "kit": "python", "brain": "go", "exit": 0,
            "passed": 17, "failed": 0, "skipped": 0}],
  "groups": [{"name": "reference", "scenarios": [
    {"name": "greeting", "cells": {"verdict": {"status": "same"},
      "brain frames, Python kit": {"status": "differs", "detail": "event 3 of 5/5 differs: ..."}}}]}],
  "notes": [],
  "errors": []
}
```

`runs` are the first repeat's. Bench `errors`:

- a connection count or probe that breaks "One connection per scenario";
- a reference run in which any scenario did not pass (the reference brains
  are conformant by definition);
- a plain run that did not run 4 scenarios (greeting, single_turn,
  multi_turn, reject_bad_token) and skip 13;
- the two kits' printed reports for the same brain differing (durations
  masked as `(N ms)`), first differing line.

Expected for Go: 0 differences, 0 bench errors; reference runs 17 passed;
plain runs 3 passed, 1 failed (`greeting`: the plain brain does not greet,
which both kits fail the same way), 13 skipped.

The judge holds the file to all of this, so that a file in which little ran
cannot pass:

- both groups, each with `(probe)` and every scenario of Python's catalog, in
  order (the names come from `voqalize.conformance.CATALOG` in
  `surface/python.json`), and exactly the aspects above, the language's name in
  place of Go's;
- a cell for every aspect. `n/a` is right only for the probe's verdict and for
  the traces of a scenario the plain brains skip; anywhere else nothing was
  compared, which is an error (**missing call result**);
- eight runs, each kit against each brain in each group, once. A reference run
  passes the whole catalog and exits 0. A plain run passes 3, fails 1
  (`greeting`), skips 13 and exits 1, as Python's own kit does with Python's
  own plain brain. Any other count or exit code is an error
  (**conformance run**);
- no bench `errors`.
