package forge

import (
	"errors"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// The page's workflows are kept as it sent them, with whatever else is in them, and edited in
// place. They may hold any JSON. Where Python raises on some, these are errors: the
// model is told that the call failed, and the page is sent nothing.
var (
	errNotRows  = errors.New("the workflow does not have a list of rows there")
	errOddField = errors.New("the workflow has a row with a field missing or of the wrong kind")
)

// orElse is a field of row, and otherwise when row has none. A null is a value.
func orElse(row *kit.Dict, field string, otherwise any) any {
	if v, ok := row.Get(field); ok {
		return v
	}
	return otherwise
}

// rows is v as a list of rows. What is empty has none, whatever its kind, as in Python. With
// an error come the rows before the one that is not a row: Python does its work on those
// before it raises.
func rows(v any) ([]*kit.Dict, error) {
	list, ok := v.([]any)
	if !ok {
		if d, isDict := v.(*kit.Dict); v == "" || isDict && len(*d) == 0 {
			return nil, nil
		}
		return nil, errNotRows
	}
	all := make([]*kit.Dict, len(list))
	for i, item := range list {
		if all[i], ok = item.(*kit.Dict); !ok {
			return all[:i], errNotRows
		}
	}
	return all, nil
}

// add puts item at the end of the list that is a field of row.
func add(row *kit.Dict, field string, item any) error {
	list, ok := orElse(row, field, nil).([]any)
	if !ok {
		return errNotRows
	}
	row.Set(field, append(list, item))
	return nil
}

// addToNew is add for a field that row may not have yet.
func addToNew(row *kit.Dict, field string, item any) error {
	if _, ok := row.Get(field); !ok {
		row.Set(field, []any{})
	}
	return add(row, field, item)
}

// fill sets the fields of row that an edit names. What it leaves empty is unchanged: to
// rewire one exit must not unwire the others.
func fill(row *kit.Dict, edit kit.Dict) {
	for _, field := range edit {
		if kit.Truthy(field.Value) {
			row.Set(field.Key, field.Value)
		}
	}
}

// trim leaves out what row leaves empty, all the way down. What the model reads is then a
// block's real shape, and not a form with blanks in it: it would come to talk about a reject
// route that is not there.
func trim(row kit.Dict) kit.Dict {
	kept := kit.Dict{}
	for _, field := range row {
		value := field.Value
		switch v := value.(type) {
		case *kit.Dict:
			value = trim(*v)
		case []any:
			items := make([]any, len(v))
			for i, item := range v {
				if d, ok := item.(*kit.Dict); ok {
					item = trim(*d)
				}
				items[i] = item
			}
			value = items
		}
		if kit.Truthy(value) {
			kept = append(kept, struct{ Key, Value any }{field.Key, value})
		}
	}
	return kept
}
