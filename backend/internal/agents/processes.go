package agents

import (
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"yo-illuminate/backend/internal/s1"
	"yo-illuminate/backend/internal/types"
)

type lsofProcessMeta struct {
	CWD                  string
	ActiveConversationID string
}

// extractActiveConvFromPath extracts the active agy conversation ID from an open
// presence/<id>.lock (highest priority) or conversations/<id>.db* file descriptor.
func extractActiveConvFromPath(p string) (convID string, isPresence bool) {
	slash := filepath.ToSlash(p)
	if idx := strings.LastIndex(slash, "/presence/"); idx != -1 {
		rest := slash[idx+len("/presence/"):]
		if strings.HasSuffix(rest, ".lock") && !strings.Contains(rest, "/") {
			id := strings.TrimSuffix(rest, ".lock")
			if id != "" {
				return id, true
			}
		}
	}
	if idx := strings.LastIndex(slash, "/conversations/"); idx != -1 {
		rest := slash[idx+len("/conversations/"):]
		if !strings.Contains(rest, "/") {
			for _, suf := range []string{".db-wal", ".db-shm", ".db"} {
				if strings.HasSuffix(rest, suf) {
					id := strings.TrimSuffix(rest, suf)
					if id != "" {
						return id, false
					}
				}
			}
		}
	}
	return "", false
}

// parseLsofOutput parses `lsof -a -p <pids> -Ffn` output into per-PID CWD and active conversation ID.
func parseLsofOutput(raw string) map[int]lsofProcessMeta {
	out := make(map[int]lsofProcessMeta)
	hasPresence := make(map[int]bool)
	curPID := 0
	curFD := ""
	for _, line := range strings.Split(raw, "\n") {
		if len(line) < 2 {
			continue
		}
		switch line[0] {
		case 'p':
			curPID, _ = strconv.Atoi(line[1:])
			curFD = ""
			if curPID > 0 {
				if _, exists := out[curPID]; !exists {
					out[curPID] = lsofProcessMeta{}
				}
			}
		case 'f':
			curFD = line[1:]
		case 'n':
			if curPID <= 0 {
				continue
			}
			val := line[1:]
			meta := out[curPID]
			if curFD == "cwd" && val != "" {
				meta.CWD = val
			} else if convID, isPres := extractActiveConvFromPath(val); convID != "" {
				if isPres || !hasPresence[curPID] {
					meta.ActiveConversationID = convID
					if isPres {
						hasPresence[curPID] = true
					}
				}
			}
			out[curPID] = meta
		}
	}
	return out
}

func inspectProcessesLsof(pids []int) map[int]lsofProcessMeta {
	if len(pids) == 0 {
		return make(map[int]lsofProcessMeta)
	}
	strs := make([]string, len(pids))
	for i, p := range pids {
		strs[i] = strconv.Itoa(p)
	}
	raw, err := exec.Command("lsof", "-a", "-p", strings.Join(strs, ","), "-Ffn").Output()
	if err != nil && len(raw) == 0 {
		return make(map[int]lsofProcessMeta)
	}
	return parseLsofOutput(string(raw))
}

// FindAgents runs `ps aux` + `lsof` and returns strictly live CLI agent processes
// along with their CWD and exact active agy conversation ID (when open).
func FindAgents() []types.ProcessInfo {
	rawRows := s1.RunPsAux()
	var cliAgents []types.ProcessInfo
	for _, r := range rawRows {
		c := s1.ClassifyProcess(r)
		if c != nil && c.Category == "cli_agent" {
			cliAgents = append(cliAgents, *c)
		}
	}

	pids := make([]int, len(cliAgents))
	for i, p := range cliAgents {
		pids[i] = p.PID
	}
	lsofMap := inspectProcessesLsof(pids)
	for i := range cliAgents {
		meta, ok := lsofMap[cliAgents[i].PID]
		if !ok {
			continue
		}
		cliAgents[i].LsofInspected = true
		cliAgents[i].ActiveConversationID = meta.ActiveConversationID
		if meta.CWD != "" {
			c := meta.CWD
			cliAgents[i].CWD = &c
			if meta.CWD != "/" {
				base := filepath.Base(meta.CWD)
				cliAgents[i].RepoFromCWD = &base
			}
		}
	}

	sort.Slice(cliAgents, func(i, j int) bool {
		return cliAgents[i].PID > cliAgents[j].PID
	})
	return cliAgents
}
