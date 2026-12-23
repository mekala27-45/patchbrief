# patchbrief architecture

## Shape

The pipeline is parse, classify, route, assemble, render. Each stage
is a package with one job and no knowledge of the stages after it.

```text
diff text ──> internal/diff ──> internal/classify ──┐
CODEOWNERS ─> internal/owners ──────────────────────┼─> internal/brief ─> internal/report
metadata JSON ──────────────────────────────────────┘        │
                                                    Markdown / HTML / JSON
```

`internal/sample` holds the three demonstration diffs. The demo
command, the evaluation gates, the examples directory, and the live
demo page all describe the same inputs, so the numbers a reader sees
on the page are the numbers the gates assert.

## Decisions

### Refuse malformed diffs instead of summarizing half of one

Hunk headers carry line counts. The parser verifies them exactly and
refuses truncated hunks, count overflow, stray lines, and missing
`+++` headers, listing every problem found. A summary that silently
drops the second half of a migration is worse than no summary. The
one leniency is a bare empty line inside a hunk, treated as empty
context while both sides still expect lines, because some tools strip
the leading space there.

### Evidence over adjectives

Every risk signal names its kind, severity, file, and line. The score
is a weighted sum with diminishing returns per kind: the first signal
of a kind counts full weight, the second half, the third a quarter.
That keeps a file full of debug prints below one dropped table, and a
reviewer can recompute the score from the signal list by hand.

### Secret values never enter a report

The hardcoded secret pattern matches on the shape of an assignment to
a secret-like name. The detail string describes the finding without
the matched text, and a gate asserts the sample placeholder value
appears nowhere in the signal list, the Markdown, or the JSON.

### Moved declarations are not breaks

A removed exported declaration that reappears unchanged as an addition
in the same file is a move, not a break, and the api-breaking signal
is dropped. A rename with edits still flags, which is the safe side:
the evidence line shows exactly what left.

### CODEOWNERS semantics, not gitignore semantics

Last matching pattern wins. Negation is refused because CODEOWNERS
does not support it, and silently treating `!docs/` as a literal path
would route files to nobody. Unowned files are reported by name so
coverage gaps stay visible instead of defaulting to a guess.

### Test evidence by convention, stated plainly

Source files map to conventional test paths per language. The report
lists source files without their test file rather than claiming
coverage numbers it cannot know. When no test file changes at all,
missing-tests is high severity; when some tests changed but a source
file lacks its own, it is medium.

## Tradeoffs

Lexical patterns over real parsers keep the tool dependency free and
language agnostic, at the cost of false positives a reviewer dismisses
from the evidence line. The alternative, embedding parsers per
language, would multiply the surface for a triage tool whose job is to
point at the right lines quickly.

The score caps at 100. A diff with three critical signals and a diff
with twelve both read critical, which is the right triage answer even
though the second is worse. The signal list carries the detail.
