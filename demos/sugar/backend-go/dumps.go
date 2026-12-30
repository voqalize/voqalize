package sugar

import (
	"fmt"
	"strings"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// dumps is Python's json.dumps(v, ensure_ascii=False), of what kit.ParseJSON returns. Package
// json leaves out the spaces and escapes U+2028, and the prompt has to be Python's.
func dumps(v any) string {
	var b strings.Builder
	writeJSON(&b, v)
	return b.String()
}

func writeJSON(b *strings.Builder, v any) {
	switch v := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		fmt.Fprint(b, v)
	case string:
		writeString(b, v)
	case *kit.Dict:
		writeJSON(b, *v)
	case kit.Dict:
		b.WriteByte('{')
		for i, item := range v {
			if i > 0 {
				b.WriteString(", ")
			}
			writeJSON(b, item.Key)
			b.WriteString(": ")
			writeJSON(b, item.Value)
		}
		b.WriteByte('}')
	case []any:
		b.WriteByte('[')
		for i, item := range v {
			if i > 0 {
				b.WriteString(", ")
			}
			writeJSON(b, item)
		}
		b.WriteByte(']')
	default: // a json.Number: json.dumps writes it as repr does, but for one too large
		b.WriteString(strings.Replace(kit.PyRepr(v), "inf", "Infinity", 1)) // 1e400
	}
}

func writeString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for i := range len(s) { // what is escaped is ASCII, so a byte at a time will do
		switch c := s[i]; c {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			if c < ' ' {
				fmt.Fprintf(b, `\u%04x`, c)
			} else {
				b.WriteByte(c)
			}
		}
	}
	b.WriteByte('"')
}
