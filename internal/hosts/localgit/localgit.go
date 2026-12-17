package localgit

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/mohitpalsingh/ai-ded-pr/internal/core/diff"
	"github.com/mohitpalsingh/ai-ded-pr/internal/core/models"
	"github.com/mohitpalsingh/ai-ded-pr/internal/hosts"
)

// Worktree is not a valid Git ref, so it cannot shadow a branch name.
const Worktree = ":worktree"

type Adapter struct {
	RepoPath string
	Base     string
	Head     string
}

func New(repoPath, base, head string) *Adapter {
	if base == "" {
		if head == Worktree {
			base = "HEAD"
		} else {
			base = "HEAD~1"
		}
	}
	if head == "" {
		head = "HEAD"
	}
	return &Adapter{RepoPath: repoPath, Base: base, Head: head}
}

func (a *Adapter) Name() string { return "local" }

func (a *Adapter) Load(ctx context.Context) (*models.PullRequest, error) {
	// A path inside a checkout means the whole repo. Don't let a user's
	// diff.relative setting limit both the patch and its coverage check.
	root, err := gitOut(ctx, a.RepoPath, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, fmt.Errorf("not a Git working tree: %s", a.RepoPath)
	}
	repoPath := strings.TrimSuffix(root, "\n")
	baseSHA, err := resolveCommit(ctx, repoPath, a.Base)
	if err != nil {
		return nil, err
	}
	headSHA := baseSHA
	comparison := baseSHA
	title := fmt.Sprintf("Tracked worktree changes against %s", short(a.Base))
	if a.Head != Worktree {
		headSHA, err = resolveCommit(ctx, repoPath, a.Head)
		if err != nil {
			return nil, err
		}
		comparison = baseSHA + "..." + headSHA
		title = fmt.Sprintf("Local diff %s...%s", short(a.Base), short(a.Head))
	}
	args := []string{"diff", "--no-relative", "--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/", "--no-color", "--unified=3", comparison, "--"}
	out, err := gitOut(ctx, repoPath, args...)
	if err != nil {
		return nil, fmt.Errorf("cannot compare %s and %s: %w", a.Base, a.Head, err)
	}
	files := diff.ParseUnifiedDiff(out)
	// Verify exact path coverage independently of the human-readable patch
	// parser, including unusual names. Fail closed rather than review a subset.
	names, err := gitOut(ctx, repoPath, "diff", "--no-relative", "--no-ext-diff", "--no-textconv", "--name-only", "-z", comparison, "--")
	if err != nil {
		return nil, fmt.Errorf("could not validate local file manifest: %w", err)
	}
	present := make(map[string]bool, len(files))
	for _, f := range files {
		present[f.Path] = true
	}
	list := strings.Split(strings.TrimSuffix(names, "\x00"), "\x00")
	if names == "" {
		list = nil
	}
	if len(list) != len(files) || len(present) != len(files) {
		return nil, fmt.Errorf("local diff manifest mismatch; refusing a partial review")
	}
	for _, name := range list {
		if !present[name] {
			return nil, fmt.Errorf("local diff path %q was not represented correctly; refusing a partial review", name)
		}
	}
	pr := &models.PullRequest{
		Host:    "local",
		Owner:   "",
		Repo:    filepath.Base(repoPath),
		Number:  0,
		Title:   title,
		Body:    fmt.Sprintf("Local review for %s", repoPath),
		Author:  "local",
		BaseRef: a.Base,
		HeadRef: a.Head,
		BaseSHA: strings.TrimSpace(baseSHA),
		HeadSHA: strings.TrimSpace(headSHA),
		URL:     repoPath,
		Files:   files,
	}
	for _, f := range files {
		pr.TotalAdd += f.Additions
		pr.TotalDel += f.Deletions
	}
	return pr, nil
}

func (a *Adapter) LoadPR(ctx context.Context, ref hosts.PRRef) (*models.PullRequest, error) {
	return a.Load(ctx)
}

func gitOut(ctx context.Context, repo string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", repo}, args...)...)
	b, err := cmd.Output()
	return string(b), err
}

func resolveCommit(ctx context.Context, repo, ref string) (string, error) {
	s, err := gitOut(ctx, repo, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("cannot resolve Git ref %q: %w", ref, err)
	}
	return strings.TrimSpace(s), nil
}

func short(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}
