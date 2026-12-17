package localgit

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestExplicitRefVsTrackedWorktree(t *testing.T) {
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("git %s: %s: %v", args, b, e)
		}
	}
	put := func(name, body string) {
		t.Helper()
		if e := os.WriteFile(filepath.Join(repo, name), []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
	}
	git("init", "-q")
	put("readme", "before\n")
	git("add", "readme")
	git("commit", "-qm", "first")
	put("readme", "after\n")
	put("untracked", "private\n")
	ctx := context.Background()
	git("config", "diff.relative", "true")
	sub := filepath.Join(repo, "sub")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	nested, e := New(sub, "", Worktree).Load(ctx)
	if e != nil || len(nested.Files) != 1 || nested.Files[0].Path != "readme" {
		t.Fatalf("wrong repo coverage from subdir: %v %+v", e, nested)
	}

	pr, err := New(repo, "HEAD", "HEAD").Load(ctx)
	if err != nil || len(pr.Files) != 0 {
		t.Fatalf("empty commit comparison replaced with worktree: %v", err)
	}
	pr, err = New(repo, "no-such-revision", "HEAD").Load(ctx)
	if err == nil || pr != nil {
		t.Fatal("invalid explicit ref must fail")
	}
	pr, err = New(repo, "", Worktree).Load(ctx)
	if err != nil || len(pr.Files) != 1 || pr.Files[0].Path != "readme" || !strings.Contains(pr.Files[0].Patch, "+after") || pr.HeadRef != Worktree {
		t.Fatalf("wrong tracked worktree: %+v %v", pr, err)
	}
}
