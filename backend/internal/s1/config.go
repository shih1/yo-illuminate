package s1

import (
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	DefaultS1URL = "http://127.0.0.1:8080/v1/systemone"
)

type Paths struct {
	HomeDir            string
	IlluminateDir      string
	CompletedTasksPath string
	ConversationsDir   string
	BrainDir           string
}

var AppPaths = initPaths()

func initPaths() Paths {
	home, _ := os.UserHomeDir()
	illum := filepath.Join(home, ".illuminate")

	return Paths{
		HomeDir:            home,
		IlluminateDir:      illum,
		CompletedTasksPath: filepath.Join(illum, "completed-tasks.jsonl"),
		ConversationsDir:   filepath.Join(illum, "conversations"),
		BrainDir:           filepath.Join(home, ".gemini", "antigravity-cli", "brain"),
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
