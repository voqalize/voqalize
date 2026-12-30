package spoken

// The word tables, as in Python. Text is compared with them in small letters and in
// Unicode's NFC form, so the words here are in both.

// ones and tens are the numbers in English words, by value and by tens.
var ones = []string{
	"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine",
	"ten", "eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen",
}

var tens = []string{"", "", "twenty", "thirty", "forty", "fifty", "sixty", "seventy", "eighty", "ninety"}

// englishWords is the value of each word in ones and tens.
var englishWords = func() map[string]float64 {
	values := map[string]float64{}
	for n, w := range ones {
		values[w] = float64(n)
	}
	for n, w := range tens[2:] {
		values[w] = float64((n + 2) * 10)
	}
	return values
}()

// hindiToNinetyNine is Hindi in Devanagari, as the Indic recogniser writes it, from one. A
// hundred is a scale.
var hindiToNinetyNine = []string{
	"एक", "दो", "तीन", "चार", "पाँच", "छह", "सात", "आठ", "नौ", "दस",
	"ग्यारह", "बारह", "तेरह", "चौदह", "पंद्रह", "सोलह", "सत्रह", "अठारह", "उन्नीस", "बीस",
	"इक्कीस", "बाईस", "तेईस", "चौबीस", "पच्चीस", "छब्बीस", "सत्ताईस", "अट्ठाईस", "उनतीस", "तीस",
	"इकतीस", "बत्तीस", "तैंतीस", "चौंतीस", "पैंतीस", "छत्तीस", "सैंतीस", "अड़तीस", "उनतालीस", "चालीस",
	"इकतालीस", "बयालीस", "तैंतालीस", "चवालीस", "पैंतालीस", "छियालीस", "सैंतालीस", "अड़तालीस", "उनचास", "पचास",
	"इक्यावन", "बावन", "तिरेपन", "चौवन", "पचपन", "छप्पन", "सत्तावन", "अट्ठावन", "उनसठ", "साठ",
	"इकसठ", "बासठ", "तिरसठ", "चौंसठ", "पैंसठ", "छियासठ", "सड़सठ", "अड़सठ", "उनहत्तर", "सत्तर",
	"इकहत्तर", "बहत्तर", "तिहत्तर", "चौहत्तर", "पचहत्तर", "छिहत्तर", "सतहत्तर", "अठहत्तर", "उन्यासी", "अस्सी",
	"इक्यासी", "बयासी", "तिरासी", "चौरासी", "पचासी", "छियासी", "सत्तासी", "अट्ठासी", "नवासी", "नब्बे",
	"इक्यानवे", "बानवे", "तिरानवे", "चौरानवे", "पंचानवे", "छियानवे", "सत्तानवे", "अट्ठानवे", "निन्यानवे",
}

// hindiWords is the value of each word in hindiToNinetyNine, and of other spellings.
var hindiWords = func() map[string]float64 {
	values := map[string]float64{
		"पांच": 5,
		"छः":   6, "छे": 6,
		"पन्द्रह": 15,
	}
	for i, w := range hindiToNinetyNine {
		values[w] = float64(i + 1)
	}
	return values
}()

// hindiLatin is Hindi in Latin letters, see [tokens.isNumber].
var hindiLatin = map[string]float64{
	"ek":   1,
	"do":   2,
	"teen": 3,
	"char": 4, "chaar": 4,
	"paanch": 5, "panch": 5,
	"chhe": 6, "chhah": 6,
	"saat":   7,
	"aath":   8,
	"nau":    9,
	"das":    10,
	"gyarah": 11,
	"barah":  12, "baarah": 12,
	"terah":   13,
	"chaudah": 14,
	"pandrah": 15,
	"solah":   16,
	"satrah":  17,
	"atharah": 18,
	"unnis":   19,
	"bees":    20,
	"pachees": 25, "pachchees": 25, "pachis": 25,
	"tees":   30,
	"chalis": 40, "chaalis": 40,
	"pachas": 50, "pachaas": 50,
	"saath":  60,
	"sattar": 70,
	"assi":   80,
	"nabbe":  90,
}

// Known bug, as in Python: "lack" is there for a misheard lakh, so "a lack of time" is a
// hundred thousand rupees.
var scales = map[string]float64{
	"hundred": 100, "sau": 100, "सौ": 100,
	"thousand": 1000, "k": 1000, "hazaar": 1000, "hazar": 1000, "hajar": 1000, "हज़ार": 1000, "हजार": 1000,
	"lakh": 1e5, "lakhs": 1e5, "lac": 1e5, "lacs": 1e5, "lack": 1e5, "लाख": 1e5,
	"million": 1e6,
	"crore":   1e7, "crores": 1e7, "cr": 1e7, "करोड़": 1e7, "करोड": 1e7,
}

// wholeFractions are a number by themselves: dedh lakh, dhai hazaar.
var wholeFractions = map[string]float64{
	"dedh": 1.5, "derh": 1.5, "डेढ़": 1.5, "डेढ": 1.5,
	"dhai": 2.5, "dhaai": 2.5, "adhai": 2.5, "arhai": 2.5, "ढाई": 2.5, "अढ़ाई": 2.5,
}

// prefixFractions change the number after them: sava do (2¼), saade teen (3½), paune do (1¾).
var prefixFractions = map[string]float64{
	"sava": 0.25, "sawa": 0.25, "savaa": 0.25, "सवा": 0.25,
	"saade": 0.5, "sade": 0.5, "saadhe": 0.5, "sadhe": 0.5, "साढ़े": 0.5, "साढे": 0.5,
	"paune": -0.25, "पौने": -0.25,
}

// approxWords make the amount after them approximate, and approxGoesOn may come between.
var approxWords = map[string]bool{
	"about": true, "almost": true, "approx": true, "approximately": true, "around": true,
	"kareeb": true, "karib": true, "lagbhag": true, "nearly": true, "roughly": true,
	"takreeban": true, "करीब": true, "क़रीब": true, "तकरीबन": true, "लगभग": true,
}

var approxGoesOn = map[string]bool{"of": true, "ki": true, "ka": true, "rs": true, "rupees": true}
