package s1

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"yo-illuminate/backend/internal/types"
)

type ServerOptions struct {
	Source           string
	Endpoint         string
	LlamaBin         string
	ModelPath        string
	HFRepo           string
	LoraPath         string
	BatchSize        int
	SleepIdleSeconds *int
}

type ServerActionResult struct {
	OK             bool   `json:"ok"`
	AlreadyRunning bool   `json:"alreadyRunning,omitempty"`
	PID            *int   `json:"pid,omitempty"`
	StoppedPIDs    []int  `json:"stoppedPids,omitempty"`
	StillLoading   bool   `json:"stillLoading,omitempty"`
	Error          string `json:"error,omitempty"`
}

var (
	lifecycleMu sync.Mutex
	transition  *string
	lastErrStr  *string
	managedPID  int
)

func setTransition(t string) {
	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()
	if t == "" {
		transition = nil
	} else {
		transition = &t
	}
}

func setLastError(msg string) {
	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()
	if msg == "" {
		lastErrStr = nil
	} else {
		lastErrStr = &msg
	}
}

func GetLifecycleState() (string, *string) {
	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()
	var tr string
	if transition != nil {
		tr = *transition
	}
	return tr, lastErrStr
}

var psRowRe = regexp.MustCompile(`^(\S+)\s+(\d+)\s+([\d.]+)\s+([\d.]+)\s+(\d+)\s+(\d+)\s+(\S+)\s+(\S+)\s+(\S+)\s+(\S+)\s+(.*)$`)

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

var aiderPyRe = regexp.MustCompile(`\bpython[\d.]*\s+.*\baider\b`)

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

	// Detect local S1 llama-server so the model selector can hot-swap it.
	if bin == "llama-server" || bin == "llama" {
		if strings.Contains(cmdLower, "ollama.app") || strings.Contains(cmdLower, ".ollama/models") {
			return nil
		}
		hfModel := extractFlag(cmd, "-hf")
		if hfModel == "" {
			hfModel = extractFlag(cmd, "--hf-repo")
		}
		modelPath := extractFlag(cmd, "--model")
		if modelPath == "" {
			modelPath = extractFlag(cmd, "-m")
		}
		portStr := extractFlag(cmd, "--port")
		isS1 := strings.Contains(cmdLower, "clef-flash") ||
			strings.Contains(cmdLower, "clef_flash") ||
			strings.Contains(cmdLower, "openjev") ||
			strings.Contains(cmdLower, "systemone") ||
			(strings.Contains(cmdLower, "serve") && strings.Contains(cmdLower, "-ub 8192"))
		if !isS1 && portStr == "" {
			return nil
		}
		out.Category = "s1_server"
		out.Kind = "SystemOne"
		out.IsS1Server = isS1
		mp := modelPath
		if mp == "" {
			mp = hfModel
		}
		if mp != "" {
			out.ModelPath = &mp
		}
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

func BuildServeArgs(opts ServerOptions) ([]string, string, error) {
	ep := ParseEndpoint(opts.Endpoint)
	source := opts.Source
	if source == "" {
		if opts.HFRepo != "" {
			source = "hf_repo"
		} else {
			source = "local_gguf"
		}
	}
	sleepSec := DefaultSleepIdleSec
	if opts.SleepIdleSeconds != nil {
		sleepSec = *opts.SleepIdleSeconds
	}
	batchSize := opts.BatchSize
	if batchSize <= 0 {
		batchSize = 8192
	}

	args := []string{"serve"}
	var modelPath string
	if source == "hf_repo" && strings.TrimSpace(opts.HFRepo) != "" {
		args = append(args, "-hf", strings.TrimSpace(opts.HFRepo))
	} else {
		modelPath = ResolveModelPath(opts.ModelPath)
		if modelPath == "" {
			return nil, "", fmt.Errorf("GGUF model not found in %s", AppPaths.HFClefSnapshotsDir)
		}
		args = append(args, "-m", modelPath)
	}

	if lora := strings.TrimSpace(opts.LoraPath); lora != "" {
		if _, err := os.Stat(lora); err != nil {
			return nil, "", fmt.Errorf("LoRA adapter not found: %s", lora)
		}
		args = append(args, "--lora", lora)
	}

	bStr := strconv.Itoa(batchSize)
	args = append(args,
		"--no-mmproj",
		"--host", ep.Host,
		"--port", strconv.Itoa(ep.Port),
		"-b", bStr,
		"-ub", bStr,
	)
	if sleepSec > 0 {
		args = append(args, "--sleep-idle-seconds", strconv.Itoa(sleepSec))
	}
	return args, modelPath, nil
}

func isPIDAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}

