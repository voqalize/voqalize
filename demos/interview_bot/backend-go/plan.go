package interviewbot

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// interview is what the page starts the call with. The page's data is assembled by
// other people's systems, so any part may be missing or of another type: what is not an
// object is read as an empty one.
type interview struct {
	job, candidate object
	goal           any
	sections       []section // in the order they are held
}

// section is one part of the interview plan: its key in the plan, and what the plan
// says of it.
type section struct {
	key    string
	fields object
}

// title is what the section is called: nearly always a string, but whatever the page
// sent.
func (s section) title() any { return or(s.fields.get("title"), s.key) }

func readInterview(init wire.JSON) (interview, error) {
	data, err := kit.ParseJSON(init)
	if err != nil {
		return interview{}, fmt.Errorf("the interview's data: %w", err)
	}
	all := asObject(data)
	plan := asObject(all.get("plan"))
	return interview{
		job:       asObject(all.get("job")),
		candidate: asObject(all.get("candidate")),
		goal:      plan.get("goal"),
		sections:  inOrder(asObject(plan.get("sections"))),
	}, nil
}

// inOrder is the plan's sections as they are held: introductions first, closings last,
// and the rest as the plan has them.
func inOrder(plan object) []section {
	var sections []section
	for _, item := range plan {
		if fields, ok := item.Value.(*kit.Dict); ok {
			sections = append(sections, section{kit.PyStr(item.Key), object(*fields)})
		}
	}
	slices.SortStableFunc(sections, func(a, b section) int { return cmp.Compare(a.rank(), b.rank()) })
	return sections
}

func (s section) rank() int {
	kind := ""
	if given, ok := kit.Dict(s.fields).Get("type"); ok {
		kind = kit.PyStr(given)
	}
	switch marker := lower(kind + " " + s.key); {
	case strings.Contains(marker, "introduction"):
		return 0
	case strings.Contains(marker, "closing"):
		return 2
	}
	return 1
}

// lower lowers the English letters alone, which is all the two words looked for need.
// strings.ToLower makes an i of the Turkish İ, and Python does not.
func lower(s string) string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, s)
}

// object is a JSON object of the page's.
type object kit.Dict

func asObject(v any) object {
	if d, ok := v.(*kit.Dict); ok {
		return object(*d)
	}
	return nil
}

// get is a field, nil when there is none.
func (o object) get(field string) any {
	v, _ := kit.Dict(o).Get(field)
	return v
}

// first is the first of the fields that is not empty, nil when all are.
func (o object) first(fields ...string) any {
	for _, field := range fields {
		if v := o.get(field); kit.Truthy(v) {
			return v
		}
	}
	return nil
}

// or is v, or otherwise when v is empty.
func or(v, otherwise any) any {
	if kit.Truthy(v) {
		return v
	}
	return otherwise
}
