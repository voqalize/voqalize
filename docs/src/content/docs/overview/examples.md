---
title: Examples
description: Every demo, grouped by the pattern it shows (screen actions, Stage, background work, init, rules in code, forms, multilingual, the avatar), each with a live link and its Python brain source.
---

Each demo is a complete app: a `frontend/` (the client on
`@voqalize/client-transport` in a Vite app) and a Python brain in `backend/`.
Try one live, then read its brain end to end. Most brains are a `GeminiBrain`;
the ones marked `OpenAIBrain` run on that class instead. The patterns carry over
to `LiteLLMBrain` and to a raw `Brain`.

## The brain drives the screen

The agent talks and, in the same turn, dispatches [actions](/build/brain/actions/) that the page renders. Clicks and form input come back to the brain as app events.

- **Travel Advisor**: builds a client itinerary on screen as a travel agent talks; edits one row at a time. Has the avatar. [Live](https://voqalize.com/demos/travel/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/travel)
- **Mobile Expert**: walks a phone buyer through a store and fills their cart; one search tool returns results the model reads before answering. [Live](https://voqalize.com/demos/shopping/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/shopping)
- **Returns Assistant**: looks up an order and drives a returns flow; a photo upload arrives as an app event without taking a turn. [Live](https://voqalize.com/demos/support/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/support)
- **Flowforge**: an admin assembles a workflow by talking; every edit names a block read off the screen. [Live](https://voqalize.com/demos/forge/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/forge)
- **Petwell Appointment Desk**: books a vet visit on a website, moving the visitor between pages, in several languages. Has the avatar. [Live](https://voqalize.com/demos/petwell/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/petwell)
- **Wanderloom Holidays** (`OpenAIBrain`): builds a whole holiday by voice, flights, hotels, activities and a priced package, edited item by item. [Live](https://voqalize.com/demos/holidays/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/holidays)
- **Kosha Homes** (`OpenAIBrain`): narrows homes by budget and commute as the filters and map move, then books a site visit, in English or Hindi. [Live](https://voqalize.com/demos/property/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/property)

## Stage: moves declared once

[Stage](/build/stage/) declares the moves an agent may make on a page in one spec, and can make each one as the voice reaches the words it belongs to.

- **Fernhollow Home**: a design adviser furnishes a room by voice: sets within budget, comparisons, look-alikes and sale prices on screen. Has the avatar. [Live](https://voqalize.com/demos/fernhollow/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/fernhollow)

## Work that runs in the background

The agent starts slow work, says so, and keeps talking while the results fill the screen.

- **Docket: Contract Review**: follows counsel reading a contract, marks clauses, and fans diligence out in parallel. Has the avatar. [Live](https://voqalize.com/demos/legal/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/legal)
- **Meridian Servicing Desk**: a mortgage advisor's copilot prepares one case while the advisor works another; the case queue arrives in `init`. Has the avatar. [Live](https://voqalize.com/demos/servicing/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/servicing)

## The app passes the user's context

The page's server sends what the brain needs about this user in [`init`](/build/brain/context/), and the brain reads it in `on_session_start`.

- **AI Interviewer**: the job, the candidate and the interview plan arrive per session; tools pace the sections. [Live](https://voqalize.com/demos/interview_bot/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/interview_bot)
- **Sugar Coach**: a daily diabetes check-in whose patient and scenario ride `init`; logs meals by voice and can switch to Hindi. [Live](https://voqalize.com/demos/sugar/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/sugar)

## Rules in code, decisions on screen

The brain keeps what must be right (sign-in, eligibility, policy, prices) in code, and the user confirms on screen.

- **Aura Bank Support**: signs the customer in on screen, then reads balances and statements with a handle the model can only pass back. [Live](https://voqalize.com/demos/aura/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/aura)
- **Global Bank** (`OpenAIBrain`): answers from the customer's own data, opens the right screen and confirms every change, in English or Hindi. [Live](https://voqalize.com/demos/bank/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/bank)
- **Vantage Bank Card Kiosk**: asks a few questions and ranks cards; eligibility runs in Python, and figures are spoken from words the tool wrote. Bilingual, with the avatar. [Live](https://voqalize.com/demos/kiosk/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/kiosk)
- **Paynora, in the HR app** (`OpenAIBrain`): inside an HR app, explains why a payslip changed and makes changes only after a confirm step. [Live](https://voqalize.com/demos/payroll_app/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/payroll_app)
- **Paynora, on the website** (`OpenAIBrain`): on a marketing site, qualifies a lead, works out the per-employee price and books a demo on screen. [Live](https://voqalize.com/demos/payroll_site/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/payroll_site)
- **Dantika Dental Front Desk** (`OpenAIBrain`): books on each dentist's real calendar, moves or cancels under the clinic's policy, and sends clinical questions to a dentist, in English or Hindi. [Live](https://voqalize.com/demos/dental/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/dental)
- **Hotel Belmonte Concierge** (`OpenAIBrain`): checks a guest in, orders food, books the spa and drives the screen while the guest presses the final button. [Live](https://voqalize.com/demos/belmonte/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/belmonte)
- **Chhatri Insurance** (`OpenAIBrain`): builds a quote from a few sentences with a live premium breakdown and fills a long claim form as the customer talks, in two languages. [Live](https://voqalize.com/demos/insurance/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/insurance)

## Forms filled as the user talks

The brain fills a long form field by field while the user describes the case.

- **Varenya University Admissions** (`OpenAIBrain`): narrows courses to those that fit, compares them side by side and fills the application as the family talks, in English or Hindi. [Live](https://voqalize.com/demos/university/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/university)
- **Fashio** (`OpenAIBrain`): finds the look from a whole sentence, advises size from each product's chart and stock, handles returns by the policy, in English or Hindi. [Live](https://voqalize.com/demos/fashio/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/fashio)
- **Sutrava Speak-Up Helpline** (`OpenAIBrain`): closes customer-service calls quietly and, for a real concern, asks follow-up questions step by step and files a case report, in English or Hindi. [Live](https://voqalize.com/demos/ethics/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/ethics)

## Multilingual

The brain sets the language for this user on both legs, and can switch it mid-session. See [Voice and language](/build/voice-and-language/).

- **Auric Gold Loan Advisor**: picks the language from the enquiry form's state before the greeting, and switches between Indic languages mid-session. [Live](https://voqalize.com/demos/lead_qual/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/lead_qual)
- **OrderDesk: B2B Order Intake**: takes spoken bulk orders in Hindi, resolves them against a real catalog, and asks one short question when a match is ambiguous. The user presses Confirm. [Live](https://voqalize.com/demos/orderdesk/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/orderdesk)

## The avatar

- **The Avatar**: pick an animated character and any language or accent its voice speaks, then chat about Harry Potter. The same brain runs the live session on the [avatar page](/build/avatar/). [Live](https://voqalize.com/demos/avatar/) · [Source](https://github.com/voqalize/voqalize/tree/main/demos/avatar)

## Read next

- [Status and support](/overview/status/): versions, clients and region.
- [Build an agent](/build/): every step, in order.
- [Build the brain](/build/brain/): the callbacks these demos implement.
