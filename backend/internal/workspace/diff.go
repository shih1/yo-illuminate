package workspace

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"yo-illuminate/backend/internal/types"
)

const (
	maxDiffLinesPerFile   = 3000
	maxTotalDiffLines     = 15000
	maxUntrackedFileBytes = 512 * 1024
)

var hunkHeaderRe = regexp.MustCompile(`^@@\s+-(\d+)(?:,(\d+))?\s+\+(\d+)(?:,(\d+))?\s+@@(.*)$`)

// DiffInput specifies how BuildDiff locates the git target to diff.
type DiffInput struct {
	WorkspaceID    string
	ConversationID string
	RepoCWD        string
	CommitSHA      string
	ContextLines   int
}

func runGitRaw(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg != "" {
			return stdout.String(), fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
		}
		return stdout.String(), fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return stdout.String(), nil
}

// ParseUnifiedDiff parses standard `git diff` / `git show --format=` output into structured files and hunks.
func ParseUnifiedDiff(raw string) ([]types.DiffFile, bool) {
	if strings.TrimSpace(raw) == "" {
		return []types.DiffFile{}, false
	}

	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var files []types.DiffFile
	var cur *types.DiffFile
	var curHunk *types.DiffHunk
	oldNum, newNum := 0, 0
	totalLines := 0
	fileLines := 0
	globalTruncated := false

	flushHunk := func() {
		if cur != nil && curHunk != nil {
			if curHunk.Lines == nil {
				curHunk.Lines = []types.DiffLine{}
			}
			cur.Hunks = append(cur.Hunks, *curHunk)
			curHunk = nil
		}
	}
	flushFile := func() {
		flushHunk()
		if cur != nil {
			if cur.Hunks == nil {
				cur.Hunks = []types.DiffHunk{}
			}
			if cur.Status == "" {
				cur.Status = "M"
			}
			files = append(files, *cur)
			cur = nil
		}
		fileLines = 0
	}

	for _, line := range lines {
		if strings.HasPrefix(line, "diff --git ") {
			flushFile()
			oldPath, newPath := parseDiffGitHeader(line)
			cur = &types.DiffFile{
				Path:    newPath,
				OldPath: oldPath,
				Status:  "M",
				Hunks:   []types.DiffHunk{},
			}
			if cur.OldPath == cur.Path {
				cur.OldPath = ""
			}
			continue
		}
		if cur == nil {
			continue
		}

		if curHunk == nil {
			switch {
			case strings.HasPrefix(line, "new file mode "):
				cur.Status = "A"
				cur.OldPath = ""
				continue
			case strings.HasPrefix(line, "deleted file mode "):
				cur.Status = "D"
				continue
			case strings.HasPrefix(line, "rename from "):
				cur.Status = "R"
				cur.OldPath = unquoteGitPath(strings.TrimPrefix(line, "rename from "))
				continue
			case strings.HasPrefix(line, "rename to "):
				cur.Status = "R"
				cur.Path = unquoteGitPath(strings.TrimPrefix(line, "rename to "))
				continue
			case strings.HasPrefix(line, "Binary files ") || line == "GIT binary patch":
				cur.Binary = true
				continue
			case strings.HasPrefix(line, "--- "):
				p := parseDiffPathLine(strings.TrimPrefix(line, "--- "))
				if p != "" && p != "/dev/null" && cur.OldPath == "" && p != cur.Path {
					cur.OldPath = p
				}
				continue
			case strings.HasPrefix(line, "+++ "):
				p := parseDiffPathLine(strings.TrimPrefix(line, "+++ "))
				if p != "" && p != "/dev/null" {
					cur.Path = p
				}
				continue
			}
		}

		if strings.HasPrefix(line, "@@ ") {
			if m := hunkHeaderRe.FindStringSubmatch(line); len(m) >= 5 {
				flushHunk()
				oldStart, _ := strconv.Atoi(m[1])
				oldCount := 1
				if m[2] != "" {
					oldCount, _ = strconv.Atoi(m[2])
				}
				newStart, _ := strconv.Atoi(m[3])
				newCount := 1
				if m[4] != "" {
					newCount, _ = strconv.Atoi(m[4])
				}
				oldNum = oldStart
				newNum = newStart
				curHunk = &types.DiffHunk{
					Header:   line,
					OldStart: oldStart,
					OldLines: oldCount,
					NewStart: newStart,
					NewLines: newCount,
					Lines:    []types.DiffLine{},
				}
				continue
			}
		}

		if curHunk == nil {
			continue
		}

		if strings.HasPrefix(line, `\ No newline at end of file`) {
			continue
		}

		if line == "" {
			// Trailing newline after split or empty context line inside hunk.
			continue
		}

		prefix := line[0]
		text := line[1:]

		switch prefix {
		case '+':
			cur.Insertions++
			if totalLines >= maxTotalDiffLines || fileLines >= maxDiffLinesPerFile {
				cur.Truncated = true
				if totalLines >= maxTotalDiffLines {
					globalTruncated = true
				}
				newNum++
				continue
			}
			curHunk.Lines = append(curHunk.Lines, types.DiffLine{
				Type:   "add",
				NewNum: newNum,
				Text:   text,
			})
			newNum++
			fileLines++
			totalLines++
		case '-':
			cur.Deletions++
			if totalLines >= maxTotalDiffLines || fileLines >= maxDiffLinesPerFile {
				cur.Truncated = true
				if totalLines >= maxTotalDiffLines {
					globalTruncated = true
				}
				oldNum++
				continue
			}
			curHunk.Lines = append(curHunk.Lines, types.DiffLine{
				Type:   "del",
				OldNum: oldNum,
				Text:   text,
			})
			oldNum++
			fileLines++
			totalLines++
		case ' ':
			if totalLines >= maxTotalDiffLines || fileLines >= maxDiffLinesPerFile {
				cur.Truncated = true
				if totalLines >= maxTotalDiffLines {
					globalTruncated = true
				}
				oldNum++
				newNum++
				continue
			}
			curHunk.Lines = append(curHunk.Lines, types.DiffLine{
				Type:   "ctx",
				OldNum: oldNum,
				NewNum: newNum,
				Text:   text,
			})
			oldNum++
			newNum++
			fileLines++
			totalLines++
		}
	}

	flushFile()
	if files == nil {
		files = []types.DiffFile{}
	}
	return files, globalTruncated
}

