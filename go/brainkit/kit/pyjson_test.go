package kit

import "testing"

func TestParseJSONMatchesPython(t *testing.T) {
	rows := table[[][3]any](t, "json")
	atLeast(t, "json", rows, 300)
	refused := 0
	for _, row := range rows {
		text := row[0].(string)
		got, err := ParseJSON([]byte(text))
		if row[1] == nil {
			refused++
			if err == nil {
				t.Errorf("%q is %s, and Python refuses it", text, PyRepr(got))
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", text, err)
			continue
		}
		if repr := PyRepr(got); repr != row[1] {
			t.Errorf("%q\n got  %s\n want %s", text, repr, row[1])
		}
		if Truthy(got) != row[2] {
			t.Errorf("%q is true: %v, want %v", text, Truthy(got), row[2])
		}
	}
	if refused < 5 {
		t.Errorf("Python refused %d texts", refused)
	}
}

// A brain finds a row of what the page sent and changes it where it is.
func TestParsedJSONIsChangedInPlace(t *testing.T) {
	v, err := ParseJSON([]byte(`{"rows": [{"id": 1}, {"id": 2}]}`))
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := v.(*Dict).Get("rows")
	rows.([]any)[1].(*Dict).Set("done", true)
	if got, want := PyRepr(v), "{'rows': [{'id': 1}, {'id': 2, 'done': True}]}"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestStripMatchesPython(t *testing.T) {
	want := table[struct {
		Texts  [][2]string
		Blocks []string
	}](t, "strip")
	atLeast(t, "strip", want.Texts, 200)
	for _, row := range want.Texts {
		if got := Strip(row[0]); got != row[1] {
			t.Errorf("Strip(%q) = %q, want %q", row[0], got, row[1])
		}
	}
	eachBlock(t, want.Blocks, func(ch string) string {
		if r, _ := decodeRune(ch); 0xd800 <= r && r < 0xe000 {
			return ""
		}
		return Strip(ch + "x" + ch)
	})
}
