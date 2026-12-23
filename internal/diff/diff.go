// Package diff parses unified diffs, including the git extended headers
// for renames, copies, mode changes, and binary files. Parsing is strict:
// a hunk whose line counts do not match its header, a truncated file
// section, or a stray line inside a hunk is refused with every problem
// listed, because a summary built on a half read diff misleads reviewers.
package diff

import (
	"fmt"
	"strconv"
	"strings"
)

// Status is the kind of change a file section describes.
type Status string

const (
	Added    Status = "added"
	Deleted  Status = "deleted"
	Modified Status = "modified"
	Renamed  Status = "renamed"
	Copied   Status = "copied"
)

// LineKind marks a hunk line as context, addition, or deletion.
type LineKind byte

const (
	Context LineKind = ' '
	Add     LineKind = '+'
	Delete  LineKind = '-'
)

// Line is one hunk line with its old and new file line numbers.
// A number is zero when the line does not exist on that side.
type Line struct {
	Kind  LineKind `json:"kind"`
	Text  string   `json:"text"`
	OldNo int      `json:"old_no,omitempty"`
	NewNo int      `json:"new_no,omitempty"`
}

// Hunk is one @@ section of a file change.
type Hunk struct {
	OldStart int    `json:"old_start"`
	OldLines int    `json:"old_lines"`
	NewStart int    `json:"new_start"`
	NewLines int    `json:"new_lines"`
	Section  string `json:"section,omitempty"`
	Lines    []Line `json:"lines"`
}

// File is one file section of a diff.
type File struct {
	OldPath    string `json:"old_path"`
	NewPath    string `json:"new_path"`
	Status     Status `json:"status"`
	Binary     bool   `json:"binary"`
	OldMode    string `json:"old_mode,omitempty"`
	NewMode    string `json:"new_mode,omitempty"`
	Similarity int    `json:"similarity,omitempty"` // percent, -1 when absent
	Hunks      []Hunk `json:"hunks,omitempty"`
	Additions  int    `json:"additions"`
	Deletions  int    `json:"deletions"`
}

// Path returns the path a reviewer should look at: the new path, or the
// old path for a deletion.
func (f File) Path() string {
	if f.Status == Deleted {
		return f.OldPath
	}
	return f.NewPath
}

