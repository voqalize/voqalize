"""The lines the brain writes itself, in every language the persona speaks.

The greetings are fixed (no model call, so the agent speaks the moment the call
connects); the ``SAID`` lines are the brain's own answer to a step it took (the
service and HR close, the call-112 line, the review read-back, the reference and
PIN), said straight after the model's few words of lead-in; the landed lines are
the floor under a turn that filled the workspace and said nothing
always followed by the next question; the
nudges are said in a quiet spell. None of them names the character: the name
comes from ``persona.json``. A language added to the persona needs a row in every
table here, which ``brain.py`` asserts at import.

The questions themselves are ``data/intake.json``'s ``ask`` (English); the Hindi
of each is :data:`ASK_HI`. Hindi is the Hindi people speak on a call: short,
warm, आप, in Devanagari, with the English words people use (report, call,
screen, Submit, order, HR) left in English. The character is a woman, so every
first-person verb is feminine ("लेती हूँ", "पहुँचा दूँगी").
"""

from __future__ import annotations

from collections.abc import Mapping

Table = Mapping[str, Mapping[str, str]]

#: The opener: fresh, or onto a workspace that is already open in this tab.
GREETING: Table = {
    "open": {
        "en": (
            "Hi, I'm {name}, on Sutrava's Speak-Up line. Everything you tell me is "
            "confidential, and you can stay anonymous if you prefer. Tell me in your own words "
            "what happened."
        ),
        "hi": (
            "नमस्ते, मैं {name} हूँ, Sutrava की Speak-Up line पर। आप जो भी बताएँगे, वो पूरी तरह "
            "confidential रहेगा, और चाहें तो आप अपना नाम बताए बिना भी बात कर सकते हैं। अपने "
            "शब्दों में बताइए, क्या हुआ?"
        ),
    },
    "resume": {
        "en": (
            "Hi, I'm {name}, on Sutrava's Speak-Up line. I can see your report is already open, "
            "so let's carry on from where you are. Everything stays confidential."
        ),
        "hi": (
            "नमस्ते, मैं {name} हूँ, Sutrava की Speak-Up line पर। आपकी report पहले से खुली है, तो "
            "वहीं से आगे बढ़ते हैं। सब कुछ confidential रहेगा।"
        ),
    },
}

#: The brain's own answers to a step it took.
SAID: Table = {
    "service_close": {
        "en": (
            "Okay, I've noted this. I'll pass it to the team, and customer care will reach out "
            "to you. Thank you for letting us know, and take care."
        ),
        "hi": (
            "ठीक है, मैंने ये नोट कर लिया है। मैं इसे टीम तक पहुँचा दूँगी, और customer care आपसे "
            "संपर्क करेगी। बताने के लिए शुक्रिया, अपना ख़याल रखिए।"
        ),
    },
    "hr_close": {
        "en": (
            "Okay, I've noted this. I'll pass it to the HR team, and they'll get in touch with "
            "you. Thank you for raising it, and take care."
        ),
        "hi": (
            "ठीक है, मैंने ये नोट कर लिया है। मैं इसे HR टीम तक पहुँचा दूँगी, और वो आपसे संपर्क "
            "करेंगे। बताने के लिए शुक्रिया, अपना ख़याल रखिए।"
        ),
    },
    "danger": {
        "en": (
            "First, if anyone is in danger right now, please call 112 or get to a safe place. "
            "Your safety comes first. I'll take the report quickly. Where is this happening?"
        ),
        "hi": (
            "सबसे पहले, अगर अभी किसी को खतरा है, तो तुरंत 112 पर call कीजिए या किसी सुरक्षित "
            "जगह पर चले जाइए। आपकी सुरक्षा सबसे ज़रूरी है। मैं report जल्दी से ले लेती हूँ। ये "
            "कहाँ हो रहा है?"
        ),
    },
    "review": {
        "en": (
            "I've written up your report; it's on your screen now. In short: {short} Is "
            "anything wrong or missing? If it all looks right, please press Submit."
        ),
        "hi": (
            "मैंने आपकी report लिख दी है, ये अभी आपकी स्क्रीन पर है। संक्षेप में: {short} क्या कुछ "
            "गलत है या कुछ छूट गया है? अगर सब ठीक है, तो कृपया Submit दबाइए।"
        ),
    },
    "review_missing": {
        "en": "Before I write it up, one more thing. {ask}",
        "hi": "Report लिखने से पहले बस एक बात और। {ask}",
    },
    "submitted": {
        "en": (
            "Thank you, your report is submitted. Please note these down; they're on your "
            "screen too. Your reference is {ref}. Your PIN is {pin}. {route}{anon}You can "
            "follow up any time on this line or on the Speak-Up page with your reference and "
            "PIN. Thank you for speaking up, and take care."
        ),
        "hi": (
            "शुक्रिया, आपकी report submit हो गई है। कृपया ये लिख लीजिए, ये आपकी स्क्रीन पर भी "
            "हैं। आपका reference है {ref}। आपका PIN है {pin}। {route}{anon}आप कभी भी इस line पर "
            "या Speak-Up page पर अपने reference और PIN से follow up कर सकते हैं। आवाज़ उठाने के "
            "लिए शुक्रिया, अपना ख़याल रखिए।"
        ),
    },
    "route": {
        "en": "It now goes to the {teams}, who will look into it confidentially. ",
        "hi": "अब ये {teams} के पास जाएगी, जो इसे पूरी गोपनीयता से देखेंगे। ",
    },
    "anon": {
        "en": "Since you're anonymous, the reference and PIN are the only way to follow up. ",
        "hi": "आप anonymous हैं, इसलिए follow up का तरीका सिर्फ़ यही reference और PIN है। ",
    },
    "switched": {"en": "Sure, let's continue in English.", "hi": "ज़रूर, अब हिंदी में बात करते हैं।"},
}

