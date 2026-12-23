package classify

import (
	"testing"

	"github.com/mekala27-45/patchbrief/internal/diff"
)

func TestAreasFor(t *testing.T) {
	cases := map[string]Area{
		"db/migrations/0001.sql":           Migration,
		"internal/auth/session.go":         Security,
		".github/workflows/ci.yml":         CI,
		"go.mod":                           Deps,
		"api/routes.go":                    API,
		"internal/billing/invoice_test.go": Tests,
		"README.md":                        Docs,
		"config/app.yaml":                  Config,
		"internal/billing/invoice.go":      Source,
	}
	for path, want := range cases {
		found := false
		for _, a := range AreasFor(path) {
			if a == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("AreasFor(%q) = %v, want %s included", path, AreasFor(path), want)
		}
	}
}

func TestMovedDeclarationIsNotBreaking(t *testing.T) {
	input := "diff --git a/x.go b/x.go\n--- a/x.go\n+++ b/x.go\n@@ -1,2 +1,2 @@\n" +
		"-func Total() int { return 1 }\n context\n+func Total() int { return 1 }\n"
	d, err := diff.Parse(input)
	if err != nil {
		t.Fatal(err)
	}
	r := Analyze(d)
	for _, s := range r.Signals {
		if s.Kind == "api-breaking" {
			t.Fatalf("moved declaration flagged: %+v", r.Signals)
		}
	}
}

func TestMissingTestMapping(t *testing.T) {
	input := "diff --git a/internal/billing/invoice.go b/internal/billing/invoice.go\n" +
		"--- a/internal/billing/invoice.go\n+++ b/internal/billing/invoice.go\n@@ -1 +1,2 @@\n package billing\n+// change\n" +
		"diff --git a/web/app.ts b/web/app.ts\n--- a/web/app.ts\n+++ b/web/app.ts\n@@ -1 +1,2 @@\n const x = 1;\n+const y = 2;\n" +
		"diff --git a/web/app.test.ts b/web/app.test.ts\n--- a/web/app.test.ts\n+++ b/web/app.test.ts\n@@ -1 +1,2 @@\n test();\n+more();\n"
	d, err := diff.Parse(input)
	if err != nil {
		t.Fatal(err)
	}
	r := Analyze(d)
	if len(r.MissingTest) != 1 || r.MissingTest[0] != "internal/billing/invoice.go" {
		t.Fatalf("missing %v", r.MissingTest)
	}
}

func TestScoreDiminishingReturns(t *testing.T) {
	one := scoreSignals([]Signal{{Kind: "debug-print", Severity: Low}})
	three := scoreSignals([]Signal{
		{Kind: "debug-print", Severity: Low},
		{Kind: "debug-print", Severity: Low},
		{Kind: "debug-print", Severity: Low},
	})
	if one != 4 || three != 7 {
		t.Fatalf("scores one=%d three=%d", one, three)
	}
}
