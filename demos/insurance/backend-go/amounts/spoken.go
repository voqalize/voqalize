// Package amounts is Indian rupee amounts, both ways: what the customer said into a
// number, and a number into words that the voice reads naturally. It is
// backend/amounts.py in Go and answers as Python does, oddities included:
// ../testdata/phrases.json holds Python's answers.
//
// Heard. The recogniser writes an amount however it heard it: "1.5 lakhs", "1,50,000",
// "one lakh fifty thousand", "15k", "dedh lakh", "डेढ़ लाख". The model passes the
// customer's own words, and [Parse] reads any of them, so that no unit is lost on the way.
//
// Spoken. [Words] writes an amount the Indian way, and [Speakable] rewrites the written
// amounts in a line: in Hindi every one, in English those without a rupee mark, since the
// voice reads an English "₹1.25 crore" right. [Speaker] does it to speech as it streams.
// The screen keeps ₹1,50,000.
package amounts

import (
	"errors"
	"math"
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// The errors of an amount past any real one. They say what Python's do, since the model
// reads them when a tool fails.
var (
	errInfinite = errors.New("cannot convert float infinity to integer")
	errNoWord   = errors.New("list index out of range")
)

// scales are the Indian groups of an amount, the largest first.
var scales = []struct {
	size           int
	english, hindi string
}{
	{1e7, " crore", " करोड़"},
	{1e5, " lakh", " लाख"},
	{1e3, " thousand", " हज़ार"},
	{1, "", ""},
}

// Words says an amount, rounded to the rupee, in lang: "hi", or English for any other. It
// is "one lakh fifty thousand rupees" or "डेढ़ लाख रुपये", and without the last word when
// rupees is false.
//
// Known bugs, kept as in Python: some amounts have no words, and the error ends the turn
// that says them. They are those from 2,000 crore on, or 10,000 crore in Hindi, and in
// Hindi 99.75 thousand, lakh and crore, which would be "a quarter less than" a number that
// has no word of its own.
func Words(amount float64, lang string, rupees bool) (string, error) {
	amount = math.RoundToEven(math.Abs(amount))
	most := 2000.0
	if lang == "hi" {
		most = float64(100 * len(hindi))
	}
	if math.IsInf(amount, 0) {
		return "", errInfinite
	}
	if amount >= most*1e7 {
		return "", errNoWord
	}
	n := int(amount)
	said, one, many := "", " rupee", " rupees"
	if lang == "hi" {
		var err error
		if said, err = hindiWords(n); err != nil {
			return "", err
		}
		one, many = " रुपया", " रुपये"
	} else {
		said = englishWords(n)
	}
	switch {
	case !rupees:
		return said, nil
	case n == 1:
		return said + one, nil
	}
	return said + many, nil
}

func englishWords(n int) string {
	if n == 0 {
		return english[0]
	}
	var parts []string
	for _, s := range scales {
		count := n / s.size
		n %= s.size
		if count == 0 {
			continue
		}
		said := englishBelow2000(count) + s.english
		if s.size == 1 && count < 100 && parts != nil {
			said = "and " + said
		}
		parts = append(parts, said)
	}
	return strings.Join(parts, " ")
}

// englishBelow2000 says a number from 1 to 1999: "nineteen hundred and ninety-nine".
func englishBelow2000(n int) string {
	var parts []string
	if n >= 100 {
		parts = append(parts, english[n/100]+" hundred")
		n %= 100
		if n > 0 {
			parts = append(parts, "and")
		}
	}
	switch {
	case n >= 20 && n%10 > 0:
		parts = append(parts, tens[n/10]+"-"+english[n%10])
	case n >= 20:
		parts = append(parts, tens[n/10])
	case n > 0:
		parts = append(parts, english[n])
	}
	return strings.Join(parts, " ")
}

func hindiWords(n int) (string, error) {
	if said, err := hindiFraction(n); said != "" || err != nil {
		return said, err
	}
	if n == 0 {
		return hindi[0], nil
	}
	var parts []string
	for _, s := range scales {
		count := n / s.size
		n %= s.size
		if count >= 100 {
			parts = append(parts, hindi[count/100]+" सौ")
		}
		if count%100 > 0 {
			parts = append(parts, hindi[count%100])
		}
		if count > 0 && s.hindi != "" {
			parts = append(parts, s.hindi[1:])
		}
	}
	return strings.Join(parts, " "), nil
}

// hindiFraction is सवा, डेढ़, ढाई, साढ़े or पौने for an amount that is exactly a quarter step
// of a crore, a lakh or a thousand, as a Hindi speaker says it, and "" for any other.
func hindiFraction(n int) (string, error) {
	for _, s := range scales[:3] {
		if n < s.size || n*4%s.size != 0 {
			continue
		}
		whole, quarter := n/s.size, n*4/s.size%4
		switch {
		case quarter == 0 || whole >= len(hindi):
			return "", nil
		case quarter == 1 && whole == 1:
			return "सवा" + s.hindi, nil
		case quarter == 1:
			return "सवा " + hindi[whole] + s.hindi, nil
		case quarter == 2 && whole == 1:
			return "डेढ़" + s.hindi, nil
		case quarter == 2 && whole == 2:
			return "ढाई" + s.hindi, nil
		case quarter == 2:
			return "साढ़े " + hindi[whole] + s.hindi, nil
		case whole+1 == len(hindi):
			return "", errNoWord
		}
		return "पौने " + hindi[whole+1] + s.hindi, nil
	}
	return "", nil
}

// devanagariWord is the Devanagari letters and digits, for use inside [ ]. The danda (।, ॥)
// is not among them: it ends a Hindi sentence.
const devanagariWord = `ऀ-ॣ०-ॿ`

var (
	// written is where a written amount begins: "₹1,50,000", "Rs 500", "1.25". It matches
	// in one way: the mark, the space and the digits each begin with another character.
	written = regexp.MustCompile(`(₹|(Rs)\.?|(INR))?[` + spaceChars + `]?` +
		`(\p{Nd}{1,3}(?:,\p{Nd}{2,3})+(?:\.\p{Nd}+)?|\p{Nd}+(?:\.\p{Nd}+)?)`)

	// writtenUnit and writtenTail are what may follow it, each held against the rest of
	// the text. A unit cut short is followed by a character that no unit may be followed by.
	writtenUnit = regexp.MustCompile(`^[` + spaceChars + `]?(lakhs?|lacs?|crores?|cr|Cr|L|k|K|thousand|लाख|करोड़|करोड|हज़ार|हजार)(?:[^` +
		wordChars + devanagariWord + `]|$)`)
	writtenTail = regexp.MustCompile(`^[` + spaceChars + `](?:rupees|rupee|रुपये|रुपए)`)
)

// startsAmount is the lookarounds of written: the mark is a word of its own, and the
// digits do not go on from a word or another number.
func startsAmount(m match) bool {
	r := m.before(4)
	return !((m.has(2) || m.has(3)) && isWordChar(m.before(0))) && !isWordChar(r) && !strings.ContainsRune("./-", r)
}

// Speakable is text with its written amounts in words, for the voice. A number with no
// rupee mark, no Indian grouping and no lakh or crore stays as it is: a year, a clause, a
// policy or an account number. The error is that of [Words].
func Speakable(text, lang string) (string, error) {
	text = norm.NFC.String(text)
	var out strings.Builder
	done := 0
	for m := range matches(text, written, startsAmount) {
		end, unit, tail := m.at[1], "", false
		if u := writtenUnit.FindStringSubmatchIndex(text[end:]); u != nil {
			unit = text[end+u[2] : end+u[3]]
			end += u[3]
		}
		if t := writtenTail.FindStringIndex(text[end:]); t != nil {
			tail = true
			end += t[1]
		}
		digits, marked := m.get(4), m.has(1)
		m.at[1] = end // the search goes on from there
		switch {
		case !marked && unit == "" && !tail && !strings.Contains(digits, ","):
			continue
		case !marked && (unit == "L" || unit == "k" || unit == "K"):
			continue // "15k steps" and "a 4K screen" are no amounts
		case lang != "hi" && marked && !tail && unit != "lacs":
			continue // the voice reads "₹1.25 crore" right as it stands
		}
		amount := toFloat(digits)
		if unit != "" {
			amount *= units[strings.ToLower(unit)]
		}
		said, err := Words(amount, lang, marked || tail)
		if err != nil {
			return "", err
		}
		out.WriteString(text[done:m.at[0]])
		if text[m.at[0]] == ' ' {
			out.WriteByte(' ')
		}
		out.WriteString(said)
		done = end
	}
	out.WriteString(text[done:])
	return out.String(), nil
}
