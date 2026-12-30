package kit

import "github.com/voqalize/voqalize-go/voice"

// Takes names the one parameter of a Gemini tool, which the model reads: a port gives each
// tool the name Python's method has for it. Without a name it is "args".
//
//	kit.Takes("action", voice.NewTool("open_order", `Open one order.`, b.openOrder)),
func Takes(parameter string, t voice.Tool) voice.Tool {
	t.Param = parameter
	return t
}
