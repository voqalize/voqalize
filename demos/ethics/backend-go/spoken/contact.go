package spoken

import "regexp"

// contactSaid is a phone number (ten digits, with a space or a hyphen between any two) or
// an email address, written or read out. Only whether it is somewhere in a text counts, so
// the characters around a word can be part of the pattern in place of Python's \b. İ and ı
// are written out because Python counts them as an i when it ignores case, and Go does not.
var contactSaid = regexp.MustCompile(`(?i)` +
	`(?:\p{Nd}[` + spaceChars + `-]?){10}` +
	`|[^` + spaceChars + `]@[^` + spaceChars + `]+\.[^` + spaceChars + `]` +
	`|(?:^|[^` + wordChars + `])(?:at the rate|at gma[iİı]l|gma[iİı]l dot|dot com)(?:[^` + wordChars + `]|$)`)

// HasContact reports whether the caller said a phone number or an email address aloud,
// which is never used and never repeated: they type their contact themselves.
func HasContact(text string) bool { return contactSaid.MatchString(text) }
