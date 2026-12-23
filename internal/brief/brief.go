// Package brief assembles the reviewer facing summary of a diff:
// a plain language headline, area breakdown, risk signals, reviewer
// routing, test evidence, and a changelog grouped from commit subjects
// when metadata is supplied.
package brief

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/mekala27-45/patchbrief/internal/classify"
	"github.com/mekala27-45/patchbrief/internal/diff"
	"github.com/mekala27-45/patchbrief/internal/owners"
)

// Metadata is the optional pull request context supplied beside a diff.
type Metadata struct {
	Title   string   `json:"title"`
	Author  string   `json:"author"`
	Labels  []string `json:"labels"`
	Commits []string `json:"commits"`
}

// ParseMetadata reads metadata JSON strictly; unknown fields refuse.
func ParseMetadata(data []byte) (Metadata, error) {
	var m Metadata
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return m, fmt.Errorf("invalid metadata: %w", err)
	}
	return m, nil
}

// Changelog groups entries by kind in release note order.
type Changelog struct {
	Breaking []string `json:"breaking,omitempty"`
	Added    []string `json:"added,omitempty"`
	Fixed    []string `json:"fixed,omitempty"`
	Changed  []string `json:"changed,omitempty"`
	Security []string `json:"security,omitempty"`
	Other    []string `json:"other,omitempty"`
}

// Brief is the complete summary of one diff.
type Brief struct {
	Title       string                `json:"title"`
	Author      string                `json:"author,omitempty"`
	Labels      []string              `json:"labels,omitempty"`
	Headline    string                `json:"headline"`
	Verdict     string                `json:"verdict"`
	Files       int                   `json:"files"`
	Additions   int                   `json:"additions"`
	Deletions   int                   `json:"deletions"`
	RiskScore   int                   `json:"risk_score"`
	Grade       string                `json:"grade"`
	Areas       map[classify.Area]int `json:"areas"`
	FileReports []classify.FileReport `json:"file_reports"`
	Signals     []classify.Signal     `json:"signals"`
	Routes      []owners.Route        `json:"routes,omitempty"`
	Reviewers   []owners.Reviewer     `json:"reviewers,omitempty"`
	Unowned     []string              `json:"unowned,omitempty"`
	TestFiles   []string              `json:"test_files,omitempty"`
	AddedTests  []string              `json:"added_tests,omitempty"`
	MissingTest []string              `json:"missing_tests,omitempty"`
	Changelog   Changelog             `json:"changelog"`
}

// Build summarizes a parsed diff. Rules may be nil when no CODEOWNERS
// content was supplied; routing fields then stay empty.
func Build(d *diff.Diff, meta Metadata, rules []owners.Rule) Brief {
	result := classify.Analyze(d)
	b := Brief{
		Title: meta.Title, Author: meta.Author, Labels: meta.Labels,
		Files: len(d.Files), Additions: d.Additions, Deletions: d.Deletions,
		RiskScore: result.RiskScore, Grade: result.Grade,
		Areas: result.AreaCounts, FileReports: result.Files,
		Signals: result.Signals, TestFiles: result.TestFiles,
		AddedTests: result.AddedTests, MissingTest: result.MissingTest,
		Changelog: changelogFrom(meta.Commits, d, result),
	}
	if b.Title == "" {
		b.Title = inferTitle(d, result)
	}
	b.Headline = headline(d, result)
	b.Verdict = verdict(result)
	if rules != nil {
		paths := make([]string, 0, len(d.Files))
		for _, f := range d.Files {
			paths = append(paths, f.Path())
		}
		b.Routes = owners.RouteFiles(rules, paths)
		b.Reviewers = owners.Reviewers(b.Routes)
		b.Unowned = owners.Unowned(b.Routes)
	}
	return b
}

func verdict(r classify.Result) string {
	switch r.Grade {
	case "critical":
		return "block until the critical signals are addressed"
	case "high":
		return "review carefully before approving"
	case "medium":
		return "review the flagged areas, then approve"
	default:
		return "low risk; a normal review pass is enough"
	}
}

