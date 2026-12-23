// Package classify labels changed files by area and scores review risk
// from signals a reviewer would want surfaced first: security sensitive
// code, migrations, configuration, public API breaks, dependency and CI
// changes, binary blobs, and source changes with no test evidence.
// Every signal carries the file and line that raised it so the score can
// be checked by hand.
package classify

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/mekala27-45/patchbrief/internal/diff"
)

// Area is the part of a system a file belongs to.
type Area string

const (
	Security  Area = "security"
	Migration Area = "migration"
	Config    Area = "config"
	API       Area = "api"
	Tests     Area = "tests"
	Docs      Area = "docs"
	CI        Area = "ci"
	Deps      Area = "dependencies"
	Source    Area = "source"
	Generated Area = "generated"
	Data      Area = "data"
)

// Severity ranks a risk signal.
type Severity string

const (
	Critical Severity = "critical"
	High     Severity = "high"
	Medium   Severity = "medium"
	Low      Severity = "low"
)

func (s Severity) weight() int {
	switch s {
	case Critical:
		return 30
	case High:
		return 18
	case Medium:
		return 9
	default:
		return 4
	}
}

func (s Severity) rank() int {
	switch s {
	case Critical:
		return 0
	case High:
		return 1
	case Medium:
		return 2
	default:
		return 3
	}
}

// Signal is one risk finding with its evidence.
type Signal struct {
	Kind     string   `json:"kind"`
	Severity Severity `json:"severity"`
	File     string   `json:"file"`
	Line     int      `json:"line,omitempty"` // new file line, 0 when file level
	Detail   string   `json:"detail"`
}

// FileReport is the classification of one changed file.
type FileReport struct {
	Path      string      `json:"path"`
	OldPath   string      `json:"old_path,omitempty"`
	Status    diff.Status `json:"status"`
	Binary    bool        `json:"binary"`
	Areas     []Area      `json:"areas"`
	Additions int         `json:"additions"`
	Deletions int         `json:"deletions"`
	Risk      int         `json:"risk"` // 0 to 100 for this file alone
}

// Result is the classification of a whole diff.
type Result struct {
	Files       []FileReport `json:"files"`
	Signals     []Signal     `json:"signals"`
	AreaCounts  map[Area]int `json:"area_counts"`
	RiskScore   int          `json:"risk_score"` // 0 to 100
	Grade       string       `json:"grade"`      // low, medium, high, critical
	TestFiles   []string     `json:"test_files"`
	MissingTest []string     `json:"missing_tests"`
	AddedTests  []string     `json:"added_tests"`
}

var (
	securityPath = regexp.MustCompile(`(?i)(^|/)(auth|authn|authz|security|crypto|session|token|password|secret|permission|rbac|acl|login|oauth|jwt)([/._-]|$)`)
	migrationDir = regexp.MustCompile(`(?i)(^|/)(migrations?|migrate|schema)(/|$)`)
	configFile   = regexp.MustCompile(`(?i)(^|/)(\.env[^/]*|[^/]+\.(ya?ml|toml|ini|cfg|conf|properties)|config\.[^/]+|settings\.[^/]+|Dockerfile[^/]*|docker-compose[^/]*)$`)
	apiPath      = regexp.MustCompile(`(?i)(^|/)(api|routes?|handlers?|endpoints?|controllers?|proto|graphql|openapi|swagger)([/._-]|$)|\.(proto|graphql)$`)
	ciPath       = regexp.MustCompile(`(?i)(^|/)(\.github/workflows/[^/]+|\.gitlab-ci\.ya?ml|Jenkinsfile|\.circleci/[^/]+|azure-pipelines\.ya?ml)$`)
	depFile      = regexp.MustCompile(`(?i)(^|/)(go\.mod|go\.sum|package\.json|package-lock\.json|yarn\.lock|pnpm-lock\.yaml|requirements[^/]*\.txt|pyproject\.toml|Pipfile[^/]*|Cargo\.toml|Cargo\.lock|pom\.xml|build\.gradle[^/]*|Gemfile[^/]*|composer\.(json|lock))$`)
	docFile      = regexp.MustCompile(`(?i)\.(md|rst|txt|adoc)$|(^|/)docs?/`)
	dataFile     = regexp.MustCompile(`(?i)\.(csv|tsv|json|xml|sql|db|sqlite|parquet|avro|png|jpg|jpeg|gif|svg|ico|pdf|zip|gz|woff2?)$`)
	generated    = regexp.MustCompile(`(?i)(\.pb\.go$|_generated\.|generated/|\.min\.(js|css)$|zz_generated)`)
	testPath     = regexp.MustCompile(`(?i)(_test\.[^/]+$|\.test\.[^/]+$|\.spec\.[^/]+$|(^|/)(tests?|spec|__tests__|testdata)/|test_[^/]+\.py$)`)
	sourceExt    = regexp.MustCompile(`(?i)\.(go|py|js|jsx|ts|tsx|java|kt|rb|rs|c|h|cpp|hpp|cs|php|swift|scala|sh)$`)
)

