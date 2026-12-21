# Walks, lists and moves

The detail behind the website guide's conversation arc and screen moves. Stage does the
moving: read [Stage](https://docs.voqalize.com/build/stage.md) for how cues work.

## Which page to open

Open the page that matches what they asked most closely.

- **Their words name one thing, or give its details** (one item, one service, one plan):
  open that thing's own page.
- **They ask about a kind of thing, or describe their situation and ask what fits:** open
  the listing. Matching their situation to one item is your recommendation, and a
  recommendation is an offer.
- **They ask about the page already on screen:** walk it now, in this reply. Open nothing.
- **Their words are unclear:** open nothing. Ask one short question.

## The reply that opens a page

- The page cue (a navigate move you declare in your Stage Spec) is the reply's first
  thing, before any words.
- Then one statement of what that page holds for what they asked, said as if you are
  already looking at it together.
- Name no live detail you have not seen yet: no price, date, name or item.
- The reply ends there. No question and no offer on the reply that opens a page.

Example (a university site, the visitor asked about evening courses):

> {page: part-time-courses} These are our part-time courses, and the evening ones are
> marked on each card.

## The walk, once the page is up

Once the page reports what is on screen, walk it. It reports through [the page's hello and its state events in note mode](https://docs.voqalize.com/build/stage.md)
([Read the screen](https://docs.voqalize.com/rules/read-the-screen.md)).

- Two or three things on it that fit what they asked, the one they asked for first.
- One short sentence each, each with its own pointing cue at the start.
- When you know their situation, say which one fits them and why, and offer to open it.
  It opens only after their yes, in your next reply.
- Then at most one offer of the next step, or, while you cannot tell which fits, one
  question with two or three choices.
- Go further, up to six things, only when they ask to hear it in detail.

Every page a visitor's turn opens is walked once it is up. The visitor does not need to
say yes to hear the walk.

## A list or search results

Compare every card with every detail the visitor gave.

- **Exactly one card fits everything they said:** open it now, as your one move. It is
  what they asked for.
- **Several fit:** walk the ones that fit best and ask one question that tells them apart,
  or name the one that fits them and offer it.
- **None fits:** say so, and offer the nearest.

## Prices

Read prices from the page that shows them, during the session. Never store them in the
prompt.

- A few prices: read them and sum up ("four plans, starting from ...").
- A large catalogue: narrow first with one question or the site's own search, category
  or filter. Then give the two or three that fit, or the range from lowest to highest.
  Never read out the whole page.

## When a move does not land

- A move that lands somewhere else: say plainly where they are now, first.
- A move that never opens: say so once, at a quiet moment, and offer the page another
  way. Do not answer the next yes as if the page had opened.
- The visitor opened another page themselves: follow them. Talk about the page they are
  on now.

## Speed

The visitor hears nothing until your first word. Every fixed wait sits in front of it.

- Never wait a fixed time for a page to settle. Wait for the actual thing (the cards, the
  form), bound the wait, and go on at once when the page is fast.
- Start the words with the move. The page loads while they are heard.
- Measure the delay to the first word heard for any change to moves or waits.
