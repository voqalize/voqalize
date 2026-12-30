// Package scripted holds fake model servers for tests: real HTTP servers that
// speak the streaming formats of Gemini (models/…:streamGenerateContent?alt=sse)
// and OpenAI (POST …/responses) and answer from a script. A brain runs with its
// real client, and only the client's base URL changes:
//
//	srv := scripted.NewGemini(scripted.Script{
//		{Match: "Show me the Pixel", Text: "Pulling it up.",
//			Calls: []scripted.Call{{Name: "open_product", Args: map[string]any{"product_id": "pixel-9"}}}},
//		{Match: "How much", Text: "Forty-five thousand rupees."},
//	})
//	defer srv.Close()
//	client, err := genai.NewClient(ctx, &genai.ClientConfig{
//		APIKey: "test", Backend: genai.BackendGeminiAPI,
//		HTTPOptions: genai.HTTPOptions{BaseURL: srv.URL()},
//	})
//	// … drive the call …
//	if err := srv.Err(); err != nil {
//		t.Error(err)
//	}
//
// The rules are those of the demos' Python fakes (voqalize_demos/testing.py),
// with one difference: the replies are one ordered list, one per request, and a
// request that does not match the next reply, or a reply no request took, is a
// failure ([Server.Err]).
//
//   - Match is a substring of the last user text: the newest user message that
//     has text. A tool result is not one.
//   - The server runs no tools. A scripted call to a tool the request does not
//     declare is a failure.
//   - A request that may not call a tool gets the reply without its calls, and
//     one that names the tools it may call gets only the calls to those.
//   - A call holds the tool's own fields. Gemini declares a tool's one argument
//     object under a parameter name (Python's own name, "args" from Go), and the
//     server wraps the fields in the name the request declares.
package scripted

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Script is the replies of one call, in order: one per model request.
type Script []Reply

// Reply is one model response. It reads from JSON as an entry of a parity
// scenario's "model" list, and a key that is not one of those is an error.
type Reply struct {
	// Match is a substring of the last user text of the request this reply
	// answers; "" matches any request.
	Match string `json:"match,omitempty"`
	// Text is the spoken answer, streamed as one chunk.
	Text string `json:"text,omitempty"`
	// Chunks is the spoken answer in pieces, instead of Text.
	Chunks []string `json:"chunks,omitempty"`
	// Calls are the tool calls the model makes after it has spoken.
	Calls []Call `json:"calls,omitempty"`
	// Error makes the provider fail with this message. In a reply with nothing
	// else the request itself fails: HTTP 400 in the provider's own error format,
	// the status its clients do not retry. In one with speech or calls those are
	// streamed first and then the stream breaks, with the error event the
	// provider sends mid-stream.
	Error string `json:"error,omitempty"`
	// Hold stops the stream part-way until the test lets it go on; nil for none.
	Hold *Hold `json:"-"`
}

// failsAtOnce reports whether the reply is only an error: no stream is begun.
func (r Reply) failsAtOnce() bool {
	return r.Error != "" && len(r.spoken()) == 0 && len(r.Calls) == 0
}

// spoken is the speech as the chunks it is streamed in.
func (r Reply) spoken() []string {
	if len(r.Chunks) > 0 {
		return r.Chunks
	}
	if r.Text != "" {
		return []string{r.Text}
	}
	return nil
}

// Call is one tool call: the tool's name and its fields, without the
// parameter name Gemini wraps them in.
type Call struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args,omitempty"`
}

// fields is the call's fields, never nil.
func (c Call) fields() map[string]any {
	if c.Args == nil {
		return map[string]any{}
	}
	return c.Args
}

// UnmarshalJSON reads a reply, refusing a key it does not know: a misspelt one
// would otherwise change what the script means without a word.
func (r *Reply) UnmarshalJSON(b []byte) error {
	type plain Reply
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode((*plain)(r))
}

// check panics on a script that cannot mean what it says: a mistake in the
// test, reported where the test made it.
func (s Script) check() {
	held := map[*Hold]bool{}
	for i, r := range s {
		_, err := json.Marshal(r)
		var wrong string
		switch {
		case err != nil:
			wrong = "cannot be written as JSON: " + err.Error()
		case r.Text != "" && len(r.Chunks) > 0:
			wrong = "has both Text and Chunks"
		case r.Hold != nil && r.failsAtOnce():
			wrong = "has a Hold, but only an Error and no stream to hold"
		case r.Hold != nil && r.Hold.Calls > 0 && len(r.Calls) == 0:
			wrong = "has a Hold after a call, and no call"
		case r.Hold != nil && held[r.Hold]:
			wrong = "has the Hold of an earlier reply"
		}
		if wrong != "" {
			panic(fmt.Sprintf("scripted: reply %d %s", i+1, wrong))
		}
		held[r.Hold] = true
	}
}

// Hold stops one reply's stream at a known point, so that a test can act while
// the model is mid-reply without sleeping. Make one with [NewHold] for each
// reply that needs it.
type Hold struct {
	// After is how many speech chunks go out before the stream stops: 0 stops
	// it before the first, and more than the reply has stops it after the last.
	After int
	// Calls, when it is not 0, has the stream stop after that many tool calls went out
	// instead, whatever After is; more than the reply sends stops it after the last one.
	// The brain may still be running the tool when Reached is closed.
	Calls int
	// Reached is closed when the stream has stopped there.
	Reached chan struct{}
	// Release is the test's: close it, or send on it, to let the stream go on.
	Release chan struct{}
	// Abandoned is closed when the connection went away while the stream was
	// held: the client dropped the request, as a brain does when the user barges
	// in, or the server was closed.
	Abandoned chan struct{}
}

// NewHold returns a Hold that stops the stream after n speech chunks.
func NewHold(n int) *Hold {
	return &Hold{
		After:     n,
		Reached:   make(chan struct{}),
		Release:   make(chan struct{}),
		Abandoned: make(chan struct{}),
	}
}

// NewHoldAfterCalls returns a Hold that stops the stream after n tool calls, so with
// all of the reply's speech and before its end: the model is still replying while the
// tools it called have run.
func NewHoldAfterCalls(n int) *Hold {
	h := NewHold(0)
	h.Calls = n
	return h
}

// Request is one model request as the server received it.
type Request struct {
	// Path is the URL path it was sent to.
	Path string
	// Model is the model it names (Gemini: in the path; OpenAI: in the body).
	Model string
	// Body is the decoded JSON body.
	Body map[string]any
}
