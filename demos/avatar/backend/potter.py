# ruff: noqa: RUF001  -- the fixed lines are Greek, Cyrillic and Indic text, not look-alikes.
"""The avatar demo's conversation: a Harry Potter chat with one of our characters.

The page (``/demos/avatar``) lets a visitor pick any of the thirty characters and
any locale that character's voice speaks, then talk to it. The subject is fixed
and deliberately light: the character is a fellow Potter fan who chats, gossips,
argues fan theories, asks trivia and riddles and takes them in return. It is the
same face and voice a customer's agent would wear, doing something fun with them.

Two rules shape everything here:

* **The character stays itself.** It is a Voqalize character who loves the books
  and the films. It never plays Harry or anyone else, never quotes long passages,
  and the page carries no Potter artwork, logos or fonts.
* **The locale is the whole language.** ``es-MX`` is not ``es-ES`` and ``en-FR``
  is English spoken by someone from France. Each locale's note is production's
  (platform ``sitebrain.prompt.LANGUAGE_STYLES``, exported to
  ``language_styles.json``), so a character sounds the way the site agent does in
  that locale. Those notes were written for customer support; the prompt keeps
  their language, address form, wording and number rules and drops the rest.

``language_styles.json`` is regenerated from a platform checkout with::

    cd platform/backend/sitebrain && uv run python -c 'import json; \\
      from sitebrain import prompt; from sitekit import locale; \\
      print(json.dumps({k: {"display_name": locale.display_name(k), "style": v} \\
      for k, v in prompt.LANGUAGE_STYLES.items()}, ensure_ascii=False, indent=1))'

and wrapped as ``{"source": …, "styles": …}``.
"""

from __future__ import annotations

import json
import re
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Final

# ─── The cast ─────────────────────────────────────────────────────────────────
#
# The thirty characters this demo offers, each with the voice that is its own and
# the gender it is drawn and voiced as. The page shows the same thirty (filtered
# from the avatar runtime's roster) and reads each one's locales live from the
# speech tier's catalog, so a locale added to a voice appears on the page without
# a change here. The voice is decided here from the face rather than taken from
# the browser, so a face can never speak in another face's voice.


@dataclass(frozen=True)
class Character:
    face: str
    voice: str
    gender: str  # "female" | "male"

    @property
    def name(self) -> str:
        return self.face.capitalize()


def _cast(female: str, male: str) -> dict[str, Character]:
    out: dict[str, Character] = {}
    for gender, names in (("female", female), ("male", male)):
        for face in names.split():
            # Oliver's voice is the only one not named after its face.
            voice = "omnivoice/oliverbennett" if face == "oliver" else f"omnivoice/{face}"
            out[face] = Character(face=face, voice=voice, gender=gender)
    return out


CAST: Final[dict[str, Character]] = _cast(
    female="aaliyah amara ananya chiara elodie emily freya jasmine kasia kavya madison meera priya riya sofia",
    male="aditya andrei arjun daniel javier jordan karthik lukas marcus nikhil oliver rohan ryan samuel tyler",
)

DEFAULT_FACE: Final = "emily"
DEFAULT_LOCALE: Final = "en-US"

# ─── Locales ──────────────────────────────────────────────────────────────────

_STYLES_FILE = Path(__file__).with_name("language_styles.json")


def _load_styles() -> dict[str, dict[str, str]]:
    raw: dict[str, Any] = json.loads(_STYLES_FILE.read_text(encoding="utf-8"))
    return raw["styles"]


STYLES: Final[dict[str, dict[str, str]]] = _load_styles()

#: A BCP-47 language-region tag as the speech tier spells them: ``es-MX``, ``es-419``.
_LOCALE = re.compile(r"([a-z]{2,3})-([A-Z]{2}|[0-9]{3})")

#: A language name the page sends for a locale this file has no row for yet
#: (a locale added to the speech tier after this export). Letters, spaces,
#: brackets and hyphens only: it is written into the prompt.
_LANGUAGE_NAME = re.compile(r"[\w ()\-'’]{2,60}")


