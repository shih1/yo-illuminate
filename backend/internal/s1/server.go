package s1

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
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
	S1Proc           *types.ProcessInfo
	HasS1Proc        bool
	CheckHealth      bool
	IncludeMetrics   bool
	IncludeLogs      bool
}

type ServerActionResult struct {
	OK             bool                     `json:"ok"`
	AlreadyRunning bool                     `json:"alreadyRunning,omitempty"`
	PID            *int                     `json:"pid,omitempty"`
	StoppedPIDs    []int                    `json:"stoppedPids,omitempty"`
	StillLoading   bool                     `json:"stillLoading,omitempty"`
	LaunchAtBoot   *types.LaunchAtBootState `json:"launchAtBoot,omitempty"`
	Error          string                   `json:"error,omitempty"`
	Telemetry      *types.S1Telemetry       `json:"telemetry,omitempty"`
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

var (
	aiderPyRe    = regexp.MustCompile(`\bpython[\d.]*\s+.*\baider\b`)
	ollamaRunRe  = regexp.MustCompile(`\bollama\s+run\s+(\S+)(?:\s+(.*))?$`)
	mlxOrVllmRe  = regexp.MustCompile(`\b(mlx_lm\.server|mlx_lm\.generate|vllm\.entrypoints)\b`)
)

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

	if bin == "ollama" {
		if m := ollamaRunRe.FindStringSubmatch(cmd); len(m) >= 2 {
			out.Category = "local_model_client"
			out.Kind = "Ollama"
			out.ModelName = m[1]
			if len(m) >= 3 && strings.TrimSpace(m[2]) != "" {
				p := strings.TrimSpace(m[2])
				out.CLIPrompt = &p
			}
			return &out
		}
	}

	if bin == "llama-server" || bin == "llama-cli" || bin == "llama" {
		isOllama := strings.Contains(cmdLower, "ollama.app") || strings.Contains(cmdLower, ".ollama/models")
		hfModel := extractFlag(cmd, "-hf")
		if hfModel == "" {
			hfModel = extractFlag(cmd, "--hf-repo")
		}
		modelPath := extractFlag(cmd, "--model")
		if modelPath == "" {
			modelPath = extractFlag(cmd, "-m")
		}
		portStr := extractFlag(cmd, "--port")
		ctxStr := extractFlag(cmd, "-c")
		if ctxStr == "" {
			ctxStr = extractFlag(cmd, "--ctx-size")
		}

		var resolvedName string
		if hfModel != "" {
			parts := strings.Split(hfModel, "/")
			resolvedName = parts[len(parts)-1]
		} else if modelPath != "" && !strings.Contains(modelPath, "sha256-") {
			resolvedName = filepath.Base(modelPath)
		}

		isS1 := !isOllama && (strings.Contains(cmdLower, "clef-flash") ||
			strings.Contains(cmdLower, "clef_flash") ||
			strings.Contains(cmdLower, "openjev") ||
			strings.Contains(cmdLower, "systemone") ||
			(strings.Contains(cmdLower, "serve") && strings.Contains(cmdLower, "--metrics") && strings.Contains(cmdLower, "-ub 8192")))

		out.Category = "local_model_server"
		if isOllama {
			out.Kind = "Ollama"
		} else if isS1 {
			out.Kind = "SystemOne"
		} else {
			out.Kind = "llama.cpp"
		}
		out.IsOllamaBackend = isOllama
		out.IsS1Server = isS1
		mp := modelPath
		if mp == "" {
			mp = hfModel
		}
		if mp != "" {
			out.ModelPath = &mp
		}
		out.ModelName = resolvedName
		if p, err := strconv.Atoi(portStr); err == nil && p > 0 {
			out.Port = &p
		}
		if c, err := strconv.Atoi(ctxStr); err == nil && c > 0 {
			out.CtxSize = &c
		}
		return &out
	}

	if mlxOrVllmRe.MatchString(cmdLower) {
		out.Category = "local_model_server"
		if strings.Contains(cmdLower, "mlx") {
			out.Kind = "MLX"
		} else {
			out.Kind = "vLLM"
		}
		out.ModelName = extractFlag(cmd, "--model")
		if p, err := strconv.Atoi(extractFlag(cmd, "--port")); err == nil && p > 0 {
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
		if c.IsS1Server {
			return c
		}
		if c.Category == "local_model_server" && !c.IsOllamaBackend && c.Port != nil && *c.Port == ep.Port {
			return c
		}
	}
	return nil
}

func xmlEsc(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return r.Replace(s)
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
			return nil, "", fmt.Errorf("Clef-Flash GGUF model not found in %s", AppPaths.HFClefSnapshotsDir)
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
		"--metrics",
	)
	if sleepSec > 0 {
		args = append(args, "--sleep-idle-seconds", strconv.Itoa(sleepSec))
	}
	return args, modelPath, nil
}

