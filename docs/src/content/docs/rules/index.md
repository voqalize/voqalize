---
title: Rules for a voice brain
description: What production taught us about voice brains, one line per rule. Read it before you write a prompt or a tool; each line links to the rule, why it exists and how to apply it.
---

Voice punishes what chat forgives. Silence sounds like a dropped call, a word
spoken cannot be scrolled back, and the user can interrupt at any moment. The
rules below came out of building and running voice agents in production.

Each line is the rule itself. Its page gives the reason (**Why:**, what went
wrong in production) and the code (**How to apply:**). The longer argument
behind them is [Designing for voice](/design/).

## Speaking

- [Speak with every action](/rules/speak-with-the-action/) — A reply that only calls a tool is silence on the line; say a line and act in the same reply
- [Cover a turn that came back silent](/rules/silent-turn/) — Cover it in code: a written line from what the action did (instant), or ask the model again with tools off (more natural, costs 1.3–3.4 s); neither is the default, and either way the line is in the voice's language and out of history
- [Start with substance](/rules/start-with-substance/) — Voqalize has already acknowledged the turn with a line that fits it ("Let me check.", "Let's add it."); never open with filler; if you write your own openers, turn ack off
- [The greeting is a fixed line](/rules/fixed-greeting/) — A string or a template over `session.init`, never a model call
- [Write for the ear](/rules/write-for-the-ear/) — End every sentence with punctuation or it waits; stay under the chunk cap or the answer is lost; spell out ids, digits, prices and units
- [Answer first, then stop](/rules/answer-first/) — Lead with the answer, keep it short, ask one question at a time; the screen carries the detail

## Tools and state

- [Tools return in 20 ms](/rules/tool-budget/) — Prefetch in `on_session_start` and run slow work in its own task; a tool that takes longer than 20 ms makes the user wait, and the SDK logs it
- [Identity comes from init](/rules/identity-from-init/) — The customer id comes from `session.init`, which your server set at `sessions.connect`, never from anything the model says; prefetch their data with it in `on_session_start`
- [A read the user waits on owes an answer](/rules/needs-result-now/) — Mark a tool whose result the reply depends on `@needs_result_now`, and give the turn a fallback line in case the model still says nothing
- [The tool result is the script](/rules/result-is-the-script/) — Return "Done", "NOT DONE", "Already done" or "NEXT: …" from every tool; the model may say only what a result says happened
- [Short handles, never tokens](/rules/short-handles/) — Keep long opaque ids and tokens out of the model's context; give it a short handle and map it back to the real value in code
- [The model never hears a secret](/rules/no-secrets-to-the-model/) — Users type sign-ins, never say them; withhold spoken digits before the model sees them, and sign a user in only on your page's own sign-in event
- [State comes from your backend](/rules/state-from-backend/) — Each session rebuilds its state from your systems when it starts; the page never seeds the brain with a screen it loaded earlier
- [Read the screen, don't remember it](/rules/read-the-screen/) — Keep the screen out of the context and give the model a read tool; version the screen so an action aimed at a stale read is refused until the model reads again
- [Never block on the UI or a person](/rules/never-block/) — A tool that needs a click or a decision puts it on screen and returns at once; the answer arrives later as an event, and the next turn sees it
- [Actions are small and repeatable](/rules/small-actions/) — One action names one row and one change and is safe to apply twice, so a late or repeated delivery cannot undo what the user did by hand

## Turns

- [Survive a cancelled turn](/rules/cancel-safe/) — A turn can be cancelled before the user hears a word and then asked again (11.6% of owed turns; a third for one customer), so every side effect must be safe to repeat; key each write on the session, the action and its target
- [History is what the user heard](/rules/history-is-heard/) — After an interruption, keep the part the user heard (Finalize.heard), never what you generated; a unit nobody heard leaves history, and the user's turns stay verbatim
- [Expect false interruptions](/rules/false-interruptions/) — Background speech and noise can cut the agent off mid-reply, and it then waits for the user; keep replies short and turn on the idle callback so your brain can pick the thread back up
- [Patience is a trade-off](/rules/patience/) — Lower patience answers sooner and cuts users off more often (at 0, more than half of one customer's turn ends were false); set stt.patience, 0 to 10, for the callers you have
- [Switch language only on evidence](/rules/language-evidence/) — Change the call's language only after whole turns heard in it; short turns keep the call's language, noise can be heard as another one, and a region tag such as es-419 matches only a voice that lists it
- [End only after goodbye](/rules/end-on-goodbye/) — End the call only once the user has said goodbye; say yours in the same reply, and call session.end() after it is yielded so it plays in full

## The model

- [Reasoning changes what the agent does](/rules/model-reasoning/) — A lower reasoning setting answers sooner, but on some models the agent then says it will show something and never does; start at `medium`, lower it only after measuring, and check the setting reaches the model.

## Running it

- [Size your brain's host](/rules/size-the-host/) — A burst of brain_disconnected on one agent means your brain died first (one ran out of memory at 2 GiB with 40 calls per instance); measure memory per live session and set concurrency below it
- [Turn on redial before you redeploy](/rules/redial/) — A redeploy of your brain ends every live call unless redial is on; turn it on in on_session_start and rebuild each session's state from a store keyed by session.id
- [Health first](/rules/health-first/) — When users click join and nothing happens, call get_session_health before reading any log; it counts failed joins, shows them by hour and names the callers who never got in
- [Test in text, then dial](/rules/test-in-text/) — Drive your brain in text with the SDK's VoqalizeDriver, put a negative control on every check, assert on what the model was sent, wait 0.1 s after a page event, then make one real call
- [On mobile, check the network first](/rules/mobile-network/) — A weak uplink makes Voqalize mishear, so check the connection before your code; read the client's call health and tell the user when the uplink is poor
