package diff

import (
	"strings"
	"testing"
)

func TestParseGitFileWithHunkLineNumbers(t *testing.T) {
	input := "diff --git a/x.go b/x.go\nindex 1111111..2222222 100644\n--- a/x.go\n+++ b/x.go\n" +
		"@@ -10,2 +10,3 @@ func main() {\n context\n-old\n+new\n+extra\n"
	d, err := Parse(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Files) != 1 || d.Additions != 2 || d.Deletions != 1 {
		t.Fatalf("shape: %+v", d)
	}
	h := d.Files[0].Hunks[0]
	if h.Section != "func main() {" {
		t.Fatalf("section %q", h.Section)
	}
	want := []Line{
		{Kind: Context, Text: "context", OldNo: 10, NewNo: 10},
		{Kind: Delete, Text: "old", OldNo: 11},
		{Kind: Add, Text: "new", NewNo: 11},
		{Kind: Add, Text: "extra", NewNo: 12},
	}
	if len(h.Lines) != len(want) {
		t.Fatalf("lines %v", h.Lines)
	}
	for i, w := range want {
		if h.Lines[i] != w {
			t.Fatalf("line %d got %+v want %+v", i, h.Lines[i], w)
		}
	}
}

func TestParseAddedDeletedRenamedBinary(t *testing.T) {
	input := "diff --git a/new.txt b/new.txt\nnew file mode 100644\n--- /dev/null\n+++ b/new.txt\n@@ -0,0 +1 @@\n+hello\n" +
		"diff --git a/a.md b/b.md\nsimilarity index 100%\nrename from a.md\nrename to b.md\n" +
		"diff --git a/logo.png b/logo.png\nindex 1111111..2222222 100644\nBinary files a/logo.png and b/logo.png differ\n"
	d, err := Parse(input)
	if err != nil {
		t.Fatal(err)
	}
	if d.Files[0].Status != Added || d.Files[1].Status != Renamed || !d.Files[2].Binary {
		t.Fatalf("statuses: %+v", d.Files)
	}
	if d.Files[1].Similarity != 100 || d.Files[1].OldPath != "a.md" || d.Files[1].NewPath != "b.md" {
		t.Fatalf("rename: %+v", d.Files[1])
	}
}

func TestParseQuotedPathAndNoNewlineMarker(t *testing.T) {
	input := "diff --git \"a/my file.txt\" \"b/my file.txt\"\n--- \"a/my file.txt\"\n+++ \"b/my file.txt\"\n" +
		"@@ -1 +1 @@\n-old\n\\ No newline at end of file\n+new\n\\ No newline at end of file\n"
	d, err := Parse(input)
	if err != nil {
		t.Fatal(err)
	}
	if d.Files[0].Path() != "my file.txt" {
		t.Fatalf("path %q", d.Files[0].Path())
	}
}

func TestParseRefusalsListProblems(t *testing.T) {
	cases := map[string]string{
		"empty":           "",
		"truncated":       "diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -1,2 +1,2 @@\n one\n",
		"bad header":      "diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ nope @@\n one\n",
		"no hunks":        "diff --git a/x b/x\n--- a/x\n+++ b/x\n",
		"stray top level": "hello world\n",
	}
	for name, input := range cases {
		if _, err := Parse(input); err == nil {
			t.Fatalf("%s: expected refusal", name)
		} else if !strings.Contains(err.Error(), "invalid diff") {
			t.Fatalf("%s: error %v", name, err)
		}
	}
}

func TestParseBinaryPatchBlocks(t *testing.T) {
	input := "diff --git a/logo.png b/logo.png\nindex 1111111..2222222 100644\nGIT binary patch\n" +
		"literal 3\nKcmZQzU|?vn\n\nliteral 0\nHcmV?d00001\n\ndiff --git a/x.txt b/x.txt\n--- a/x.txt\n+++ b/x.txt\n@@ -1 +1 @@\n-a\n+b\n"
	d, err := Parse(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Files) != 2 || !d.Files[0].Binary {
		t.Fatalf("files %+v", d.Files)
	}
}
