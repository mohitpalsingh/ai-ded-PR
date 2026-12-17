package github

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/mohitpalsingh/ai-ded-pr/internal/hosts"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Exercise the actual HTTP client and its pagination contract in memory.
func TestCoverage(t *testing.T) {
	for _, tc := range []struct {
		name    string
		n       int
		failure string
		pages   int
	}{
		{"zero", 0, "", 0}, {"single", 1, "", 1}, {"exact page", 100, "", 1}, {"two pages", 101, "", 2}, {"exact limit", 3000, "", 30},
		{"too many", 3001, "limit", 0}, {"count absent", 1, "missing", 0}, {"short page", 101, "short", 2}, {"failed second page", 101, "http", 2}, {"duplicate page", 101, "duplicate", 2}, {"head changed", 101, "changed", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pages, reads := 0, 0
			c := &Client{BaseURL: "https://example.invalid", HTTP: &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
				var obj any
				code := 200
				switch req.URL.Path {
				case "/repos/o/r/pulls/1":
					reads++
					h := "head"
					if tc.failure == "changed" && reads > 1 {
						h = "new-head"
					}
					meta := map[string]any{"number": 1, "head": map[string]string{"sha": h}, "base": map[string]string{"sha": "base"}}
					if tc.failure != "missing" {
						meta["changed_files"] = tc.n
					}
					obj = meta
				case "/repos/o/r/pulls/1/files":
					pages++
					if req.URL.Query().Get("page") != strconv.Itoa(pages) || req.URL.Query().Get("per_page") != "100" {
						t.Fatalf("unexpected page: %s", req.URL)
					}
					batch := []ghFile{}
					end := min(tc.n, pages*100)
					if tc.failure == "short" && pages == 2 {
						end--
					}
					for i := (pages - 1) * 100; i < end; i++ {
						id := i
						if tc.failure == "duplicate" && pages == 2 {
							id = 0
						}
						batch = append(batch, ghFile{Filename: fmt.Sprintf("file-%d", id), Status: "modified", Additions: 1})
					}
					if len(batch) > 1 {
						batch[0].Patch = "@@ -1,1 +1,1 @@\n-old\n+new"
						batch[0].Additions = 2
						batch[0].Deletions = 1
						batch[1].Patch = "@@ -0,0 +1 @@\n+new"
					}
					obj = batch
					if tc.failure == "http" && pages == 2 {
						code = 503
					}
				default:
					t.Fatalf("unexpected request: %s", req.URL)
				}
				body, _ := json.Marshal(obj)
				return &http.Response{StatusCode: code, Status: fmt.Sprint(code), Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(body)))}, nil
			})}}
			pr, err := c.LoadPR(context.Background(), hosts.PRRef{Owner: "o", Repo: "r", Number: 1})
			if pages != tc.pages {
				t.Fatalf("pages=%d want %d", pages, tc.pages)
			}
			if tc.failure != "" {
				if err == nil || pr != nil {
					t.Fatalf("partial manifest accepted: %v %v", pr, err)
				}
				return
			}
			if err != nil || pr == nil || len(pr.Files) != tc.n {
				t.Fatalf("missing files or wrong totals: %v", err)
			}
			if tc.n >= 100 && (!pr.Files[0].PatchPartial || pr.Files[1].PatchPartial) {
				t.Fatal("incomplete and complete patches misclassified")
			}
			if tc.n > 0 && (!pr.Files[tc.n-1].PatchUnavailable || pr.Files[tc.n-1].Binary) {
				t.Fatal("absent remote patch must not be called binary")
			}
		})
	}
}

func TestParsePRURL(t *testing.T) {
	for _, raw := range []string{"https://notgithub.com/o/r/pull/1", "https://example.org/github.com/o/r/pull/1", "https://github.com.evil.invalid/o/r/pull/1", "https://user@github.com/o/r/pull/1", "https://github.com/o/r/pull/1fake", "https://github.com/o/r/pull/0", "https://github.com/o/../pull/1", "https://github.com/o/r%2Fz/pull/1", "http://github.com/o/r/pull/1"} {
		if _, _, _, e := ParsePRURL(raw); e == nil {
			t.Errorf("accepted mistargeted URL %q", raw)
		}
	}
	for _, raw := range []string{"https://github.com/o/r/pull/1", "https://github.com/o/r/pull/1/files#diff-x"} {
		if o, r, n, e := ParsePRURL(raw); e != nil || o != "o" || r != "r" || n != 1 {
			t.Errorf("rejected valid URL %q: %v", raw, e)
		}
	}
}
