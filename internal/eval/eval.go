// Package eval runs labeled gates over the sample diffs and small
// constructed cases. Every gate checks an exact expected value: file
// counts, signal kinds, reviewer routes, changelog groups, and refusal
// of malformed input.
package eval

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/mekala27-45/patchbrief/internal/brief"
	"github.com/mekala27-45/patchbrief/internal/classify"
	"github.com/mekala27-45/patchbrief/internal/diff"
	"github.com/mekala27-45/patchbrief/internal/owners"
	"github.com/mekala27-45/patchbrief/internal/sample"
)

// Result is one gate outcome.
type Result struct {
	Name   string
	Pass   bool
	Detail string
}

func signalKinds(signals []classify.Signal) []string {
	seen := map[string]bool{}
	var kinds []string
	for _, s := range signals {
		if !seen[s.Kind] {
			seen[s.Kind] = true
			kinds = append(kinds, s.Kind)
		}
	}
	sort.Strings(kinds)
	return kinds
}

// Run executes every gate and returns results in order.
func Run() []Result {
	var results []Result
	check := func(name string, pass bool, detail string) {
		results = append(results, Result{Name: name, Pass: pass, Detail: detail})
	}

	rules, err := owners.Parse(sample.Owners)
	check("owners parse", err == nil && len(rules) == 6, fmt.Sprintf("rules=%d err=%v", len(rules), err))

	// Risky sample: exact shape, signals, routing, changelog.
	risky, err := diff.Parse(sample.Risky)
	if err != nil {
		check("risky parse", false, err.Error())
		return results
	}
	check("risky shape", len(risky.Files) == 5 && risky.Additions == 12 && risky.Deletions == 6,
		fmt.Sprintf("files=%d +%d -%d", len(risky.Files), risky.Additions, risky.Deletions))
	rb := brief.Build(risky, sample.RiskyMeta, rules)
	wantKinds := []string{"api-breaking", "broad-permission", "ci-change", "dependency",
		"destructive-sql", "hardcoded-secret", "migration", "missing-tests",
		"route-removed", "schema-change", "security-area", "weak-crypto"}
	check("risky signals exact", reflect.DeepEqual(signalKinds(rb.Signals), wantKinds),
		fmt.Sprintf("got %v", signalKinds(rb.Signals)))
	check("risky grade critical", rb.Grade == "critical" && rb.RiskScore >= 60,
		fmt.Sprintf("score=%d grade=%s", rb.RiskScore, rb.Grade))
	check("risky missing tests", len(rb.MissingTest) == 2 && len(rb.TestFiles) == 0,
		fmt.Sprintf("missing=%v tests=%v", rb.MissingTest, rb.TestFiles))
	routeOf := map[string][]string{}
	for _, r := range rb.Routes {
		routeOf[r.File] = r.Owners
	}
	check("risky routing",
		reflect.DeepEqual(routeOf["db/migrations/0042_drop_legacy.sql"], []string{"@data-team"}) &&
			reflect.DeepEqual(routeOf["internal/auth/session.go"], []string{"@security-team"}) &&
			reflect.DeepEqual(routeOf["api/routes.go"], []string{"@api-team"}) &&
			reflect.DeepEqual(routeOf[".github/workflows/ci.yml"], []string{"@platform-team"}) &&
			reflect.DeepEqual(routeOf["go.mod"], []string{"@ajay"}),
		fmt.Sprintf("routes=%v", routeOf))
	check("risky changelog",
		len(rb.Changelog.Breaking) == 1 && len(rb.Changelog.Added) == 1 &&
			len(rb.Changelog.Fixed) == 1 && len(rb.Changelog.Changed) == 1,
		fmt.Sprintf("changelog=%+v", rb.Changelog))
	check("secret value withheld", !strings.Contains(fmt.Sprintf("%+v", rb.Signals), "demo-placeholder"),
		"signal details must not carry the matched value")

	// Clean sample: low risk, test evidence present.
	clean, err := diff.Parse(sample.Clean)
	if err != nil {
		check("clean parse", false, err.Error())
		return results
	}
	cb := brief.Build(clean, sample.CleanMeta, rules)
	check("clean shape", len(clean.Files) == 2 && clean.Additions == 17 && clean.Deletions == 0,
		fmt.Sprintf("files=%d +%d -%d", len(clean.Files), clean.Additions, clean.Deletions))
	check("clean low risk", cb.Grade == "low" && len(cb.Signals) == 0,
		fmt.Sprintf("score=%d signals=%v", cb.RiskScore, signalKinds(cb.Signals)))
	check("clean test evidence", len(cb.TestFiles) == 1 && reflect.DeepEqual(cb.AddedTests, []string{"TestTotal"}) &&
		len(cb.MissingTest) == 0,
		fmt.Sprintf("tests=%v added=%v missing=%v", cb.TestFiles, cb.AddedTests, cb.MissingTest))

	// Rename sample: rename, binary, and config in one diff.
	ren, err := diff.Parse(sample.Rename)
	if err != nil {
		check("rename parse", false, err.Error())
		return results
	}
	nb := brief.Build(ren, brief.Metadata{}, rules)
	statuses := map[string]diff.Status{}
	for _, f := range ren.Files {
		statuses[f.Path()] = f.Status
	}
	check("rename shape", len(ren.Files) == 3 && ren.Additions == 2 && ren.Deletions == 2 &&
		statuses["docs/handbook.md"] == diff.Renamed && ren.Files[1].Binary &&
		ren.Files[0].Similarity == 92,
		fmt.Sprintf("files=%d statuses=%v", len(ren.Files), statuses))
	check("rename signals", reflect.DeepEqual(signalKinds(nb.Signals), []string{"binary", "config"}),
		fmt.Sprintf("got %v", signalKinds(nb.Signals)))
	check("rename changelog fallback", len(nb.Changelog.Changed) == 1 &&
		strings.Contains(nb.Changelog.Changed[0], "rename docs/guide.md to docs/handbook.md"),
		fmt.Sprintf("changelog=%+v", nb.Changelog))

	// Plain unified diff without git headers, plus a deleted file.
	plain := "--- a/notes.txt\n+++ b/notes.txt\n@@ -1,2 +1,2 @@\n hello\n-old line\n+new line\n" +
		"diff --git a/old.txt b/old.txt\ndeleted file mode 100644\nindex 1111111..0000000\n" +
		"--- a/old.txt\n+++ /dev/null\n@@ -1 +0,0 @@\n-gone\n"
	pd, err := diff.Parse(plain)
	check("plain and deleted parse", err == nil && len(pd.Files) == 2 &&
		pd.Files[1].Status == diff.Deleted && pd.Additions == 1 && pd.Deletions == 2,
		fmt.Sprintf("err=%v", err))

	// Mode change only section.
	mode := "diff --git a/run.sh b/run.sh\nold mode 100644\nnew mode 100755\n"
	md, err := diff.Parse(mode)
	mb := brief.Build(md, brief.Metadata{}, nil)
	check("mode change signal", err == nil && reflect.DeepEqual(signalKinds(mb.Signals), []string{"mode-change"}),
		fmt.Sprintf("err=%v signals=%v", err, signalKinds(mb.Signals)))

	// CODEOWNERS matching rules.
	check("owners glob rules",
		owners.Match("*.md", "docs/guide.md") &&
			owners.Match("/docs/", "docs/guide.md") &&
			!owners.Match("/docs/", "src/docs/guide.md") &&
			owners.Match("docs/**", "docs/a/b.md") &&
			owners.Match("src/*.go", "src/main.go") &&
			!owners.Match("src/*.go", "src/sub/main.go") &&
			owners.Match("Makefile", "tools/Makefile"),
		"pattern semantics")

	// Invalid inputs refuse with problems listed.
	invalid := []struct{ name, input string }{
		{"empty", ""},
		{"no sections", "just some text\n"},
		{"truncated hunk", "diff --git a/x.go b/x.go\n--- a/x.go\n+++ b/x.go\n@@ -1,3 +1,3 @@\n one\n"},
		{"bad hunk header", "diff --git a/x.go b/x.go\n--- a/x.go\n+++ b/x.go\n@@ nonsense @@\n one\n"},
		{"missing plus header", "diff --git a/x.go b/x.go\n--- a/x.go\n@@ -1 +1 @@\n one\n"},
		{"stray line in hunk", "diff --git a/x.go b/x.go\n--- a/x.go\n+++ b/x.go\n@@ -1,2 +1,2 @@\n one\n?bogus\n"},
		{"count overflow", "diff --git a/x.go b/x.go\n--- a/x.go\n+++ b/x.go\n@@ -1 +1 @@\n one\n+extra\n"},
	}
	for _, tc := range invalid {
		_, err := diff.Parse(tc.input)
		check("refuse "+tc.name, err != nil, fmt.Sprintf("err=%v", err))
	}
	if _, err := owners.Parse("*.md\n!docs/ @team\n"); err == nil {
		check("refuse bad owners", false, "expected error")
	} else {
		check("refuse bad owners", true, err.Error())
	}
	if _, err := brief.ParseMetadata([]byte(`{"title":"x","bogus":1}`)); err == nil {
		check("refuse bad metadata", false, "expected error")
	} else {
		check("refuse bad metadata", true, err.Error())
	}

	return results
}

// Passed counts passing gates.
func Passed(results []Result) int {
	n := 0
	for _, r := range results {
		if r.Pass {
			n++
		}
	}
	return n
}
