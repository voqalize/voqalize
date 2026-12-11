---
title: Write for the ear
description: End every sentence with punctuation or it waits; stay under the chunk cap or the answer is lost; spell out ids, digits, prices and units.
---

Everything you send is read aloud, so write what you want to hear. End each sentence with punctuation, keep each one short, and write ids, prices, ranges and units the way a person says them.

**Why:**

- **Text with no sentence end waits.** Voqalize speaks a sentence at a time and holds text until one completes. One long unpunctuated clause is spoken only when `SpeechEnd` flushes it, so the user hears nothing until you finish.
- **A sentence over about 500 characters is refused.** The synthesizer rejects a frame past that cap, the turn produces no audio and the user hears nothing. In September 2026 a model streamed a 744-character block with no sentence end, a state dump it should never have said, and the answer was lost.
- **Written forms are misread.** A rupee amount with two decimals before a scale word ("₹1.25 crore") reached the voice as "one rupee and twenty five paisa crore", and a range with the scale said once ("₹8 to 12 lakh") was read "eight rupees to 12 lakh". The fix was to write what is meant: "eight to twelve lakh rupees".

**How to apply:**

- Tell the model in the prompt: short sentences, each ending in a period or question mark; no lists, markdown, symbols or dashes; prices as "299 dollars"; never read an id, code or bracket aloud ([Short handles, never tokens](/rules/short-handles/)).
- Return tool results as prose, not dict-shaped state the model may speak or copy.
- For a model that still slips, rewrite on the way out. Cut at sentence ends yourself, so a price split across two chunks is rewritten whole.

```python
import re
from collections.abc import AsyncIterator

from voqalize.sdk import SpeechChunk

PRICE = re.compile(r"\$(\d[\d,]*(?:\.\d+)?)")


def spoken(text: str) -> str:
    """'$1,299' becomes '1299 dollars'."""
    return PRICE.sub(lambda m: m.group(1).replace(",", "") + " dollars", text)


async def speak(pieces: AsyncIterator[str]) -> AsyncIterator[SpeechChunk]:
    """Yield whole sentences in spoken form from a stream of model text."""
    buf = ""
    async for piece in pieces:
        buf += piece
        cut = max(buf.rfind(". "), buf.rfind("? "), buf.rfind("! "))
        if cut >= 0:
            yield SpeechChunk(spoken(buf[: cut + 1]) + " ")
            buf = buf[cut + 2 :]
    if buf:
        yield SpeechChunk(spoken(buf))
```

Yield these between `SpeechStart()` and `SpeechEnd()` as usual. Whatever you rewrite is what the user hears, and `Finalize.heard` reports it, so record that in history rather than the original ([History is what the user heard](/rules/history-is-heard/)).

Related: [Answer first, then stop](/rules/answer-first/) · [Short handles, never tokens](/rules/short-handles/) · [Speaking](/build/brain/speaking/#stream-so-speech-starts-before-generation-ends)
