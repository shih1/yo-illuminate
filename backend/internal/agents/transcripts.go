package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"yo-illuminate/backend/internal/s1"
)

type TranscriptMeta struct {
	Kind             string
	FilePath         string
	SessionID        string
	MtimeMs          int64
	ClaudeProjectDir string
}

type ParsedTranscript struct {
	FileMtimeMs           int64
	StepsCount            int
	AssistantTurns        int
	LatestModel           string
	UserPrompts           []string
	ToolNames             []string
	CmdHistory            []string
	RecentTrace           []string
	SeenPaths             []string
	LatestCmd             string
	LatestSummary         string
	LatestAssistantNote   string
	ErrorCount            int
	ConsecutiveErrors     int
	RepeatedCmds          int
	TotalInput            int
	TotalCacheRead        int
	TotalOutput           int
	LastTurnContextTokens int
	LastCacheHitRate      *float64
	LastStepIndex         int
	LastStepType          string
	ClaudeCWD             string
}

var (
	userReqRe     = regexp.MustCompile(`(?is)<USER_REQUEST>(.*?)</USER_REQUEST>`)
	addlMetaRe    = regexp.MustCompile(`(?is)<ADDITIONAL_METADATA>.*?</ADDITIONAL_METADATA>`)
	userSetChgRe  = regexp.MustCompile(`(?is)<USER_SETTINGS_CHANGE>.*?</USER_SETTINGS_CHANGE>`)
	userTagRe     = regexp.MustCompile(`(?i)</?USER_REQUEST>`)
	wsRe          = regexp.MustCompile(`\s+`)
	horizWsRe     = regexp.MustCompile(`[ \t]+`)
	multiNlRe     = regexp.MustCompile(`\n{3,}`)
	dividerLineRe = regexp.MustCompile(`─{5,}`)
	paraSplitRe   = regexp.MustCompile(`\n\s*\n`)
	userPathRe    = regexp.MustCompile(`/Users/[^/\s]+/[^/\s]+`)
)

