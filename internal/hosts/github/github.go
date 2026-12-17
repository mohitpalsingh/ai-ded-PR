package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/mohitpalsingh/ai-ded-pr/internal/core/diff"
	"github.com/mohitpalsingh/ai-ded-pr/internal/core/models"
	"github.com/mohitpalsingh/ai-ded-pr/internal/hosts"
)

type Client struct {
	Token   string
	HTTP    *http.Client
	BaseURL string
}

func New(token string) *Client {
	if token == "" {
		token = os.Getenv("GITHUB_TOKEN")
		if token == "" {
			token = os.Getenv("GH_TOKEN")
		}
	}
	return &Client{Token: token, HTTP: http.DefaultClient, BaseURL: "https://api.github.com"}
}

func (c *Client) Name() string { return "github" }

type ghUser struct {
	Login string `json:"login"`
}

type ghRef struct {
	Ref string `json:"ref"`
	SHA string `json:"sha"`
}

type ghPR struct {
	ChangedFiles *int   `json:"changed_files"`
	Number       int    `json:"number"`
	Title        string `json:"title"`
	Body         string `json:"body"`
	User         ghUser `json:"user"`
	Base         ghRef  `json:"base"`
	Head         ghRef  `json:"head"`
	HTMLURL      string `json:"html_url"`
}

type ghFile struct {
	Filename         string `json:"filename"`
	PreviousFilename string `json:"previous_filename"`
	Status           string `json:"status"`
	Additions        int    `json:"additions"`
	Deletions        int    `json:"deletions"`
	Patch            string `json:"patch"`
}

func (c *Client) do(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", c.BaseURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ai-ded-pr")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read GitHub response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("github %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	return b, nil
}

