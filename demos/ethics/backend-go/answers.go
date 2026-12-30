package ethics

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// answers is what the caller told so far, by field, in the order it was first given: the
// order the model reads it in. The page keeps the same shape. A choice is its option's id,
// a multi choice a list of ids, an amount a number, a text a string, a date or a place an
// object, and people a list of objects.
//
// A value is what [kit.ParseJSON] makes of what the page sent (nil, bool, string,
// json.Number, []any, *kit.Dict), or an int from a tool. A value is replaced and never
// changed in place.
type answers struct{ given kit.Dict }

// get is the answer to a field, nil when there is none.
func (a *answers) get(id string) any {
	v, _ := a.given.Get(id)
	return v
}

// text is the answer to a field if it is a text or one option, and "" otherwise.
func (a *answers) text(id string) string {
	s, _ := a.get(id).(string)
	return s
}

// has says that a field has an answer that says something: not null, empty or false.
func (a *answers) has(id string) bool { return kit.Truthy(a.get(id)) }

func (a *answers) set(id string, value any) { a.given.Set(id, value) }

func (a *answers) drop(id string) {
	a.given = slices.DeleteFunc(a.given, func(f struct{ Key, Value any }) bool { return f.Key == id })
}

// people are those reported so far.
func (a *answers) people() []any {
	people, _ := a.get("people").([]any)
	return slices.Clone(people)
}

// isSet says that a value is an answer: 0 and false are, and what is empty is not.
func isSet(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case string:
		return v != ""
	case []any:
		return len(v) > 0
	case *kit.Dict:
		return len(*v) > 0
	}
	return true
}

// includes says that an answer is one of values, or has one of them: a multi choice in
// its list, a date by its kind and a place by its code.
func includes(answer any, values []string) bool {
	among := func(v any) bool {
		s, ok := v.(string)
		return ok && slices.Contains(values, s)
	}
	switch answer := answer.(type) {
	case []any:
		return slices.ContainsFunc(answer, among)
	case *kit.Dict:
		kind, _ := answer.Get("kind")
		code, _ := answer.Get("unit_code")
		return among(kind) || among(code)
	}
	return among(answer)
}

// numberOf is an answer that is a number.
func numberOf(answer any) (n float64, ok bool) {
	switch answer := answer.(type) {
	case int:
		return float64(answer), true
	case json.Number:
		n, err := answer.Float64()
		return n, err == nil
	}
	return 0, false
}

// short is an answer as the model reads it, a long text cut.
func short(value any) string {
	switch v := value.(type) {
	case []any:
		items := make([]string, len(v))
		for i, item := range v {
			items[i] = short(item)
		}
		return "[" + strings.Join(items, ", ") + "]"
	case *kit.Dict:
		var parts []string
		for _, f := range *v {
			if isSet(f.Value) {
				parts = append(parts, kit.PyStr(f.Key)+" "+short(f.Value))
			}
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	text := kit.PyStr(value)
	if utf8.RuneCountInString(text) <= 80 {
		return text
	}
	return string([]rune(text)[:77]) + "..."
}

// list is ids as an answer.
func list(ids []string) []any {
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}
