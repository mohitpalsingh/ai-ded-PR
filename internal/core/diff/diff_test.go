package diff

import (
	"strings"
	"testing"

	"github.com/mohitpalsingh/ai-ded-pr/internal/core/models"
)

func TestParseUnifiedDiffRetainsLongLineAndLaterFiles(t *testing.T) {
	longLine := strings.Repeat("x", (1<<20)+100)
	patch := "diff --git a/assets.js b/assets.js\n--- a/assets.js\n+++ b/assets.js\n" +
		"@@ -1 +1 @@\n-old\n+" + longLine + "\n@@ -5 +5 @@\n-five\n+new-five\n" +
		"diff --git a/next.go b/next.go\n--- a/next.go\n+++ b/next.go\n@@ -1 +1 @@\n-before\n+after"
	files := ParseUnifiedDiff(patch)
	if len(files) != 2 || files[0].Path != "assets.js" || files[1].Path != "next.go" {
		t.Fatalf("got %d files; want assets.js followed by next.go", len(files))
	}
	first := files[0]
	if len(first.Hunks) != 2 || len(first.Hunks[0].Lines) != 2 || first.Additions != 2 || first.Deletions != 2 {
		t.Fatalf("first file stats = %d hunks, +%d/-%d; want 2 hunks, +2/-2", len(first.Hunks), first.Additions, first.Deletions)
	}
	if line := first.Hunks[0].Lines[1]; line.Content != longLine || line.NewNum != 1 {
		t.Fatalf("long added line changed: length=%d, line number=%d", len(line.Content), line.NewNum)
	}
	if files[1].Additions != 1 || files[1].Deletions != 1 {
		t.Fatalf("next.go stats = +%d/-%d; want +1/-1", files[1].Additions, files[1].Deletions)
	}
}

func TestParsePatchPreservesLongCRLFLine(t *testing.T) {
	longLine := strings.Repeat("x", (1<<20)+100)
	hunks := ParsePatch("@@ -1 +1,2 @@\r\n-old\r\n+" + longLine + "\r\n+tail\r\n")
	if len(hunks) != 1 || len(hunks[0].Lines) != 3 {
		t.Fatal("expected all three lines in one hunk")
	}
	if hunks[0].Lines[1].Content != longLine || hunks[0].Lines[2].Content != "tail" {
		t.Fatal("expected long line and tail to survive without CRLF delimiters")
	}
}

func TestParseUnifiedDiffGitPathsAndBoundaries(t *testing.T) {
	patch := `diff --git "a/caf\303\251.go" "b/caf\303\251.go"
--- "a/caf\303\251.go"
+++ "b/caf\303\251.go"
@@ -1 +1 @@
--- a/not-a-header
+++ b/not-a-header
diff --git a/normal.go b/normal.go
--- a/normal.go
+++ b/normal.go
@@ -1 +1 @@
-old
+new
diff --git "a/\346\235\261\344\272\254.go" "b/\346\235\261\344\272\254.go"
--- "a/\346\235\261\344\272\254.go"
+++ "b/\346\235\261\344\272\254.go"
@@ -1 +1 @@
-old
+new
diff --git a/dir b/file.go b/dir b/file.go
old mode 100644
new mode 100755
diff --git a/old name.go "b/new\tname.go"
similarity index 100%
rename from old name.go
rename to "new\tname.go"
diff --git "a/old\"name.go" b/two words.go
similarity index 100%
rename from "old\"name.go"
rename to two words.go
diff --git a/file b/one.go b/new file.go
--- a/file b/one.go` + "\t\n" + `+++ b/new file.go` + "\t\n" + `@@ -1 +1 @@
-old
+new
`
	want := []struct{ old, path, status string }{
		{"café.go", "café.go", "modified"},
		{"normal.go", "normal.go", "modified"},
		{"東京.go", "東京.go", "modified"},
		{"dir b/file.go", "dir b/file.go", "modified"},
		{"old name.go", "new\tname.go", "renamed"},
		{`old"name.go`, "two words.go", "renamed"},
		{"file b/one.go", "new file.go", "modified"},
	}
	files := ParseUnifiedDiff(patch)
	if len(files) != len(want) {
		t.Fatalf("got %d files, want %d", len(files), len(want))
	}
	for i, f := range files {
		w := want[i]
		if f.Path != w.path || f.OldPath != w.old || f.Status != w.status || f.Language != "Go" {
			t.Errorf("file %d: got %q → %q, %s, %s; want %q → %q, %s, Go", i, f.OldPath, f.Path, f.Status, f.Language, w.old, w.path, w.status)
		}
	}
	if f := files[0]; f.Additions != 1 || f.Deletions != 1 || len(f.Hunks) != 1 || len(f.Hunks[0].Lines) != 2 {
		t.Fatal("metadata-like hunk content did not survive")
	} else if del, add := f.Hunks[0].Lines[0], f.Hunks[0].Lines[1]; del.Type != models.DiffRemove || del.Content != "-- a/not-a-header" || add.Type != models.DiffAdd || add.Content != "++ b/not-a-header" {
		t.Errorf("unexpected diff lines: %+v, %+v", del, add)
	}
}
