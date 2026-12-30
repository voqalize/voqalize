package scripted

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
)

// NewGemini starts a fake Gemini API playing script. Give its URL to
// genai.HTTPOptions.BaseURL, with the Gemini API backend.
func NewGemini(script Script) *Server { return newServer(gemini{}, script) }

type gemini struct{}

func (gemini) open(r *http.Request, _ map[string]any) (string, error) {
	_, rest, ok := strings.Cut(r.URL.Path, "/models/")
	model, ok2 := strings.CutSuffix(rest, ":streamGenerateContent")
	if r.Method != http.MethodPost || !ok || !ok2 || r.URL.Query().Get("alt") != "sse" {
		return "", fmt.Errorf("%s %s is not POST …/models/<model>:streamGenerateContent?alt=sse", r.Method, r.URL)
	}
	return model, nil
}

func (gemini) userTexts(body map[string]any) []string {
	var out []string
	for _, c := range list(body["contents"]) {
		if content := object(c); str(content["role"]) == "user" {
			var text strings.Builder
			for _, p := range list(content["parts"]) {
				text.WriteString(str(object(p)["text"]))
			}
			out = append(out, text.String())
		}
	}
	return out
}

func (gemini) tools(body map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, t := range list(body["tools"]) {
		for _, f := range list(object(t)["functionDeclarations"]) {
			fn := object(f)
			var params map[string]any
			// Gemini's own Schema type; a JSON Schema as Go's genai spells the
			// field; and as Python's google-genai does.
			for _, key := range []string{"parameters", "parametersJsonSchema", "parameters_json_schema"} {
				if p := object(fn[key]); len(p) > 0 {
					params = p
					break
				}
			}
			out[str(fn["name"])] = params
		}
	}
	return out
}

func (gemini) mayCall(body map[string]any, tool string) bool {
	config := object(object(body["toolConfig"])["functionCallingConfig"])
	if str(config["mode"]) == "NONE" {
		return false
	}
	allowed := list(config["allowedFunctionNames"])
	return len(allowed) == 0 || slices.Contains(allowed, any(tool))
}

func (gemini) errorBody(message string) any {
	return geminiError(http.StatusBadRequest, "INVALID_ARGUMENT", message)
}

func geminiError(code int, status, message string) map[string]any {
	return map[string]any{"error": map[string]any{"code": code, "message": message, "status": status}}
}

// events is a chunk for each piece of speech and each call, then one with the
// finish reason and the usage; or, for a reply that fails, the error.
func (gemini) events(r Reply, calls []sentCall, _ string) []event {
	chunk := func(finish string, parts ...any) event {
		candidate := map[string]any{"content": map[string]any{"role": "model", "parts": append([]any{}, parts...)}}
		if finish != "" {
			candidate["finishReason"] = finish
		}
		return event{data: map[string]any{"candidates": []any{candidate}}}
	}
	var out []event
	for _, text := range r.spoken() {
		e := chunk("", map[string]any{"text": text})
		e.speech = true
		out = append(out, e)
	}
	for _, c := range calls {
		e := chunk("", map[string]any{"functionCall": map[string]any{
			"id": c.id, "name": c.Name, "args": wrap(c.fields(), c.params),
		}})
		e.call = true
		out = append(out, e)
	}
	if r.Error != "" {
		return append(out, event{data: geminiError(http.StatusInternalServerError, "INTERNAL", r.Error)})
	}
	last := chunk("STOP")
	last.data["usageMetadata"] = map[string]any{
		"promptTokenCount": inputTokens, "candidatesTokenCount": outputTokens, "totalTokenCount": inputTokens + outputTokens,
	}
	return append(out, last)
}

// wrap puts a call's fields under the parameter the declaration names, when it
// declares one parameter and that is an object: a tool's one argument model. A
// tool declared with its fields as they are, or with none, gets them unwrapped.
func wrap(fields, params map[string]any) map[string]any {
	properties := object(params["properties"])
	if len(properties) != 1 {
		return fields
	}
	name := slices.Collect(maps.Keys(properties))[0]
	if !isObject(properties[name], params, 0) {
		return fields
	}
	return map[string]any{name: fields}
}

// isObject reports whether a schema describes an object, following a $ref into
// root's $defs and looking through anyOf and allOf (an optional model).
func isObject(v any, root map[string]any, depth int) bool {
	schema := object(v)
	if schema == nil || depth > 8 {
		return false
	}
	if strings.EqualFold(str(schema["type"]), "object") {
		return true
	}
	if name, ok := strings.CutPrefix(str(schema["$ref"]), "#/$defs/"); ok {
		return isObject(object(root["$defs"])[name], root, depth+1)
	}
	return slices.ContainsFunc(slices.Concat(list(schema["anyOf"]), list(schema["allOf"])), func(s any) bool {
		return isObject(s, root, depth+1)
	})
}
