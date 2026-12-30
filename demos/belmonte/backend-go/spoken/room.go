// Package spoken is what stands between the brain and the voice, both ways. It is
// backend/spoken.py in Go and answers as Python does, oddities included:
// ../testdata/phrases.json holds Python's answers.
//
//   - room.go: a room number as a front desk says it, "room fourteen twelve".
//   - speaker.go: the same for speech as it streams.
//   - when.go: a time or a day as the guest said it, "half past six" or "Friday".
//
// Amounts and times need nothing: the voice reads "$18.50" and "7:30 PM" right.
package spoken

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// What Python's \w and \s match, for use inside [ ]. In Go they are ASCII only, and so
// are \d, which is \p{Nd} here, and \b.
const (
	wordChars  = `\p{L}\p{N}_`
	spaceChars = `\t-\r\x1c-\x20\x{85}\p{Z}`

	// Python's \b beside something that begins and ends with a letter or a digit. These take
	// the character in, so they are for a search of one match, and not to replace.
	begins = `(?:^|[^` + wordChars + `])`
	ends   = `(?:$|[^` + wordChars + `])`
)

func isWordChar(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' }

var ones = []string{
	"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine",
	"ten", "eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen",
}

var tens = []string{"", "", "twenty", "thirty", "forty", "fifty", "sixty", "seventy", "eighty", "ninety"}

// twoDigits is a number under a hundred in words.
func twoDigits(n int) string {
	if n < 20 {
		return ones[n]
	}
	if n%10 == 0 {
		return tens[n/10]
	}
	return tens[n/10] + "-" + ones[n%10]
}

// roomWords is a room's number as it is said: 1412 is fourteen twelve, 1108 eleven oh
// eight and 0516 five sixteen. It has four digits at most, of any script, but as in Python
// only an ASCII zero in front goes unsaid.
func roomWords(digits string) string {
	digits = strings.TrimLeft(digits, "0")
	number := Number(digits)
	floor, room := number/100, number%100
	switch {
	case utf8.RuneCountInString(digits) <= 2:
		return twoDigits(room)
	case room == 0:
		return twoDigits(floor) + " hundred"
	case room < 10:
		return twoDigits(floor) + " oh " + ones[room]
	}
	return twoDigits(floor) + " " + twoDigits(room)
}

// roomNumber can match in one way only from where it begins, and nowhere inside itself, so
// a match that is no word of its own can be passed over whole.
var roomNumber = regexp.MustCompile(`([Rr]oom|ROOM)[` + spaceChars + `]+(\p{Nd}{3,4})`)

// Text is text as the voice should be given it.
func Text(text string) string {
	var out strings.Builder
	written := 0
	for _, at := range roomNumber.FindAllStringSubmatchIndex(text, -1) {
		before, _ := utf8.DecodeLastRuneInString(text[:at[0]])
		after, _ := utf8.DecodeRuneInString(text[at[1]:])
		if isWordChar(before) || isWordChar(after) { // "bathroom 304", "room 14123"
			continue
		}
		out.WriteString(text[written:at[3]] + " " + roomWords(text[at[4]:at[5]]))
		written = at[1]
	}
	return out.String() + text[written:]
}

// Number is the value of some digits, of any script, as Python's int reads them. It stops
// growing where no number that anybody says is.
func Number(digits string) (n int) {
	for _, r := range digits {
		n = min(n*10+digit(r), 1e9)
	}
	return n
}

// digit is the value of a decimal digit. Unicode has them in rows from zero to nine.
func digit(r rune) int {
	n := 0
	for unicode.IsDigit(r - rune(n) - 1) {
		n++
	}
	return n % 10
}