#: The floor under a turn that filled the workspace and said nothing. The brain
#: adds the next question after it.
LANDED: Mapping[str, Mapping[str, tuple[str, ...]]] = {
    "noted": {
        "en": ("Noted.", "I've noted that."),
        "hi": ("नोट कर लिया।", "ठीक है, नोट कर लिया है।"),
    },
    "begin": {
        "en": ("I've opened a report for you on the screen.",),
        "hi": ("मैंने आपके लिए स्क्रीन पर report खोल दी है।",),
    },
    "step": {"en": ("It's on your screen.",), "hi": ("ये आपकी स्क्रीन पर है।",)},
    "evidence": {
        "en": ("You can drop any files on the screen now; they stay with your report.",),
        "hi": ("आप अभी स्क्रीन पर files डाल सकते हैं, वो आपकी report के साथ ही रहेंगी।",),
    },
}

#: What is said in a quiet spell, once per spot.
NUDGE: Table = {
    "review": {
        "en": "Take your time to read it. When it looks right, please press Submit.",
        "hi": "आराम से पढ़ लीजिए। जब सब ठीक लगे, तो Submit दबा दीजिए।",
    },
    "evidence": {
        "en": (
            "Take your time. Drop the files on the screen when you're ready, or just tell me "
            "what exists if you can't share it."
        ),
        "hi": (
            "कोई जल्दी नहीं है। जब तैयार हों, files स्क्रीन पर डाल दीजिए, या अगर share नहीं कर "
            "सकते तो बस बता दीजिए कि क्या है।"
        ),
    },
    "contact": {
        "en": "You can type your name and contact on the card yourself; I won't ask you to say them.",
        "hi": "अपना नाम और contact आप card पर ख़ुद type कर दीजिए, मैं बोलने को नहीं कहूँगी।",
    },
    "quiet": {
        "en": "Take your time. I'm here whenever you're ready.",
        "hi": "आराम से, कोई जल्दी नहीं है। मैं यहीं हूँ।",
    },
}

