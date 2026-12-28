# Flowforge

A voice workflow studio: an administrator authors and edits service-request
workflows by talking to a copilot, Ada.

## How it is built

- **A workflow is a block-based statechart over a typed context.** It is
  assembled from a governed connector catalogue and block palette
  (`frontend/src/data.ts`), never generated free-form. The renderer is an
  opinionated vertical flow (`frontend/src/flow.tsx`), not a canvas. **Why:** an
  administrator edits a governed process; a free-form canvas invites shapes the
  runtime cannot run.
- **Guards and code blocks are JavaScript over `ctx`**, and the store's small
  statechart interpreter really runs them (`frontend/src/store.tsx`), so a test
  run and the persona run are proofs rather than theatre. Context keys are dotted
  and nest: `requester.type` reads `ctx.requester.type`. Derived fields are flat:
  `privilegedApp` is read as `ctx.privilegedApp`.
- **Test is graph simulation**: "in {state}, {event} → expect {state}", plus a
  coverage linter that lists the unhandled (state, event) pairs.
- **The words are an administrator's, not a developer's**: Action, Decision,
  Script, steps, Live. Durable execution is described as "runs are durable; every
  step runs exactly once", and never by the name of a workflow engine or vendor
  (`backend/brain.py`, the PUBLISH section of the prompt).
- **The hero edit** inserts a Decision after manager approval: a contractor asking
  for a privileged app goes to a security review and then a VP, and rejoins the
  flow at provisioning.

The ref-backed store and its re-render trap are in
[`demos/README.md`](../README.md#a-ref-backed-store-needs-its-tick-in-the-providers-memo-deps).
