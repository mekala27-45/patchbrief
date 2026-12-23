# patchbrief

Pull request summariser in Go. It reads a unified diff and returns the
brief a reviewer actually needs: what changed by area, where the risk
sits with file and line evidence, who should review it from CODEOWNERS
routing, whether test evidence came along, and a changelog grouped from
commit subjects.

Live demo: https://mekala27-45.github.io/patchbrief/

## Why

Large pull requests fail review in predictable ways. A migration hides
inside a feature change. An exported function disappears and breaks
callers nobody listed. CI permissions widen in a one line edit. Source
changes land with no test file anywhere in the diff. The right
reviewers never get asked because ownership lived in a file nobody
re-read.

patchbrief checks each of those mechanically, scores the risk with
evidence a reviewer can verify by hand, and keeps the summary honest:
malformed diffs are refused instead of half summarized, and a matched
secret value is never copied into a report.

## Quick start

```sh
go run ./cmd/patchbrief demo
go run ./cmd/patchbrief eval
go run ./cmd/patchbrief summarize --in examples/risky.diff --owners examples/CODEOWNERS --meta examples/meta.json
go run ./cmd/patchbrief summarize --in examples/clean.diff --format json
git diff main...HEAD | go run ./cmd/patchbrief summarize --in - --owners .github/CODEOWNERS --strict
```

Exit codes: 0 summarized, 1 eval gate failure, 2 refused input,
3 high or critical risk under `--strict`, so a pipeline can gate on
review risk without parsing the report.

## What it reads

- Unified diffs in git format or plain `---`/`+++` format, including
  renames, copies, mode changes, binary files and binary patches,
  quoted paths, and no-newline markers. Hunk line counts are verified;
  a truncated or inconsistent hunk refuses the whole input with every
  problem listed.
- Optional CODEOWNERS content for reviewer routing. Last matching
  pattern wins, `**` crosses directories, a pattern without a slash
  matches the file name at any depth, and unowned files stay visible.
- Optional metadata JSON with title, author, labels, and commit
  subjects. Conventional commit prefixes group into Breaking, Added,
  Fixed, Security, and Changed changelog sections. Without commits,
  the changelog falls back to notable file changes.

## Risk signals

Signals carry severity, file, and line evidence, and the 0 to 100
score uses diminishing returns per signal kind so ten debug prints do
not outrank one dropped table.

| Signal | Severity | Raised when |
| --- | --- | --- |
| hardcoded-secret | critical | an added line assigns a literal to a secret-like name |
| destructive-sql | critical | DROP TABLE, DROP COLUMN, TRUNCATE, or unscoped DELETE |
| broad-permission | critical | write-all, chmod 777, public-read, open CIDR, GRANT ALL |
| migration | high | a migration or schema file changes |
| schema-change | high | ALTER TABLE, CREATE INDEX, ADD or RENAME COLUMN |
| api-breaking | high | an exported declaration is removed and not moved |
| route-removed | high | a route registration is removed |
| weak-crypto | high | MD5, SHA1, DES, RC4, or a non cryptographic random source |
| missing-tests | high or medium | source files change without their test files |
| deleted-surface | high | a file in an API or security area is deleted |
| env-config | high | an environment file changes |
| mode-change | medium or high | file mode changes, high when it becomes executable |
| binary | medium | binary content changes |
| ci-change | medium | a CI workflow changes |
| dependency | medium | a dependency manifest or lockfile changes |
| security-area | medium | security sensitive paths change |
| large-file, large-change | medium | one file or the whole diff is very large |
| config, debug-print, todo | low | configuration edits, debug output, TODO markers |

Grades: low under 15, medium under 35, high under 60, critical at 60
or above. The verdict line follows the grade, from a normal review
pass to blocking until critical signals are addressed.

## Test evidence

Each changed source file maps to its conventional test paths for Go,
Python, TypeScript, JavaScript, Rust, Java, Kotlin, and Ruby. A source
file whose test file is absent from the diff is listed by name, and
added test names are extracted from test files that did change. Docs,
config, generated, and data files do not owe a test.

## Reports

Markdown for a pull request comment, standalone HTML with escaped
values and no scripts, and JSON for tooling, all rendered from the
same summary. `--out dir` writes all three.

## Architecture

- `internal/diff` strict unified diff parser
- `internal/classify` area labels, risk signals, test evidence mapping
- `internal/owners` CODEOWNERS parsing, glob matching, routing
- `internal/brief` headline, verdict, changelog assembly
- `internal/report` Markdown, HTML, and JSON rendering
- `internal/sample` demonstration diffs shared by demo, eval, and page
- `internal/eval` labeled gates with exact expected values

Design notes and tradeoffs are in [docs/architecture.md](docs/architecture.md).

## Evaluation

`go run ./cmd/patchbrief eval` runs 26 labeled gates: exact file and
line counts for three sample diffs, the exact risk signal set for the
risky sample, reviewer routing per file, changelog grouping, secret
value withholding, CODEOWNERS glob semantics, and refusal of seven
malformed diff shapes plus bad CODEOWNERS and metadata input.

## Limits

- Risk patterns are lexical. A renamed exported symbol with callers
  updated in the same diff still raises api-breaking; the evidence line
  lets a reviewer dismiss it in seconds.
- Test mapping follows naming conventions only. A test in an
  unconventional location reads as missing.
- Combined diffs from merge commits are refused rather than guessed at.
- The score is a review triage aid, not a merge gate by itself. Pair
  `--strict` with human review for high and critical grades.

## Roadmap

- Symbol level API diff for Go and TypeScript using real parsers
- Ownership suggestions from recent commit history when CODEOWNERS is absent
- Per reviewer load balancing when one owner collects most files
- Inline comment rendering anchored to hunk lines

## License

MIT. See [LICENSE](LICENSE).
