// Package report renders a brief as Markdown, escaped HTML with no
// scripts, and JSON, all from the same Brief value.
package report

import (
	"encoding/json"
	"fmt"
	"html"
	"sort"
	"strings"

	"github.com/mekala27-45/patchbrief/internal/brief"
	"github.com/mekala27-45/patchbrief/internal/classify"
)

// JSON renders the brief as indented JSON.
func JSON(b brief.Brief) ([]byte, error) {
	return json.MarshalIndent(b, "", "  ")
}

func areaLine(b brief.Brief) string {
	type kv struct {
		area  classify.Area
		count int
	}
	var list []kv
	for a, c := range b.Areas {
		list = append(list, kv{a, c})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].count != list[j].count {
			return list[i].count > list[j].count
		}
		return list[i].area < list[j].area
	})
	parts := make([]string, len(list))
	for i, e := range list {
		parts[i] = fmt.Sprintf("%s %d", e.area, e.count)
	}
	return strings.Join(parts, ", ")
}

func changelogSections(c brief.Changelog) []struct {
	Name  string
	Items []string
} {
	return []struct {
		Name  string
		Items []string
	}{
		{"Breaking", c.Breaking},
		{"Added", c.Added},
		{"Fixed", c.Fixed},
		{"Security", c.Security},
		{"Changed", c.Changed},
		{"Other", c.Other},
	}
}

