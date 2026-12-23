// Command patchbrief summarizes a unified diff for reviewers.
//
// Usage:
//
//	patchbrief demo
//	patchbrief eval
//	patchbrief summarize --in change.diff [--owners CODEOWNERS]
//	    [--meta meta.json] [--format markdown|html|json] [--out dir]
//	    [--strict]
//
// Exit codes: 0 summarized, 1 eval gate failure, 2 refused input,
// 3 high or critical risk under --strict.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/mekala27-45/patchbrief/internal/brief"
	"github.com/mekala27-45/patchbrief/internal/diff"
	"github.com/mekala27-45/patchbrief/internal/eval"
	"github.com/mekala27-45/patchbrief/internal/owners"
	"github.com/mekala27-45/patchbrief/internal/report"
	"github.com/mekala27-45/patchbrief/internal/sample"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: patchbrief demo|eval|summarize")
		return 2
	}
	switch args[0] {
	case "demo":
		return demo(stdout, stderr)
	case "eval":
		return runEval(stdout)
	case "summarize":
		return summarize(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n", args[0])
		return 2
	}
}

func build(diffText string, meta brief.Metadata, ownersText string) (brief.Brief, error) {
	d, err := diff.Parse(diffText)
	if err != nil {
		return brief.Brief{}, err
	}
	var rules []owners.Rule
	if ownersText != "" {
		rules, err = owners.Parse(ownersText)
		if err != nil {
			return brief.Brief{}, err
		}
	}
	return brief.Build(d, meta, rules), nil
}

func demo(stdout, stderr io.Writer) int {
	for _, tc := range []struct {
		name string
		diff string
		meta brief.Metadata
	}{
		{"risky change", sample.Risky, sample.RiskyMeta},
		{"clean change", sample.Clean, sample.CleanMeta},
		{"rename and binary", sample.Rename, brief.Metadata{}},
	} {
		b, err := build(tc.diff, tc.meta, sample.Owners)
		if err != nil {
			fmt.Fprintf(stderr, "demo %s: %v\n", tc.name, err)
			return 2
		}
		fmt.Fprintf(stdout, "== %s ==\n%s\nVerdict: %s\n\n", tc.name, b.Headline, b.Verdict)
	}
	return 0
}

func runEval(stdout io.Writer) int {
	results := eval.Run()
	for _, r := range results {
		status := "pass"
		if !r.Pass {
			status = "FAIL"
		}
		fmt.Fprintf(stdout, "%s %s (%s)\n", status, r.Name, r.Detail)
	}
	fmt.Fprintf(stdout, "%d of %d gates passed\n", eval.Passed(results), len(results))
	if eval.Passed(results) != len(results) {
		return 1
	}
	return 0
}

func summarize(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("summarize", flag.ContinueOnError)
	fs.SetOutput(stderr)
	in := fs.String("in", "", "diff file to summarize, or - for stdin")
	ownersPath := fs.String("owners", "", "CODEOWNERS file for reviewer routing")
	metaPath := fs.String("meta", "", "pull request metadata JSON file")
	format := fs.String("format", "markdown", "markdown, html, or json")
	out := fs.String("out", "", "directory to write report.md, report.html, and report.json")
	strict := fs.Bool("strict", false, "exit 3 when risk grade is high or critical")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *in == "" {
		fmt.Fprintln(stderr, "summarize needs --in")
		return 2
	}
	var diffBytes []byte
	var err error
	if *in == "-" {
		diffBytes, err = io.ReadAll(os.Stdin)
	} else {
		diffBytes, err = os.ReadFile(*in)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	var meta brief.Metadata
	if *metaPath != "" {
		data, err := os.ReadFile(*metaPath)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		meta, err = brief.ParseMetadata(data)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}
	ownersText := ""
	if *ownersPath != "" {
		data, err := os.ReadFile(*ownersPath)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		ownersText = string(data)
	}
	b, err := build(string(diffBytes), meta, ownersText)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if *out != "" {
		if err := writeReports(*out, b); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		fmt.Fprintf(stdout, "wrote reports to %s\n%s\n", *out, b.Headline)
	} else {
		switch *format {
		case "markdown":
			fmt.Fprint(stdout, report.Markdown(b))
		case "html":
			fmt.Fprint(stdout, report.HTML(b))
		case "json":
			data, err := report.JSON(b)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 2
			}
			fmt.Fprintln(stdout, string(data))
		default:
			fmt.Fprintf(stderr, "unknown format %q\n", *format)
			return 2
		}
	}
	if *strict && (b.Grade == "high" || b.Grade == "critical") {
		return 3
	}
	return 0
}

func writeReports(dir string, b brief.Brief) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	jsonData, err := report.JSON(b)
	if err != nil {
		return err
	}
	files := map[string][]byte{
		"report.md":   []byte(report.Markdown(b)),
		"report.html": []byte(report.HTML(b)),
		"report.json": append(jsonData, '\n'),
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