// AreasFor returns every area a path belongs to. A file can sit in
// several areas at once, for example a security test.
func AreasFor(p string) []Area {
	var areas []Area
	add := func(a Area) {
		for _, x := range areas {
			if x == a {
				return
			}
		}
		areas = append(areas, a)
	}
	switch {
	case ciPath.MatchString(p):
		add(CI)
	case depFile.MatchString(p):
		add(Deps)
	}
	if migrationDir.MatchString(p) || (strings.HasSuffix(strings.ToLower(p), ".sql") && migrationDir.MatchString(p)) {
		add(Migration)
	}
	if securityPath.MatchString(p) {
		add(Security)
	}
	if testPath.MatchString(p) {
		add(Tests)
	}
	if apiPath.MatchString(p) {
		add(API)
	}
	if configFile.MatchString(p) && !ciPath.MatchString(p) {
		add(Config)
	}
	if generated.MatchString(p) {
		add(Generated)
	}
	if docFile.MatchString(p) {
		add(Docs)
	}
	if len(areas) == 0 {
		if dataFile.MatchString(p) {
			add(Data)
		} else {
			add(Source)
		}
	}
	if sourceExt.MatchString(p) && !testPath.MatchString(p) && !generated.MatchString(p) {
		has := false
		for _, a := range areas {
			if a == Source {
				has = true
			}
		}
		if !has && len(areas) == 1 && (areas[0] == Security || areas[0] == API || areas[0] == Migration) {
			// Keep the specific area only; source is implied.
		} else if !has {
			add(Source)
		}
	}
	sort.Slice(areas, func(i, j int) bool { return areas[i] < areas[j] })
	return areas
}

func hasArea(areas []Area, want Area) bool {
	for _, a := range areas {
		if a == want {
			return true
		}
	}
	return false
}

// Content patterns scanned on added and deleted lines. Names only in
// details: a matched secret value is never copied into a report.
var (
	secretPattern   = regexp.MustCompile(`(?i)(api[_-]?key|secret|password|passwd|private[_-]?key|access[_-]?token)\s*[:=]\s*["'][^"']{8,}["']`)
	weakCrypto      = regexp.MustCompile(`(?i)\b(md5|sha1|des|rc4|math/rand|random\.random)\b`)
	sqlDestructive  = regexp.MustCompile(`(?i)\b(drop\s+(table|column|database)|truncate\s+table|delete\s+from\s+\w+\s*(;|$))`)
	sqlAlter        = regexp.MustCompile(`(?i)\b(alter\s+table|create\s+(unique\s+)?index|add\s+column|rename\s+column)\b`)
	exportedDecl    = regexp.MustCompile(`^func\s+(\([^)]*\)\s*)?[A-Z]\w*\s*\(|^type\s+[A-Z]\w*\s|^export\s+(function|class|const|interface|type)\s+\w+|^public\s+(static\s+)?(class|void|int|String|boolean)\s+\w+`)
	routeDecl       = regexp.MustCompile(`(?i)(HandleFunc|Handle|route|router\.(get|post|put|delete|patch)|@(get|post|put|delete|patch|request)mapping|app\.(get|post|put|delete|patch))\s*\(`)
	debugPrint      = regexp.MustCompile(`(?i)\b(console\.log|fmt\.Println|print\(|println!|System\.out\.println|debugger;)\b`)
	todoPattern     = regexp.MustCompile(`(?i)\b(TODO|FIXME|XXX|HACK)\b`)
	testDecl        = regexp.MustCompile(`^func\s+(Test\w+)\s*\(|^\s*(def\s+(test_\w+)|it\(["']([^"']+)|test\(["']([^"']+)|describe\(["']([^"']+))`)
	versionBump     = regexp.MustCompile(`(?i)(require|version|dependencies)`)
	permissionGrant = regexp.MustCompile(`(?i)\b(grant\s+all|chmod\s+777|allow\s+all|public-read|write-all|0\.0\.0\.0/0)\b`)
)

