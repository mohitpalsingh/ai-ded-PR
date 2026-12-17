package diff

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/mohitpalsingh/ai-ded-pr/internal/core/models"
)

var hunkRe = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@(.*)$`)

// ParsePatch parses a unified-diff patch (one file) into hunks.
func ParsePatch(patch string) []models.Hunk {
	var hunks []models.Hunk
	var cur *models.Hunk
	oldNum, newNum := 0, 0
	for raw := range strings.Lines(patch) {
		line := trimLineEnding(raw)
		m := hunkRe.FindStringSubmatch(line)
		if m != nil {
			if cur != nil {
				hunks = append(hunks, *cur)
			}
			oc := 1
			nc := 1
			if m[2] != "" {
				fmt.Sscan(m[2], &oc)
			}
			if m[4] != "" {
				fmt.Sscan(m[4], &nc)
			}
			fmt.Sscan(m[1], &oldNum)
			fmt.Sscan(m[3], &newNum)
			cur = &models.Hunk{
				OldStart: oldNum,
				OldCount: oc,
				NewStart: newNum,
				NewCount: nc,
				Header:   strings.TrimSpace(m[5]),
			}
			continue
		}
		if cur == nil {
			continue
		}
		if line == "" {
			// treat as context? skip trailing empties
			continue
		}
		prefix := line[:1]
		content := ""
		if len(line) > 1 {
			content = line[1:]
		}
		switch prefix {
		case " ":
			cur.Lines = append(cur.Lines, models.DiffLine{Type: models.DiffContext, OldNum: oldNum, NewNum: newNum, Content: content})
			oldNum++
			newNum++
		case "+":
			cur.Lines = append(cur.Lines, models.DiffLine{Type: models.DiffAdd, NewNum: newNum, Content: content})
			newNum++
		case "-":
			cur.Lines = append(cur.Lines, models.DiffLine{Type: models.DiffRemove, OldNum: oldNum, Content: content})
			oldNum++
		case "\\":
			// "\ No newline at end of file"
			continue
		}
	}
	if cur != nil {
		hunks = append(hunks, *cur)
	}
	return hunks
}

// ParseUnifiedDiff parses the output of `git diff` / unified diff into changed files.
func ParseUnifiedDiff(text string) []models.ChangedFile {
	var files []models.ChangedFile
	var cur *models.ChangedFile
	var patchLines []string
	inHunk := false
	flush := func() {
		if cur == nil {
			return
		}
		cur.Patch = strings.Join(patchLines, "\n")
		cur.Hunks = ParsePatch(cur.Patch)
		recomputeStats(cur)
		files = append(files, *cur)
		cur = nil
		patchLines = nil
	}

	for raw := range strings.Lines(text) {
		line := trimLineEnding(raw)
		if header, ok := strings.CutPrefix(line, "diff --git "); ok {
			flush()
			inHunk = false
			if oldPath, newPath, ok := gitHeaderPaths(header); ok {
				cur = &models.ChangedFile{Path: newPath, OldPath: oldPath, Status: "modified"}
				patchLines = []string{line}
			}
			continue
		}
		if cur == nil {
			continue
		}
		if strings.HasPrefix(line, "@@") {
			inHunk = true
		}
		if inHunk {
			// A deleted line can begin with "--- a/", and an added line
			// with "+++ b/". Neither is file metadata inside a hunk.
			if line != "" && (line[0] == '@' || line[0] == ' ' || line[0] == '+' || line[0] == '-' || line[0] == '\\') {
				patchLines = append(patchLines, line)
			}
			continue
		}
		// meta
		if strings.HasPrefix(line, "new file mode") {
			cur.Status = "added"
			patchLines = append(patchLines, line)
			continue
		}
		if strings.HasPrefix(line, "deleted file mode") {
			cur.Status = "deleted"
			patchLines = append(patchLines, line)
			continue
		}
		if strings.HasPrefix(line, "rename from ") {
			if path, ok := gitPath(strings.TrimPrefix(line, "rename from ")); ok {
				cur.OldPath = path
			}
			cur.Status = "renamed"
			patchLines = append(patchLines, line)
			continue
		}
		if strings.HasPrefix(line, "rename to ") {
			if path, ok := gitPath(strings.TrimPrefix(line, "rename to ")); ok {
				cur.Path = path
			}
			patchLines = append(patchLines, line)
			continue
		}
		if path, ok := strings.CutPrefix(line, "--- "); ok {
			if p, ok := gitSidePath(path, "a/"); ok {
				cur.OldPath = p
			}
			patchLines = append(patchLines, line)
			continue
		}
		if path, ok := strings.CutPrefix(line, "+++ "); ok {
			if p, ok := gitSidePath(path, "b/"); ok {
				cur.Path = p
			}
			patchLines = append(patchLines, line)
			continue
		}
		if strings.HasPrefix(line, "index ") || strings.HasPrefix(line, "old mode") ||
			strings.HasPrefix(line, "new mode") || strings.HasPrefix(line, "similarity index") ||
			strings.HasPrefix(line, "Binary files") {
			if strings.HasPrefix(line, "Binary files") {
				cur.Binary = true
			}
			patchLines = append(patchLines, line)
			continue
		}
	}
	flush()
	// Language detection
	for i := range files {
		files[i].Language = LanguageFromPath(files[i].Path)
	}
	return files
}

func trimLineEnding(s string) string {
	// Match bufio.ScanLines for CRLF without imposing a maximum line size.
	return strings.TrimSuffix(strings.TrimSuffix(s, "\n"), "\r")
}

// gitHeaderPaths parses Git's diff header. Git quotes unusual path bytes,
// but ordinary spaces are left bare. Rename and patch headers provide the
// authoritative paths if an unquoted rename header is ambiguous.
func gitHeaderPaths(s string) (oldPath, newPath string, ok bool) {
	var oldRaw, newRaw string
	switch {
	case strings.HasPrefix(s, `"`):
		q, err := strconv.QuotedPrefix(s)
		if err != nil || !strings.HasPrefix(s[len(q):], " ") {
			return "", "", false
		}
		oldRaw, newRaw = q, s[len(q)+1:]
	default:
		i := strings.Index(s, ` "b/`)
		if i < 0 {
			// Prefer the midpoint if the two paths match, including paths
			// that themselves contain a literal " b/" substring.
			mid := (len(s) - 1) / 2
			if mid >= 2 && len(s)%2 == 1 && strings.HasPrefix(s[mid:], " b/") && s[2:mid] == s[mid+3:] {
				i = mid
			} else {
				i = strings.LastIndex(s, " b/")
			}
		}
		if i < 0 {
			return "", "", false
		}
		oldRaw, newRaw = s[:i], s[i+1:]
	}
	oldPath, oldOK := gitSidePath(oldRaw, "a/")
	newPath, newOK := gitSidePath(newRaw, "b/")
	return oldPath, newPath, oldOK && newOK
}

