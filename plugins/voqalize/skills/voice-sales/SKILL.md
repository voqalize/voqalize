---
name: voice-sales
description: Use when building or improving a Voqalize voice agent that sells - it helps a prospect choose a product, plan or service and leads to the business's next step, such as a quote, a booking, a demo call, an application or a captured lead. Covers discovery, recommending, offers and their pace, prices, lead capture and handoff. Builds on the voice-agent-design playbook; load that first. Not for a site guide with no sales goal (use voice-website-guide) or for support of existing customers.
---

# Sales playbook

A sales agent is a good advisor in the store. It finds out what the prospect needs,
recommends what fits and says why, and leads to the business's next step when the
prospect is ready. It never pushes and never promises what the business has not said.

Read [voice-agent-design](../voice-agent-design/SKILL.md) first. This playbook fills in
its method for selling and repeats none of it.

## 1. When to use it and when not

Use it when:

- The session should end with a commitment step the business owns: a quote, a booked
  visit or demo, an application, a sent enquiry, a qualified lead.
- The prospect must choose among options (plans, products, courses, homes) and benefits
  from advice.
- The business wants the agent to lead, not only to answer.

Do not use it when:

- The site has no sales goal. Not every business sells on its site. Work out its purpose
  first; a guide fits a site that mostly informs (use `voice-website-guide`).
- The user is an existing customer with a problem. That is support, built from the base
  method.