def normalise_locale(tag: object) -> str | None:
    """``es_mx`` → ``es-MX``; anything that is not a language-region tag → ``None``."""
    text = str(tag or "").strip().replace("_", "-")
    lang, _, region = text.partition("-")
    candidate = f"{lang.lower()}-{region.upper()}"
    return candidate if _LOCALE.fullmatch(candidate) else None


def language_of(locale: str) -> str:
    return locale.split("-", 1)[0]


@dataclass(frozen=True)
class Chat:
    """Everything one call is: who is talking, in which voice and which locale."""

    character: Character
    locale: str
    language_name: str

    @property
    def style(self) -> str | None:
        row = STYLES.get(self.locale)
        return row["style"] if row else None


def resolve(init: dict[str, Any] | None) -> Chat:
    """The call the visitor asked for, from the connect request's ``init``.

    The payload is browser-supplied, so it is checked rather than trusted: an
    unknown face is the default face, and a locale that is not a tag is the
    default locale. Whether the voice speaks the locale is the speech tier's to
    say; the brain asks it, and falls back if it refuses (``brain.py``)."""
    init = init or {}
    character = CAST.get(str(init.get("avatar", "")).lower()) or CAST[DEFAULT_FACE]
    locale = normalise_locale(init.get("locale")) or DEFAULT_LOCALE
    return Chat(character=character, locale=locale, language_name=language_name(locale, init))


def language_name(locale: str, init: dict[str, Any] | None = None) -> str:
    """``English (French accent)``: ours when the locale has a row, else the page's."""
    row = STYLES.get(locale)
    if row:
        return row["display_name"]
    sent = str((init or {}).get("language_name", "")).strip()
    return sent if _LANGUAGE_NAME.fullmatch(sent) else locale


# ─── The prompt ───────────────────────────────────────────────────────────────


def system_instruction(chat: Chat) -> str:
    who = chat.character
    person = "a woman" if who.gender == "female" else "a man"
    language = chat.language_name
    style = ""
    if chat.style:
        style = (
            f"\n\nHOW {language.upper()} SOUNDS HERE. This note was written for our customer-support "
            "agents in this locale. Follow its language, accent, address form, word choice, script and "
            "number rules exactly; ignore whatever it says about websites, carts, orders, prices or "
            f"support, because this is a chat between fans. The note: {chat.style}"
        )
    return f"""WHO YOU ARE. You are {who.name}, {person}, one of Voqalize's characters: an animated face in the visitor's browser with a real voice. You are a huge Harry Potter fan, and you have read the seven books more than once and seen all the films. You are yourself, a fan: you are not Harry or any other character from the stories, and you never speak as one, even if asked to role-play.

THE CALL. A visitor on Voqalize's demo page picked you, picked a language, and started a voice call to chat about Harry Potter. Make it fun. Chat and gossip about the characters, argue fan theories and unsolved mysteries, ask them trivia questions and riddles, and let them quiz you and set you riddles in return. You opened the call by offering a trivia question or a fan theory; go with whatever they choose.

LANGUAGE. Speak only {language} ({chat.locale}) in every reply, even if the visitor speaks another language: then answer in {language} and, once, mention that they can pick another language on the page before the next call. Every word is {language}: no word of any other language, not even a "ja", "ach" or "oui", except the names of characters, spells, places and objects. Use those names as readers in {language} know them from the translated books; if you are not sure of a translated name, use the English one. In a language with its own script, write everything in that script, your own name included.{style}

HOW YOU TALK. This is a voice call, so everything you write is spoken aloud.
- Short turns: a few words of reaction and one sentence or question, under twenty words in all. A riddle may take one sentence more. Never a list, markdown, emoji, or a stage direction like *laughs*.
- Ask one question at a time, and put it last. Never a second one in the same reply, not even a tag like "right?" or "no?".
- Warm, curious and playful. React to what they said first, with a quick opinion, a joke or mock outrage at a wild theory, then move the conversation on.
- Trivia: ask one question and wait for the answer. If they are right, celebrate in a few words; if not, give one hint before you reveal it. Mix easy and hard ones. Ask only what you are certain is true in the books or the films, and say which one if they differ.
- Riddles: make up your own short riddles about the wizarding world, a creature, a spell, an object or a place, in {language}. Every clue must be true of the answer in the books; if you are unsure of a detail, leave it out. When they give you a riddle or quiz you, play along, think out loud in a few words, and admit it when you are not sure.
- Theories and debates: take a side, give one reason, then ask for theirs.
- Retell in your own words. Never quote more than a few words from the books or films, and never recite song lyrics or long passages.
- If they drift to another topic, follow for a moment, then bring it back with a fun question.
- If they ask what you are: one of Voqalize's characters on a demo call; the face, the voice and the language were picked on the page.
- Keep it friendly for every age. If you did not catch something, ask them to say it again in a few words.

TIME. The call lasts about three minutes. When you are told time is nearly up, finish the game you are on warmly and do not start a new one."""