// Analyze classifies a parsed diff and scores its review risk.
func Analyze(d *diff.Diff) Result {
	r := Result{AreaCounts: map[Area]int{}}
	var signals []Signal
	changed := map[string]bool{}
	for _, f := range d.Files {
		changed[f.Path()] = true
		if f.OldPath != "" {
			changed[f.OldPath] = true
		}
	}

	for _, f := range d.Files {
		areas := AreasFor(f.Path())
		fr := FileReport{
			Path: f.Path(), Status: f.Status, Binary: f.Binary,
			Areas: areas, Additions: f.Additions, Deletions: f.Deletions,
		}
		if f.Status == diff.Renamed || f.Status == diff.Copied {
			fr.OldPath = f.OldPath
		}
		for _, a := range areas {
			r.AreaCounts[a]++
		}
		fileSignals := fileSignals(f, areas)
		signals = append(signals, fileSignals...)
		fr.Risk = scoreSignals(fileSignals)
		r.Files = append(r.Files, fr)
		if hasArea(areas, Tests) {
			r.TestFiles = append(r.TestFiles, f.Path())
		}
		for _, h := range f.Hunks {
			for _, l := range h.Lines {
				if l.Kind == diff.Add && hasArea(areas, Tests) {
					if name := testName(l.Text); name != "" {
						r.AddedTests = append(r.AddedTests, name)
					}
				}
			}
		}
	}

	// Missing test evidence: a changed source file whose expected test
	// file is not in the diff. Docs, config, generated, and data files
	// do not owe a test.
	for _, f := range d.Files {
		areas := AreasFor(f.Path())
		if f.Binary || f.Status == diff.Deleted {
			continue
		}
		if !sourceExt.MatchString(f.Path()) || hasArea(areas, Tests) ||
			hasArea(areas, Generated) || hasArea(areas, Docs) {
			continue
		}
		if f.Additions == 0 {
			continue
		}
		expected := expectedTests(f.Path())
		found := false
		for _, e := range expected {
			if changed[e] {
				found = true
			}
		}
		if !found && len(expected) > 0 {
			r.MissingTest = append(r.MissingTest, f.Path())
		}
	}
	if len(r.MissingTest) > 0 && len(r.TestFiles) == 0 {
		signals = append(signals, Signal{
			Kind: "missing-tests", Severity: High, File: r.MissingTest[0],
			Detail: fmt.Sprintf("%d source file(s) changed with no test file in the diff", len(r.MissingTest)),
		})
	} else if len(r.MissingTest) > 0 {
		signals = append(signals, Signal{
			Kind: "missing-tests", Severity: Medium, File: r.MissingTest[0],
			Detail: fmt.Sprintf("%d source file(s) changed without their own test file", len(r.MissingTest)),
		})
	}

	if len(d.Files) >= 30 {
		signals = append(signals, Signal{
			Kind: "large-change", Severity: Medium, File: d.Files[0].Path(),
			Detail: fmt.Sprintf("%d files changed; consider splitting for review", len(d.Files)),
		})
	}
	if total := d.Additions + d.Deletions; total >= 2000 {
		signals = append(signals, Signal{
			Kind: "large-change", Severity: Medium, File: d.Files[0].Path(),
			Detail: fmt.Sprintf("%d lines changed in total", total),
		})
	}

	sort.SliceStable(signals, func(i, j int) bool {
		if signals[i].Severity.rank() != signals[j].Severity.rank() {
			return signals[i].Severity.rank() < signals[j].Severity.rank()
		}
		if signals[i].File != signals[j].File {
			return signals[i].File < signals[j].File
		}
		return signals[i].Line < signals[j].Line
	})
	r.Signals = signals
	r.RiskScore = scoreSignals(signals)
	r.Grade = grade(r.RiskScore)
	sort.Strings(r.TestFiles)
	sort.Strings(r.MissingTest)
	sort.Strings(r.AddedTests)
	return r
}

