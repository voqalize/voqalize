# proto — the Voqalize wire contract

The canonical protobuf schema for the Voqalize wire lives in
[`voqalize/frames/frames.proto`](voqalize/frames/frames.proto). Everything a
brain sends or receives is one envelope from that file. The proto package is
`voqalize.frames`.

This is the **contract of record**. The SDKs in this repo are generated from
(Python) or written against (React) this schema; the hosted Voqalize runtime
speaks the same set. The wire protocol itself is language-neutral — this proto
is the contract a future Go (or any other language) SDK would regenerate stubs
from.

The wire has two planes. The **voice plane** — turns, speech units, heard truth,
the control leg — is Voqalize's own vocabulary. The **RTVI plane** is a tunnel:
one `RTVIFrame` carries one pipecat RTVI message, and Voqalize forwards the
whitelisted types verbatim in both directions.

- Every identifier lives in the body that mints or references it. The envelope
  is the `oneof` and nothing else.
- Opaque payloads are JSON-encoded strings (no `google.protobuf.Struct`
  dependency).

## Regenerating stubs

From the repo root:

```bash
make proto
```

This runs `buf lint` + `buf generate` and copies the generated stub into the
SDK that consumes it — the Python stub into
`sdk/python/src/voqalize/sdk/wire/_frames_pb2.py`. Run it after editing any
`*.proto`. The generated `gen/` tree is git-ignored; the copied-in stub is
committed with the SDK.

**Never read `gen/` as the contract.** Because it is ignored, the copy on your
disk is whatever the last `buf generate` in this checkout produced, from
whatever branch was checked out then, so it can carry fields `frames.proto`
does not have. The contract is `voqalize/frames/frames.proto` and the SDK's
`wire/` module that is committed beside it.

The private platform repo's control plane and voice runtime are built against
this same schema.
