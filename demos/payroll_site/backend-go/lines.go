package payrollsite

import (
	"regexp"
	"slices"
	"strings"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// The lines the brain says by itself, in every language the character speaks. None names
// the character but by {name}. The Hindi lines use masculine first-person forms, as
// persona.json's hindi_forms says; a character with feminine ones needs them rewritten.

// greetings open the call: one for each job, said without asking the model.
var greetings = map[job]map[string]string{
	salesRep: {
		"en": "Hi, I'm {name} from Paynora. I can show you how Paynora would run payroll for your team. Roughly how many people do you have, and how do you run payroll today?",
		"hi": "नमस्ते, मैं Paynora से {name} हूँ। मैं आपको दिखा सकता हूँ कि Paynora आपकी टीम का पेरोल कैसे चलाएगा। आपकी टीम में लगभग कितने लोग हैं, और अभी पेरोल कैसे चलता है?",
	},
	pricer: {
		"en": "Hi, I'm {name} from Paynora. Tell me how many employees you have and what you need, and I'll work out your price on the calculator, line by line.",
		"hi": "नमस्ते, मैं Paynora से {name} हूँ। बताइए आपके कितने कर्मचारी हैं और आपको क्या चाहिए, मैं कैलकुलेटर पर आपकी कीमत लाइन दर लाइन निकाल दूँगा।",
	},
	booker: {
		"en": "Hi, I'm {name} from Paynora. I can book you a 30-minute demo with our sales team. Which day suits you?",
		"hi": "नमस्ते, मैं Paynora से {name} हूँ। मैं आपके लिए हमारी सेल्स टीम के साथ 30 मिनट का डेमो बुक कर सकता हूँ। आपके लिए कौन सा दिन ठीक रहेगा?",
	},
}

// landedLines are the floor under a turn that moved the screen and said nothing.
var landedLines = map[string]map[string][]string{
	"lead": {
		"en": {"Noted on your card.", "That's on your card now."},
		"hi": {"आपके कार्ड पर लिख दिया।", "यह आपके कार्ड पर आ गया।"},
	},
	"modules": {
		"en": {"These are the modules that fit."},
		"hi": {"ये मॉड्यूल आपके काम के हैं।"},
	},
	"pricing": {
		"en": {"The calculator has your numbers now.", "Here's the working, line by line."},
		"hi": {"कैलकुलेटर में आपके नंबर भर दिए।", "यह रहा हिसाब, लाइन दर लाइन।"},
	},
	"open": {
		"en": {"Here it is.", "It's on your screen."},
		"hi": {"यह रहा।", "यह आपकी स्क्रीन पर है।"},
	},
	"calendar": {
		"en": {"Here are the free slots."},
		"hi": {"ये रहे खाली स्लॉट।"},
	},
	"pick": {
		"en": {"I've picked that slot."},
		"hi": {"वह स्लॉट चुन लिया।"},
	},
}

// askLine is how hold_slot suggests the model should ask for the yes.
var askLine = map[string]string{
	"en": "Shall I confirm {when} with {rep}?",
	"hi": "क्या मैं {when} {rep} के साथ डेमो पक्का कर दूँ?",
}

// bookingLine is said while the page books, and bookedLine or failedLine when it has answered.
var bookingLine = map[string]string{
	"en": "Confirming it now.",
	"hi": "अभी पक्का कर रहा हूँ।",
}

var bookedLine = map[string]string{
	"en": "You're booked for {when} with {rep}, reference {reference}. An invite with the video link is on its way to your email.",
	"hi": "आपका डेमो {when} {rep} के साथ बुक हो गया है, रेफ़रेंस {reference}। वीडियो लिंक के साथ इनवाइट आपके ईमेल पर आ रहा है।",
}

var failedLine = map[string]string{
	"en": "That didn't go through: {why}. Shall I pick another slot?",
	"hi": "यह बुक नहीं हुआ: {why}। क्या मैं कोई और स्लॉट चुनूँ?",
}

// toggledLine answers a press on the page's language toggle.
var toggledLine = map[string]string{
	"en": "Sure, let's continue in English.",
	"hi": "ज़रूर, अब हिंदी में बात करते हैं।",
}

// yesWords and noWords answer "shall I confirm it?".
var yesWords = []string{
	"yes", "yeah", "yep", "sure", "ok", "okay", "go ahead", "confirm", "confirm it", "book it", "please do", "do it", "haan", "han", "ji", "theek hai", "हाँ", "हां", "जी", "ठीक है", "कर दो", "कर दीजिए", "पक्का",
}

var noWords = []string{"no", "not now", "wait", "don't", "nahi", "nahin", "नहीं", "रुको", "रुकिए"}

// fill puts values in the {names} of a line: fill(line, "when", "Thursday", "rep", "Kavya").
func fill(line string, pairs ...string) string {
	for i := 0; i < len(pairs); i += 2 {
		pairs[i] = "{" + pairs[i] + "}"
	}
	return strings.NewReplacer(pairs...).Replace(line)
}

type answer int

const (
	unclear answer = iota
	yes
	no
)

// betweenWords is what Python's [^\wऀ-ॿ ] matches: \w is ASCII in a Go regexp.
var betweenWords = regexp.MustCompile(`[^\p{L}\p{N}_\x{0900}-\x{097F} ]`)

// yesOrNo reads the answer to "shall I confirm it?". A no anywhere wins over a yes.
//
// Known bug, kept as in Python: "Don't book it" is a yes. The apostrophe is made a space
// before "don't" is looked for, so that word never matches, and "book it" does.
func yesOrNo(text string) answer {
	said := " " + betweenWords.ReplaceAllString(kit.Lower(text), " ") + " "
	among := func(words []string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(said, " "+w+" ") })
	}
	switch {
	case among(noWords):
		return no
	case among(yesWords):
		return yes
	}
	return unclear
}
