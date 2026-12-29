// Package demotest is what the tests of a demo's Go brain start from. A port says
// once which brain it is and which model it uses:
//
//	var demo = demotest.Demo{Brain: Brain, Model: scripted.NewGemini}
//
//	//go:embed testdata/python.json
//	var pythonJSON []byte
//
//	var python = demotest.Load(pythonJSON, &tables)
//
//	func TestAnswersAsPythonDoes(t testing.TB) { python.Replay(t, demo) }
//	func TestConformance(t testing.TB)         { demo.Conformance(t) }
//
// and writes tests of its own, for what the recording cannot hold, on a [Call]:
//
//		c := demo.Dial(t, demotest.Reply("Here it is."))
//		got := c.Says("Show me the Pixel.")
//
//	  - call.go: one call of the real brain, with a scripted model.
//	  - python.go: the recording of the Python brain (demos/bin/pytable.py), replayed.
//	  - model.go: what a brain asked its model, read from the requests.
//	  - generated.go: the page's generated files, against the ones the Go brain makes.
package demotest
