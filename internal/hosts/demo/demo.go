// Package demo provides a bundled review without a checkout, network or model.
package demo

import (
	"github.com/mohitpalsingh/ai-ded-pr/internal/core/diff"
	"github.com/mohitpalsingh/ai-ded-pr/internal/core/models"
)

const patch = `diff --git a/checkout/policy.go b/checkout/policy.go
--- a/checkout/policy.go
+++ b/checkout/policy.go
@@ -1,2 +1,2 @@
 package checkout
-const retryLimit = 1
+const retryLimit = 3
diff --git a/checkout/retry.go b/checkout/retry.go
--- a/checkout/retry.go
+++ b/checkout/retry.go
@@ -1,2 +1,2 @@
 package checkout
-func canRetry(attempt int) bool { return attempt < 1 }
+func canRetry(attempt int) bool { return attempt < retryLimit }
diff --git a/checkout/retry_test.go b/checkout/retry_test.go
--- a/checkout/retry_test.go
+++ b/checkout/retry_test.go
@@ -1,3 +1,3 @@
 func TestRetryLimit(t *testing.T) {
-    if canRetry(1) { t.Fatal("retry allowed") }
+    if canRetry(3) { t.Fatal("retry allowed at limit") }
 }
`

func Load() *models.PullRequest {
	pr := &models.PullRequest{Host: "demo", Repo: "checkout-demo", Title: "Sample review: make checkout retries configurable", Files: diff.ParseUnifiedDiff(patch)}
	for _, f := range pr.Files {
		pr.TotalAdd += f.Additions
		pr.TotalDel += f.Deletions
	}
	return pr
}
