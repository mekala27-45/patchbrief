package owners

import "testing"

func TestLastMatchWins(t *testing.T) {
	rules, err := Parse("* @everyone\n*.md @docs\n/docs/ @docs-team\n")
	if err != nil {
		t.Fatal(err)
	}
	routes := RouteFiles(rules, []string{"docs/guide.md", "README.md", "main.go"})
	want := map[string]string{
		"docs/guide.md": "@docs-team",
		"README.md":     "@docs",
		"main.go":       "@everyone",
	}
	for _, r := range routes {
		if len(r.Owners) != 1 || r.Owners[0] != want[r.File] {
			t.Fatalf("route %+v", r)
		}
	}
}

func TestMatchSemantics(t *testing.T) {
	cases := []struct {
		pattern, file string
		want          bool
	}{
		{"*.go", "internal/auth/session.go", true},
		{"/internal/auth/", "internal/auth/session.go", true},
		{"/internal/auth/", "other/internal/auth/session.go", false},
		{"docs/**", "docs/a/b/c.md", true},
		{"src/*.go", "src/main.go", true},
		{"src/*.go", "src/sub/main.go", false},
		{"Makefile", "tools/Makefile", true},
		{"apps/web", "apps/web/src/main.ts", true},
		{"*.md", "main.go", false},
	}
	for _, tc := range cases {
		if got := Match(tc.pattern, tc.file); got != tc.want {
			t.Fatalf("Match(%q, %q) = %v, want %v", tc.pattern, tc.file, got, tc.want)
		}
	}
}

func TestParseRefusalsAndUnowned(t *testing.T) {
	if _, err := Parse("*.md\n"); err == nil {
		t.Fatal("expected refusal for ownerless pattern")
	}
	rules, err := Parse("*.go @go-team\n")
	if err != nil {
		t.Fatal(err)
	}
	routes := RouteFiles(rules, []string{"main.go", "README.md"})
	if got := Unowned(routes); len(got) != 1 || got[0] != "README.md" {
		t.Fatalf("unowned %v", got)
	}
	reviewers := Reviewers(routes)
	if len(reviewers) != 1 || reviewers[0].Owner != "@go-team" {
		t.Fatalf("reviewers %+v", reviewers)
	}
}