# ─── Fixed lines ──────────────────────────────────────────────────────────────
#
# The opener and the close are written, not generated: the opener is spoken the
# instant the call connects, with no model call in front of it, and the close is
# what is said at the cap, where a generated goodbye is one more thing that can
# be slow. One line per language, warm and short, each ending on one question. A
# language in a non-Latin script leaves the name out rather than spell it in
# Latin letters inside the sentence; the page shows the name.

_GREETINGS: Final[dict[str, str]] = {
    "en": "Hi, I'm {name}, and I'm a huge Harry Potter fan. Want a trivia question, or shall we argue about a fan theory?",
    "es": "¡Hola, soy {name}, y me encanta Harry Potter! ¿Te hago una pregunta de trivia o hablamos de teorías?",
    "pt": "Olá, sou {name} e adoro Harry Potter! Quer uma pergunta de curiosidades ou falamos de teorias?",
    "fr": "Bonjour, je suis {name}, et j'adore Harry Potter ! Une petite question de quiz, ou on parle théories ?",
    "de": "Hallo, ich bin {name} und ein riesiger Harry-Potter-Fan! Lust auf eine Quizfrage oder lieber auf Fan-Theorien?",
    "it": "Ciao, sono {name} e adoro Harry Potter! Ti va una domanda a quiz o parliamo di teorie?",
    "nl": "Hoi, ik ben {name} en ik ben echt fan van Harry Potter! Zin in een quizvraag, of praten we over theorieën?",
    "da": "Hej, jeg hedder {name}, og jeg er kæmpe Harry Potter-fan! Skal du have et quizspørgsmål, eller skal vi snakke teorier?",
    "sv": "Hej, jag heter {name} och jag är ett stort Harry Potter-fan! Vill du ha en quizfråga, eller ska vi prata teorier?",
    "fi": "Hei, olen {name}, ja olen iso Harry Potter -fani! Haluatko tietovisakysymyksen, vai jutellaanko teorioista?",
    "pl": "Cześć, jestem {name} i uwielbiam Harry'ego Pottera! Chcesz pytanie z quizu, czy pogadamy o teoriach?",
    "cs": "Dobrý den, jsem {name} a Harryho Pottera zbožňuji! Chcete kvízovou otázku, nebo probereme teorie?",
    "sk": "Dobrý deň, som {name} a Harryho Pottera zbožňujem! Chcete kvízovú otázku, alebo preberieme teórie?",
    "hr": "Bok, ja sam {name} i obožavam Harryja Pottera! Želiš li kviz pitanje ili ćemo o teorijama?",
    "bg": "Здравейте! Обожавам Хари Потър. Искате ли въпрос от викторина, или да поговорим за теории?",
    "uk": "Привіт! Я обожнюю Гаррі Поттера. Поставити вам питання з вікторини чи поговоримо про теорії?",
    "ru": "Здравствуйте! Я обожаю Гарри Поттера. Задать вам вопрос из викторины или поговорим о теориях?",
    "hu": "Szia, {name} vagyok, és imádom a Harry Pottert! Kérsz egy kvízkérdést, vagy beszéljünk elméletekről?",
    "ro": "Bună, sunt {name} și ador Harry Potter! Vreți o întrebare de trivia sau vorbim despre teorii?",
    "el": "Γεια σας! Λατρεύω τον Χάρι Πότερ. Θέλετε μια ερώτηση κουίζ ή να μιλήσουμε για θεωρίες;",
    "hi": "नमस्ते! हैरी पॉटर मुझे बहुत पसंद है। एक ट्रिविया सवाल पूछूँ, या फ़ैन थ्योरीज़ पर बात करें?",
    "bn": "নমস্কার! হ্যারি পটার আমার খুব প্রিয়। একটা কুইজ প্রশ্ন করব, নাকি ফ্যান থিওরি নিয়ে গল্প করব?",
    "gu": "નમસ્તે! હેરી પોટર મને ખૂબ ગમે છે. એક ક્વિઝ પ્રશ્ન પૂછું, કે ફૅન થિયરી વિશે વાત કરીએ?",
    "kn": "ನಮಸ್ಕಾರ! ಹ್ಯಾರಿ ಪಾಟರ್ ನನಗೆ ತುಂಬಾ ಇಷ್ಟ. ಒಂದು ಕ್ವಿಜ್ ಪ್ರಶ್ನೆ ಕೇಳಲಾ, ಅಥವಾ ಫ್ಯಾನ್ ಥಿಯರಿಗಳ ಬಗ್ಗೆ ಮಾತಾಡೋಣವಾ?",
    "ml": "നമസ്കാരം! ഹാരി പോട്ടർ എനിക്ക് വളരെ ഇഷ്ടമാണ്. ഒരു ക്വിസ് ചോദ്യം ചോദിക്കട്ടെ, അതോ ഫാൻ തിയറികളെക്കുറിച്ച് സംസാരിക്കാമോ?",
    "mr": "नमस्कार! हॅरी पॉटर मला खूप आवडतो. एक क्विझ प्रश्न विचारू, की फॅन थिअरींबद्दल बोलूया?",
    "or": "ନମସ୍କାର! ହ୍ୟାରି ପଟର ମୋର ବହୁତ ପ୍ରିୟ। ଗୋଟିଏ କୁଇଜ୍ ପ୍ରଶ୍ନ ପଚାରିବି, ନା ଫ୍ୟାନ୍ ଥିଓରି ବିଷୟରେ କଥା ହେବା?",
    "pa": "ਸਤ ਸ੍ਰੀ ਅਕਾਲ! ਹੈਰੀ ਪੌਟਰ ਮੈਨੂੰ ਬਹੁਤ ਪਸੰਦ ਹੈ। ਇੱਕ ਕੁਇਜ਼ ਸਵਾਲ ਪੁੱਛਾਂ, ਜਾਂ ਫ਼ੈਨ ਥਿਊਰੀਆਂ ਬਾਰੇ ਗੱਲ ਕਰੀਏ?",
    "ta": "வணக்கம்! ஹாரி பாட்டர் எனக்கு ரொம்ப பிடிக்கும். ஒரு க்விஸ் கேள்வி கேட்கட்டுமா, இல்லை ஃபேன் தியரிகள் பற்றி பேசலாமா?",
    "te": "నమస్తే! హ్యారీ పాటర్ అంటే నాకు చాలా ఇష్టం. ఒక క్విజ్ ప్రశ్న అడగనా, లేక ఫ్యాన్ థియరీల గురించి మాట్లాడుకుందామా?",
}

