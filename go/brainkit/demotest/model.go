package demotest

import (
	"slices"
	"strings"

	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

// Prompt is the system instruction of a request.
func Prompt(r scripted.Request) string {
	if text, ok := r.Body["instructions"].(string); ok {
		return text // OpenAI
	}
	return texts(object(r.Body["systemInstruction"])["parts"])
}

// Declarations are the tools a request offers, each as its provider writes it.
func Declarations(r scripted.Request) (tools []any) {
	for _, t := range list(r.Body["tools"]) {
		if object(t)["type"] == "function" {
			tools = append(tools, t) // OpenAI
		}
		tools = append(tools, list(object(t)["functionDeclarations"])...)
	}
	return tools
}

// Results are what the tools of the whole conversation so far returned, in order, as
// a request tells the model: a string, or for a call Gemini's API was told of in
// another shape, such as an error, the object.
func Results(r scripted.Request) (results []any) {
	for _, m := range messages(r) {
		if m["type"] == "function_call_output" {
			results = append(results, m["output"]) // OpenAI
		}
		for _, part := range list(m["parts"]) {
			response, ok := object(part)["functionResponse"]
			if !ok {
				continue
			}
			body := object(response)["response"]
			if result, ok := object(body)["result"]; ok {
				body = result
			}
			results = append(results, body)
		}
	}
	return results
}

// Read is what a request says after the model's last word: what the user said, and
// the notes the brain wrote beside it. Tool results are left out.
func Read(r scripted.Request) (read []string) {
	for _, m := range slices.Backward(messages(r)) {
		if m["role"] == "model" || m["role"] == "assistant" || m["type"] == "function_call" {
			break
		}
		text, ok := m["content"].(string)
		if !ok {
			text = texts(m["parts"]) + texts(m["content"])
		}
		if text != "" {
			read = append(read, text)
		}
	}
	slices.Reverse(read)
	return read
}

// messages are the conversation: Gemini's contents, or OpenAI's input.
func messages(r scripted.Request) (all []map[string]any) {
	for _, m := range append(list(r.Body["contents"]), list(r.Body["input"])...) {
		all = append(all, object(m))
	}
	return all
}

func texts(parts any) (text string) {
	for _, p := range list(parts) {
		t, _ := object(p)["text"].(string)
		text += t
	}
	return text
}

func object(v any) map[string]any { m, _ := v.(map[string]any); return m }

func list(v any) []any { l, _ := v.([]any); return l }

// Conversation is all the text of a request's messages, for a test that something is
// or is not in it.
func Conversation(r scripted.Request) string {
	var all strings.Builder
	for _, m := range messages(r) {
		if text, ok := m["content"].(string); ok {
			all.WriteString(text + "\n")
		}
		all.WriteString(texts(m["parts"]) + texts(m["content"]) + "\n")
	}
	return all.String()
}
