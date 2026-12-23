package review

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/mohitpalsingh/ai-ded-pr/internal/core/models"
	"github.com/mohitpalsingh/ai-ded-pr/internal/modelsvc"
)

// TestLiveReview exercises the production planner without any saved summaries.
func TestLiveReview(t *testing.T) {
	path := os.Getenv("REVIEW_EVAL_MODEL")
	if path == "" {
		t.Skip("set REVIEW_EVAL_MODEL for live inference")
	}
	start := time.Now()
	p := NewPlanner(nil, nil)
	if path != "builtin" {
		s, err := modelsvc.StartServer(context.Background(), "llama-server", path, 18986, 8192, false)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Stop()
		t.Log("startup", time.Since(start))
		p.Client = s.Client()
	}
	cases := []struct{ path, patch, fact, query string }{
		{"checkout/retry.go", "-return attempt <= 3\n+return attempt < 3", "3|three|third", "where is retry behavior implemented?"},
		{"checkout/retry_test.go", "-require.True(t, allowed(3))\n+require.False(t, allowed(3))", "false|deni|reject|disallow|fail", "which test covers retry limits?"},
		{"cache/store.py", "-ttl_seconds = 60\n+ttl_seconds = 3600", "3600|hour", "where is cache expiry configured?"},
		{"db/users.sql", "-CREATE INDEX email_idx ON users(email);\n+CREATE UNIQUE INDEX email_idx ON users(email);", "uniqu|duplic", "which migration changes email constraints?"},
		{"api/upload.ts", "-const maxBytes = 1024\n+const maxBytes = 4096", "4096|4 ?k|quadrupl", "where is the upload limit?"},
		{"worker/pool.go", "-const concurrency = 16\n+const concurrency = 2", "\\b2\\b|two", "where is worker parallelism set?"},
	}
	var all models.PullRequest
	for _, c := range cases {
		all.Files = append(all.Files, models.ChangedFile{Path: c.path, Patch: c.patch, Status: "modified", Additions: 1, Deletions: 1})
	}
	var hits, exact, assisted, literal int
	times := map[string][]time.Duration{}
	for run := 1; run <= 3; run++ {
		for i := 0; i < len(cases); i += 2 {
			pr := models.PullRequest{Title: "Update service defaults", Files: all.Files[i : i+2]}
			start = time.Now()
			plan, err := p.Plan(context.Background(), &pr)
			if err != nil {
				t.Fatal(err)
			}
			elapsed := time.Since(start)
			times["plan"] = append(times["plan"], elapsed)
			t.Logf("plan %d %d %dus", run, i, elapsed.Microseconds())
			if len(plan.Steps) != 2 {
				t.Error("wrong coverage")
			}
			for _, c := range cases[i : i+2] {
				found := false
				for _, step := range plan.Steps {
					if step.Path != c.path {
						continue
					}
					found = true
					assertCanonical(t, c.path, step.Rationale)
					if c.path == "checkout/retry.go" && regexp.MustCompile(`(?i)returns? (?:the )?(?:value )?[0-9]+`).MatchString(step.Rationale) {
						t.Errorf("numeric return claimed for boolean comparison: %s", step.Rationale)
					}
					hit := regexp.MustCompile("(?i)" + c.fact).MatchString(step.Rationale)
					if hit {
						hits++
					}
					if step.ModelAssisted {
						assisted++
					}
					t.Logf("%s ai=%t fact=%t %q", step.Path, step.ModelAssisted, hit, step.Rationale)
				}
				if !found {
					t.Error("missing", c.path)
				}
			}
		}
		for _, c := range cases {
			for _, q := range []string{c.query, filepath.Base(c.path)} {
				start = time.Now()
				got := p.Search(context.Background(), &all, q)
				elapsed := time.Since(start)
				if len(got) == 1 && got[0] == c.path {
					if q == c.query {
						exact++
					} else {
						literal++
					}
				}
				kind := "search"
				if q != c.query {
					kind = "literal"
				}
				times[kind] = append(times[kind], elapsed)
				t.Logf("%s %d %s %dus exact=%t %q", kind, run, c.path, elapsed.Microseconds(), len(got) == 1 && got[0] == c.path, got)
			}
		}
	}
	for kind, samples := range times {
		slices.Sort(samples)
		n := len(samples)
		t.Logf("%s median=%v max=%v", kind, (samples[(n-1)/2]+samples[n/2])/2, samples[n-1])
	}
	t.Logf("of 18 each: assisted=%d fact_mentions=%d exact_search=%d literal=%d", assisted, hits, exact, literal)
	if path != "builtin" && assisted == 0 {
		t.Error("all plans fell back")
	}
}
