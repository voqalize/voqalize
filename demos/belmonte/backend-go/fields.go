package belmonte

import (
	"encoding/json"
	"fmt"

	"github.com/voqalize/voqalize-go/wire"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// fields is an object that the app sent: its init, or the data of an event. A field that
// is missing, null, empty or of another kind reads as nothing, so that an old page still
// gets a call.
type fields map[string]any

func parseFields(object []byte) (fields, error) {
	v, err := kit.ParseJSON(object)
	if err != nil {
		return nil, fmt.Errorf("belmonte: the app's init is no JSON: %w", err)
	}
	f, _ := asFields(v)
	return f, nil
}

func asFields(v any) (f fields, ok bool) {
	object, ok := v.(*kit.Dict)
	if !ok {
		return nil, false
	}
	f = fields{}
	for _, field := range *object {
		f[kit.PyStr(field.Key)] = field.Value
	}
	return f, true
}

func eventFields(data map[string]wire.JSON) fields {
	f := fields{}
	for name, raw := range data {
		f[name], _ = kit.ParseJSON(raw)
	}
	return f
}

func (f fields) has(name string) bool { return f[name] != nil }

// text is a field as text, "" when it says nothing.
func (f fields) text(name string) string {
	if v := f[name]; kit.Truthy(v) {
		return kit.PyStr(v)
	}
	return ""
}

func (f fields) is(name string) bool { return kit.Truthy(f[name]) }

func (f fields) number(name string) float64 {
	n, _ := f[name].(json.Number)
	v, _ := n.Float64()
	return v
}

// object is a field that is an object, nil when it is none.
func (f fields) object(name string) fields {
	object, _ := asFields(f[name])
	return object
}

// objects are those in a list.
func (f fields) objects(name string) (objects []fields) {
	list, _ := f[name].([]any)
	for _, v := range list {
		if object, ok := asFields(v); ok {
			objects = append(objects, object)
		}
	}
	return objects
}

func (f fields) texts(name string) (texts []string) {
	list, _ := f[name].([]any)
	for _, v := range list {
		texts = append(texts, kit.PyStr(v))
	}
	return texts
}