func CleanUserPrompt(text string) string {
	if text == "" {
		return ""
	}
	s := text
	if m := userReqRe.FindStringSubmatch(s); len(m) >= 2 {
		s = m[1]
	}
	s = addlMetaRe.ReplaceAllString(s, "")
	s = userSetChgRe.ReplaceAllString(s, "")
	s = userTagRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = horizWsRe.ReplaceAllString(s, " ")
	s = multiNlRe.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

func Truncate(str string, maxLen int) string {
	if maxLen <= 0 {
		maxLen = 58
	}
	clean := strings.TrimSpace(wsRe.ReplaceAllString(str, " "))
	if clean == "" {
		return "—"
	}
	runes := []rune(clean)
	if len(runes) <= maxLen {
		return clean
	}
	return strings.TrimRight(string(runes[:maxLen-1]), " ") + "…"
}

// TruncateHeadTail preserves both opening context (head) and the trailing instruction (tail)
// when a user pastes long logs or terminal scrollback before their actual prompt.
func TruncateHeadTail(str string, maxLen int, tailRatio float64) string {
	if maxLen <= 0 {
		maxLen = 650
	}
	if tailRatio <= 0 || tailRatio >= 1 {
		tailRatio = 0.55
	}
	clean := strings.TrimSpace(wsRe.ReplaceAllString(str, " "))
	if clean == "" {
		return ""
	}
	runes := []rune(clean)
	if len(runes) <= maxLen {
		return clean
	}
	sep := []rune(" … ")
	budget := maxLen - len(sep)
	if budget < 20 {
		budget = 20
	}
	tailLen := int(float64(budget)*tailRatio + 0.5)
	if tailLen < 10 {
		tailLen = 10
	}
	headLen := budget - tailLen
	if headLen < 10 {
		headLen = 10
	}
	head := strings.TrimRight(string(runes[:headLen]), " ")
	tail := strings.TrimLeft(string(runes[len(runes)-tailLen:]), " ")
	return head + string(sep) + tail
}

// ExtractImpliedObjective surfaces the trailing user instruction when a prompt starts
// with pasted terminal scrollback or divider blocks (────).
func ExtractImpliedObjective(prompt string, maxLen int) string {
	raw := strings.TrimSpace(prompt)
	if raw == "" {
		return "—"
	}
	if dividerLineRe.MatchString(raw) {
		rawParts := dividerLineRe.Split(raw, -1)
		var nonEmpty []string
		for _, p := range rawParts {
			if t := strings.TrimSpace(p); t != "" {
				nonEmpty = append(nonEmpty, t)
			}
		}
		if len(nonEmpty) > 1 {
			tailPart := nonEmpty[len(nonEmpty)-1]
			paras := paraSplitRe.Split(tailPart, -1)
			var cleanParas []string
			for _, p := range paras {
				if c := strings.TrimSpace(wsRe.ReplaceAllString(p, " ")); c != "" {
					cleanParas = append(cleanParas, c)
				}
			}
			if len(cleanParas) > 0 {
				return Truncate(cleanParas[len(cleanParas)-1], maxLen)
			}
			return Truncate(tailPart, maxLen)
		}
	}
	if len([]rune(raw)) > 280 && strings.Contains(raw, "\n") {
		paras := paraSplitRe.Split(raw, -1)
		var cleanParas []string
		for _, p := range paras {
			if c := strings.TrimSpace(wsRe.ReplaceAllString(p, " ")); c != "" {
				cleanParas = append(cleanParas, c)
			}
		}
		if len(cleanParas) > 1 {
			tail := cleanParas[len(cleanParas)-1]
			if len([]rune(tail)) >= 6 && len([]rune(tail)) <= 240 {
				return Truncate(tail, maxLen)
			}
		}
	}
	return Truncate(raw, maxLen)
}

func DiscoverAllTranscripts() []TranscriptMeta {
	var found []TranscriptMeta

	if entries, err := os.ReadDir(s1.AppPaths.BrainDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			logsDir := filepath.Join(s1.AppPaths.BrainDir, e.Name(), ".system_generated", "logs")
			cand := filepath.Join(logsDir, "transcript_full.jsonl")
			st, err := os.Stat(cand)
			if err != nil {
				cand = filepath.Join(logsDir, "transcript.jsonl")
				st, err = os.Stat(cand)
			}
			if err != nil || st.IsDir() {
				continue
			}
			found = append(found, TranscriptMeta{
				Kind:      "AGY",
				FilePath:  cand,
				SessionID: e.Name(),
				MtimeMs:   st.ModTime().UnixMilli(),
			})
		}
	}

	if projs, err := os.ReadDir(s1.AppPaths.ClaudeDir); err == nil {
		for _, p := range projs {
			if !p.IsDir() {
				continue
			}
			pDir := filepath.Join(s1.AppPaths.ClaudeDir, p.Name())
			files, err := os.ReadDir(pDir)
			if err != nil {
				continue
			}
			for _, f := range files {
				if f.IsDir() || !strings.HasSuffix(f.Name(), ".jsonl") {
					continue
				}
				fp := filepath.Join(pDir, f.Name())
				st, err := os.Stat(fp)
				if err != nil {
					continue
				}
				found = append(found, TranscriptMeta{
					Kind:             "Claude",
					FilePath:         fp,
					SessionID:        strings.TrimSuffix(f.Name(), ".jsonl"),
					MtimeMs:          st.ModTime().UnixMilli(),
					ClaudeProjectDir: p.Name(),
				})
			}
		}
	}

	sort.Slice(found, func(i, j int) bool { return found[i].MtimeMs > found[j].MtimeMs })
	return found
}

type cachedTranscriptEntry struct {
	mtimeMs int64
	size    int64
	data    *ParsedTranscript
}

var (
	transcriptCacheMu sync.Mutex
	transcriptCache   = make(map[string]cachedTranscriptEntry)
)