#: The questions in Hindi, by intake.json field id (the English is its ``ask``).
ASK_HI: Mapping[str, str] = {
    "description": "अपने शब्दों में बताइए, क्या हुआ?",
    "category": "ये किस बारे में है, थोड़ा और बता सकते हैं?",
    "relationship": "आप Sutrava से कैसे जुड़े हैं? जैसे कर्मचारी, contract worker, vendor या customer?",
    "anonymity": (
        "आप अपना नाम बता सकते हैं, उसे सिर्फ़ Ethics Office तक confidential रख सकते हैं, या पूरी "
        "तरह anonymous रह सकते हैं। आप क्या चाहेंगे?"
    ),
    "posh_role": "क्या ये आपके साथ हुआ, या आपने किसी और के साथ होते देखा?",
    "posh_relation": "ये व्यक्ति आपकी तुलना में किस पद पर है, जैसे आपके manager, colleague, या बाहर का कोई?",
    "posh_nature": (
        "जितना आप सहज हों उतना ही, इनमें से क्या था: टिप्पणियाँ, बिना मर्ज़ी छूना, messages, काम "
        "के बदले कोई फ़ेवर, या डराने वाला माहौल?"
    ),
    "posh_frequency": "क्या ये एक बार हुआ, या एक से ज़्यादा बार?",
    "safe_now": "क्या आप अभी सुरक्षित हैं?",
    "interim_relief": "जब तक इसकी जाँच हो, क्या कोई चीज़ मदद करेगी, जैसे उस व्यक्ति के साथ काम न करना?",
    "brib_direction": "पैसे किसने दिए या offer किए, और किसने लिए?",
    "brib_official": "क्या कोई सरकारी अधिकारी शामिल है, जैसे कोई inspector या licensing office?",
    "brib_form": "क्या दिया गया: cash, UPI या bank transfer, gifts, trips, या कुछ और?",
    "brib_amount": "मोटे तौर पर कितना, अगर आपको पता है?",
    "brib_frequency": "ये एक बार हुआ, या ऐसा अक्सर होता है?",
    "brib_linked": "क्या ये किसी purchase order, invoice, tender या licence से जुड़ा है?",
    "fraud_kind": "ये किस तरह का fraud है: झूठे expense claims, stock या cash गायब होना, accounts में गलत entries, या कुछ और?",
    "fraud_amount": "मोटे तौर पर कितने पैसे या कितना stock इसमें है?",
    "fraud_systems": "कौन से records या systems में ये दिखेगा, जैसे expense tool, store billing या stock register?",
    "coi_relationship": "रिश्ता क्या है, जैसे कोई रिश्तेदार, business partner, या कोई financial interest?",
    "coi_decision": "इसका असर किस फ़ैसले पर पड़ा?",
    "coi_beneficiary": "किस vendor या व्यक्ति को इसका फ़ायदा हुआ?",
    "coi_value": "क्या आपको पता है, मोटे तौर पर कितने का business है?",
    "safety_now": "क्या ये अभी हो रहा है?",
    "safety_hazard": "खतरा क्या है?",
    "safety_injury": "क्या किसी को चोट लगी है?",
    "safety_exposed": "मोटे तौर पर कितने लोग इसकी चपेट में हैं?",
    "safety_raised": "क्या ये supervisor या unit के safety officer को बताया गया है?",
    "labour_kind": "आपने क्या देखा: बच्चे काम करते हुए, workers के ID papers रखे जाना, wages न मिलना, बहुत लंबे घंटे, या कुछ और?",
    "labour_workers": "मोटे तौर पर कितने workers पर इसका असर है?",
    "labour_ages": "बच्चे कितनी उम्र के लगते हैं?",
    "har_kind": "इनमें से क्या था: bullying, अपमान, धमकी, मार-पीट, या आप कौन हैं इस वजह से अलग बर्ताव?",
    "har_ground": "किस आधार पर, जैसे जाति, धर्म, gender, disability या आप कहाँ से हैं?",
    "har_pattern": "ये एक बार हुआ, या बार-बार होता है?",
    "data_whose": "ये किसकी जानकारी है: customers की, employees की, vendors की, या company की अपनी?",
    "data_what": "कौन सी जानकारी है?",
    "data_how": "ये company से बाहर कैसे गई, या इसका गलत इस्तेमाल कैसे हुआ?",
    "data_count": "मोटे तौर पर कितने लोगों की जानकारी है?",
    "ret_earlier": "पहले वाली report के बारे में बताइए: कब की थी, किसे, और अगर reference हो तो वो भी।",
    "ret_action": "उसके बाद से आपके साथ क्या किया गया है?",
    "prod_kind": "product के साथ क्या किया गया: नकली माल, labels या packs से छेड़छाड़, seconds को नया बताकर बेचना, या quality checks में गड़बड़ी?",
    "prod_item": "कौन सा product है, और क्या आपको batch या label पता है?",
    "conduct_kind": "इनमें से कौन सा सबसे क़रीब है?",
    "when": "ये कब हुआ? कोई तारीख, कोई समय-अवधि, या अंदाज़ा भी चलेगा।",
    "where": "ये कहाँ हुआ: कौन सा office, factory, store या शहर?",
    "people": "इसमें कौन शामिल था? नाम पता हो तो नाम, वरना उनका पद ही काफ़ी है। और क्या किसी और ने ये देखा?",
    "how_known": "आपको इसके बारे में कैसे पता चला?",
    "reported_before": "क्या आपने पहले किसी को ये बताया है, और फिर क्या हुआ?",
    "reported_outcome": "बताने के बाद क्या हुआ?",
    "evidence": (
        "क्या आपके पास कुछ है जो ये दिखाए, जैसे photos, screenshots, messages या documents? आप "
        "उन्हें यहाँ डाल सकते हैं, वो आपकी report के साथ रहेंगे। अगर share नहीं कर सकते, तो बस "
        "बता दीजिए कि क्या है।"
    ),
    "retaliation_fear": "क्या आपको डर है कि किसी को पता चलेगा या इस report की वजह से कोई आपके ख़िलाफ़ कुछ करेगा?",
    "outcome": "आप चाहेंगे कि इसके बाद क्या हो?",
    "order_ref": "अगर order number पास है, तो आप उसे यहाँ type कर सकते हैं, वो SUT से शुरू होता है।",
    "store": "कौन सा store था?",
    "hr_unit": "आप कौन से office, factory, store या warehouse में काम करते हैं?",
}

#: A question the graph has no words for (the service or HR kind is inferred).
ASK_ANY: Mapping[str, str] = {
    "en": "Could you tell me a little more?",
    "hi": "थोड़ा और बता सकते हैं?",
}
