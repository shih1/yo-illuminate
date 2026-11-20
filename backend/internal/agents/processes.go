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

func resolveCWDs(pids []int) map[int]string {
	out := make(map[int]string)
	if len(pids) == 0 {
		return out
	}
	strs := make([]string, len(pids))
	for i, p := range pids {
		strs[i] = strconv.Itoa(p)
	}
	raw, err := exec.Command("lsof", "-a", "-p", strings.Join(strs, ","), "-d", "cwd", "-Fn").Output()
	if err != nil {
		return out
	}
	curPID := 0
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "p") {
			curPID, _ = strconv.Atoi(line[1:])
		} else if strings.HasPrefix(line, "n") && curPID > 0 {
			out[curPID] = line[1:]
		}
	}
	return out
}

// FindAgents runs `ps aux` + `lsof -d cwd` and returns strictly live CLI agent processes.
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
	cwdMap := resolveCWDs(pids)
	for i := range cliAgents {
		if cwd, ok := cwdMap[cliAgents[i].PID]; ok && cwd != "" {
			c := cwd
			cliAgents[i].CWD = &c
			if cwd != "/" {
				base := filepath.Base(cwd)
				cliAgents[i].RepoFromCWD = &base
			}
		}
	}

	sort.Slice(cliAgents, func(i, j int) bool {
		return cliAgents[i].PID > cliAgents[j].PID
	})
	return cliAgents
}
