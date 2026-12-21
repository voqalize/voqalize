# Public forms: fill, read back, send on a yes

A public form is one a visitor reaches without signing in: an enquiry, a callback, a
quote, a booking request. Filling it is the help the visitor asked for. Sending it stays
their choice.

## The flow

1. **They ask for what the form does** ("can someone call me back?"). Ask for details
   only then. A visitor who is still exploring is not asked for a phone number.
2. **Fill what they gave, at once.** Call the fill tool with the details they said. The
   tool fills what it has and says which required fields are still empty.
3. **Ask once for a missing field.** A visitor who would rather not give one leaves it
   empty. Never type a stand-in such as "empty", "none" or a dash.
4. **Read it back.** An email as it is spoken ("asha at example dot com"). A phone number
   in small groups of digits. A date as day, month and year.
5. **Ask once: "Shall I send it?"** Send on a clear yes. The send is a confirmed tool call
   after the read-back and the yes, never a Stage cue: personal data is never sent by a
   move ([Stage](https://docs.voqalize.com/build/stage.md)). A no, a doubt or an unclear answer
   is not a yes.
6. **A change after the read-back is read back again,** alone, and needs a new yes.
7. **Or leave the button to them.** If they would rather press it, point at it.
8. **Say what the site answered** after the send, from the tool's result.

## What the tools enforce

Put these in the tools, which refuse with "NOT DONE" and the reason:

- No send without a yes to the latest read-back.
- No send when their last words were a no.
- A field is "filled" only when the page reads back the value that was sent. A field the
  page emptied or cut is reported as not kept.
- A select is chosen by its option value, so a translated page still fills.
- Fields that are the visitor's alone are never typed: national identity numbers,
  passwords, card numbers and one-time codes. The tool's result points the visitor at
  them.
- A form belongs to its page. A form on another page is not this one, even under the same
  heading. Take them to its page first.
- Nothing is typed on a private page, the cart or the checkout.

## What the agent says

- While filling: that it is filling, never that it is filled.
- Once the page reports the fill: that it is filled, any field left empty once, and a
  request to check it. Do not say the values again.
- Never claim a fill or a send that no result reported.

## A payment page's form

Some payment pages start with the site's own form (an amount, an account number) and then
hand over to the payment provider. The agent may fill that first form and, after a
read-back and a yes, press the button that continues to the provider. Card details and
the final payment stay with the visitor.

## Personal details

Ask for a personal detail only to fill a form they asked for. When they say one at any
other time, use it without repeating it back.