// Markdown renders the brief for a pull request comment.
func Markdown(b brief.Brief) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "# %s\n\n", b.Title)
	if b.Author != "" {
		fmt.Fprintf(&sb, "Author: %s\n\n", b.Author)
	}
	fmt.Fprintf(&sb, "%s\n\n", b.Headline)
	fmt.Fprintf(&sb, "**Verdict:** %s. Risk %d of 100 (%s).\n\n", b.Verdict, b.RiskScore, b.Grade)
	fmt.Fprintf(&sb, "Areas: %s\n\n", areaLine(b))

	sb.WriteString("## Files\n\n| File | Status | Areas | + | - | Risk |\n| --- | --- | --- | ---: | ---: | ---: |\n")
	for _, f := range b.FileReports {
		name := f.Path
		if f.OldPath != "" {
			name = f.OldPath + " -> " + f.Path
		}
		if f.Binary {
			name += " (binary)"
		}
		areas := make([]string, len(f.Areas))
		for i, a := range f.Areas {
			areas[i] = string(a)
		}
		fmt.Fprintf(&sb, "| %s | %s | %s | %d | %d | %d |\n",
			name, f.Status, strings.Join(areas, ", "), f.Additions, f.Deletions, f.Risk)
	}

	if len(b.Signals) > 0 {
		sb.WriteString("\n## Risk signals\n\n")
		for _, s := range b.Signals {
			loc := s.File
			if s.Line > 0 {
				loc = fmt.Sprintf("%s:%d", s.File, s.Line)
			}
			fmt.Fprintf(&sb, "- **%s** %s (%s): %s\n", s.Severity, s.Kind, loc, s.Detail)
		}
	}

	sb.WriteString("\n## Test evidence\n\n")
	if len(b.TestFiles) > 0 {
		fmt.Fprintf(&sb, "Test files changed: %s\n\n", strings.Join(b.TestFiles, ", "))
	} else {
		sb.WriteString("No test files changed.\n\n")
	}
	if len(b.AddedTests) > 0 {
		fmt.Fprintf(&sb, "Tests added: %s\n\n", strings.Join(b.AddedTests, ", "))
	}
	if len(b.MissingTest) > 0 {
		fmt.Fprintf(&sb, "Source files without their own test file: %s\n\n", strings.Join(b.MissingTest, ", "))
	}

	if len(b.Reviewers) > 0 || len(b.Unowned) > 0 {
		sb.WriteString("## Reviewers\n\n")
		for _, r := range b.Reviewers {
			fmt.Fprintf(&sb, "- %s: %s\n", r.Owner, strings.Join(r.Files, ", "))
		}
		if len(b.Unowned) > 0 {
			fmt.Fprintf(&sb, "- No owner matched: %s\n", strings.Join(b.Unowned, ", "))
		}
		sb.WriteString("\n")
	}

	sb.WriteString("## Changelog\n\n")
	for _, section := range changelogSections(b.Changelog) {
		if len(section.Items) == 0 {
			continue
		}
		fmt.Fprintf(&sb, "### %s\n\n", section.Name)
		for _, item := range section.Items {
			fmt.Fprintf(&sb, "- %s\n", item)
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

// HTML renders the brief as a standalone page. Every interpolated value
// is escaped and the page carries no scripts.
func HTML(b brief.Brief) string {
	esc := html.EscapeString
	var sb strings.Builder
	sb.WriteString("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n")
	fmt.Fprintf(&sb, "<title>%s</title>\n", esc(b.Title))
	sb.WriteString("<style>body{font-family:system-ui,sans-serif;margin:2rem auto;max-width:56rem;padding:0 1rem;line-height:1.5}" +
		"table{border-collapse:collapse;width:100%}th,td{border:1px solid #ccc;padding:.35rem .5rem;text-align:left}" +
		".critical{color:#b00020}.high{color:#c75100}.medium{color:#8a6d00}.low{color:#2e7d32}</style>\n</head>\n<body>\n")
	fmt.Fprintf(&sb, "<h1>%s</h1>\n", esc(b.Title))
	fmt.Fprintf(&sb, "<p>%s</p>\n", esc(b.Headline))
	fmt.Fprintf(&sb, "<p><strong>Verdict:</strong> %s. Risk %d of 100 (%s).</p>\n",
		esc(b.Verdict), b.RiskScore, esc(b.Grade))
	fmt.Fprintf(&sb, "<p>Areas: %s</p>\n", esc(areaLine(b)))

	sb.WriteString("<h2>Files</h2>\n<table>\n<tr><th>File</th><th>Status</th><th>Areas</th><th>+</th><th>-</th><th>Risk</th></tr>\n")
	for _, f := range b.FileReports {
		name := f.Path
		if f.OldPath != "" {
			name = f.OldPath + " -> " + f.Path
		}
		if f.Binary {
			name += " (binary)"
		}
		areas := make([]string, len(f.Areas))
		for i, a := range f.Areas {
			areas[i] = string(a)
		}
		fmt.Fprintf(&sb, "<tr><td>%s</td><td>%s</td><td>%s</td><td>%d</td><td>%d</td><td>%d</td></tr>\n",
			esc(name), esc(string(f.Status)), esc(strings.Join(areas, ", ")),
			f.Additions, f.Deletions, f.Risk)
	}
	sb.WriteString("</table>\n")

	if len(b.Signals) > 0 {
		sb.WriteString("<h2>Risk signals</h2>\n<ul>\n")
		for _, s := range b.Signals {
			loc := s.File
			if s.Line > 0 {
				loc = fmt.Sprintf("%s:%d", s.File, s.Line)
			}
			fmt.Fprintf(&sb, "<li><strong class=\"%s\">%s</strong> %s (%s): %s</li>\n",
				esc(string(s.Severity)), esc(string(s.Severity)), esc(s.Kind), esc(loc), esc(s.Detail))
		}
		sb.WriteString("</ul>\n")
	}

	sb.WriteString("<h2>Test evidence</h2>\n")
	if len(b.TestFiles) > 0 {
		fmt.Fprintf(&sb, "<p>Test files changed: %s</p>\n", esc(strings.Join(b.TestFiles, ", ")))
	} else {
		sb.WriteString("<p>No test files changed.</p>\n")
	}
	if len(b.MissingTest) > 0 {
		fmt.Fprintf(&sb, "<p>Source files without their own test file: %s</p>\n",
			esc(strings.Join(b.MissingTest, ", ")))
	}

	if len(b.Reviewers) > 0 || len(b.Unowned) > 0 {
		sb.WriteString("<h2>Reviewers</h2>\n<ul>\n")
		for _, r := range b.Reviewers {
			fmt.Fprintf(&sb, "<li>%s: %s</li>\n", esc(r.Owner), esc(strings.Join(r.Files, ", ")))
		}
		if len(b.Unowned) > 0 {
			fmt.Fprintf(&sb, "<li>No owner matched: %s</li>\n", esc(strings.Join(b.Unowned, ", ")))
		}
		sb.WriteString("</ul>\n")
	}

	sb.WriteString("<h2>Changelog</h2>\n")
	for _, section := range changelogSections(b.Changelog) {
		if len(section.Items) == 0 {
			continue
		}
		fmt.Fprintf(&sb, "<h3>%s</h3>\n<ul>\n", esc(section.Name))
		for _, item := range section.Items {
			fmt.Fprintf(&sb, "<li>%s</li>\n", esc(item))
		}
		sb.WriteString("</ul>\n")
	}
	sb.WriteString("</body>\n</html>\n")
	return sb.String()
}
