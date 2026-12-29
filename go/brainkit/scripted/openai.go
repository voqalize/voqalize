package scripted

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// NewOpenAI starts a fake OpenAI Responses API playing script. Give its URL to
// option.WithBaseURL, beside option.WithUnsafeAllowHTTP: openai-go sends no key
// over plain HTTP without it, and with it only to this machine.
func NewOpenAI(script Script) *Server { return newServer(openai{}, script) }

type openai struct{}

func (openai) open(r *http.Request, body map[string]any) (string, error) {
	if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/responses") {
		return "", fmt.Errorf("%s %s is not POST …/responses", r.Method, r.URL)
	}
	if body["stream"] != true {
		return "", errors.New(`the request does not set "stream": true`)
	}
	return str(body["model"]), nil
}

func (openai) userTexts(body map[string]any) []string {
	if text, ok := body["input"].(string); ok {
		return []string{text}
	}
	var out []string
	for _, i := range list(body["input"]) {
		item := object(i)
		if str(item["role"]) != "user" {
			continue
		}
		text := str(item["content"])
		for _, p := range list(item["content"]) {
			if part := object(p); str(part["type"]) == "input_text" {
				text += str(part["text"])
			}
		}
		out = append(out, text)
	}
	return out
}

func (openai) tools(body map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, t := range list(body["tools"]) {
		if tool := object(t); str(tool["type"]) == "function" {
			out[str(tool["name"])] = object(tool["parameters"])
		}
	}
	return out
}

func (openai) mayCall(body map[string]any, tool string) bool {
	if choice := object(body["tool_choice"]); choice != nil {
		// One named tool, or a list of the allowed ones.
		named := []any{choice}
		if str(choice["type"]) == "allowed_tools" {
			named = list(choice["tools"])
		}
		return slices.ContainsFunc(named, func(t any) bool { return str(object(t)["name"]) == tool })
	}
	return str(body["tool_choice"]) != "none"
}

func (openai) errorBody(status int, message string) any {
	kind := "server_error"
	if status == http.StatusBadRequest {
		kind = "invalid_request_error"
	}
	return map[string]any{"error": map[string]any{"message": message, "type": kind, "param": nil, "code": nil}}
}

// events is response.created, the speech as one message of text deltas, each call
// as a finished function_call item, then response.completed with the whole
// output; or, for a reply that fails, an error event after the speech. These are
// the events openai's own stream helpers need, not every one the API sends.
// OpenAI takes a tool's fields as they are.
func (openai) events(r Reply, calls []sentCall, model string) []event {
	var out []event
	add := func(kind string, fields map[string]any) {
		fields["type"], fields["sequence_number"] = kind, len(out)
		out = append(out, event{name: kind, data: fields, speech: kind == "response.output_text.delta"})
	}
	output := []any{}
	response := func(status string) map[string]any {
		return map[string]any{
			"id": "resp_0", "object": "response", "created_at": 0, "status": status, "model": model,
			"output": output, "parallel_tool_calls": true, "tool_choice": "auto", "tools": []any{},
		}
	}
	message := func(status string, content ...any) map[string]any {
		return map[string]any{
			"type": "message", "id": "msg_0", "role": "assistant", "status": status, "content": append([]any{}, content...),
		}
	}
	part := func(text string) map[string]any {
		return map[string]any{"type": "output_text", "text": text, "annotations": []any{}}
	}

	add("response.created", map[string]any{"response": response("in_progress")})
	if spoken := r.spoken(); len(spoken) > 0 {
		add("response.output_item.added", map[string]any{"output_index": 0, "item": message("in_progress")})
		add("response.content_part.added", map[string]any{
			"item_id": "msg_0", "output_index": 0, "content_index": 0, "part": part(""),
		})
		for _, text := range spoken {
			add("response.output_text.delta", map[string]any{
				"item_id": "msg_0", "output_index": 0, "content_index": 0, "delta": text, "logprobs": []any{},
			})
		}
		output = append(output, message("completed", part(strings.Join(spoken, ""))))
	}
	if r.Error != "" {
		add("error", map[string]any{"code": "server_error", "message": r.Error, "param": nil})
		return out
	}
	for _, c := range calls {
		arguments, _ := json.Marshal(c.fields()) // Script.check made sure it can be
		item := map[string]any{
			"type": "function_call", "id": "fc_" + c.id, "call_id": c.id, "name": c.Name,
			"arguments": string(arguments), "status": "completed",
		}
		add("response.output_item.done", map[string]any{"output_index": len(output), "item": item})
		output = append(output, item)
	}
	completed := response("completed")
	completed["usage"] = map[string]any{
		"input_tokens": 0, "input_tokens_details": map[string]any{"cached_tokens": 0, "cache_write_tokens": 0},
		"output_tokens": 0, "output_tokens_details": map[string]any{"reasoning_tokens": 0},
		"total_tokens": 0,
	}
	add("response.completed", map[string]any{"response": completed})
	return out
}
