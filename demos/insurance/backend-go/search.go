package insurance

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// Finding the clause that answers "am I covered if…" in the customer's own policies: a
// plain word search over each clause's tags, title and wording. The documents are small,
// and the model reads the few clauses it gets back and says what they say.

// commonWords say nothing about which clause is meant.
var commonWords = strings.Fields(`
	a an the i im i'm my me we our you your is am are was were be been do does did if what whats
	which who when where how can could will would should shall may might it its this that these
	those to of in on at for from by with and or but not no yes covered cover covers coverage
	insurance policy policies claim get got have has had any some about under there their them they
	he she him her his hers kya hai ki ka ke mein agar toh bhi`)

var searchWord = regexp.MustCompile(`[\p{L}\p{N}_']+`)

// terms are the words of a text that a search compares: small letters without accents, no
// common words, and no endings, so that "flooding" finds "floods".
func terms(text string) (words []string) {
	text = strings.Map(func(r rune) rune {
		if norm.NFKD.PropertiesString(string(r)).CCC() != 0 {
			return -1
		}
		return r
	}, norm.NFKD.String(kit.Lower(text)))
	for _, w := range searchWord.FindAllString(text, -1) {
		if utf8.RuneCountInString(w) > 1 && !slices.Contains(commonWords, w) {
			words = append(words, stem(w))
		}
	}
	return words
}

func stem(word string) string {
	for _, ending := range []string{"ing", "ed", "es", "s"} {
		if strings.HasSuffix(word, ending) && utf8.RuneCountInString(word) > len(ending)+3 {
			return strings.TrimSuffix(word, ending)
		}
	}
	return word
}

// found is a clause that has some of the words asked for.
type found struct {
	policy string
	section
	clause
	score int
}

// String is the clause as the model reads it.
func (f found) String() string {
	return fmt.Sprintf("%s clause %s (%s) — %s [%s]: %s In plain words: %s",
		f.policy, f.clause.ID, f.section.Title, f.clause.Title, f.Kind, f.Text, f.Plain)
}

// indexed is a clause with its words. index has every clause of every policy.
type indexed struct {
	found
	tags, title, wording []string
}

var index = func() (all []indexed) {
	for _, p := range policies {
		for _, s := range p.Sections {
			for _, c := range s.Clauses {
				all = append(all, indexed{
					found{policy: p.ID, section: s, clause: c},
					terms(strings.Join(c.Tags, "\n")), terms(c.Title), terms(c.Text + " " + c.Plain),
				})
			}
		}
	}
	return all
}()

// score counts the words asked for that the clause has: a tag counts for three, the title
// for two and the wording for one.
func (c indexed) score(asked []string) (score int) {
	for _, word := range asked {
		if slices.Contains(c.tags, word) {
			score += 3
		}
		if slices.Contains(c.title, word) {
			score += 2
		}
		if slices.Contains(c.wording, word) {
			score++
		}
	}
	return score
}

// search is the four clauses that fit the question best, the best first, in one policy, or
// in all of them for "".
func search(question, policyID string) []found {
	asked := terms(question)
	var fit []found
	for _, c := range index {
		if c.found.score = c.score(asked); c.found.score > 0 && (policyID == "" || c.policy == policyID) {
			fit = append(fit, c.found)
		}
	}
	slices.SortStableFunc(fit, func(a, b found) int { return b.score - a.score })
	return fit[:min(4, len(fit))]
}
