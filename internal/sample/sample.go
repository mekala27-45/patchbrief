// Package sample holds the demonstration diffs used by the demo
// command, the evaluation gates, and the live demo page. The risky
// sample uses an obvious placeholder value where a secret would sit.
package sample

import "github.com/mekala27-45/patchbrief/internal/brief"

// Risky is a migration, auth, API, CI, and dependency change with no
// test evidence.
const Risky = `diff --git a/db/migrations/0042_drop_legacy.sql b/db/migrations/0042_drop_legacy.sql
new file mode 100644
index 0000000..1111111
--- /dev/null
+++ b/db/migrations/0042_drop_legacy.sql
@@ -0,0 +1,3 @@
+DROP TABLE legacy_sessions;
+ALTER TABLE users DROP COLUMN password_hint;
+CREATE INDEX idx_users_email ON users (email);
diff --git a/internal/auth/session.go b/internal/auth/session.go
index 2222222..3333333 100644
--- a/internal/auth/session.go
+++ b/internal/auth/session.go
@@ -1,5 +1,7 @@
 package auth
 
-func ValidateToken(token string) bool {
-	return token != ""
-}
+func validateToken(token string) bool {
+	sum := md5.Sum([]byte(token))
+	return len(sum) > 0
+}
+const apiKey = "demo-placeholder-value"
diff --git a/api/routes.go b/api/routes.go
index 4444444..5555555 100644
--- a/api/routes.go
+++ b/api/routes.go
@@ -10,3 +10,3 @@
 func Register(mux *http.ServeMux) {
-	mux.HandleFunc("/v1/users", listUsers)
+	mux.HandleFunc("/v2/users", listUsersV2)
 }
diff --git a/.github/workflows/ci.yml b/.github/workflows/ci.yml
index 6666666..7777777 100644
--- a/.github/workflows/ci.yml
+++ b/.github/workflows/ci.yml
@@ -5,3 +5,4 @@
 jobs:
   test:
-    runs-on: ubuntu-latest
+    runs-on: ubuntu-latest
+    permissions: write-all
diff --git a/go.mod b/go.mod
index 8888888..9999999 100644
--- a/go.mod
+++ b/go.mod
@@ -1,2 +1,2 @@
 module example.com/app
-require example.com/lib v1.2.0
+require example.com/lib v2.0.0
`

// Clean is a small feature with its test file included.
const Clean = `diff --git a/internal/billing/invoice.go b/internal/billing/invoice.go
index 1111111..2222222 100644
--- a/internal/billing/invoice.go
+++ b/internal/billing/invoice.go
@@ -1 +1,9 @@
 package billing
+// Total returns the sum of line item amounts in cents.
+func Total(items []int) int {
+	sum := 0
+	for _, v := range items {
+		sum += v
+	}
+	return sum
+}
diff --git a/internal/billing/invoice_test.go b/internal/billing/invoice_test.go
new file mode 100644
index 0000000..3333333
--- /dev/null
+++ b/internal/billing/invoice_test.go
@@ -0,0 +1,9 @@
+package billing
+
+import "testing"
+
+func TestTotal(t *testing.T) {
+	if Total([]int{100, 250}) != 350 {
+		t.Fatal("unexpected total")
+	}
+}
`

// Rename mixes a rename, a binary change, and a config edit.
const Rename = `diff --git a/docs/guide.md b/docs/handbook.md
similarity index 92%
rename from docs/guide.md
rename to docs/handbook.md
index 1111111..2222222 100644
--- a/docs/guide.md
+++ b/docs/handbook.md
@@ -1,2 +1,2 @@
 # Guide
-Old intro line.
+New intro line.
diff --git a/assets/logo.png b/assets/logo.png
index 3333333..4444444 100644
Binary files a/assets/logo.png and b/assets/logo.png differ
diff --git a/config/app.yaml b/config/app.yaml
index 5555555..6666666 100644
--- a/config/app.yaml
+++ b/config/app.yaml
@@ -1,2 +1,2 @@
 server:
-  debug: false
+  debug: true
`

// Owners is the CODEOWNERS content paired with the samples.
const Owners = `# Default owner for everything.
* @ajay
/db/migrations/ @data-team
/internal/auth/ @security-team
/api/ @api-team
*.md @docs-team
.github/ @platform-team
`

// RiskyMeta is the pull request metadata paired with Risky.
var RiskyMeta = brief.Metadata{
	Title:  "Drop legacy sessions and rotate token validation",
	Author: "ajay",
	Labels: []string{"database", "security"},
	Commits: []string{
		"feat!: drop legacy session table",
		"fix: rotate session validation",
		"chore: bump example.com/lib to v2",
	},
}

// CleanMeta is the pull request metadata paired with Clean.
var CleanMeta = brief.Metadata{
	Title:   "Add invoice total helper",
	Author:  "ajay",
	Commits: []string{"feat: add invoice total helper", "test: cover invoice total"},
}
