# Sources for the Doom content

Every fact in `chronicle.json` and every answer in `trivia.json` carries a `source_url`.
Each page below was opened and read (2026-12-10), not taken from search snippets.

## Doom's history (chronicle + doom trivia)

- Marvel Database (Fandom), Victor von Doom (Earth-616): https://marvel.fandom.com/wiki/Victor_von_Doom_(Earth-616)
  (the page refuses direct fetches with HTTP 402, so it was read whole through the wiki's own
  MediaWiki API: `api.php?action=parse&page=Victor_von_Doom_(Earth-616)&prop=wikitext`)
- Marvel.com, Doctor Doom, In Comics biography: https://www.marvel.com/characters/doctor-doom-victor-von-doom/in-comics
- Wikipedia, Doctor Doom: https://en.wikipedia.org/wiki/Doctor_Doom
- Wikipedia, Valeria Richards: https://en.wikipedia.org/wiki/Valeria_Richards
- Wikipedia, Infamous Iron Man: https://en.wikipedia.org/wiki/Infamous_Iron_Man

## Comics lore and multiverse (trivia)

- https://en.wikipedia.org/wiki/Fantastic_Four
- https://en.wikipedia.org/wiki/Silver_Surfer
- https://en.wikipedia.org/wiki/Squirrel_Girl
- https://en.wikipedia.org/wiki/Earth-616
- https://en.wikipedia.org/wiki/Secret_Wars (1984)
- https://en.wikipedia.org/wiki/Secret_Wars_(2015_comic_book)

## Films (trivia)

Released MCU films only. Latest released MCU film as of 2026-12-10 is Spider-Man: Brand New Day
(31 July 2026), per https://en.wikipedia.org/wiki/List_of_Marvel_Cinematic_Universe_films and
https://en.wikipedia.org/wiki/Spider-Man:_Brand_New_Day. No question uses Brand New Day, and nothing
uses Avengers: Doomsday (releases 18 December 2026).

- https://en.wikipedia.org/wiki/Iron_Man_(2008_film)
- https://en.wikipedia.org/wiki/Thor_(film)
- https://en.wikipedia.org/wiki/Captain_America:_The_First_Avenger
- https://en.wikipedia.org/wiki/The_Avengers_(2012_film)
- https://en.wikipedia.org/wiki/Avengers:_Age_of_Ultron
- https://en.wikipedia.org/wiki/Doctor_Strange_(2016_film)
- https://en.wikipedia.org/wiki/Black_Panther_(film)
- https://en.wikipedia.org/wiki/Avengers:_Infinity_War
- https://en.wikipedia.org/wiki/Captain_Marvel_(film)
- https://en.wikipedia.org/wiki/Avengers:_Endgame
- https://en.wikipedia.org/wiki/Spider-Man:_Into_the_Spider-Verse (Sony animated film, not MCU)
- https://en.wikipedia.org/wiki/Spider-Man:_No_Way_Home
- https://en.wikipedia.org/wiki/Doctor_Strange_in_the_Multiverse_of_Madness
- https://en.wikipedia.org/wiki/Deadpool_%26_Wolverine
- https://en.wikipedia.org/wiki/The_Fantastic_Four:_First_Steps

## Where the continuities disagree, and what we chose

The chronicle follows the modern retelling (Books of Doom, 2005-06, as summarised by the Marvel
Database) where it is consistent with Marvel.com's own biography. Points of disagreement:

- University: Fantastic Four Annual #2 and Marvel.com say "State University" in New York; the
  Wikipedia fictional biography says "Empire State University". We say State University and ask no
  trivia question about it.
- His mother's death: Marvel.com says she was lost "to a soldier's anger"; the Marvel Database says
  she was hunted and slain by King Vladimir's men after her pact with Mephisto; Wikipedia notes that
  Books of Doom instead has her killed through a demon she summoned. We say she made a pact with
  Mephisto and was slain by the King's men, and avoid "how did she die" trivia.
- The king: older tellings say a baron; the modern telling names King Vladimir. We use King Vladimir.
- Reed's warning: some accounts say Reed warned of a calculation error; others say Reed could not
  follow Doom's mix of science and magic. We use the warning (the classic version, also the basis of
  What If? #22).
- The scar: Marvel.com says the explosion left only small scars that Doom believed ruinous. The
  mask "put on before it could cool" is from the modern retelling (Marvel Database); Wikipedia's
  summary says the mask bonded to his skin. We use "put on while still hot" and do not claim how
  badly the mask burned him.
- Monks: Marvel.com says Tibet; the Marvel Database says a hidden order in the Himalayas (Tibetan
  monks in its overview). Trivia dm05 accepts Tibet or the Himalayas.

## Dropped as uncertain or out of scope

- Loki (TV series) TVA / He Who Remains questions: TV, not film. The TVA question uses Deadpool &
  Wolverine instead.
- The Silver Surfer in The Fantastic Four: First Steps is Shalla-Bal, not Norrin Radd, so no
  film question asks who the Surfer is.
- Answers that are hard to say aloud or that speech recognition mishears (2026-12-11): Mjolnir,
  Sokovia, Vormir, Kamar-Taj, the Chitauri, Norrin Radd, Doomstadt, Mephisto. Every answer in
  the bank is a word a visitor can say plainly and a recognizer can catch.
- Who Doom is in the MCU (Robert Downey Jr., cameos): left out entirely, per the no-Doomsday rule.
- "Doom's college" and "how did Doom's mother die" trivia: continuities disagree (above).
