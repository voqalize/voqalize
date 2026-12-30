package amounts

// english and tens are the English numbers, and hindi is 0 to 99, where every number has a
// word of its own.
var (
	english = []string{
		"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven",
		"twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen",
	}
	tens  = []string{"", "", "twenty", "thirty", "forty", "fifty", "sixty", "seventy", "eighty", "ninety"}
	hindi = []string{
		"शून्य", "एक", "दो", "तीन", "चार", "पाँच", "छह", "सात", "आठ", "नौ", "दस", "ग्यारह", "बारह",
		"तेरह", "चौदह", "पंद्रह", "सोलह", "सत्रह", "अठारह", "उन्नीस", "बीस", "इक्कीस", "बाईस", "तेईस",
		"चौबीस", "पच्चीस", "छब्बीस", "सत्ताईस", "अट्ठाईस", "उनतीस", "तीस", "इकतीस", "बत्तीस", "तैंतीस",
		"चौंतीस", "पैंतीस", "छत्तीस", "सैंतीस", "अड़तीस", "उनतालीस", "चालीस", "इकतालीस", "बयालीस",
		"तैंतालीस", "चौवालीस", "पैंतालीस", "छियालीस", "सैंतालीस", "अड़तालीस", "उनचास", "पचास", "इक्यावन",
		"बावन", "तिरपन", "चौवन", "पचपन", "छप्पन", "सत्तावन", "अट्ठावन", "उनसठ", "साठ", "इकसठ", "बासठ",
		"तिरसठ", "चौंसठ", "पैंसठ", "छियासठ", "सड़सठ", "अड़सठ", "उनहत्तर", "सत्तर", "इकहत्तर", "बहत्तर",
		"तिहत्तर", "चौहत्तर", "पचहत्तर", "छिहत्तर", "सतहत्तर", "अठहत्तर", "उन्यासी", "अस्सी", "इक्यासी",
		"बयासी", "तिरासी", "चौरासी", "पचासी", "छियासी", "सत्तासी", "अट्ठासी", "नवासी", "नब्बे",
		"इक्यानबे", "बानबे", "तिरानबे", "चौरानबे", "पंचानबे", "छियानबे", "सत्तानबे", "अट्ठानबे",
		"निन्यानबे",
	}
)

// numberWords are the words heard for a number: english, tens and hindi, and here the
// Hindi ones as typed in Latin letters, and other spellings.
var numberWords = func() map[string]float64 {
	words := map[string]float64{
		"a": 1, "an": 1, "ek": 1,
		"do":   2,
		"teen": 3,
		"char": 4, "chaar": 4,
		"paanch": 5, "panch": 5, "पांच": 5,
		"chhe": 6, "che": 6, "छः": 6,
		"saat":   7,
		"aath":   8,
		"nau":    9,
		"das":    10,
		"gyarah": 11,
		"barah":  12, "baarah": 12,
		"pandrah": 15,
		"bees":    20,
		"pachees": 25, "pachchis": 25, "pachis": 25,
		"tees":   30,
		"chalis": 40, "chaalis": 40,
		"pachas": 50, "pachaas": 50,
		"saath":  60,
		"sattar": 70,
		"assi":   80,
		"nabbe":  90,
	}
	for i, w := range english {
		words[w] = float64(i)
	}
	for i, w := range tens[2:] {
		words[w] = float64(20 + 10*i)
	}
	for i, w := range hindi {
		words[w] = float64(i)
	}
	return words
}()

// units are the multipliers. "k" and "l" also come glued to the digits: "15k", "1.5L".
var units = map[string]float64{
	"hundred": 100, "sau": 100, "सौ": 100,
	"thousand": 1e3, "k": 1e3, "hazaar": 1e3, "hazar": 1e3, "hajar": 1e3, "hazaar.": 1e3, "हज़ार": 1e3, "हजार": 1e3,
	"lakh": 1e5, "lakhs": 1e5, "lac": 1e5, "lacs": 1e5, "lakhs.": 1e5, "l": 1e5, "लाख": 1e5,
	"crore": 1e7, "crores": 1e7, "cr": 1e7, "karod": 1e7, "karor": 1e7, "करोड़": 1e7, "करोड": 1e7,
}

// fractions are Hindi words with a value of their own, and shifts are those that change
// the number after them: sava do is 2.25, saade teen 3.5, paune do 1.75.
var (
	fractions = map[string]float64{
		"dedh": 1.5, "derh": 1.5, "डेढ़": 1.5, "डेढ": 1.5,
		"dhai": 2.5, "dhaai": 2.5, "ढाई": 2.5,
	}
	shifts = map[string]float64{
		"sava": 0.25, "sawa": 0.25, "सवा": 0.25,
		"saade": 0.5, "saadhe": 0.5, "sade": 0.5, "साढ़े": 0.5, "साढे": 0.5,
		"paune": -0.25, "पौने": -0.25,
	}
)

// estimates are the words for "about".
var estimates = map[string]bool{
	"around": true, "about": true, "approximately": true, "approx": true, "roughly": true,
	"nearly": true, "almost": true, "some": true, "like": true, "lagbhag": true, "karib": true,
	"kareeb": true, "takreeban": true, "लगभग": true, "करीब": true, "क़रीब": true, "तकरीबन": true,
	"तक़रीबन": true, "कोई": true,
}
