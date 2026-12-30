// Command report is the judge of the parity bench: it compares one
// language's results with Python's and exits 1 on any error. It holds no
// rule of its own for a language beyond the kinds its items have
// (languages.go); a language's accepted differences are in its overlay.
//
//	report -lang node -overlay parity/differs.yaml -pins parity/pins \
//	       -map parity/surface.yaml -surface parity/surface/node.json \
//	       -results parity/results [-out parity/report.md]
//
// Layers: 1 interface (python.json against -surface through -map), 2 wire
// bytes (golden/frames.json against <results>/wire.json), 3 frame behavior,
// 4 Stage cases, 5 adapter contract, 6 tool schemas (no rule yet), 7 full
// calls. Formats are in CONTRACT.md.
//
// The shared cases come from the folder the judge was built from (-shared to
// name another). Other paths are relative to the working directory.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var p Paths
	fs.StringVar(&p.Lang, "lang", "", "the language to judge: "+languageIDs()+" (required)")
	fs.StringVar(&p.Overlay, "overlay", "", "its accepted differences and pending layers (required)")
	fs.StringVar(&p.Pins, "pins", "", "folder of the pinned results of its accepted differences: frames/, stage/, contract/ (required)")
	fs.StringVar(&p.Map, "map", "", "its interface map (required)")
	fs.StringVar(&p.Surface, "surface", "", "its interface, as its lister writes it (required)")
	fs.StringVar(&p.Results, "results", "", "folder of its results: wire.json, frames.json, stage.json, contract.json, calls.json (required)")
	fs.StringVar(&p.Shared, "shared", "", "the shared bench (default: the folder this judge was built from)")
	fs.StringVar(&p.PythonResults, "python-results", "", "folder of Python's results (default: <shared>/results/python)")
	out := fs.String("out", "", "markdown report to write (default: none)")
	verdicts := fs.String("verdicts", "", "JSON file to write every item's verdict to, by layer (default: none)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 1
	}
	fail := func(format string, args ...any) int {
		fmt.Fprintf(stderr, "report: "+format+"\n", args...)
		return 1
	}
	if fs.NArg() > 0 {
		return fail("unexpected arguments: %v", fs.Args())
	}
	for _, req := range []struct{ name, v string }{
		{"lang", p.Lang}, {"overlay", p.Overlay}, {"pins", p.Pins}, {"map", p.Map}, {"surface", p.Surface}, {"results", p.Results},
	} {
		if req.v == "" {
			return fail("-%s is required", req.name)
		}
	}
	if p.Shared == "" {
		p.Shared = sharedDir()
	}
	if p.PythonResults == "" {
		p.PythonResults = filepath.Join(p.Shared, "results", "python")
	}

	in, err := loadInputs(p)
	if err != nil {
		return fail("%v", err)
	}
	res := analyze(in)
	writeText(stdout, res)

	if *out != "" {
		var md bytes.Buffer
		writeMarkdown(&md, res)
		if err := os.WriteFile(*out, md.Bytes(), 0o644); err != nil {
			return fail("%v", err)
		}
	}
	if *verdicts != "" {
		b, err := json.MarshalIndent(res.Verdicts, "", "  ")
		if err == nil {
			err = os.WriteFile(*verdicts, append(b, '\n'), 0o644)
		}
		if err != nil {
			return fail("%v", err)
		}
	}
	if !res.OK() {
		return 1
	}
	return 0
}

// sharedDir is the shared bench this judge was built from: the folder two
// levels above this source file.
func sharedDir() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "."
	}
	return filepath.Dir(filepath.Dir(filepath.Dir(file)))
}