// Diff is a parsed unified diff.
type Diff struct {
	Files     []File `json:"files"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
}

// ParseError lists every problem found in the input at once.
type ParseError struct {
	Problems []string
}

func (e *ParseError) Error() string {
	return "invalid diff: " + strings.Join(e.Problems, "; ")
}

// Parse reads a unified diff in git format or plain ---/+++ format.
func Parse(input string) (*Diff, error) {
	if strings.TrimSpace(input) == "" {
		return nil, &ParseError{Problems: []string{"input is empty"}}
	}
	lines := strings.Split(strings.ReplaceAll(input, "\r\n", "\n"), "\n")
	// A trailing newline produces a final empty element that is not a line.
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	p := &parser{lines: lines}
	return p.run()
}

type parser struct {
	lines    []string
	i        int
	problems []string
	files    []File
}

func (p *parser) problem(format string, args ...any) {
	p.problems = append(p.problems, fmt.Sprintf("line %d: %s", p.i+1, fmt.Sprintf(format, args...)))
}

func (p *parser) run() (*Diff, error) {
	for p.i < len(p.lines) {
		line := p.lines[p.i]
		switch {
		case strings.HasPrefix(line, "diff --git "):
			p.parseGitFile()
		case strings.HasPrefix(line, "--- "):
			p.parsePlainFile()
		case strings.TrimSpace(line) == "":
			p.i++
		case strings.HasPrefix(line, "index ") || strings.HasPrefix(line, "From ") ||
			strings.HasPrefix(line, "Subject:") || strings.HasPrefix(line, "diff --cc") ||
			strings.HasPrefix(line, "diff --combined"):
			if strings.HasPrefix(line, "diff --cc") || strings.HasPrefix(line, "diff --combined") {
				p.problem("combined diffs are not supported")
			}
			p.i++
		default:
			p.problem("unexpected line outside a file section: %q", truncate(line))
			p.i++
		}
	}
	if len(p.files) == 0 && len(p.problems) == 0 {
		p.problems = append(p.problems, "no file sections found")
	}
	if len(p.problems) > 0 {
		return nil, &ParseError{Problems: p.problems}
	}
	d := &Diff{Files: p.files}
	for _, f := range p.files {
		d.Additions += f.Additions
		d.Deletions += f.Deletions
	}
	return d, nil
}

func truncate(s string) string {
	if len(s) > 60 {
		return s[:60] + "..."
	}
	return s
}

// unquotePath handles the C style quoting git uses for paths with
// special characters, and strips the a/ b/ prefix.
func unquotePath(raw string) string {
	raw = strings.TrimSpace(raw)
	// Plain diffs may carry a tab separated timestamp after the path.
	if idx := strings.IndexByte(raw, '\t'); idx >= 0 {
		raw = strings.TrimSpace(raw[:idx])
	}
	if len(raw) >= 2 && raw[0] == '"' {
		if unq, err := strconv.Unquote(raw); err == nil {
			raw = unq
		}
	}
	if raw == "/dev/null" {
		return raw
	}
	if strings.HasPrefix(raw, "a/") || strings.HasPrefix(raw, "b/") {
		raw = raw[2:]
	}
	return raw
}

// splitGitPaths splits the two paths on a diff --git line. Quoted paths
// keep their quotes so unquotePath can decode them.
func splitGitPaths(rest string) (string, string, bool) {
	rest = strings.TrimSpace(rest)
	if strings.HasPrefix(rest, "\"") {
		end := 1
		for end < len(rest) {
			if rest[end] == '\\' {
				end += 2
				continue
			}
			if rest[end] == '"' {
				break
			}
			end++
		}
		if end >= len(rest) {
			return "", "", false
		}
		return rest[:end+1], strings.TrimSpace(rest[end+1:]), true
	}
	// Unquoted: the split point is the " b/" that starts the second path.
	// Paths with spaces are ambiguous in this format; git quotes those.
	if idx := strings.Index(rest, " b/"); idx > 0 {
		return rest[:idx], rest[idx+1:], true
	}
	parts := strings.Fields(rest)
	if len(parts) == 2 {
		return parts[0], parts[1], true
	}
	return "", "", false
}

func (p *parser) parseGitFile() {
	header := p.lines[p.i]
	oldRaw, newRaw, ok := splitGitPaths(strings.TrimPrefix(header, "diff --git "))
	f := File{Status: Modified, Similarity: -1}
	if !ok {
		p.problem("cannot split paths in %q", truncate(header))
	} else {
		f.OldPath = unquotePath(oldRaw)
		f.NewPath = unquotePath(newRaw)
	}
	p.i++

	sawContent := false // ---/+++ pair, binary marker, or rename only section
	for p.i < len(p.lines) {
		line := p.lines[p.i]
		switch {
		case strings.HasPrefix(line, "old mode "):
			f.OldMode = strings.TrimSpace(strings.TrimPrefix(line, "old mode "))
			p.i++
		case strings.HasPrefix(line, "new mode "):
			f.NewMode = strings.TrimSpace(strings.TrimPrefix(line, "new mode "))
			p.i++
		case strings.HasPrefix(line, "new file mode "):
			f.Status = Added
			f.NewMode = strings.TrimSpace(strings.TrimPrefix(line, "new file mode "))
			p.i++
		case strings.HasPrefix(line, "deleted file mode "):
			f.Status = Deleted
			f.OldMode = strings.TrimSpace(strings.TrimPrefix(line, "deleted file mode "))
			p.i++
		case strings.HasPrefix(line, "copy from "):
			f.Status = Copied
			f.OldPath = unquotePath(strings.TrimPrefix(line, "copy from "))
			p.i++
		case strings.HasPrefix(line, "copy to "):
			f.Status = Copied
			f.NewPath = unquotePath(strings.TrimPrefix(line, "copy to "))
			p.i++
		case strings.HasPrefix(line, "rename from "):
			f.Status = Renamed
			f.OldPath = unquotePath(strings.TrimPrefix(line, "rename from "))
			p.i++
		case strings.HasPrefix(line, "rename to "):
			f.Status = Renamed
			f.NewPath = unquotePath(strings.TrimPrefix(line, "rename to "))
			p.i++
		case strings.HasPrefix(line, "similarity index "):
			f.Similarity = parsePercent(strings.TrimPrefix(line, "similarity index "))
			p.i++
		case strings.HasPrefix(line, "dissimilarity index "):
			p.i++
		case strings.HasPrefix(line, "index "):
			p.i++
		case strings.HasPrefix(line, "Binary files ") && strings.HasSuffix(line, " differ"):
			f.Binary = true
			sawContent = true
			p.i++
		case line == "GIT binary patch":
			f.Binary = true
			sawContent = true
			p.i++
			p.skipBinaryPatch()
		case strings.HasPrefix(line, "--- "):
			sawContent = true
			p.parseHunks(&f)
		default:
			goto done
		}
	}
done:
	if !sawContent && f.Status != Renamed && f.Status != Copied &&
		f.OldMode == "" && f.NewMode == "" {
		p.problems = append(p.problems, fmt.Sprintf("file section for %s has no content, rename, mode change, or binary marker", f.Path()))
	}
	if f.Status == Added {
		f.OldPath = "/dev/null"
	}
	if f.Status == Deleted {
		f.NewPath = "/dev/null"
	}
	finishFile(&f)
	p.files = append(p.files, f)
}

func parsePercent(s string) int {
	s = strings.TrimSuffix(strings.TrimSpace(s), "%")
	n, err := strconv.Atoi(s)
	if err != nil {
		return -1
	}
	return n
}

// skipBinaryPatch consumes base85 blocks: a header line like
// "literal 123" or "delta 45" followed by length prefixed lines and a
// blank line. Two blocks are present in a full binary patch.
func (p *parser) skipBinaryPatch() {
	for p.i < len(p.lines) {
		line := p.lines[p.i]
		if strings.HasPrefix(line, "literal ") || strings.HasPrefix(line, "delta ") {
			p.i++
			for p.i < len(p.lines) && p.lines[p.i] != "" {
				p.i++
			}
			if p.i < len(p.lines) {
				p.i++ // blank separator
			}
			continue
		}
		return
	}
}

func (p *parser) parsePlainFile() {
	f := File{Status: Modified, Similarity: -1}
	p.parseHunks(&f)
	if f.OldPath == "/dev/null" {
		f.Status = Added
	}
	if f.NewPath == "/dev/null" {
		f.Status = Deleted
	}
	finishFile(&f)
	p.files = append(p.files, f)
}

func finishFile(f *File) {
	for _, h := range f.Hunks {
		for _, l := range h.Lines {
			switch l.Kind {
			case Add:
				f.Additions++
			case Delete:
				f.Deletions++
			}
		}
	}
}

// parseHunks consumes the ---/+++ pair and every following hunk.
// The current line must be the --- line.
func (p *parser) parseHunks(f *File) {
	oldPath := unquotePath(strings.TrimPrefix(p.lines[p.i], "--- "))
	p.i++
	if p.i >= len(p.lines) || !strings.HasPrefix(p.lines[p.i], "+++ ") {
		p.problem("expected +++ line after --- for %s", oldPath)
		return
	}
	newPath := unquotePath(strings.TrimPrefix(p.lines[p.i], "+++ "))
	p.i++
	// Trust the ---/+++ pair over the diff --git header, except for
	// renames where git already gave exact paths.
	if f.Status != Renamed && f.Status != Copied {
		f.OldPath, f.NewPath = oldPath, newPath
	}
	if oldPath == "/dev/null" {
		f.Status = Added
	}
	if newPath == "/dev/null" {
		f.Status = Deleted
	}
	hunks := 0
	for p.i < len(p.lines) && strings.HasPrefix(p.lines[p.i], "@@") {
		p.parseHunk(f)
		hunks++
	}
	if hunks == 0 {
		p.problem("file %s has ---/+++ headers but no hunks", f.Path())
	}
}

func (p *parser) parseHunk(f *File) {
	header := p.lines[p.i]
	h, ok := parseHunkHeader(header)
	if !ok {
		p.problem("malformed hunk header %q", truncate(header))
		p.i++
		return
	}
	p.i++
	oldLeft, newLeft := h.OldLines, h.NewLines
	oldNo, newNo := h.OldStart, h.NewStart
	for oldLeft > 0 || newLeft > 0 {
		if p.i >= len(p.lines) {
			p.problem("hunk for %s is truncated: %d old and %d new lines still expected", f.Path(), oldLeft, newLeft)
			break
		}
		line := p.lines[p.i]
		if strings.HasPrefix(line, "\\") { // "\ No newline at end of file"
			p.i++
			continue
		}
		if line == "" {
			// Some tools strip the leading space on blank context lines.
			// Treat a bare empty line as empty context only while both
			// sides still expect lines.
			if oldLeft > 0 && newLeft > 0 {
				h.Lines = append(h.Lines, Line{Kind: Context, Text: "", OldNo: oldNo, NewNo: newNo})
				oldNo++
				newNo++
				oldLeft--
				newLeft--
				p.i++
				continue
			}
			p.problem("empty line inside hunk for %s", f.Path())
			p.i++
			break
		}
		kind := LineKind(line[0])
		text := line[1:]
		switch kind {
		case Context:
			if oldLeft == 0 || newLeft == 0 {
				p.problem("context line exceeds hunk counts for %s", f.Path())
			}
			h.Lines = append(h.Lines, Line{Kind: kind, Text: text, OldNo: oldNo, NewNo: newNo})
			oldNo++
			newNo++
			oldLeft--
			newLeft--
		case Add:
			if newLeft == 0 {
				p.problem("added line exceeds hunk counts for %s", f.Path())
			}
			h.Lines = append(h.Lines, Line{Kind: kind, Text: text, NewNo: newNo})
			newNo++
			newLeft--
		case Delete:
			if oldLeft == 0 {
				p.problem("deleted line exceeds hunk counts for %s", f.Path())
			}
			h.Lines = append(h.Lines, Line{Kind: kind, Text: text, OldNo: oldNo})
			oldNo++
			oldLeft--
		default:
			p.problem("line inside hunk for %s does not start with space, +, or -: %q", f.Path(), truncate(line))
			p.i++
			f.Hunks = append(f.Hunks, h)
			return
		}
		p.i++
	}
	// A no-newline marker may follow the final counted line.
	if p.i < len(p.lines) && strings.HasPrefix(p.lines[p.i], "\\") {
		p.i++
	}
	f.Hunks = append(f.Hunks, h)
}

// parseHunkHeader parses "@@ -a,b +c,d @@ section". Counts default to 1.
func parseHunkHeader(line string) (Hunk, bool) {
	var h Hunk
	if !strings.HasPrefix(line, "@@ -") {
		return h, false
	}
	rest := line[4:]
	end := strings.Index(rest, " @@")
	if end < 0 {
		return h, false
	}
	ranges := rest[:end]
	h.Section = strings.TrimSpace(rest[end+3:])
	parts := strings.Fields(ranges)
	if len(parts) != 2 || !strings.HasPrefix(parts[1], "+") {
		return h, false
	}
	var ok bool
	h.OldStart, h.OldLines, ok = parseRange(parts[0])
	if !ok {
		return h, false
	}
	h.NewStart, h.NewLines, ok = parseRange(strings.TrimPrefix(parts[1], "+"))
	if !ok {
		return h, false
	}
	// A zero count range starts at the line before, so start may be 0.
	if h.OldStart < 0 || h.NewStart < 0 || h.OldLines < 0 || h.NewLines < 0 {
		return h, false
	}
	if h.OldLines > 0 && h.OldStart == 0 {
		return h, false
	}
	if h.NewLines > 0 && h.NewStart == 0 {
		return h, false
	}
	return h, true
}

func parseRange(s string) (start, count int, ok bool) {
	count = 1
	if idx := strings.IndexByte(s, ','); idx >= 0 {
		c, err := strconv.Atoi(s[idx+1:])
		if err != nil {
			return 0, 0, false
		}
		count = c
		s = s[:idx]
	}
	st, err := strconv.Atoi(s)
	if err != nil {
		return 0, 0, false
	}
	return st, count, true
}
