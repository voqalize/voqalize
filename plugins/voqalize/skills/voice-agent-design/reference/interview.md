# The interview: questions before any code

Ask these before you write a prompt or a tool. Explain each in plain words and say why
you ask it. When there are options, describe them and compare them in simple terms
before you ask the developer to choose. Ask again any question that was left unanswered.

Write the answers down in the project, for example in a `VOICE_AGENT.md` beside the
brain. The prompt, the tools and the test conversations are built from them.

## Success

- **What does a good session end with?** One outcome, said as something you can check:
  "a booked visit", "a sent enquiry", "the right plan page open". Why: the conversation
  arc leads there, and the test conversations check it.
- **What does a bad session look like?** A wrong promise, a pushy offer, a user who
  leaves without an answer. Why: these become guardrails and failing checks.

## What the agent may do, and what it may never do

- **List every action.** Answer a question, open a page, point at something, search,
  fill a form, add to a cart, book. Why: each action is a tool or a screen move, and
  nothing else may happen.
- **List what stays with the user.** Paying, signing in, consent, one-time codes,
  passwords, national identity numbers, and the final press on anything binding. Why:
  these are enforced in the tools, which refuse.
- **Which forms may the agent send for the user, after a read-back and a clear yes, and
  which does the user always send?** Why: the answer changes the tool's return contract.
  A send the agent makes is a confirmed tool call after the read-back and the yes, never a
  Stage cue: personal data is never sent by a move
  ([Stage](https://docs.voqalize.com/build/stage.md)).

## Who takes over

- **Where does a user go when the agent cannot help?** A phone number, a contact page,
  a chat with a person, a callback. Why: "say it is not here and offer a person" needs a
  real way to reach one.
- **What should make the agent hand over early?** A complaint, a medical or legal
  question, an angry user. Why: these become situations in the prompt.

## What the agent knows at session start

- **Is the user signed in, and what do you know about them?** Their name, account,
  orders, the page they started on. Why: you load this once at session start, from
  your backend, never from what the model says.
- **What does the page tell the agent while the session runs?** Which events, with
  which ids. Why: the agent reads the screen from events, not from memory.

## The business's real offering

- **What is the complete list?** Products, services, plans, branches, courses. Why: the
  prompt states the complete list and a rule for the nearest option; it never lists
  what the business lacks.
- **Where do prices live, and how often do they change?** Why: prices are read live
  from that place, never copied into the prompt.
- **Which facts may the agent state, and from which source?** Why: the agent says only
  what the business's data says. Never add specs, stock, delivery dates or claims that
  are not in that data.
- **Which next steps does the business have?** Book, buy, ask for a quote, apply, call.
  Why: the agent offers only these.

## Voice and language

- **Which languages do users speak, and how do you know a user's language?** Why: voice
  and language are set per session, from evidence.
- **Which names must be said right?** The brand, places, people, products. Why: you test
  each one by ear before you hand over.
- **What tone fits the business?** Warm and brief, formal, playful. Why: it becomes the
  persona's one line of manner.
