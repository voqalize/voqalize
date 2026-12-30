// Package ethicsdata is Sutrava's intake graph, its company and the helpline's agent,
// embedded for the Go brain in backend-go. The Python brain and the page read the same
// files, so there is one source; go:embed cannot reach them from backend-go, which is why
// this file is here.
package ethicsdata

import _ "embed"

// Persona is the character: its name, voices and languages.
//
//go:embed persona.json
var Persona []byte

// Intake is what the agent asks, in which order, and how a case is prioritised and routed.
//
//go:embed data/intake.json
var Intake []byte

// Company is the company, with its offices, factories, stores and vendors.
//
//go:embed data/company.json
var Company []byte