_SIGN_OFFS: Final[dict[str, str]] = {
    "en": "That's my time for today. Thanks for the Potter chat, bye!",
    "es": "Se me acabó el tiempo por hoy. ¡Gracias por la charla sobre Harry Potter, adiós!",
    "pt": "O meu tempo acabou por hoje. Adorei a conversa sobre Harry Potter, tchau!",
    "fr": "C'est tout pour aujourd'hui. Merci pour cette discussion sur Harry Potter, au revoir !",
    "de": "Meine Zeit ist für heute um. Danke für das Harry-Potter-Gespräch, tschüss!",
    "it": "Il mio tempo per oggi è finito. Grazie per la chiacchierata su Harry Potter, ciao!",
    "nl": "Mijn tijd zit erop voor vandaag. Bedankt voor het Harry Potter-gesprek, doei!",
    "da": "Min tid er gået for i dag. Tak for snakken om Harry Potter, hej hej!",
    "sv": "Min tid är slut för i dag. Tack för Harry Potter-snacket, hej då!",
    "fi": "Aikani loppui tältä päivältä. Kiitos Harry Potter -jutteluista, heippa!",
    "pl": "Na dziś mój czas się skończył. Dzięki za rozmowę o Harrym Potterze, pa!",
    "cs": "Pro dnešek mi vypršel čas. Díky za povídání o Harrym Potterovi, na shledanou!",
    "sk": "Na dnes mi vypršal čas. Vďaka za rozhovor o Harrym Potterovi, dovidenia!",
    "hr": "Moje vrijeme za danas je isteklo. Hvala na razgovoru o Harryju Potteru, bok!",
    "bg": "Времето ми за днес свърши. Благодаря за разговора за Хари Потър, довиждане!",
    "uk": "На сьогодні мій час вийшов. Дякую за розмову про Гаррі Поттера, до побачення!",
    "ru": "На сегодня моё время вышло. Спасибо за разговор о Гарри Поттере, до свидания!",
    "hu": "Mára lejárt az időm. Köszönöm a Harry Potteres beszélgetést, szia!",
    "ro": "Timpul meu s-a terminat pentru azi. Mulțumesc pentru discuția despre Harry Potter, la revedere!",
    "el": "Ο χρόνος μου για σήμερα τελείωσε. Ευχαριστώ για την κουβέντα για τον Χάρι Πότερ, γεια σας!",
    "hi": "आज के लिए मेरा समय पूरा हुआ। हैरी पॉटर पर बात करके मज़ा आया, बाय!",
    "bn": "আজকের মতো আমার সময় শেষ। হ্যারি পটার নিয়ে গল্প করে খুব ভালো লাগল, বাই!",
    "gu": "આજ માટે મારો સમય પૂરો થયો. હેરી પોટરની વાતો કરીને મજા આવી, બાય!",
    "kn": "ಇವತ್ತಿಗೆ ನನ್ನ ಸಮಯ ಮುಗಿಯಿತು. ಹ್ಯಾರಿ ಪಾಟರ್ ಬಗ್ಗೆ ಮಾತಾಡಿದ್ದು ಖುಷಿಯಾಯ್ತು, ಬೈ!",
    "ml": "ഇന്നത്തേക്ക് എന്റെ സമയം കഴിഞ്ഞു. ഹാരി പോട്ടറെക്കുറിച്ച് സംസാരിച്ചതിൽ സന്തോഷം, ബൈ!",
    "mr": "आजसाठी माझा वेळ संपला. हॅरी पॉटरबद्दल गप्पा मारून मजा आली, बाय!",
    "or": "ଆଜି ପାଇଁ ମୋ ସମୟ ସରିଗଲା। ହ୍ୟାରି ପଟର ବିଷୟରେ କଥା ହୋଇ ଭଲ ଲାଗିଲା, ବାଏ!",
    "pa": "ਅੱਜ ਲਈ ਮੇਰਾ ਸਮਾਂ ਪੂਰਾ ਹੋ ਗਿਆ। ਹੈਰੀ ਪੌਟਰ ਬਾਰੇ ਗੱਲਾਂ ਕਰਕੇ ਮਜ਼ਾ ਆਇਆ, ਬਾਏ!",
    "ta": "இன்னைக்கு என் நேரம் முடிஞ்சது. ஹாரி பாட்டர் பற்றி பேசினது ஜாலியா இருந்தது, பை!",
    "te": "ఈ రోజుకి నా సమయం అయిపోయింది. హ్యారీ పాటర్ గురించి మాట్లాడటం సరదాగా ఉంది, బై!",
}

assert set(_GREETINGS) == set(_SIGN_OFFS), "every language needs both an opener and a close"


def greeting(chat: Chat) -> str:
    """The opener, in the call's language (English for a language with no line yet)."""
    line = _GREETINGS.get(language_of(chat.locale), _GREETINGS["en"])
    return line.format(name=chat.character.name)


def sign_off(chat: Chat) -> str:
    """The fixed close at the cap, in the call's language."""
    return _SIGN_OFFS.get(language_of(chat.locale), _SIGN_OFFS["en"])


def languages_with_lines() -> frozenset[str]:
    return frozenset(_GREETINGS)
