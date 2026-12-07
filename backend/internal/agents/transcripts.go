package agents

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"yo-illuminate/backend/internal/s1"
)

type TranscriptMeta struct {
	Kind      string
	FilePath  string
	SessionID string
	MtimeMs   int64
}

type TurnExchange struct {
	User       string
	Assistant  string
	WroteFiles bool
}

type ParsedTranscript struct {
	FileMtimeMs           int64
	StepsCount            int
	AssistantTurns        int
	LatestModel           string
	UserPrompts           []string
	RecentExchanges       []TurnExchange
	ToolNames             []string
	CmdHistory            []string
	RecentTrace           []string
	TurnDigest            []string
	UniqueFilesRead       []string
	UniqueFilesWritten    []string
	SeenPaths             []string
	LatestCmd             string
	LatestSummary         string
	LatestAssistantNote   string
	LastTurnWroteFiles    bool
	NarrationChars        int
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
	LastUserPromptMs      int64
	HasPray               bool
	HasGodspeed           bool
	HasFin                bool
}

var (
	userReqRe     = regexp.MustCompile(`(?is)<USER_REQUEST>(.*?)</USER_REQUEST>`)
	addlMetaRe    = regexp.MustCompile(`(?is)<ADDITIONAL_METADATA>.*?</ADDITIONAL_METADATA>`)
	userSetChgRe  = regexp.MustCompile(`(?is)<USER_SETTINGS_CHANGE>.*?</USER_SETTINGS_CHANGE>`)
	sysRemindRe   = regexp.MustCompile(`(?is)<system-reminder>.*?</system-reminder>`)
	userTagRe     = regexp.MustCompile(`(?i)</?USER_REQUEST>`)
	ansiEscRe     = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)
	wsRe          = regexp.MustCompile(`\s+`)
	horizWsRe     = regexp.MustCompile(`[ \t]+`)
	multiNlRe     = regexp.MustCompile(`\n{3,}`)
	dividerLineRe = regexp.MustCompile(`(?m)^[─━═\-_*]{5,}$`)
	paraSplitRe   = regexp.MustCompile(`\n\s*\n`)
	userPathRe    = regexp.MustCompile(`/Users/[^/\s]+/[^/\s]+`)
	cliNoiseRe    = regexp.MustCompile(`(?m)^\s*(?:[○●]\s+(?:Thought for|Ran|Edited|Explored)\b.*|(?:Enumerating|Counting|Compressing|Writing) objects:.*|remote: Resolving deltas:.*)\s*$`)
	fileLinkRe    = regexp.MustCompile(`\[([^\]]+)\]\(file://[^)]+\)`)
	fencedCodeRe  = regexp.MustCompile("(?s)```([a-zA-Z0-9_-]*)\\n(.*?)```")
	boxDrawingRe  = regexp.MustCompile(`[┌┐└┘│─]{4,}`)
	logLineRe     = regexp.MustCompile(`^\s*(?:at \S+|Traceback\b|FAIL\b|\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}|\[(?:INFO|WARN|ERROR|DEBUG)\]|goroutine \d+)`)
	aiSlopHeadRe  = regexp.MustCompile(`(?i)^(?:certainly!|sure!|here(?:'s| is) a (?:comprehensive|detailed|complete)\b)`)
	prayCmdRe            = regexp.MustCompile(`(?i)(?:^|\s)/(?:illuminate[:\-])?pray\b`)
	godspeedCmdLineRe    = regexp.MustCompile(`(?i)^\s*/(?:illuminate[:\-])?godspeed\b`)
	finCmdLineRe         = regexp.MustCompile(`(?i)^\s*/(?:illuminate[:\-])?fin\b`)
	invokedSkillPrayRe   = regexp.MustCompile(`(?i)explicitly invoked the \(pray\) skill`)
	invokedSkillGodspRe  = regexp.MustCompile(`(?i)explicitly invoked the \(godspeed\) skill`)
	invokedSkillFinRe    = regexp.MustCompile(`(?i)explicitly invoked the \(fin\) skill`)
)

