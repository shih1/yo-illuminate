package s1

import (
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	DefaultS1URL        = "http://127.0.0.1:8080/v1/systemone"
	DefaultLLMURL       = "http://127.0.0.1:11434/api/chat"
	DefaultLLMModel     = "deepseek-coder:latest"
	DefaultSleepIdleSec = 60
	LaunchdLabel        = "com.illuminate.s1-server"
)

type Paths struct {
	HomeDir            string
	IlluminateDir      string
	ModelsDir          string
	SettingsPath       string
	RegistryPath       string
	BenchmarksPath     string
	LogPath            string
	LaunchAgentsDir    string
	PlistPath          string
	HFHubDir           string
	HFClefSnapshotsDir string
	GoldenCasesPath    string
	BrainDir           string
	ClaudeDir          string
}

var AppPaths = initPaths()

func initPaths() Paths {
	home, _ := os.UserHomeDir()
	illum := filepath.Join(home, ".illuminate")
	launchDir := filepath.Join(home, "Library", "LaunchAgents")
	hfHub := filepath.Join(home, ".cache", "huggingface", "hub")

	// Resolve repo root relative to executable or working directory
	golden := filepath.Join(home, "yo-illuminate", "tests", "golden_contexts.json")
	if exe, err := os.Executable(); err == nil {
		cand := filepath.Clean(filepath.Join(filepath.Dir(exe), "..", "..", "tests", "golden_contexts.json"))
		if _, err := os.Stat(cand); err == nil {
			golden = cand
		}
	}

	return Paths{
		HomeDir:            home,
		IlluminateDir:      illum,
		ModelsDir:          filepath.Join(illum, "models"),
		SettingsPath:       filepath.Join(illum, "hud-settings.json"),
		RegistryPath:       filepath.Join(illum, "s1-models.json"),
		BenchmarksPath:     filepath.Join(illum, "s1-benchmarks.json"),
		LogPath:            filepath.Join(illum, "s1-server.log"),
		LaunchAgentsDir:    launchDir,
		PlistPath:          filepath.Join(launchDir, LaunchdLabel+".plist"),
		HFHubDir:           hfHub,
		HFClefSnapshotsDir: filepath.Join(hfHub, "models--ggml-org--Clef-Flash-GGUF", "snapshots"),
		GoldenCasesPath:    golden,
		BrainDir:           filepath.Join(home, ".gemini", "antigravity-cli", "brain"),
		ClaudeDir:          filepath.Join(home, ".claude", "projects"),
	}
}

func EffectiveDefaultS1URL() string {
	if v := strings.TrimSpace(os.Getenv("ILLUMINATE_S1_URL")); v != "" {
		return v
	}
	return DefaultS1URL
}

func EffectiveDefaultLLMURL() string {
	if v := strings.TrimSpace(os.Getenv("ILLUMINATE_LLM_URL")); v != "" {
		return v
	}
	return DefaultLLMURL
}

func EffectiveDefaultLLMModel() string {
	if v := strings.TrimSpace(os.Getenv("ILLUMINATE_LLM_MODEL")); v != "" {
		return v
	}
	return DefaultLLMModel
}

type EndpointInfo struct {
	Protocol string
	Host     string
	Port     int
	BaseURL  string
	IsLocal  bool
	Endpoint string
}

func ParseEndpoint(raw string) EndpointInfo {
	if strings.TrimSpace(raw) == "" {
		raw = EffectiveDefaultS1URL()
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		u, _ = url.Parse(DefaultS1URL)
	}
	proto := "http:"
	if u.Scheme == "https" {
		proto = "https:"
	}
	host := u.Hostname()
	if host == "" {
		host = "127.0.0.1"
	}
	port := 8080
	if proto == "https:" {
		port = 443
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n > 0 {
			port = n
		}
	}
	baseURL := proto + "//" + host + ":" + strconv.Itoa(port)
	isLocal := host == "127.0.0.1" || host == "localhost" || host == "::1"
	return EndpointInfo{
		Protocol: proto,
		Host:     host,
		Port:     port,
		BaseURL:  baseURL,
		IsLocal:  isLocal,
		Endpoint: u.String(),
	}
}

func ResolveLlamaBinary(custom string) string {
	candidates := []string{
		custom,
		os.Getenv("ILLUMINATE_LLAMA_BIN"),
		"/opt/homebrew/bin/llama",
		"/usr/local/bin/llama",
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

func ResolveModelPath(custom string) string {
	if custom != "" {
		if st, err := os.Stat(custom); err == nil && !st.IsDir() {
			return custom
		}
	}
	if envModel := os.Getenv("ILLUMINATE_S1_MODEL"); envModel != "" {
		if st, err := os.Stat(envModel); err == nil && !st.IsDir() {
			return envModel
		}
	}
	entries, err := os.ReadDir(AppPaths.HFClefSnapshotsDir)
	if err != nil {
		return ""
	}
	type snapDir struct {
		path  string
		mtime int64
	}
	var snaps []snapDir
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p := filepath.Join(AppPaths.HFClefSnapshotsDir, e.Name())
		var mt int64
		if info, err := e.Info(); err == nil {
			mt = info.ModTime().UnixMilli()
		}
		snaps = append(snaps, snapDir{path: p, mtime: mt})
	}
	sort.Slice(snaps, func(i, j int) bool { return snaps[i].mtime > snaps[j].mtime })

	for _, s := range snaps {
		pref := filepath.Join(s.path, "Clef-Flash-Q4_K_M.gguf")
		if _, err := os.Stat(pref); err == nil {
			return pref
		}
		files, _ := os.ReadDir(s.path)
		for _, f := range files {
			lower := strings.ToLower(f.Name())
			if strings.HasSuffix(lower, ".gguf") && !strings.HasPrefix(lower, "mmproj-") {
				return filepath.Join(s.path, f.Name())
			}
		}
	}
	return ""
}