func gitSidePath(raw, side string) (string, bool) {
	// ---/+++ headers can carry a trailing tab separator. Literal tabs in
	// a filename are escaped inside quotes by Git.
	raw, _, _ = strings.Cut(raw, "\t")
	path, ok := gitPath(raw)
	if !ok {
		return "", false
	}
	path, ok = strings.CutPrefix(path, side)
	return path, ok && path != ""
}

func gitPath(raw string) (string, bool) {
	if raw == "" {
		return "", false
	}
	if raw[0] != '"' {
		return raw, true
	}
	path, err := strconv.Unquote(raw)
	return path, err == nil && path != ""
}

func recomputeStats(f *models.ChangedFile) {
	add, del := 0, 0
	for _, h := range f.Hunks {
		for _, l := range h.Lines {
			switch l.Type {
			case models.DiffAdd:
				add++
			case models.DiffRemove:
				del++
			}
		}
	}
	f.Additions = add
	f.Deletions = del
}

var extLang = map[string]string{
	".go":    "Go",
	".py":    "Python",
	".js":    "JavaScript",
	".ts":    "TypeScript",
	".tsx":   "TypeScript",
	".rs":    "Rust",
	".java":  "Java",
	".kt":    "Kotlin",
	".c":     "C",
	".h":     "C",
	".cpp":   "C++",
	".cc":    "C++",
	".rb":    "Ruby",
	".swift": "Swift",
	".md":    "Markdown",
	".json":  "JSON",
	".yaml":  "YAML",
	".yml":   "YAML",
	".sh":    "Shell",
}

func LanguageFromPath(p string) string {
	i := strings.LastIndex(p, ".")
	if i < 0 {
		return ""
	}
	if v, ok := extLang[strings.ToLower(p[i:])]; ok {
		return v
	}
	return ""
}