func hasLineMatch(text string, re *regexp.Regexp) bool {
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, ">") {
			continue
		}
		if re.MatchString(trimmed) {
			return true
		}
	}
	return false
}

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
	s = sysRemindRe.ReplaceAllString(s, "")
	s = userTagRe.ReplaceAllString(s, "")
	s = ansiEscRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = horizWsRe.ReplaceAllString(s, " ")
	s = multiNlRe.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

// FilterHumanPrompt applies light pre-truncation filtering to human input (H1-H2):
// keeps the human's own words and newlines verbatim, stripping only harness wrappers
// and collapsing pasted CLI logs or copy-pasted AI slop walls.
func FilterHumanPrompt(raw string) (cleaned string, savedH1 int, savedH2 int) {
	if strings.TrimSpace(raw) == "" {
		return "", 0, 0
	}
	beforeH1 := len([]rune(raw))
	s := CleanUserPrompt(raw)
	afterH1 := len([]rune(s))
	if beforeH1 > afterH1 {
		savedH1 = beforeH1 - afterH1
	}

	beforeH2 := afterH1
	// Strip CLI spinner/progress lines and divider bars.
	s = cliNoiseRe.ReplaceAllString(s, "")
	s = dividerLineRe.ReplaceAllString(s, "")

	// Collapse consecutive pasted log / stack-trace runs (>= 5 lines) into a 1-line stub.
	lines := strings.Split(s, "\n")
	var outLines []string
	var logRun []string
	flushLogRun := func() {
		if len(logRun) >= 5 {
			tail := strings.TrimSpace(logRun[len(logRun)-1])
			if r := []rune(tail); len(r) > 90 {
				tail = string(r[:89]) + "…"
			}
			outLines = append(outLines, fmt.Sprintf("[pasted log: %d lines, tail: %s]", len(logRun), tail))
		} else {
			outLines = append(outLines, logRun...)
		}
		logRun = nil
	}
	for _, ln := range lines {
		if logLineRe.MatchString(ln) {
			logRun = append(logRun, ln)
		} else {
			flushLogRun()
			outLines = append(outLines, ln)
		}
	}
	flushLogRun()
	s = strings.Join(outLines, "\n")

	// Collapse copy-pasted AI slop paragraphs (> 350 runes starting with classic AI boilerplate).
	paras := paraSplitRe.Split(s, -1)
	var keptParas []string
	for _, p := range paras {
		pt := strings.TrimSpace(p)
		if pt == "" {
			continue
		}
		if aiSlopHeadRe.MatchString(pt) && len([]rune(pt)) >= 350 {
			lc := len(strings.Split(pt, "\n"))
			keptParas = append(keptParas, fmt.Sprintf("[pasted AI block: %d lines omitted]", lc))
			continue
		}
		keptParas = append(keptParas, pt)
	}
	s = strings.TrimSpace(multiNlRe.ReplaceAllString(strings.Join(keptParas, "\n\n"), "\n\n"))
	afterH2 := len([]rune(s))
	if beforeH2 > afterH2 {
		savedH2 = beforeH2 - afterH2
	}
	return s, savedH1, savedH2
}