func waitForHealth(endpoint string, timeout time.Duration, watchPID int) (bool, bool, string) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		h := CheckHealth(endpoint, 600*time.Millisecond)
		if h.State == "online" {
			return true, false, ""
		}
		if watchPID > 0 && !isPIDAlive(watchPID) {
			return false, false, fmt.Sprintf("S1 server process (PID %d) exited prematurely.", watchPID)
		}
		time.Sleep(400 * time.Millisecond)
	}
	finalH := CheckHealth(endpoint, 600*time.Millisecond)
	if finalH.State == "loading" {
		return true, true, ""
	}
	return false, false, "Timed out waiting for S1 server /health to respond."
}

func StartServer(opts ServerOptions) ServerActionResult {
	ep := ParseEndpoint(opts.Endpoint)
	if !ep.IsLocal {
		msg := fmt.Sprintf("Cannot start remote S1 endpoint (%s).", ep.BaseURL)
		setLastError(msg)
		return ServerActionResult{OK: false, Error: msg}
	}

	existingH := CheckHealth(ep.Endpoint, 600*time.Millisecond)
	existingProc := FindS1Process(ep.Endpoint, nil)
	if existingH.State == "online" || existingProc != nil {
		setLastError("")
		setTransition("")
		var pidPtr *int
		if existingProc != nil {
			pidPtr = &existingProc.PID
		}
		return ServerActionResult{OK: true, AlreadyRunning: true, PID: pidPtr}
	}

	setTransition("starting")
	setLastError("")
	defer setTransition("")

	llamaBin := ResolveLlamaBinary(opts.LlamaBin)
	if llamaBin == "" {
		msg := "llama binary not found at /opt/homebrew/bin/llama or /usr/local/bin/llama."
		setLastError(msg)
		return ServerActionResult{OK: false, Error: msg}
	}
	args, _, err := BuildServeArgs(opts)
	if err != nil {
		setLastError(err.Error())
		return ServerActionResult{OK: false, Error: err.Error()}
	}
	_ = os.MkdirAll(AppPaths.IlluminateDir, 0o755)

	logFile, err := os.OpenFile(AppPaths.LogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		setLastError(err.Error())
		return ServerActionResult{OK: false, Error: err.Error()}
	}
	_, _ = fmt.Fprintf(logFile, "\n--- [Illuminate] Starting S1 server at %s ---\n", time.Now().UTC().Format(time.RFC3339))
	cmd := exec.Command(llamaBin, args...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Env = append(os.Environ(), "PATH=/opt/homebrew/bin:/usr/local/bin:"+os.Getenv("PATH"))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		setLastError(err.Error())
		return ServerActionResult{OK: false, Error: err.Error()}
	}
	_ = logFile.Close()
	watchedPID := cmd.Process.Pid
	lifecycleMu.Lock()
	managedPID = watchedPID
	lifecycleMu.Unlock()
	go func() { _ = cmd.Wait() }()

	ok, stillLoading, errMsg := waitForHealth(ep.Endpoint, 22*time.Second, watchedPID)
	if !ok {
		setLastError(errMsg)
		return ServerActionResult{OK: false, Error: errMsg}
	}
	liveProc := FindS1Process(ep.Endpoint, nil)
	var pidPtr *int
	if liveProc != nil {
		lifecycleMu.Lock()
		managedPID = liveProc.PID
		lifecycleMu.Unlock()
		pidPtr = &liveProc.PID
	} else if watchedPID > 0 {
		pidPtr = &watchedPID
	}
	setLastError("")
	ClearOfflineBackoff()
	return ServerActionResult{OK: true, PID: pidPtr, StillLoading: stillLoading}
}

func StopServer(opts ServerOptions) ServerActionResult {
	ep := ParseEndpoint(opts.Endpoint)
	setTransition("stopping")
	setLastError("")
	defer setTransition("")

	proc := FindS1Process(ep.Endpoint, nil)
	pids := make(map[int]struct{})
	if proc != nil && proc.PID > 0 {
		pids[proc.PID] = struct{}{}
	}
	lifecycleMu.Lock()
	if managedPID > 0 && isPIDAlive(managedPID) {
		pids[managedPID] = struct{}{}
	}
	lifecycleMu.Unlock()

	for pid := range pids {
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}

	deadline := time.Now().Add(3500 * time.Millisecond)
	for time.Now().Before(deadline) {
		stillAlive := false
		for pid := range pids {
			if isPIDAlive(pid) {
				stillAlive = true
				break
			}
		}
		if !stillAlive {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}

	var stopped []int
	for pid := range pids {
		if isPIDAlive(pid) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
		stopped = append(stopped, pid)
	}
	lifecycleMu.Lock()
	managedPID = 0
	lifecycleMu.Unlock()
	return ServerActionResult{OK: true, StoppedPIDs: stopped}
}

func RestartServer(opts ServerOptions) ServerActionResult {
	setTransition("restarting")
	defer setTransition("")
	_ = StopServer(opts)
	time.Sleep(300 * time.Millisecond)
	return StartServer(opts)
}