func BuildLaunchdPlistXML(opts ServerOptions) (string, error) {
	llamaBin := ResolveLlamaBinary(opts.LlamaBin)
	if llamaBin == "" {
		return "", fmt.Errorf("llama binary not found at /opt/homebrew/bin/llama or /usr/local/bin/llama")
	}
	args, _, err := BuildServeArgs(opts)
	if err != nil {
		return "", err
	}
	allArgs := append([]string{llamaBin}, args...)
	var sb strings.Builder
	for _, a := range allArgs {
		sb.WriteString("    <string>" + xmlEsc(a) + "</string>\n")
	}

	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>%s</string>
  <key>ProgramArguments</key>
  <array>
%s  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <false/>
  <key>StandardOutPath</key>
  <string>%s</string>
  <key>StandardErrorPath</key>
  <string>%s</string>
  <key>EnvironmentVariables</key>
  <dict>
    <key>PATH</key>
    <string>/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin</string>
  </dict>
</dict>
</plist>
`, xmlEsc(LaunchdLabel), sb.String(), xmlEsc(AppPaths.LogPath), xmlEsc(AppPaths.LogPath)), nil
}

func guiDomain() string {
	return fmt.Sprintf("gui/%d", os.Getuid())
}

func runLaunchctl(args ...string) (string, error) {
	cmd := exec.Command("launchctl", args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

var pidPrintRe = regexp.MustCompile(`\bpid\s*=\s*(\d+)`)

func GetLaunchAtBootState() types.LaunchAtBootState {
	if runtime.GOOS != "darwin" {
		return types.LaunchAtBootState{
			Supported: false,
			PlistPath: AppPaths.PlistPath,
			Label:     LaunchdLabel,
		}
	}
	_, err := os.Stat(AppPaths.PlistPath)
	enabled := err == nil
	loaded := false
	var launchdPID *int
	out, lErr := runLaunchctl("print", guiDomain()+"/"+LaunchdLabel)
	if lErr == nil {
		loaded = true
		if m := pidPrintRe.FindStringSubmatch(out); len(m) >= 2 {
			if p, err := strconv.Atoi(m[1]); err == nil {
				launchdPID = &p
			}
		}
	}
	return types.LaunchAtBootState{
		Supported:  true,
		Enabled:    enabled,
		Loaded:     loaded,
		LaunchdPID: launchdPID,
		PlistPath:  AppPaths.PlistPath,
		Label:      LaunchdLabel,
	}
}

func ReadLogTail(maxLines int) []string {
	if maxLines <= 0 {
		maxLines = 24
	}
	f, err := os.Open(AppPaths.LogPath)
	if err != nil {
		return []string{}
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return []string{}
	}
	size := st.Size()
	toRead := int64(16384)
	if size < toRead {
		toRead = size
	}
	buf := make([]byte, toRead)
	_, err = f.ReadAt(buf, size-toRead)
	if err != nil && toRead == 0 {
		return []string{}
	}
	var lines []string
	for _, l := range strings.Split(string(buf), "\n") {
		l = strings.TrimRight(l, "\r")
		if strings.TrimSpace(l) != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return lines
}

func isPIDAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil
}

func waitForHealth(endpoint string, timeout time.Duration, watchPID int) (bool, bool, string) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		h := CheckHealth(endpoint, 600*time.Millisecond)
		if h.State == "online" {
			return true, false, ""
		}
		if watchPID > 0 && !isPIDAlive(watchPID) {
			tail := strings.Join(ReadLogTail(5), " | ")
			if tail == "" {
				tail = fmt.Sprintf("S1 server process (PID %d) exited prematurely.", watchPID)
			}
			return false, false, tail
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
		msg := fmt.Sprintf("Cannot start remote S1 endpoint (%s). Point s1Endpoint to 127.0.0.1 to manage locally.", ep.BaseURL)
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

	bootState := GetLaunchAtBootState()
	watchedPID := 0

	if bootState.Supported && bootState.Enabled {
		plistXML, err := BuildLaunchdPlistXML(opts)
		if err != nil {
			setLastError(err.Error())
			return ServerActionResult{OK: false, Error: err.Error()}
		}
		_ = os.MkdirAll(AppPaths.LaunchAgentsDir, 0o755)
		_ = os.WriteFile(AppPaths.PlistPath, []byte(plistXML), 0o644)
		domain := guiDomain()
		target := domain + "/" + LaunchdLabel
		_, _ = runLaunchctl("enable", target)
		if bootState.Loaded {
			_, _ = runLaunchctl("bootout", target)
			time.Sleep(200 * time.Millisecond)
		}
		if out, bErr := runLaunchctl("bootstrap", domain, AppPaths.PlistPath); bErr != nil {
			if kOut, kErr := runLaunchctl("kickstart", "-k", target); kErr != nil {
				msg := fmt.Sprintf("launchctl start failed: %s %s", strings.TrimSpace(out), strings.TrimSpace(kOut))
				setLastError(msg)
				return ServerActionResult{OK: false, Error: msg}
			}
		}
	} else {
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
		watchedPID = cmd.Process.Pid
		lifecycleMu.Lock()
		managedPID = watchedPID
		lifecycleMu.Unlock()
		go func() { _ = cmd.Wait() }()
	}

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

	bootState := GetLaunchAtBootState()
	proc := FindS1Process(ep.Endpoint, nil)
	pids := make(map[int]struct{})
	if proc != nil && proc.PID > 0 {
		pids[proc.PID] = struct{}{}
	}
	if bootState.LaunchdPID != nil && *bootState.LaunchdPID > 0 {
		pids[*bootState.LaunchdPID] = struct{}{}
	}
	lifecycleMu.Lock()
	if managedPID > 0 && isPIDAlive(managedPID) {
		pids[managedPID] = struct{}{}
	}
	lifecycleMu.Unlock()

	if bootState.Supported && bootState.Loaded && bootState.LaunchdPID != nil {
		_, _ = runLaunchctl("kill", "SIGTERM", guiDomain()+"/"+LaunchdLabel)
	}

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

func SetLaunchAtBoot(enabled bool, opts ServerOptions) ServerActionResult {
	if runtime.GOOS != "darwin" {
		msg := "Launch at boot via LaunchAgent is currently supported on macOS only."
		setLastError(msg)
		b := GetLaunchAtBootState()
		return ServerActionResult{OK: false, Error: msg, LaunchAtBoot: &b}
	}

	ep := ParseEndpoint(opts.Endpoint)
	domain := guiDomain()
	target := domain + "/" + LaunchdLabel
	setLastError("")

	if enabled {
		_ = os.MkdirAll(AppPaths.IlluminateDir, 0o755)
		_ = os.MkdirAll(AppPaths.LaunchAgentsDir, 0o755)
		plistXML, err := BuildLaunchdPlistXML(opts)
		if err != nil {
			setLastError(err.Error())
			b := GetLaunchAtBootState()
			return ServerActionResult{OK: false, Error: err.Error(), LaunchAtBoot: &b}
		}

		existingProc := FindS1Process(ep.Endpoint, nil)
		prevBoot := GetLaunchAtBootState()
		if prevBoot.Loaded {
			_, _ = runLaunchctl("bootout", target)
			time.Sleep(250 * time.Millisecond)
		}
		if existingProc != nil && (prevBoot.LaunchdPID == nil || existingProc.PID != *prevBoot.LaunchdPID) {
			_ = StopServer(opts)
			time.Sleep(250 * time.Millisecond)
		}

		if err := os.WriteFile(AppPaths.PlistPath, []byte(plistXML), 0o644); err != nil {
			setLastError(err.Error())
			b := GetLaunchAtBootState()
			return ServerActionResult{OK: false, Error: err.Error(), LaunchAtBoot: &b}
		}
		_, _ = runLaunchctl("enable", target)
		if out, err := runLaunchctl("bootstrap", domain, AppPaths.PlistPath); err != nil {
			msg := fmt.Sprintf("launchctl bootstrap failed: %s", strings.TrimSpace(out))
			setLastError(msg)
			b := GetLaunchAtBootState()
			return ServerActionResult{OK: false, Error: msg, LaunchAtBoot: &b}
		}
		_, _, _ = waitForHealth(ep.Endpoint, 12*time.Second, 0)
		ClearOfflineBackoff()
		b := GetLaunchAtBootState()
		return ServerActionResult{OK: true, LaunchAtBoot: &b}
	}

	_, _ = runLaunchctl("bootout", target)
	_ = os.Remove(AppPaths.PlistPath)
	lifecycleMu.Lock()
	managedPID = 0
	lifecycleMu.Unlock()
	b := GetLaunchAtBootState()
	return ServerActionResult{OK: true, LaunchAtBoot: &b}
}

func GetTelemetry(opts ServerOptions) types.S1Telemetry {
	ep := ParseEndpoint(opts.Endpoint)
	var proc *types.ProcessInfo
	if opts.HasS1Proc {
		proc = opts.S1Proc
	} else {
		proc = FindS1Process(ep.Endpoint, nil)
	}
	boot := GetLaunchAtBootState()
	llamaBin := ResolveLlamaBinary(opts.LlamaBin)
	modelPath := ResolveModelPath(opts.ModelPath)
	sleepSec := DefaultSleepIdleSec
	if opts.SleepIdleSeconds != nil {
		sleepSec = *opts.SleepIdleSeconds
	}

	lifecycleMu.Lock()
	curTrans := transition
	curErr := lastErrStr
	lifecycleMu.Unlock()

	shouldCheckHealth := proc != nil || curTrans != nil || opts.CheckHealth || opts.IncludeMetrics
	var health types.HealthStatus
	if shouldCheckHealth {
		health = CheckHealth(ep.Endpoint, 600*time.Millisecond)
	} else {
		health = types.HealthStatus{
			Reachable:  false,
			HTTPStatus: 0,
			State:      "offline",
			StatusText: "stopped",
		}
	}

	serverStatus := "offline"
	if curTrans != nil {
		serverStatus = *curTrans
	} else if health.State == "loading" {
		serverStatus = "loading"
	} else if health.State == "online" {
		serverStatus = "online"
	} else if proc != nil {
		serverStatus = "starting"
	}

	var metrics *types.PromMetrics
	if opts.IncludeMetrics && (health.State == "online" || health.State == "loading") {
		metrics = FetchPrometheusMetrics(ep.Endpoint, 800*time.Millisecond)
	}

	var logTail []string
	if opts.IncludeLogs {
		logTail = ReadLogTail(24)
	}

	var pidPtr, rssPtr *int
	var cpuPtr, memPtr *float64
	var elapsedPtr, startedPtr, cmdPtr *string
	if proc != nil {
		pid := proc.PID
		pidPtr = &pid
		cpu := proc.CPUPct
		cpuPtr = &cpu
		mem := proc.MemPct
		memPtr = &mem
		rss := proc.RSSMb
		rssPtr = &rss
		el := proc.Elapsed
		elapsedPtr = &el
		st := proc.Started
		startedPtr = &st
		cm := proc.Command
		cmdPtr = &cm
	} else if boot.LaunchdPID != nil {
		pidPtr = boot.LaunchdPID
	}

	var llamaPtr, mpPtr, mnPtr *string
	if llamaBin != "" {
		llamaPtr = &llamaBin
	}
	if modelPath != "" {
		mpPtr = &modelPath
		mn := filepath.Base(modelPath)
		mnPtr = &mn
	}

	return types.S1Telemetry{
		Status:       serverStatus,
		Endpoint:     ep.Endpoint,
		BaseURL:      ep.BaseURL,
		Host:         ep.Host,
		Port:         ep.Port,
		IsLocal:      ep.IsLocal,
		Running:      proc != nil || health.Reachable,
		PID:          pidPtr,
		CPUPct:       cpuPtr,
		MemPct:       memPtr,
		RSSMb:        rssPtr,
		Elapsed:      elapsedPtr,
		Started:      startedPtr,
		Command:      cmdPtr,
		Health:       health,
		Metrics:      metrics,
		LaunchAtBoot: boot,
		Config: types.S1ConfigSummary{
			LlamaBin:         llamaPtr,
			ModelPath:        mpPtr,
			ModelName:        mnPtr,
			SleepIdleSeconds: sleepSec,
			LogPath:          AppPaths.LogPath,
		},
		Transition: curTrans,
		LastError:  curErr,
		LogTail:    logTail,
	}
}
