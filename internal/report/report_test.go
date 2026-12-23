package report

import (
	"strings"
	"testing"

	"github.com/mekala27-45/patchbrief/internal/brief"
	"github.com/mekala27-45/patchbrief/internal/diff"
	"github.com/mekala27-45/patchbrief/internal/owners"
	"github.com/mekala27-45/patchbrief/internal/sample"
)

func sampleBrief(t *testing.T) brief.Brief {
	t.Helper()
	d, err := diff.Parse(sample.Risky)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := owners.Parse(sample.Owners)
	if err != nil {
		t.Fatal(err)
	}
	return brief.Build(d, sample.RiskyMeta, rules)
}

func TestMarkdownSections(t *testing.T) {
	md := Markdown(sampleBrief(t))
	for _, want := range []string{"# Drop legacy sessions", "## Files", "## Risk signals",
		"## Test evidence", "## Reviewers", "## Changelog", "@security-team", "### Breaking"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q", want)
		}
	}
	if strings.Contains(md, "demo-placeholder") {
		t.Fatal("markdown leaked the placeholder secret value")
	}
}

func TestHTMLEscapesAndHasNoScripts(t *testing.T) {
	b := sampleBrief(t)
	b.Title = "<script>alert(1)</script>"
	page := HTML(b)
	if strings.Contains(page, "<script>alert") {
		t.Fatal("title not escaped")
	}
	if !strings.Contains(page, "&lt;script&gt;") {
		t.Fatal("escaped title missing")
	}
}

func TestJSONRoundTripShape(t *testing.T) {
	data, err := JSON(sampleBrief(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"risk_score"`, `"grade": "critical"`, `"reviewers"`, `"changelog"`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("json missing %s", want)
		}
	}
}