func strField(m map[string]any, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func numField(m map[string]any, key string) (int, bool) {
	if v, ok := m[key].(float64); ok {
		return int(v), true
	}
	return 0, false
}

func formatToolCmd(name string, args map[string]any) string {
	if name == "" {
		return ""
	}
	if name == "run_command" {
		cmd := strField(args, "CommandLine")
		if cmd == "" {
			cmd = strField(args, "command")
		}
		if cmd != "" {
			return `"` + Truncate(cmd, 34) + `"`
		}
		return `"run_command"`
	}
	if name == "write_file" || name == "edit_file" || name == "read_file" {
		p := strField(args, "Path")
		if p == "" {
			p = strField(args, "path")
		}
		base := "file"
		if p != "" {
			base = filepath.Base(p)
		}
		verb := strings.TrimSuffix(name, "_file")
		return `"` + verb + " " + Truncate(base, 26) + `"`
	}
	return `"` + Truncate(name, 30) + `"`
}

func ParseTranscriptCached(filePath string) *ParsedTranscript {
	st, err := os.Stat(filePath)
	if err != nil || st.IsDir() {
		return nil
	}
	mtimeMs := st.ModTime().UnixMilli()
	size := st.Size()

	transcriptCacheMu.Lock()
	if c, ok := transcriptCache[filePath]; ok && c.mtimeMs == mtimeMs && c.size == size {
		transcriptCacheMu.Unlock()
		return c.data
	}
	transcriptCacheMu.Unlock()

	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil
	}

	out := &ParsedTranscript{
		FileMtimeMs: mtimeMs,
	}

	var shellCmdHistory []string
	var recentTrace []string

	lines := strings.Split(string(raw), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var step map[string]any
		if json.Unmarshal([]byte(line), &step) != nil {
			continue
		}
		out.StepsCount++
		if idx, ok := numField(step, "step_index"); ok {
			out.LastStepIndex = idx
		}
		if t := strField(step, "type"); t != "" {
			out.LastStepType = t
		}
		if cwd := strField(step, "cwd"); cwd != "" {
			out.ClaudeCWD = cwd
		}
		if m := strField(step, "model"); m != "" {
			out.LatestModel = m
		}

		msg, _ := step["message"].(map[string]any)
		if msg != nil {
			if m := strField(msg, "model"); m != "" {
				out.LatestModel = m
			}
		}

		status := strField(step, "status")
		if status == "ERROR" {
			out.ErrorCount++
			out.ConsecutiveErrors++
		} else if status == "DONE" {
			out.ConsecutiveErrors = 0
		}

		// Antigravity token fields
		inp, hasInp := numField(step, "input_tokens")
		cache, hasCache := numField(step, "cache_read_tokens")
		outTok, _ := numField(step, "output_tokens")
		if hasInp || hasCache {
			out.TotalInput += inp
			out.TotalCacheRead += cache
			out.TotalOutput += outTok
			denom := inp + cache
			if denom > 0 {
				rate := float64(cache) / float64(denom)
				out.LastCacheHitRate = &rate
				out.LastTurnContextTokens = denom
			}
		}

		// Claude Code usage fields
		if msg != nil {
			if usage, ok := msg["usage"].(map[string]any); ok {
				cInp, hasCInp := numField(usage, "input_tokens")
				cCache, hasCCache := numField(usage, "cache_read_input_tokens")
				cOut, _ := numField(usage, "output_tokens")
				if hasCInp || hasCCache {
					out.TotalInput += cInp
					out.TotalCacheRead += cCache
					out.TotalOutput += cOut
					denom := cInp + cCache
					if denom > 0 {
						rate := float64(cCache) / float64(denom)
						out.LastCacheHitRate = &rate
						out.LastTurnContextTokens = denom
					}
				}
			}
		}

		stepType := strField(step, "type")
		if stepType == "USER_INPUT" {
			if c := CleanUserPrompt(strField(step, "content")); c != "" {
				out.UserPrompts = append(out.UserPrompts, c)
			}
		} else if stepType == "user" && msg != nil {
			if cStr, ok := msg["content"].(string); ok {
				if c := CleanUserPrompt(cStr); c != "" {
					out.UserPrompts = append(out.UserPrompts, c)
				}
			} else if cArr, ok := msg["content"].([]any); ok {
				for _, item := range cArr {
					if blk, ok := item.(map[string]any); ok && strField(blk, "type") == "text" {
						if txt := CleanUserPrompt(strField(blk, "text")); txt != "" {
							out.UserPrompts = append(out.UserPrompts, txt)
							break
						}
					}
				}
			}
		}

		if stepType == "PLANNER_RESPONSE" {
			out.AssistantTurns++
			if note := strings.TrimSpace(strField(step, "content")); note != "" {
				out.LatestAssistantNote = note
			}
		} else if stepType == "assistant" {
			out.AssistantTurns++
			if msg != nil {
				if cStr, ok := msg["content"].(string); ok && strings.TrimSpace(cStr) != "" {
					out.LatestAssistantNote = strings.TrimSpace(cStr)
				} else if cArr, ok := msg["content"].([]any); ok {
					var parts []string
					for _, item := range cArr {
						if blk, ok := item.(map[string]any); ok && strField(blk, "type") == "text" {
							if t := strings.TrimSpace(strField(blk, "text")); t != "" {
								parts = append(parts, t)
							}
						}
					}
					if len(parts) > 0 {
						out.LatestAssistantNote = strings.Join(parts, " ")
					}
				}
			}
		}

		// Antigravity tool_calls
		if tcs, ok := step["tool_calls"].([]any); ok {
			for _, rawTC := range tcs {
				tc, ok := rawTC.(map[string]any)
				if !ok {
					continue
				}
				name := strField(tc, "name")
				if name == "" {
					continue
				}
				out.ToolNames = append(out.ToolNames, name)
				args, _ := tc["args"].(map[string]any)
				if args == nil {
					args, _ = tc["arguments"].(map[string]any)
				}
				if p := strField(args, "Path"); p != "" {
					out.SeenPaths = append(out.SeenPaths, p)
				}
				if cmdLine := strField(args, "CommandLine"); cmdLine != "" {
					matches := userPathRe.FindAllString(cmdLine, -1)
					out.SeenPaths = append(out.SeenPaths, matches...)
				}
				formatted := formatToolCmd(name, args)
				if formatted != "" {
					out.LatestCmd = formatted
					out.CmdHistory = append(out.CmdHistory, formatted)
					traceLine := name + ": " + formatted
					if status == "ERROR" {
						traceLine += " [ERROR]"
					}
					recentTrace = append(recentTrace, traceLine)
					if name == "run_command" {
						fullCmd := strings.TrimSpace(strField(args, "CommandLine"))
						if fullCmd == "" {
							fullCmd = strings.TrimSpace(strField(args, "command"))
						}
						if fullCmd == "" {
							fullCmd = formatted
						}
						shellCmdHistory = append(shellCmdHistory, fullCmd)
					}
				}
				if sum := strField(args, "toolSummary"); sum != "" {
					out.LatestSummary = sum
				}
			}
		}

		// Claude Code assistant tool_use blocks
		if msg != nil {
			if cArr, ok := msg["content"].([]any); ok {
				for _, item := range cArr {
					blk, ok := item.(map[string]any)
					if !ok || strField(blk, "type") != "tool_use" {
						continue
					}
					name := strField(blk, "name")
					out.ToolNames = append(out.ToolNames, name)
					inp, _ := blk["input"].(map[string]any)
					fp := strField(inp, "file_path")
					if fp != "" {
						out.SeenPaths = append(out.SeenPaths, fp)
					}
					var cmdStr string
					if cmd := strField(inp, "command"); cmd != "" {
						cmdStr = `"` + Truncate(cmd, 34) + `"`
					} else if fp != "" {
						cmdStr = `"` + strings.ToLower(name) + " " + filepath.Base(fp) + `"`
					} else {
						cmdStr = `"` + name + `"`
					}
					out.LatestCmd = cmdStr
					out.CmdHistory = append(out.CmdHistory, cmdStr)
					recentTrace = append(recentTrace, name+": "+cmdStr)
					if name == "Bash" {
						if cmd := strings.TrimSpace(strField(inp, "command")); cmd != "" {
							shellCmdHistory = append(shellCmdHistory, cmd)
						}
					}
				}
			}
		}
	}

	if out.LastStepIndex == 0 {
		out.LastStepIndex = out.StepsCount
	}
	if len(recentTrace) > 8 {
		out.RecentTrace = recentTrace[len(recentTrace)-8:]
	} else {
		out.RecentTrace = recentTrace
	}

	recentShell := shellCmdHistory
	if len(recentShell) > 8 {
		recentShell = recentShell[len(recentShell)-8:]
	}
	cmdCounts := make(map[string]int)
	for _, c := range recentShell {
		if cmdCounts[c] >= 1 {
			out.RepeatedCmds++
		}
		cmdCounts[c]++
	}

	transcriptCacheMu.Lock()
	transcriptCache[filePath] = cachedTranscriptEntry{
		mtimeMs: mtimeMs,
		size:    size,
		data:    out,
	}
	transcriptCacheMu.Unlock()
	return out
}