func headline(d *diff.Diff, r classify.Result) string {
	areas := topAreas(r.AreaCounts, 3)
	parts := []string{fmt.Sprintf("%d file(s) changed, +%d/-%d lines",
		len(d.Files), d.Additions, d.Deletions)}
	if len(areas) > 0 {
		parts = append(parts, "mainly "+joinAreas(areas))
	}
	parts = append(parts, fmt.Sprintf("risk %d of 100 (%s)", r.RiskScore, r.Grade))
	if len(r.Signals) > 0 {
		top := r.Signals[0]
		parts = append(parts, fmt.Sprintf("top signal: %s in %s", top.Kind, top.File))
	}
	if len(r.TestFiles) > 0 {
		parts = append(parts, fmt.Sprintf("%d test file(s) included", len(r.TestFiles)))
	} else if len(r.MissingTest) > 0 {
		parts = append(parts, "no test evidence included")
	}
	return strings.Join(parts, "; ") + "."
}

func topAreas(counts map[classify.Area]int, n int) []classify.Area {
	type kv struct {
		area  classify.Area
		count int
	}
	var list []kv
	for a, c := range counts {
		list = append(list, kv{a, c})
	}
	priority := map[classify.Area]int{
		classify.Security: 0, classify.Migration: 1, classify.API: 2,
		classify.Config: 3, classify.CI: 4, classify.Deps: 5,
		classify.Source: 6, classify.Tests: 7, classify.Data: 8,
		classify.Docs: 9, classify.Generated: 10,
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].count != list[j].count {
			return list[i].count > list[j].count
		}
		return priority[list[i].area] < priority[list[j].area]
	})
	var out []classify.Area
	for i, e := range list {
		if i >= n {
			break
		}
		out = append(out, e.area)
	}
	return out
}

func joinAreas(areas []classify.Area) string {
	names := make([]string, len(areas))
	for i, a := range areas {
		names[i] = string(a)
	}
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func inferTitle(d *diff.Diff, r classify.Result) string {
	areas := topAreas(r.AreaCounts, 1)
	area := "source"
	if len(areas) > 0 {
		area = string(areas[0])
	}
	added, deleted, renamed := 0, 0, 0
	for _, f := range d.Files {
		switch f.Status {
		case diff.Added:
			added++
		case diff.Deleted:
			deleted++
		case diff.Renamed, diff.Copied:
			renamed++
		}
	}
	verb := "Update"
	switch {
	case added == len(d.Files):
		verb = "Add"
	case deleted == len(d.Files):
		verb = "Remove"
	case renamed == len(d.Files):
		verb = "Rename"
	}
	if len(d.Files) == 1 {
		return fmt.Sprintf("%s %s", verb, d.Files[0].Path())
	}
	return fmt.Sprintf("%s %s across %d files", verb, area, len(d.Files))
}

var conventional = regexp.MustCompile(`^(\w+)(\([^)]*\))?(!)?:\s*(.+)$`)

// changelogFrom groups conventional commit subjects. Without commits it
// falls back to one line per notable file change so the section is
// never empty.
func changelogFrom(commits []string, d *diff.Diff, r classify.Result) Changelog {
	var c Changelog
	for _, subject := range commits {
		subject = strings.TrimSpace(subject)
		if subject == "" {
			continue
		}
		m := conventional.FindStringSubmatch(subject)
		if m == nil {
			c.Other = append(c.Other, subject)
			continue
		}
		kind, bang, text := strings.ToLower(m[1]), m[3] == "!", m[4]
		if bang || strings.Contains(strings.ToLower(text), "breaking") {
			c.Breaking = append(c.Breaking, text)
		}
		switch kind {
		case "feat":
			c.Added = append(c.Added, text)
		case "fix":
			c.Fixed = append(c.Fixed, text)
		case "security":
			c.Security = append(c.Security, text)
		case "docs", "chore", "ci", "build", "style", "test", "refactor", "perf", "revert":
			c.Changed = append(c.Changed, text)
		default:
			c.Other = append(c.Other, subject)
		}
	}
	if len(commits) == 0 {
		for _, f := range d.Files {
			switch f.Status {
			case diff.Added:
				c.Added = append(c.Added, "add "+f.Path())
			case diff.Deleted:
				c.Changed = append(c.Changed, "remove "+f.OldPath)
			case diff.Renamed:
				c.Changed = append(c.Changed, fmt.Sprintf("rename %s to %s", f.OldPath, f.NewPath))
			}
		}
		for _, s := range r.Signals {
			if s.Kind == "api-breaking" || s.Kind == "route-removed" {
				c.Breaking = append(c.Breaking, s.Detail+" ("+s.File+")")
			}
		}
		if len(c.Added)+len(c.Changed)+len(c.Breaking) == 0 {
			c.Changed = append(c.Changed, fmt.Sprintf("update %d file(s)", len(d.Files)))
		}
	}
	return c
}