func (c *Client) LoadPR(ctx context.Context, ref hosts.PRRef) (*models.PullRequest, error) {
	owner, repo := ref.Owner, ref.Repo
	if owner == "" || repo == "" {
		o, r, n, err := parseRef(ref)
		if err != nil {
			return nil, err
		}
		owner, repo = o, r
		ref.Number = n
	}
	path := fmt.Sprintf("/repos/%s/%s/pulls/%d", owner, repo, ref.Number)
	b, err := c.do(ctx, path)
	if err != nil {
		return nil, err
	}
	var pr ghPR
	if err := json.Unmarshal(b, &pr); err != nil {
		return nil, err
	}
	// The REST endpoint exposes at most 3,000 files. Never offer a partial
	// manifest as a complete review. Count the files and reject duplicates:
	// the PR or its ordering may have changed between page requests.
	const limit, perPage = 3000, 100
	if pr.Head.SHA == "" || pr.Base.SHA == "" {
		return nil, fmt.Errorf("GitHub did not identify both revisions; cannot verify review snapshot")
	}
	if pr.ChangedFiles == nil || *pr.ChangedFiles < 0 {
		return nil, fmt.Errorf("GitHub did not report a valid changed-file count; cannot verify review coverage")
	}
	want := *pr.ChangedFiles
	if want > limit {
		return nil, fmt.Errorf("PR has %d changed files; GitHub's PR files API exposes at most %d. Review the base and head in a local clone instead", want, limit)
	}
	var ghFiles []ghFile
	seen := make(map[string]bool, want)
	for page := 1; len(ghFiles) < want; page++ {
		fb, err := c.do(ctx, fmt.Sprintf("%s/files?per_page=%d&page=%d", path, perPage, page))
		if err != nil {
			return nil, fmt.Errorf("GitHub files page %d: %w", page, err)
		}
		var batch []ghFile
		if err := json.Unmarshal(fb, &batch); err != nil {
			return nil, fmt.Errorf("GitHub files page %d: %w", page, err)
		}
		if len(batch) != min(perPage, want-len(ghFiles)) {
			return nil, fmt.Errorf("incomplete or changing PR: expected %d files, received %d through page %d; reload the review", want, len(ghFiles)+len(batch), page)
		}
		for _, f := range batch {
			if f.Filename == "" || seen[f.Filename] {
				return nil, fmt.Errorf("invalid or duplicate path on GitHub files page %d; reload the review", page)
			}
			seen[f.Filename] = true
		}
		ghFiles = append(ghFiles, batch...)
	}
	// The files endpoint addresses a live PR, not an immutable revision.
	// Check both refs again before attaching the manifest to this snapshot.
	if want > 0 {
		raw, err := c.do(ctx, path)
		if err != nil {
			return nil, fmt.Errorf("verify GitHub review snapshot: %w", err)
		}
		var latest ghPR
		if err := json.Unmarshal(raw, &latest); err != nil {
			return nil, err
		}
		if latest.Base.SHA != pr.Base.SHA || latest.Head.SHA != pr.Head.SHA || latest.ChangedFiles == nil || *latest.ChangedFiles != want {
			return nil, fmt.Errorf("PR changed during loading; reload the review")
		}
	}
	prm := &models.PullRequest{
		Host:    "github",
		Owner:   owner,
		Repo:    repo,
		Number:  pr.Number,
		Title:   pr.Title,
		Body:    pr.Body,
		Author:  pr.User.Login,
		BaseRef: pr.Base.Ref,
		HeadRef: pr.Head.Ref,
		BaseSHA: pr.Base.SHA,
		HeadSHA: pr.Head.SHA,
		URL:     pr.HTMLURL,
	}
	for _, gf := range ghFiles {
		cf := models.ChangedFile{
			Path:             gf.Filename,
			OldPath:          gf.PreviousFilename,
			Status:           gf.Status,
			Additions:        gf.Additions,
			Deletions:        gf.Deletions,
			Patch:            gf.Patch,
			PatchUnavailable: gf.Patch == "",
			Language:         diff.LanguageFromPath(gf.Filename),
		}
		if gf.Patch != "" {
			cf.Hunks = diff.ParsePatch(gf.Patch)
			add, del := 0, 0
			for _, h := range cf.Hunks {
				for _, l := range h.Lines {
					switch l.Type {
					case models.DiffAdd:
						add++
					case models.DiffRemove:
						del++
					}
				}
			}
			cf.PatchPartial = add != gf.Additions || del != gf.Deletions || len(cf.Hunks) == 0
		}
		prm.Files = append(prm.Files, cf)
		prm.TotalAdd += cf.Additions
		prm.TotalDel += cf.Deletions
	}
	return prm, nil
}

var prURLRe = regexp.MustCompile(`^/([A-Za-z0-9._-]+)/([A-Za-z0-9._-]+)/pull/([0-9]+)(?:/(?:files|commits|changes))?/?$`)

func ParsePRURL(raw string) (owner, repo string, number int, err error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") || u.User != nil || u.RawPath != "" {
		return "", "", 0, fmt.Errorf("expected an https://github.com/owner/repo/pull/number URL")
	}
	m := prURLRe.FindStringSubmatch(u.Path)
	if m == nil || m[1] == "." || m[1] == ".." || m[2] == "." || m[2] == ".." {
		return "", "", 0, fmt.Errorf("not a GitHub pull request URL")
	}
	n, err := strconv.Atoi(m[3])
	if err != nil || n <= 0 {
		return "", "", 0, fmt.Errorf("invalid pull request number")
	}
	return m[1], m[2], n, nil
}

func parseRef(ref hosts.PRRef) (string, string, int, error) {
	if ref.URL != "" {
		o, r, n, err := ParsePRURL(ref.URL)
		if err == nil {
			return o, r, n, nil
		}
	}
	if ref.Number > 0 {
		// owner/repo maybe in URL query? fallback
	}
	return "", "", 0, fmt.Errorf("could not resolve github ref")
}

// MakeRefFromURL builds a PRRef from a URL.
func MakeRefFromURL(raw string) (hosts.PRRef, error) {
	o, r, n, err := ParsePRURL(raw)
	if err != nil {
		return hosts.PRRef{}, err
	}
	return hosts.PRRef{Owner: o, Repo: r, Number: n, URL: raw}, nil
}
