package leadqual

import (
	"slices"

	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// Language is a language Priya speaks, by the name the model and the enquiry form
// use for it.
type Language string

const (
	Hindi     Language = "Hindi"
	Telugu    Language = "Telugu"
	Tamil     Language = "Tamil"
	Kannada   Language = "Kannada"
	Malayalam Language = "Malayalam"
	Marathi   Language = "Marathi"
	Gujarati  Language = "Gujarati"
	Bengali   Language = "Bengali"
)

// JSONSchemaEnum lists the languages, for the model.
func (Language) JSONSchemaEnum() []any {
	return []any{Hindi, Telugu, Tamil, Kannada, Malayalam, Marathi, Gujarati, Bengali}
}

// spoken is what a call needs to be in one language. The voice goes with the language
// because no one female voice speaks all eight: ananya does not speak the four
// Dravidian languages, and meera not Bengali or Gujarati. Priya is one character in
// both.
//
// The greeting is a whole fixed sentence, without the customer's name: that comes from
// the form in English letters, which a voice reading native script mispronounces.
type spoken struct{ tag, voice, greeting string }

var speech = map[Language]spoken{
	Hindi:     {"hi", "aurivox-1/ananya", "नमस्ते जी, मैं प्रिया बोल रही हूँ, ऑरिक गोल्ड फाइनेंस से। आपने जो गोल्ड लोन एन्क्वायरी की थी, उसके बारे में कुछ पूछना था।"},
	Telugu:    {"te", "aurivox-1/meera", "నమస్తే, నేను ప్రియ, ఆరిక్ గోల్డ్ ఫైనాన్స్ నుండి. మీరు చేసిన గోల్డ్ లోన్ ఎంక్వైరీ గురించి కొన్ని ప్రశ్నలు అడగాలనుకుంటున్నాను."},
	Tamil:     {"ta", "aurivox-1/meera", "வணக்கம், நான் பிரியா, ஆரிக் கோல்ட் ஃபைனான்ஸிலிருந்து பேசுகிறேன். நீங்கள் செய்த கோல்ட் லோன் விசாரணை பற்றி சில கேள்விகள் கேட்க விரும்புகிறேன்."},
	Kannada:   {"kn", "aurivox-1/meera", "ನಮಸ್ಕಾರ, ನಾನು ಪ್ರಿಯಾ, ಆರಿಕ್ ಗೋಲ್ಡ್ ಫೈನಾನ್ಸ್‌ನಿಂದ ಮಾತನಾಡುತ್ತಿದ್ದೇನೆ. ನೀವು ಮಾಡಿದ ಗೋಲ್ಡ್ ಲೋನ್ ಎಂಕ್ವೈರಿ ಬಗ್ಗೆ ಕೆಲವು ಪ್ರಶ್ನೆಗಳನ್ನು ಕೇಳಬೇಕಿತ್ತು."},
	Malayalam: {"ml", "aurivox-1/meera", "നമസ്കാരം, ഞാൻ പ്രിയ, ഓറിക് ഗോൾഡ് ഫിനാൻസിൽ നിന്നാണ്. നിങ്ങൾ ചെയ്ത ഗോൾഡ് ലോൺ എൻക്വയറിയെക്കുറിച്ച് കുറച്ച് ചോദ്യങ്ങൾ ചോദിക്കാൻ ആഗ്രഹിക്കുന്നു."},
	Marathi:   {"mr", "aurivox-1/ananya", "नमस्कार, मी प्रिया, ऑरिक गोल्ड फायनान्सकडून बोलतेय. तुम्ही केलेल्या गोल्ड लोन एन्क्वायरीबद्दल काही प्रश्न विचारायचे होते."},
	Gujarati:  {"gu", "aurivox-1/ananya", "નમસ્તે, હું પ્રિયા, ઓરિક ગોલ્ડ ફાયનાન્સ તરફથી બોલું છું. તમે કરેલી ગોલ્ડ લોન એન્ક્વાયરી વિશે થોડા પ્રશ્નો પૂછવા હતા."},
	Bengali:   {"bn", "aurivox-1/ananya", "নমস্কার, আমি প্রিয়া, অরিক গোল্ড ফাইন্যান্স থেকে বলছি। আপনি যে গোল্ড লোন এনকোয়ারি করেছিলেন সে বিষয়ে কয়েকটা প্রশ্ন জিজ্ঞাসা করতে চেয়েছিলাম।"},
}

// languageOfState is the language a customer is answered in, by the state they gave.
// Everyone else gets Hindi.
var languageOfState = map[string]Language{
	"Andhra Pradesh": Telugu,
	"Telangana":      Telugu,
	"Tamil Nadu":     Tamil,
	"Karnataka":      Kannada,
	"Kerala":         Malayalam,
	"Maharashtra":    Marathi,
	"Goa":            Marathi,
	"Gujarat":        Gujarati,
	"West Bengal":    Bengali,
}

// languageFor is the language a call starts in: the customer's own choice, else their
// state's, else Hindi. A choice may have spaces around it and a state may not.
func languageFor(form kit.Dict) Language {
	chosen := Language(kit.Strip(formText(form, "language")))
	if slices.Contains(chosen.JSONSchemaEnum(), any(chosen)) {
		return chosen
	}
	if l, ok := languageOfState[formText(form, "state")]; ok {
		return l
	}
	return Hindi
}

// config moves the recognizer and the voice to l together, so that the call is never
// half in each.
func (l Language) config() wire.Config {
	in := speech[l]
	return wire.Config{
		TTS: &wire.TTSConfig{Language: &in.tag, Voice: &in.voice},
		STT: &wire.STTConfig{Language: &in.tag, Patience: new(kit.Patience)},
	}
}
