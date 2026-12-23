// Package owners parses CODEOWNERS style files and routes changed
// files to reviewers. Pattern rules follow the usual convention: the
// last matching pattern wins, a pattern without a slash matches the
// file name at any depth, a trailing slash matches a directory tree,
// and ** crosses directory boundaries.
package owners

import (
	"fmt"
	"path"
	"sort"
	"strings"
)

// Rule is one CODEOWNERS line.
type Rule struct {
	Pattern string   `json:"pattern"`
	Owners  []string `json:"owners"`
	Line    int      `json:"line"`
}

// Route is the reviewer assignment for one changed file.
type Route struct {
	File    string   `json:"file"`
	Owners  []string `json:"owners"`
	Pattern string   `json:"pattern,omitempty"`
}

// Reviewer aggregates the files one owner is asked to review.
type Reviewer struct {
	Owner string   `json:"owner"`
	Files []string `json:"files"`
}

// Parse reads CODEOWNERS content. Invalid lines are refused together.
func Parse(content string) ([]Rule, error) {
	var rules []Rule
	var problems []string
	for i, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			problems = append(problems, fmt.Sprintf("line %d: pattern %q has no owners", i+1, fields[0]))
			continue
		}
		pattern := fields[0]
		if strings.HasPrefix(pattern, "!") {
			problems = append(problems, fmt.Sprintf("line %d: negation patterns are not supported in CODEOWNERS", i+1))
			continue
		}
		owners := fields[1:]
		for _, o := range owners {
			if !strings.HasPrefix(o, "@") && !strings.Contains(o, "@") {
				problems = append(problems, fmt.Sprintf("line %d: owner %q is not a handle or email", i+1, o))
			}
		}
		rules = append(rules, Rule{Pattern: pattern, Owners: owners, Line: i + 1})
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("invalid CODEOWNERS: %s", strings.Join(problems, "; "))
	}
	return rules, nil
}

// Match reports whether a CODEOWNERS pattern matches a repo relative path.
func Match(pattern, file string) bool {
	file = strings.TrimPrefix(file, "/")
	pat := pattern
	dirOnly := strings.HasSuffix(pat, "/")
	pat = strings.TrimSuffix(pat, "/")
	anchored := strings.HasPrefix(pat, "/") || strings.Contains(strings.TrimPrefix(pat, "/"), "/")
	pat = strings.TrimPrefix(pat, "/")
	if pat == "" {
		return false
	}
	if dirOnly {
		// Directory pattern: matches everything under a matching directory.
		parts := strings.Split(file, "/")
		for i := 1; i < len(parts); i++ {
			dir := strings.Join(parts[:i], "/")
			if matchPath(pat, dir, anchored) {
				return true
			}
		}
		return false
	}
	if matchPath(pat, file, anchored) {
		return true
	}
	// A pattern naming a directory without a trailing slash also owns
	// everything beneath it, matching gitignore behavior.
	parts := strings.Split(file, "/")
	for i := 1; i < len(parts); i++ {
		dir := strings.Join(parts[:i], "/")
		if matchPath(pat, dir, anchored) {
			return true
		}
	}
	return false
}

func matchPath(pat, file string, anchored bool) bool {
	if anchored {
		return globMatch(pat, file)
	}
	return globMatch(pat, path.Base(file))
}

// globMatch matches **, *, and ? against a slash separated path.
func globMatch(pattern, name string) bool {
	return matchParts(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func matchParts(pat, name []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			if len(pat) == 1 {
				return true
			}
			for i := 0; i <= len(name); i++ {
				if matchParts(pat[1:], name[i:]) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 {
			return false
		}
		ok, err := path.Match(pat[0], name[0])
		if err != nil || !ok {
			return false
		}
		pat = pat[1:]
		name = name[1:]
	}
	return len(name) == 0
}

// RouteFiles assigns owners to each file; the last matching rule wins.
// Files with no match come back with empty owners so gaps stay visible.
func RouteFiles(rules []Rule, files []string) []Route {
	routes := make([]Route, 0, len(files))
	for _, f := range files {
		route := Route{File: f}
		for _, rule := range rules {
			if Match(rule.Pattern, f) {
				route.Owners = rule.Owners
				route.Pattern = rule.Pattern
			}
		}
		routes = append(routes, route)
	}
	return routes
}

// Reviewers aggregates routes per owner, largest load first.
func Reviewers(routes []Route) []Reviewer {
	byOwner := map[string][]string{}
	for _, r := range routes {
		for _, o := range r.Owners {
			byOwner[o] = append(byOwner[o], r.File)
		}
	}
	reviewers := make([]Reviewer, 0, len(byOwner))
	for owner, files := range byOwner {
		sort.Strings(files)
		reviewers = append(reviewers, Reviewer{Owner: owner, Files: files})
	}
	sort.Slice(reviewers, func(i, j int) bool {
		if len(reviewers[i].Files) != len(reviewers[j].Files) {
			return len(reviewers[i].Files) > len(reviewers[j].Files)
		}
		return reviewers[i].Owner < reviewers[j].Owner
	})
	return reviewers
}

// Unowned lists files no rule covers.
func Unowned(routes []Route) []string {
	var out []string
	for _, r := range routes {
		if len(r.Owners) == 0 {
			out = append(out, r.File)
		}
	}
	sort.Strings(out)
	return out
}
