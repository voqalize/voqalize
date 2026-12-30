package holidays

import (
	"encoding/json"
	"strconv"

	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// fields is an object that the page sent: its init, or the data of an event. A field that
// is missing, null, empty or of another kind reads as nothing, so that an old page still
// gets a call.
type fields map[string]any

func asFields(v any) fields {
	f := fields{}
	if object, ok := v.(*kit.Dict); ok {
		for _, field := range *object {
			f[kit.PyStr(field.Key)] = field.Value
		}
	}
	return f
}

func eventFields(data map[string]wire.JSON) fields {
	f := fields{}
	for name, raw := range data {
		f[name], _ = kit.ParseJSON(raw)
	}
	return f
}

// text is a field as text, "" when it says nothing.
func (f fields) text(name string) string {
	if v := f[name]; kit.Truthy(v) {
		return kit.PyStr(v)
	}
	return ""
}

func (f fields) integer(name string) (n int, ok bool) { return integer(f[name]) }

func integer(v any) (n int, ok bool) {
	number, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(number.String())
	return n, err == nil
}

func (f fields) list(name string) []any {
	list, _ := f[name].([]any)
	return list
}
