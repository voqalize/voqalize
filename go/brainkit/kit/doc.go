// Package kit is what the demos' Python helpers (demos/voqalize_demos/) are in
// Go: the small rules every brain we host shares.
//
//   - [ConfigureSoon], [Patience]: a configuration change from a tool that does
//     not wait for Voqalize's answer.
//   - [HelloFor]: a one-word hello per demo language.
//   - [FallbackLine], [Landed], [Phrase]: a turn that acted on screen and said
//     nothing gets a line of the brain's own.
//   - [ScreenState], [ScreenProse]: the screen is read, never remembered.
//   - [LanguageHold]: a Spanish call stays in Spanish until the visitor plainly
//     speaks English.
//   - [SpeechLocale]: the locale a Latin American demo's speech legs carry.
//   - [PyRepr], [PyStr], [Dict], [Tuple]: a value as Python writes it, which is
//     what the demos' tools return to the model.
//   - [ParseJSON], [Truthy], [Strip]: json.loads, bool and str.strip, for what the page
//     sends and a brain writes into a prompt.
//   - [Lower], [Casefold], [Fields]: str.lower, str.casefold and str.split, for code
//     that searches or compares what the user or the model wrote.
//   - [Rupees]: an amount in Indian grouping.
//   - [Now]: a clock the parity bench can stop.
//   - [Takes]: what a tool's parameter is called.
//   - [Rejoin]: the brains of dropped sockets, for a redial to pick up.
//   - [StageTurn]: a Stage's moves on the turn that makes them.
//   - [Go]: background work that logs its panic instead of ending the process.
//
// Python is the reference. Each helper gives the output Python gives for the same
// input, checked against tables written by running the Python code
// (testdata/gen/gen.py says how). Everything here may be used from several
// goroutines at once.
//
// With BRAINKIT_DETERMINISTIC=1 in the environment a random choice takes the
// first allowed item.
package kit