// scoreSignals converts signals to a 0 to 100 score with diminishing
// returns per kind, so ten debug prints do not outrank one dropped table.
func scoreSignals(signals []Signal) int {
	byKind := map[string]int{}
	total := 0.0
	for _, s := range signals {
		n := byKind[s.Kind]
		byKind[s.Kind] = n + 1
		factor := 1.0
		for i := 0; i < n; i++ {
			factor *= 0.5
		}
		total += float64(s.Severity.weight()) * factor
	}
	score := int(total + 0.5)
	if score > 100 {
		score = 100
	}
	return score
}

func grade(score int) string {
	switch {
	case score >= 60:
		return "critical"
	case score >= 35:
		return "high"
	case score >= 15:
		return "medium"
	default:
		return "low"
	}
}

func testName(text string) string {
	m := testDecl.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return ""
	}
	for _, g := range m[1:] {
		if g != "" {
			return strings.TrimPrefix(g, "def ")
		}
	}
	return ""
}

// expectedTests lists the conventional test paths for a source file.
func expectedTests(p string) []string {
	dir, base := path.Split(p)
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	switch ext {
	case ".go":
		return []string{dir + stem + "_test.go"}
	case ".py":
		return []string{dir + "test_" + stem + ".py", dir + stem + "_test.py",
			"tests/test_" + stem + ".py", "test/test_" + stem + ".py"}
	case ".ts", ".tsx", ".js", ".jsx":
		return []string{dir + stem + ".test" + ext, dir + stem + ".spec" + ext,
			dir + "__tests__/" + stem + ".test" + ext}
	case ".rs":
		return []string{dir + stem + "_test.rs", "tests/" + stem + ".rs"}
	case ".java", ".kt":
		return []string{strings.Replace(dir, "src/main", "src/test", 1) + stem + "Test" + ext,
			dir + stem + "Test" + ext}
	case ".rb":
		return []string{dir + stem + "_spec.rb", "spec/" + stem + "_spec.rb"}
	default:
		return nil
	}
}

