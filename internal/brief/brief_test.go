package brief

import (
	"strings"
	"testing"

	"github.com/mekala27-45/patchbrief/internal/diff"
)

func TestChangelogGrouping(t *testing.T) {
	d, err := diff.Parse("diff --git a/x.txt b/x.txt\n--- a/x.txt\n+++ b/x.txt\n@@ -1 +1 @@\n-a\n+b\n")
	if err != nil {
		t.Fatal(err)
	}
	b := Build(d, Metadata{Commits: []string{
		"feat(api)!: replace v1 routes",
		"fix: handle empty token",
		"security: rotate keys",
		"random subject line",
	}}, nil)
	if len(b.Changelog.Breaking) != 1 || len(b.Changelog.Added) != 1 ||
		len(b.Changelog.Fixed) != 1 || len(b.Changelog.Security) != 1 ||
		len(b.Changelog.Other) != 1 {
		t.Fatalf("changelog %+v", b.Changelog)
	}
}

func TestHeadlineAndInferredTitle(t *testing.T) {
	d, err := diff.Parse("diff --git a/docs/guide.md b/docs/guide.md\n--- a/docs/guide.md\n+++ b/docs/guide.md\n@@ -1 +1 @@\n-old\n+new\n")
	if err != nil {
		t.Fatal(err)
	}
	b := Build(d, Metadata{}, nil)
	if b.Title != "Update docs/guide.md" {
		t.Fatalf("title %q", b.Title)
	}
	if !strings.Contains(b.Headline, "1 file(s) changed") || !strings.Contains(b.Headline, "risk") {
		t.Fatalf("headline %q", b.Headline)
	}
}

func TestMetadataStrict(t *testing.T) {
	if _, err := ParseMetadata([]byte(`{"title":"x","extra":true}`)); err == nil {
		t.Fatal("expected refusal")
	}
	m, err := ParseMetadata([]byte(`{"title":"x","commits":["feat: y"]}`))
	if err != nil || m.Title != "x" || len(m.Commits) != 1 {
		t.Fatalf("meta %+v err %v", m, err)
	}
}