// FilterAgentNote applies aggressive pre-truncation filtering to assistant output (A3-A4):
// strips file:// link URL bloat and collapses fenced code blocks / ASCII wireframes,
// while preserving markdown headings, lists, and Pre-Flight Spec structure with newlines intact.
func FilterAgentNote(raw string) (cleaned string, savedA3 int, savedA4 int) {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
	if s == "" {
		return "", 0, 0
	}

	// A3: [basename](file:///Users/...) -> basename
	beforeA3 := len([]rune(s))
	s = fileLinkRe.ReplaceAllString(s, "$1")
	afterA3 := len([]rune(s))
	if beforeA3 > afterA3 {
		savedA3 = beforeA3 - afterA3
	}

	// A4: Strip fenced code blocks and ASCII box-drawing wireframes.
	beforeA4 := afterA3
	s = fencedCodeRe.ReplaceAllStringFunc(s, func(match string) string {
		sub := fencedCodeRe.FindStringSubmatch(match)
		lang := ""
		body := match
		if len(sub) >= 3 {
			lang = strings.TrimSpace(sub[1])
			body = sub[2]
		}
		lineCount := len(strings.Split(strings.TrimSpace(body), "\n"))
		if boxDrawingRe.MatchString(body) {
			return fmt.Sprintf("[wireframe omitted: %d lines]", lineCount)
		}
		if lang != "" {
			return fmt.Sprintf("[code %s: %d lines omitted]", lang, lineCount)
		}
		return fmt.Sprintf("[code: %d lines omitted]", lineCount)
	})
	s = strings.TrimSpace(multiNlRe.ReplaceAllString(s, "\n\n"))
	afterA4 := len([]rune(s))
	if beforeA4 > afterA4 {
		savedA4 = beforeA4 - afterA4
	}
	return s, savedA3, savedA4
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

// CompressPrompt strips repetitive terminal progress/spinner lines and divider bars,
// deduplicates consecutive identical lines, and applies head+tail bounding if still over maxRunes.
func CompressPrompt(prompt string, maxRunes int) string {
	raw := strings.TrimSpace(prompt)
	if raw == "" {
		return ""
	}
	if maxRunes <= 0 {
		maxRunes = 1400
	}
	cleaned := cliNoiseRe.ReplaceAllString(raw, "")
	cleaned = dividerLineRe.ReplaceAllString(cleaned, "\n---\n")

	var deduped []string
	var prev string
	for _, line := range strings.Split(cleaned, "\n") {
		trimmed := strings.TrimSpace(horizWsRe.ReplaceAllString(line, " "))
		if trimmed == "" {
			if len(deduped) > 0 && deduped[len(deduped)-1] != "" {
				deduped = append(deduped, "")
			}
			continue
		}
		if trimmed == prev {
			continue
		}
		prev = trimmed
		deduped = append(deduped, trimmed)
	}
	compact := strings.TrimSpace(strings.Join(deduped, "\n"))
	runes := []rune(compact)
	if len(runes) <= maxRunes {
		return compact
	}
	return TruncateHeadTail(compact, maxRunes, 0.60)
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
	var turnDigest []string
	var recentExchanges []TurnExchange
	var filesReadOrder []string
	var filesWrittenOrder []string
	seenRead := make(map[string]bool)
	seenWritten := make(map[string]bool)
	var curTurnUser string
	var curTurnTools []string
	var curTurnNote string
	var curTurnErr bool
	var curTurnWroteFiles bool

	flushTurn := func() {
		if curTurnUser != "" || curTurnNote != "" {
			recentExchanges = append(recentExchanges, TurnExchange{
				User:       curTurnUser,
				Assistant:  curTurnNote,
				WroteFiles: curTurnWroteFiles,
			})
		}
		curTurnUser = ""
		if len(curTurnTools) == 0 && curTurnNote == "" {
			curTurnErr = false
			curTurnWroteFiles = false
			return
		}
		turnNum := len(turnDigest) + 1
		toolsPart := ""
		if len(curTurnTools) > 0 {
			shown := curTurnTools
			extra := 0
			if len(shown) > 4 {
				extra = len(shown) - 4
				shown = shown[:4]
			}
			toolsPart = strings.Join(shown, ", ")
			if extra > 0 {
				toolsPart += fmt.Sprintf(" (+%d more)", extra)
			}
		}
		errTag := ""
		if curTurnErr {
			errTag = " [ERR]"
		}
		notePart := ""
		if curTurnNote != "" {
			notePart = TruncateHeadTail(curTurnNote, 140, 0.55)
		}
		var entry string
		switch {
		case toolsPart != "" && notePart != "":
			entry = fmt.Sprintf("T%d%s: [%s] -> %s", turnNum, errTag, toolsPart, notePart)
		case toolsPart != "":
			entry = fmt.Sprintf("T%d%s: [%s]", turnNum, errTag, toolsPart)
		default:
			entry = fmt.Sprintf("T%d%s: %s", turnNum, errTag, notePart)
		}
		turnDigest = append(turnDigest, entry)
		curTurnTools = nil
		curTurnNote = ""
		curTurnErr = false
		curTurnWroteFiles = false
	}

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
		if m := strField(step, "model"); m != "" {
			out.LatestModel = m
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

		stepType := strField(step, "type")
		if stepType == "USER_INPUT" {
			flushTurn()
			rawContent := strField(step, "content")
			if c := CleanUserPrompt(rawContent); c != "" {
				out.UserPrompts = append(out.UserPrompts, c)
				switch {
				case invokedSkillFinRe.MatchString(rawContent) || hasLineMatch(c, finCmdLineRe):
					out.HasFin = true
				case invokedSkillGodspRe.MatchString(rawContent) || hasLineMatch(c, godspeedCmdLineRe):
					out.HasGodspeed = true
					out.HasFin = false
				case invokedSkillPrayRe.MatchString(rawContent) || prayCmdRe.MatchString(c):
					out.HasPray = true
					out.HasGodspeed = false
					out.HasFin = false
				}
				curTurnUser = c
				if ts := strField(step, "created_at"); ts != "" {
					if parsedTs, err := time.Parse(time.RFC3339, ts); err == nil {
						out.LastUserPromptMs = parsedTs.UnixMilli()
					}
				}
			}
		}

		if stepType == "PLANNER_RESPONSE" {
			out.AssistantTurns++
			tcs, hasTCs := step["tool_calls"].([]any)
			isToolNarration := hasTCs && len(tcs) > 0
			if note := strings.TrimSpace(strField(step, "content")); note != "" {
				if isToolNarration {
					// A1: Intermediate tool-preamble narration adds noise; track stripped runes.
					out.NarrationChars += len([]rune(note))
				} else {
					out.LatestAssistantNote = note
					curTurnNote = note
				}
			}
		}

		if status == "ERROR" {
			curTurnErr = true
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
					base := filepath.Base(p)
					if name == "write_file" || name == "edit_file" {
						curTurnWroteFiles = true
						if !seenWritten[base] {
							seenWritten[base] = true
							filesWrittenOrder = append(filesWrittenOrder, base)
						}
					} else if name == "read_file" {
						slashP := filepath.ToSlash(p)
						switch {
						case strings.HasSuffix(slashP, "/skills/fin/SKILL.md"):
							out.HasFin = true
						case strings.HasSuffix(slashP, "/skills/godspeed/SKILL.md"):
							out.HasGodspeed = true
							out.HasFin = false
						case strings.HasSuffix(slashP, "/skills/pray/SKILL.md"):
							out.HasPray = true
							out.HasGodspeed = false
							out.HasFin = false
						}
						if !seenRead[base] {
							seenRead[base] = true
							filesReadOrder = append(filesReadOrder, base)
						}
					}
				}
				if cmdLine := strField(args, "CommandLine"); cmdLine != "" {
					matches := userPathRe.FindAllString(cmdLine, -1)
					out.SeenPaths = append(out.SeenPaths, matches...)
				}
				formatted := formatToolCmd(name, args)
				if formatted != "" {
					out.LatestCmd = formatted
					out.CmdHistory = append(out.CmdHistory, formatted)
					curTurnTools = append(curTurnTools, strings.Trim(formatted, `"`))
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
	}

	out.LastTurnWroteFiles = curTurnWroteFiles
	flushTurn()
	out.TurnDigest = turnDigest
	// Retain full turn history (no 3-turn hard slice) so S1 never drops earlier human decisions.
	out.RecentExchanges = recentExchanges
	out.UniqueFilesRead = filesReadOrder
	out.UniqueFilesWritten = filesWrittenOrder

	if out.LastStepIndex == 0 {
		out.LastStepIndex = out.StepsCount
	}
	if len(recentTrace) > 10 {
		out.RecentTrace = recentTrace[len(recentTrace)-10:]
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