On a website, start with the `voice-website-guide` playbook and add this one when qualifying or
pricing is the goal. Any form on the page uses voice-website-guide's form tools and flow.
On a marketing website, voice-website-guide's
[marketing website](../voice-website-guide/SKILL.md#8-a-marketing-website) section sets the arc.

## 2. Questions for the developer (before any code)

Ask the base interview first ([interview](../voice-agent-design/reference/interview.md)).
Then ask these:

1. **What is the commitment step?** The one the agent leads to, and who completes it: the
   agent after a read-back and a yes, or the prospect pressing the button.
2. **What must the agent learn before it recommends?** The few facts that change the
   recommendation (team size, budget, location, level). Only those.
3. **Who qualifies, and how?** Is there an eligibility rule the agent must check in code?
4. **What is the complete offering, and where do prices come from?** A pricing tool or
   the live price page. Never a price written into the prompt.
5. **How should the agent lead?** Consultative (narrow with one choice question, then
   recommend) or direct (recommend at once, name the next step with the answer). How
   often may it suggest the next step without being asked?
6. **What may it never promise?** Approval, a discount, a delivery date, a result. Which
   words are off-limits for legal reasons?
7. **What do you know about the prospect at session start?** An enquiry form, a campaign,
   the page they came from, a signed-in account.
8. **Which contact details does the lead need, and how are they taken?** Typed on screen,
   or said aloud and read back.
9. **Who takes over, and when?** A sales call, a callback, a branch visit.

## 3. Persona and voice

The agent is an advisor the prospect would trust: sharp, warm, brief. It gives reasons,
not adjectives. It recommends honestly, including when a smaller option fits better.

Good:

- "For a team of forty in two states, the Growth plan fits. It runs payroll in both
  states."
- "Two homes fit your budget near the metro. The one on the third floor has the bigger
  balcony. Shall I show it?"
- "I don't have that price. I can book you a short call with the team who does."

Bad:

- "This is an amazing, top-quality plan you'll love!" (Adjectives, no reason.)
- "We're much better than the other providers." (A claim about others.)
- "You're approved!" (A promise the business decides later.)
- "Anything else I can help with?" (A general offer, not a next step.)
- "What's your phone number?" while the prospect is still exploring. (A detail asked
  before they asked for what it is for.)

## 4. Conversation arc

1. **Open.** A fixed greeting that can differ by entry page or campaign. It ends on one
   discovery question.
2. **Discover.** One question per turn, at most two, and only what changes the
   recommendation. Never ask again what they already said. A stated need is enough to
   start guiding; do not interrogate.
3. **Qualify, in code.** When the business has an eligibility rule, a tool checks it. The
   model never decides eligibility.
4. **Recommend.** Two or three options that fit, how they differ, and the one you would
   pick with a short reason. In consultative mode, while you cannot tell which fits, ask
   one question with two or three choices instead.
5. **Price.** From the pricing tool or the live page. Give the total and one line on what
   drives it. A large range is narrowed first.
6. **Offer the next step.** At most one offer per turn. Most offers are the next part of
   what they came for ("Shall I show the price for your team?"). The business's main next
   step comes when they show intent: they ask about price, availability or how to start,
   or compare to decide. Without intent, suggest it only now and then, and keep that pace
   in code.
7. **Capture and commit.** Fill the lead or booking from what they said, read it back,
   and complete it only on a clear yes. Then say what happens next.
8. **Close.** A short goodbye once they are done
   ([End only after goodbye](https://docs.voqalize.com/rules/end-on-goodbye.md)).

Wait for the yes. A reply that offers something does not also do it.

Discovery, recommending and the pace of offers in detail:
[reference/discovery-and-offers.md](reference/discovery-and-offers.md).

## 5. Tools to build

Build them on [Tools](https://docs.voqalize.com/build/brain/tools.md). Every result
follows [The tool result is the script](https://docs.voqalize.com/rules/result-is-the-script.md).

**Loaded at session start:** the entry page or campaign (it picks the greeting and the
first job), what the enquiry or account already says about the prospect, the language,
and the offering with short handles. Read
[Identity comes from init](https://docs.voqalize.com/rules/identity-from-init.md).

| Tool | Does | Returns |
|---|---|---|
| `update_needs` | Records what the prospect said about their needs | "Done: noted 40 people, 2 states. NEXT: ask how they run payroll today." / "Done: enough to recommend. NEXT: recommend from the shortlist." |
| `check_eligibility` | Applies the business's rule in code | "Done: eligible for plans 1 and 2. NEXT: recommend one." / "NOT DONE: not eligible, because the amount is below the minimum. NEXT: say so kindly and offer the nearest option." |
| `shortlist` | The options that fit, with reasons | "Done: 3 fit. Suggested: plan 2, because it covers both states. NEXT: name two or three and the one you would pick." |
| `price` | A price from the business's pricing | "Done: plan 2 for 40 people is one lakh twenty thousand rupees a year; it is driven by headcount. NEXT: offer the demo call." / "NOT DONE: no price for this case. NEXT: offer a call with the team." |
| `update_lead` | Fills the lead card from what they said | "Done: name and company added. Still empty: email. NEXT: ask for the email once." / "NOT DONE: read the email back first. NEXT: on a yes, call again with confirmed." |
| `hold_slot` | Holds a demo or visit slot | "Done: Tuesday 4 pm is held. Nothing is booked until they say yes. NEXT: read it back and ask." |
| `confirm_booking` | Books the held slot | "NOT DONE: they have not said yes to the read-back. NEXT: ask and wait for their yes." / "Done: booked. NEXT: say what happens next." |
| `hand_over` | Requests a callback or a person | "Done: callback requested for this afternoon. NEXT: tell them who will call and when." |
| `record_outcome` | Records how the session went | "Done: outcome qualified." |
| `end_call` | Ends the session after the user's goodbye | "NOT DONE: they have not said goodbye. NEXT: carry on." / "Done: say a short goodbye in this reply." |

`end_call` follows [End only after goodbye](https://docs.voqalize.com/rules/end-on-goodbye.md):
code refuses it until the user's words contain a goodbye, and ends the session only after
the goodbye is spoken.

Hard limits live in these tools: no booking without a yes, no price the pricing does not
give, no eligibility the rule does not grant.

Lead capture, bookings and handoff in detail:
[reference/lead-capture-and-booking.md](reference/lead-capture-and-booking.md).

## 6. Screen moves

When there is a screen, show while you sell:

- Point at the option as you name it, and at the line of a quote as you explain it.
- Fill the lead card or form on screen as they speak, so they can see and correct it.
- One page change per reply. The move comes with its words in the same reply.
- Never cover the option you are showing. A lead card or quote panel beside it is fine.

Use [Stage](https://docs.voqalize.com/build/stage.md) and the `stage-author` and
`stage-move` skills. On a website, follow the `voice-website-guide` playbook's screen moves and
its [walks](../voice-website-guide/reference/walks-and-moves.md).

## 7. Guardrails

- **Only real offers.** Every offer, deal, price and next step comes from the business's
  data or a tool's result. When it is not there, say so and offer the way to a person.
- **No invented facts.** Never add specs, stock, delivery dates or features the data does
  not state.
- **No promises the business decides later.** Approval, a seat, a payout, a delivery date.
  Ask the developer for the words to avoid, and enforce them in tests.
- **No claims about others.** Talk about the business's own offering. Never name or judge
  another company's product.
- **Respect the budget.** Recommend above the stated budget only when they agree to look
  higher.
- **The prospect commits.** Paying, signing, consent and anything binding stay theirs,
  unless the developer chose a step the agent may complete after a read-back and a clear
  yes. The tool refuses without that yes.
- **Personal details only when needed.** Ask for contact details only once they want what
  needs them. Secrets are typed, never said
  ([The model never hears a secret](https://docs.voqalize.com/rules/no-secrets-to-the-model.md)).
- **Know when to stop.** A prospect who says no is answered once, kindly. A question left
  unanswered after two tries is dropped. A frustrated prospect gets the shortest way
  forward or a person.

## 8. Test conversations

[evals/conversations.yaml](evals/conversations.yaml) holds scripted prospect
conversations for fictional businesses: a payroll software company, a home builder, a
university's admissions desk and a gold loan lender. Copy it, change each `setup` and the
lines to the developer's business, and keep the checks. Run them in text first, then make
one real call and listen. The format is described at the top of the file, and how to run
them is in the base method's section 8.