func parseDiffGitHeader(line string) (string, string) {
	rest := strings.TrimPrefix(line, "diff --git ")
	// Handle quoted paths or standard `a/path b/path`.
	parts := splitTwoGitPaths(rest)
	if len(parts) == 2 {
		return stripABPrefix(unquoteGitPath(parts[0]), "a/"), stripABPrefix(unquoteGitPath(parts[1]), "b/")
	}
	fields := strings.Fields(rest)
	if len(fields) >= 2 {
		return stripABPrefix(fields[0], "a/"), stripABPrefix(fields[len(fields)-1], "b/")
	}
	return "", rest
}

func splitTwoGitPaths(s string) []string {
	var out []string
	i := 0
	n := len(s)
	for i < n {
		for i < n && s[i] == ' ' {
			i++
		}
		if i >= n {
			break
		}
		if s[i] == '"' {
			start := i
			i++
			for i < n {
				if s[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if s[i] == '"' {
					i++
					break
				}
				i++
			}
			out = append(out, s[start:i])
		} else {
			// Look for ` b/` delimiter when unquoted paths might contain spaces.
			if len(out) == 0 {
				if idx := strings.Index(s[i:], " b/"); idx > 0 {
					out = append(out, s[i:i+idx])
					out = append(out, s[i+idx+1:])
					break
				}
			}
			start := i
			for i < n && s[i] != ' ' {
				i++
			}
			out = append(out, s[start:i])
		}
	}
	return out
}

func parseDiffPathLine(raw string) string {
	s := strings.TrimSpace(raw)
	if tab := strings.IndexByte(s, '\t'); tab >= 0 {
		s = s[:tab]
	}
	s = unquoteGitPath(s)
	if s == "/dev/null" {
		return s
	}
	s = stripABPrefix(s, "a/")
	s = stripABPrefix(s, "b/")
	return s
}

func stripABPrefix(p, prefix string) string {
	return strings.TrimPrefix(p, prefix)
}

func unquoteGitPath(p string) string {
	if len(p) >= 2 && p[0] == '"' && p[len(p)-1] == '"' {
		if u, err := strconv.Unquote(p); err == nil {
			return u
		}
	}
	return p
}

func synthesizeUntrackedFiles(dir string, existing map[string]bool) ([]types.DiffFile, bool) {
	out, err := runGitRaw(dir, "ls-files", "--others", "--exclude-standard")
	if err != nil || strings.TrimSpace(out) == "" {
		return nil, false
	}

	var added []types.DiffFile
	anyTruncated := false
	for _, rel := range strings.Split(strings.TrimSpace(out), "\n") {
		rel = strings.TrimSpace(rel)
		if rel == "" || existing[rel] {
			continue
		}
		fullPath := filepath.Join(dir, rel)
		info, err := os.Stat(fullPath)
		if err != nil || info.IsDir() {
			continue
		}

		df := types.DiffFile{
			Path:      rel,
			Status:    "A",
			Untracked: true,
			Hunks:     []types.DiffHunk{},
		}

		if info.Size() > maxUntrackedFileBytes {
			df.Truncated = true
			anyTruncated = true
			added = append(added, df)
			continue
		}

		data, err := os.ReadFile(fullPath)
		if err != nil {
			continue
		}
		// Binary check: NUL byte in first 8KB.
		probeLen := len(data)
		if probeLen > 8192 {
			probeLen = 8192
		}
		if bytes.IndexByte(data[:probeLen], 0) >= 0 {
			df.Binary = true
			added = append(added, df)
			continue
		}

		text := strings.ReplaceAll(string(data), "\r\n", "\n")
		text = strings.TrimSuffix(text, "\n")
		var fileLines []string
		if text != "" {
			fileLines = strings.Split(text, "\n")
		}
		df.Insertions = len(fileLines)
		hunkLines := make([]types.DiffLine, 0, minInt(len(fileLines), maxDiffLinesPerFile))
		for idx, l := range fileLines {
			if idx >= maxDiffLinesPerFile {
				df.Truncated = true
				anyTruncated = true
				break
			}
			hunkLines = append(hunkLines, types.DiffLine{
				Type:   "add",
				NewNum: idx + 1,
				Text:   l,
			})
		}
		if len(hunkLines) > 0 {
			df.Hunks = []types.DiffHunk{{
				Header:   fmt.Sprintf("@@ -0,0 +1,%d @@ (new file)", len(fileLines)),
				OldStart: 0,
				OldLines: 0,
				NewStart: 1,
				NewLines: len(fileLines),
				Lines:    hunkLines,
			}}
		}
		added = append(added, df)
	}
	return added, anyTruncated
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// BuildDiff computes a structured GitHub-style DiffResponse for a workspace, commit, or live git repo.
func (m *Manager) BuildDiff(in DiffInput) types.DiffResponse {
	ctxLines := in.ContextLines
	if ctxLines <= 0 || ctxLines > 20 {
		ctxLines = 3
	}
	uFlag := fmt.Sprintf("-U%d", ctxLines)

	// 1. Resolve workspace if requested by WorkspaceID or ConversationID.
	var ws *types.Workspace
	if m != nil && (strings.TrimSpace(in.WorkspaceID) != "" || strings.TrimSpace(in.ConversationID) != "") {
		if list, err := m.List(); err == nil {
			wsID := strings.TrimSpace(in.WorkspaceID)
			convID := strings.TrimSpace(in.ConversationID)
			for i := range list {
				cand := list[i]
				if wsID != "" && cand.ID == wsID {
					ws = &cand
					break
				}
				if wsID == "" && convID != "" && cand.ConversationID == convID {
					ws = &cand
					break
				}
			}
		}
	}

	if ws != nil {
		switch ws.Status {
		case StatusIsolated, StatusConflict:
			if st, err := os.Stat(ws.WorktreePath); err == nil && st.IsDir() {
				raw, err := runGitRaw(ws.WorktreePath, "diff", "--no-color", "--no-ext-diff", "-M", uFlag, ws.BaseBranch)
				if err != nil {
					return types.DiffResponse{
						OK:              false,
						Source:          "workspace",
						Repo:            ws.Repo,
						BaseRef:         ws.BaseBranch,
						HeadRef:         ws.Branch,
						WorkspaceID:     ws.ID,
						WorkspaceStatus: ws.Status,
						Files:           []types.DiffFile{},
						Error:           err.Error(),
					}
				}
				files, truncated := ParseUnifiedDiff(raw)
				seen := make(map[string]bool, len(files))
				for _, f := range files {
					seen[f.Path] = true
				}
				if untracked, uTrunc := synthesizeUntrackedFiles(ws.WorktreePath, seen); len(untracked) > 0 {
					files = append(files, untracked...)
					truncated = truncated || uTrunc
				}
				return finalizeDiffResponse(types.DiffResponse{
					OK:              true,
					Source:          "workspace",
					Repo:            ws.Repo,
					BaseRef:         ws.BaseBranch,
					HeadRef:         ws.Branch,
					WorkspaceID:     ws.ID,
					WorkspaceStatus: ws.Status,
					Truncated:       truncated,
					Files:           files,
				})
			}
		case StatusShipped:
			if ws.ShippedCommit != "" && ws.RepoRoot != "" {
				raw, err := runGitRaw(ws.RepoRoot, "show", "--no-color", "--no-ext-diff", "-M", "--format=", uFlag, ws.ShippedCommit)
				if err != nil {
					return types.DiffResponse{
						OK:              false,
						Source:          "commit",
						Repo:            ws.Repo,
						BaseRef:         ws.BaseBranch,
						HeadRef:         ws.ShippedCommit,
						WorkspaceID:     ws.ID,
						WorkspaceStatus: ws.Status,
						Files:           []types.DiffFile{},
						Error:           err.Error(),
					}
				}
				files, truncated := ParseUnifiedDiff(raw)
				return finalizeDiffResponse(types.DiffResponse{
					OK:              true,
					Source:          "commit",
					Repo:            ws.Repo,
					BaseRef:         ws.BaseBranch,
					HeadRef:         ws.ShippedCommit,
					WorkspaceID:     ws.ID,
					WorkspaceStatus: ws.Status,
					Truncated:       truncated,
					Files:           files,
				})
			}
		case StatusDiscarded:
			return types.DiffResponse{
				OK:              true,
				Source:          "workspace",
				Repo:            ws.Repo,
				BaseRef:         ws.BaseBranch,
				HeadRef:         ws.Branch,
				WorkspaceID:     ws.ID,
				WorkspaceStatus: ws.Status,
				Files:           []types.DiffFile{},
			}
		}
	}

	// 2. Explicit commit diff.
	cwd := strings.TrimSpace(in.RepoCWD)
	sha := strings.TrimSpace(in.CommitSHA)
	if sha != "" && cwd != "" {
		raw, err := runGitRaw(cwd, "show", "--no-color", "--no-ext-diff", "-M", "--format=", uFlag, sha)
		if err != nil {
			return types.DiffResponse{OK: false, Source: "commit", HeadRef: sha, Files: []types.DiffFile{}, Error: err.Error()}
		}
		files, truncated := ParseUnifiedDiff(raw)
		return finalizeDiffResponse(types.DiffResponse{
			OK:        true,
			Source:    "commit",
			Repo:      filepath.Base(cwd),
			BaseRef:   sha + "^",
			HeadRef:   sha,
			Truncated: truncated,
			Files:     files,
		})
	}

	// 3. Fallback: live working tree diff against HEAD in RepoCWD.
	if cwd != "" {
		top, err := runGit(cwd, "rev-parse", "--show-toplevel")
		if err != nil {
			return types.DiffResponse{
				OK:     true,
				Source: "none",
				Files:  []types.DiffFile{},
			}
		}
		branch, _ := runGit(top, "rev-parse", "--abbrev-ref", "HEAD")
		raw, err := runGitRaw(top, "diff", "--no-color", "--no-ext-diff", "-M", uFlag, "HEAD")
		if err != nil {
			// Repo might have no commits yet; try plain `git diff`.
			raw, err = runGitRaw(top, "diff", "--no-color", "--no-ext-diff", "-M", uFlag)
			if err != nil {
				return types.DiffResponse{OK: false, Source: "working_tree", Repo: filepath.Base(top), Files: []types.DiffFile{}, Error: err.Error()}
			}
		}
		files, truncated := ParseUnifiedDiff(raw)
		seen := make(map[string]bool, len(files))
		for _, f := range files {
			seen[f.Path] = true
		}
		if untracked, uTrunc := synthesizeUntrackedFiles(top, seen); len(untracked) > 0 {
			files = append(files, untracked...)
			truncated = truncated || uTrunc
		}
		return finalizeDiffResponse(types.DiffResponse{
			OK:        true,
			Source:    "working_tree",
			Repo:      filepath.Base(top),
			BaseRef:   "HEAD",
			HeadRef:   branch,
			Truncated: truncated,
			Files:     files,
		})
	}

	return types.DiffResponse{
		OK:     true,
		Source: "none",
		Files:  []types.DiffFile{},
	}
}

func finalizeDiffResponse(resp types.DiffResponse) types.DiffResponse {
	if resp.Files == nil {
		resp.Files = []types.DiffFile{}
	}
	resp.TotalFiles = len(resp.Files)
	add, del := 0, 0
	for _, f := range resp.Files {
		add += f.Insertions
		del += f.Deletions
	}
	resp.TotalAdd = add
	resp.TotalDel = del
	return resp
}
