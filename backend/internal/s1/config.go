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
	DefaultSleepIdleSec = 60
)

type Paths struct {
	HomeDir            string
	IlluminateDir      string
	ModelsDir          string
	RegistryPath       string
	CompletedTasksPath string
	ConversationsDir   string
	SwarmsDir          string
	LogPath            string
	HFHubDir           string
	HFClefSnapshotsDir string
	BrainDir           string
	ClaudeDir          string
}

var AppPaths = initPaths()

func initPaths() Paths {
	home, _ := os.UserHomeDir()
	illum := filepath.Join(home, ".illuminate")
	hfHub := filepath.Join(home, ".cache", "huggingface", "hub")

	return Paths{
		HomeDir:            home,
		IlluminateDir:      illum,
		ModelsDir:          filepath.Join(illum, "models"),
		RegistryPath:       filepath.Join(illum, "s1-models.json"),
		CompletedTasksPath: filepath.Join(illum, "completed-tasks.jsonl"),
		ConversationsDir:   filepath.Join(illum, "conversations"),
		SwarmsDir:          filepath.Join(illum, "swarms"),
		LogPath:            filepath.Join(illum, "s1-server.log"),
		HFHubDir:           hfHub,
		HFClefSnapshotsDir: filepath.Join(hfHub, "models--ggml-org--Clef-Flash-GGUF", "snapshots"),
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

func EffectiveFilterS1URL() string {
	if v := strings.TrimSpace(os.Getenv("ILLUMINATE_S1_FILTER_URL")); v != "" {
		return v
	}
	return EffectiveDefaultS1URL()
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
