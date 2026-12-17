package review

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mohitpalsingh/ai-ded-pr/internal/core/models"
)

func StatePath(pr *models.PullRequest) string {
	home, _ := os.UserHomeDir()
	// Length prefixes keep path, status, and patch boundaries unambiguous.
	// Don't migrate the old head-only key: it cannot prove review identity.
	h := sha256.New()
	var prefix [8]byte
	field := func(s string) {
		binary.LittleEndian.PutUint64(prefix[:], uint64(len(s)))
		h.Write(prefix[:])
		io.WriteString(h, s)
	}
	for _, s := range []string{"review-snapshot-v1", pr.Host, pr.Owner, pr.Repo, pr.URL, strconv.Itoa(pr.Number), pr.BaseRef, pr.HeadRef, pr.BaseSHA, pr.HeadSHA} {
		field(s)
	}
	for _, f := range pr.Files {
		field(f.Path)
		field(f.OldPath)
		field(f.Status)
		field(strconv.Itoa(f.Additions))
		field(strconv.Itoa(f.Deletions))
		field(strconv.FormatBool(f.PatchUnavailable))
		field(strconv.FormatBool(f.PatchPartial))
		field(strconv.FormatBool(f.Binary))
		field(f.Patch)
	}
	dir := filepath.Join(home, ".cache", "ai-pr-review", "state")
	return filepath.Join(dir, hex.EncodeToString(h.Sum(nil))+".json")
}

// stateVersion 2: pre-v2 summaries could contain bullets silently clipped by
// the old 160-char rationale cap (and the legacy Notes->Summaries alias served
// that same era), so they are dropped once on load and regenerate cleanly.
const stateVersion = 2

type State struct {
	snapshot  *models.PullRequest
	path      string
	Version   int               `json:"version,omitempty"`
	Done      map[string]bool   `json:"done"`
	Skipped   map[string]bool   `json:"skipped"`
	Notes     map[string]string `json:"notes"`
	Summaries map[string]string `json:"summaries,omitempty"`
}

func LoadState(pr *models.PullRequest) *State {
	st := &State{Done: map[string]bool{}, Skipped: map[string]bool{}, Notes: map[string]string{}}
	st.snapshot, st.path = pr, StatePath(pr)
	b, err := os.ReadFile(st.path)
	if err != nil {
		return st
	}
	if err := json.Unmarshal(b, st); err != nil {
		return &State{snapshot: pr, path: st.path, Done: map[string]bool{}, Skipped: map[string]bool{}, Notes: map[string]string{}}
	}
	if st.Version < stateVersion {
		st.Summaries = nil
	}
	if st.Done == nil {
		st.Done = map[string]bool{}
	}
	if st.Skipped == nil {
		st.Skipped = map[string]bool{}
	}
	if st.Notes == nil {
		st.Notes = map[string]string{}
	}
	return st
}

// SaveState atomically replaces the snapshot. An interrupted write preserves
// the last complete review; errors reach the UI rather than implying a save.
func SaveState(pr *models.PullRequest, st *State) error {
	st.Version = stateVersion
	path := st.path
	if st.snapshot != pr || path == "" {
		path = StatePath(pr)
		st.snapshot, st.path = pr, path
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".review-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(b); err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}

// Apply restores statuses and persisted per-file summaries onto a plan so
// summaries are generated once and never recalculated.
func ApplyState(plan *models.ReviewPlan, st *State) {
	if plan == nil || st == nil {
		return
	}
	for i := range plan.Steps {
		if st.Done[plan.Steps[i].Path] {
			plan.Steps[i].Status = models.StatusDone
		} else if st.Skipped[plan.Steps[i].Path] {
			plan.Steps[i].Status = models.StatusSkipped
		}
		if s, ok := st.Summaries[plan.Steps[i].Path]; ok && strings.TrimSpace(s) != "" {
			plan.Steps[i].Rationale = s
		}
	}
}
