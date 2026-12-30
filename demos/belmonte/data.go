// Package belmontedata is Hotel Belmonte's data and its concierge, embedded for the Go
// brain in backend-go. The Python brain and the app read the same files, so there is one
// source; go:embed cannot reach them from backend-go, which is why this file is here.
package belmontedata

import _ "embed"

// Persona is the character: its name, voice and greetings.
//
//go:embed persona.json
var Persona []byte

// Hotel is the hotel, its guest and the two days the demo can start on.
//
//go:embed data/hotel.json
var Hotel []byte
