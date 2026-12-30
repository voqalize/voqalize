package interviewbot

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// asText writes a value from the page as one short text for the prompt: a text without
// its markup, a list as its items, and an object as its name.
func asText(v any) string {
	switch v := v.(type) {
	case string:
		return withoutMarkup(v)
	case []any:
		var items []string
		for _, item := range v {
			if o, ok := item.(*kit.Dict); ok {
				item = or(object(*o).first("name", "title", "text"), item)
			}
			if text := kit.PyStr(item); text != "" {
				items = append(items, text)
			}
		}
		return strings.Join(items, "; ")
	case *kit.Dict:
		return withoutMarkup(kit.PyStr(or(object(*v).first("name", "title"), v)))
	}
	return kit.PyStr(v)
}

var tag = regexp.MustCompile(`<[^>]+>`)

// withoutMarkup is text without its HTML tags, on one line. A job description pasted from
// a web page has no-break spaces, which kit.Fields splits at as Python's \s does and the
// regexp package's does not.
func withoutMarkup(text string) string {
	return strings.Join(kit.Fields(tag.ReplaceAllString(text, " ")), " ")
}

// truncate is text of at most limit characters, and a mark where it was cut.
func truncate(text string, limit int) string {
	text = kit.Strip(text)
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	return kit.Strip(string([]rune(text)[:limit])) + " …"
}
