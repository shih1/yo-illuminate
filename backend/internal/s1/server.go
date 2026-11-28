package s1

import (
	"math"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"yo-illuminate/backend/internal/types"
)

var (
	psRowRe   = regexp.MustCompile(`^(\S+)\s+(\d+)\s+([\d.]+)\s+([\d.]+)\s+(\d+)\s+(\d+)\s+(\S+)\s+(\S+)\s+(\S+)\s+(\S+)\s+(.*)$`)
	aiderPyRe = regexp.MustCompile(`\bpython[\d.]*\s+.*\baider\b`)
)

func ParsePsAux(stdout string) []types.ProcessInfo {
	var rows []types.ProcessInfo
	for _, raw := range strings.Split(stdout, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "USER ") {
			continue
		}
		m := psRowRe.FindStringSubmatch(line)
		if len(m) < 12 {
			continue
		}
		pid, _ := strconv.Atoi(m[2])
		cpu, _ := strconv.ParseFloat(m[3], 64)
		mem, _ := strconv.ParseFloat(m[4], 64)
		vsz, _ := strconv.Atoi(m[5])
		rss, _ := strconv.Atoi(m[6])
		rows = append(rows, types.ProcessInfo{
			User:    m[1],
			PID:     pid,
			CPUPct:  cpu,
			MemPct:  mem,
			VSZKb:   vsz,
			RSSKb:   rss,
			RSSMb:   int(math.Round(float64(rss) / 1024.0)),
			TTY:     m[7],
			Stat:    m[8],
			Started: m[9],
			Elapsed: m[10],
			Command: m[11],
		})
	}
	return rows
}

func RunPsAux() []types.ProcessInfo {
	out, err := exec.Command("ps", "aux").Output()
	if err != nil {
		return nil
	}
	return ParsePsAux(string(out))
}

func extractFlag(cmd, flag string) string {
	re := regexp.MustCompile(`(?:^|\s)` + regexp.QuoteMeta(flag) + `\s+(\S+)`)
	m := re.FindStringSubmatch(cmd)
	if len(m) >= 2 {
		return m[1]
	}
	return ""
}

func ClassifyProcess(row types.ProcessInfo) *types.ProcessInfo {
	cmd := strings.TrimSpace(row.Command)
	if cmd == "" {
		return nil
	}
	fields := strings.Fields(cmd)
	if len(fields) == 0 {
		return nil
	}
	bin := strings.ToLower(filepath.Base(fields[0]))
	cmdLower := strings.ToLower(cmd)

	if bin == "grep" || bin == "zsh" || bin == "bash" || bin == "sh" || bin == "ruby" ||
		bin == "illuminate" ||
		strings.Contains(cmdLower, "brew.rb") ||
		strings.Contains(cmdLower, "cursoruiviewservice") ||
		strings.Contains(cmdLower, "yo-illuminate/app") ||
		strings.Contains(cmdLower, "yo-illuminate/backend") {
		return nil
	}

	out := row
	out.Bin = bin

	if bin == "agy" {
		if strings.Contains(cmdLower, "remote-control") || strings.Contains(cmdLower, "mic-serve") {
			return nil
		}
		out.Category = "cli_agent"
		out.Kind = "AGY"
		return &out
	}
	if bin == "claude" && !strings.Contains(cmdLower, "claude.app") {
		out.Category = "cli_agent"
		out.Kind = "Claude"
		return &out
	}
	if bin == "codex" {
		out.Category = "cli_agent"
		out.Kind = "Codex"
		return &out
	}
	if bin == "aider" || aiderPyRe.MatchString(cmdLower) {
		out.Category = "cli_agent"
		out.Kind = "Aider"
		return &out
	}
	if strings.Contains(cmdLower, "openhands") {
		out.Category = "cli_agent"
		out.Kind = "OpenHands"
		return &out
	}

	// Detect local Clef-Flash llama-server process.
	if bin == "llama-server" || bin == "llama" {
		if strings.Contains(cmdLower, "ollama.app") || strings.Contains(cmdLower, ".ollama/models") {
			return nil
		}
		portStr := extractFlag(cmd, "--port")
		isS1 := strings.Contains(cmdLower, "clef-flash") ||
			strings.Contains(cmdLower, "clef_flash") ||
			strings.Contains(cmdLower, "systemone") ||
			(strings.Contains(cmdLower, "serve") && strings.Contains(cmdLower, "-ub 8192"))
		if !isS1 && portStr == "" {
			return nil
		}
		out.Category = "s1_server"
		out.Kind = "Clef-Flash"
		out.IsS1Server = isS1
		if p, err := strconv.Atoi(portStr); err == nil && p > 0 {
			out.Port = &p
		}
		return &out
	}

	return nil
}

func FindS1Process(endpoint string, preloaded []types.ProcessInfo) *types.ProcessInfo {
	ep := ParseEndpoint(endpoint)
	rows := preloaded
	if rows == nil {
		rows = RunPsAux()
	}
	for _, r := range rows {
		c := ClassifyProcess(r)
		if c == nil {
			continue
		}
		if c.IsS1Server || (c.Category == "s1_server" && c.Port != nil && *c.Port == ep.Port) {
			return c
		}
	}
	return nil
}