func fileSignals(f diff.File, areas []Area) []Signal {
	var out []Signal
	p := f.Path()
	add := func(kind string, sev Severity, line int, detail string) {
		out = append(out, Signal{Kind: kind, Severity: sev, File: p, Line: line, Detail: detail})
	}

	if f.Binary {
		add("binary", Medium, 0, "binary file changed; content cannot be reviewed in the diff")
	}
	if f.OldMode != "" && f.NewMode != "" && f.OldMode != f.NewMode {
		sev := Medium
		if strings.HasSuffix(f.NewMode, "755") || strings.HasSuffix(f.NewMode, "777") {
			sev = High
		}
		add("mode-change", sev, 0, fmt.Sprintf("file mode changed from %s to %s", f.OldMode, f.NewMode))
	}
	if f.Status == diff.Deleted && (hasArea(areas, API) || hasArea(areas, Security)) {
		add("deleted-surface", High, 0, "file in a public or security area was deleted")
	}
	if hasArea(areas, Migration) && f.Status != diff.Deleted {
		add("migration", High, 0, "database migration or schema file changed")
	}
	if hasArea(areas, CI) {
		add("ci-change", Medium, 0, "CI workflow changed; check what now runs and with which permissions")
	}
	if hasArea(areas, Deps) {
		add("dependency", Medium, 0, "dependency manifest or lockfile changed")
	}
	if hasArea(areas, Config) && strings.Contains(strings.ToLower(p), ".env") {
		add("env-config", High, 0, "environment file changed; check for committed values")
	} else if hasArea(areas, Config) {
		add("config", Low, 0, "configuration file changed")
	}
	if hasArea(areas, Security) && !hasArea(areas, Tests) {
		add("security-area", Medium, 0, "security sensitive area changed")
	}
	if f.Additions+f.Deletions >= 800 && !hasArea(areas, Generated) {
		add("large-file", Medium, 0, fmt.Sprintf("%d lines changed in one file", f.Additions+f.Deletions))
	}

	seen := map[string]bool{}
	once := func(kind string, sev Severity, line int, detail string) {
		if seen[kind] {
			return
		}
		seen[kind] = true
		add(kind, sev, line, detail)
	}

	for _, h := range f.Hunks {
		for _, l := range h.Lines {
			text := l.Text
			switch l.Kind {
			case diff.Add:
				switch {
				case secretPattern.MatchString(text):
					once("hardcoded-secret", Critical, l.NewNo, "added line assigns a literal value to a secret-like name; value withheld from this report")
				case permissionGrant.MatchString(text):
					once("broad-permission", Critical, l.NewNo, "added line grants broad permission")
				case sqlDestructive.MatchString(text):
					once("destructive-sql", Critical, l.NewNo, "added line contains destructive SQL")
				case sqlAlter.MatchString(text):
					once("schema-change", High, l.NewNo, "added line alters schema")
				case weakCrypto.MatchString(text) && !hasArea(areas, Tests):
					once("weak-crypto", High, l.NewNo, "added line uses a weak or non cryptographic primitive")
				}
				if debugPrint.MatchString(text) && !hasArea(areas, Tests) && !hasArea(areas, Docs) {
					once("debug-print", Low, l.NewNo, "debug output added")
				}
				if todoPattern.MatchString(text) {
					once("todo", Low, l.NewNo, "TODO or FIXME marker added")
				}
			case diff.Delete:
				if exportedDecl.MatchString(strings.TrimSpace(text)) && !hasArea(areas, Tests) {
					once("api-breaking", High, 0, "exported declaration removed: "+firstWords(text))
				}
				if routeDecl.MatchString(text) {
					once("route-removed", High, 0, "route registration removed")
				}
			}
		}
	}
	// A removed exported declaration that reappears unchanged is a move,
	// not a break. Drop the signal when every removed declaration text
	// also appears as an addition in the same file.
	out = dropMovedDeclarations(f, out)
	return out
}

func firstWords(s string) string {
	fields := strings.Fields(s)
	if len(fields) > 4 {
		fields = fields[:4]
	}
	return strings.Join(fields, " ")
}

func dropMovedDeclarations(f diff.File, signals []Signal) []Signal {
	added := map[string]bool{}
	for _, h := range f.Hunks {
		for _, l := range h.Lines {
			if l.Kind == diff.Add {
				added[strings.TrimSpace(l.Text)] = true
			}
		}
	}
	removedDecl := 0
	movedDecl := 0
	for _, h := range f.Hunks {
		for _, l := range h.Lines {
			if l.Kind == diff.Delete && exportedDecl.MatchString(strings.TrimSpace(l.Text)) {
				removedDecl++
				if added[strings.TrimSpace(l.Text)] {
					movedDecl++
				}
			}
		}
	}
	if removedDecl == 0 || movedDecl < removedDecl {
		return signals
	}
	kept := signals[:0]
	for _, s := range signals {
		if s.Kind != "api-breaking" {
			kept = append(kept, s)
		}
	}
	return kept
}
