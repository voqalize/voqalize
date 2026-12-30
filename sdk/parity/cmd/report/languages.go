package main

import (
	"regexp"
	"slices"
	"strings"
)

// language is what the judge needs to know of a language: how to name it, and
// which kinds of its items a Python kind may map to. To add a language, add
// an entry to languages and its table to CONTRACT.md, "Kind compatibility".
type language struct {
	// ID is what -lang, the overlay, the surface file and the map's keys
	// say ("node": the map's target key is node, its own names node_only).
	ID string
	// Name is the language in the report's prose.
	Name string
	// Kinds reports whether a Python item of kind pyKind may be marked same
	// or differs against target item g.
	Kinds func(pyKind string, g SurfaceItem, targetItems map[string]SurfaceItem) bool
}

// Only is the map's section of names Python does not have: "node_only".
func (l language) Only() string { return l.ID + "_only" }

// File is the surface file's name in messages: "node.json".
func (l language) File() string { return l.ID + ".json" }

var languages = map[string]language{
	"go":   {ID: "go", Name: "Go", Kinds: kindCompatible},
	"node": {ID: "node", Name: "Node", Kinds: nodeKindCompatible},
}

// nodeKindGroups maps a Python kind to the Node kinds it may target.
var nodeKindGroups = func() map[string][]string {
	types := []string{"class", "interface", "type", "enum", "exception"}
	callables := []string{"method", "function"}
	values := []string{"field", "attribute", "constant"}
	consts := []string{"constant", "enum_value", "attribute"}
	return map[string][]string{
		"module":      {"module"},
		"class":       types,
		"struct":      types,
		"enum":        types,
		"exception":   types,
		"type":        types,
		"interface":   types,
		"method":      callables,
		"function":    callables,
		"field":       values,
		"attribute":   values,
		"constant":    consts,
		"enum_value":  consts,
		"cli_command": {"cli_command"},
		"cli_flag":    {"cli_flag"},
	}
}()

// tsFunction matches a TypeScript function type: "(a: string) => void",
// "<T>(x: T) => T".
var tsFunction = regexp.MustCompile(`^(<.*>)?\(.*\) => `)

// nodeKindCompatible is Node's kind table (CONTRACT.md, "Kind
// compatibility"). A method or function may also map to a field, attribute or
// constant that holds a function.
func nodeKindCompatible(pyKind string, g SurfaceItem, _ map[string]SurfaceItem) bool {
	if slices.Contains(nodeKindGroups[pyKind], g.Kind) {
		return true
	}
	callable := pyKind == "method" || pyKind == "function"
	return callable && slices.Contains([]string{"field", "attribute", "constant"}, g.Kind) && tsFunction.MatchString(g.Signature)
}

// languageIDs lists the known languages, for messages.
func languageIDs() string { return strings.Join(sortedKeys(languages), ", ") }
