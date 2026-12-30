// Package holidaysdata is what Wanderloom Holidays sells and who its trip planner is,
// embedded for the Go brain in backend-go. The Python brain and the page read the same
// files, so there is one source; go:embed cannot reach them from backend-go, which is why
// this file is here.
package holidaysdata

import _ "embed"

// Persona is the character: its name, role, languages, voices and greetings.
//
//go:embed persona.json
var Persona []byte

// Inventory is the destinations with their hotels and activities, the flights, and the
// rules of a price.
//
//go:embed data/inventory.json
var Inventory []byte
