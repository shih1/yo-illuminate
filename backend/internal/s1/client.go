package s1

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"yo-illuminate/backend/internal/types"
)

const (
	DefaultRequestTimeout = 30 * time.Second
	maxStage1TurnRunes    = 2000
)

// boundTurnForStage1 trims oversized single turns (head + tail) before Stage 1
// load-bearing classification so giant assistant replies don't stall Clef-Flash.
func boundTurnForStage1(text string, maxRunes int) string {
	trimmed := strings.TrimSpace(text)
	if maxRunes <= 0 {
		return trimmed
	}
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed
	}
	headLen := (maxRunes * 2) / 3
	tailLen := maxRunes - headLen - 3
	if tailLen < 1 {
		return string(runes[:maxRunes])
	}
	return strings.TrimRight(string(runes[:headLen]), " \t\n") + "\n…\n" + strings.TrimLeft(string(runes[len(runes)-tailLen:]), " \t\n")
}

// Shared HTTP client with keep-alive pooling for Clef-Flash.
var s1HTTPClient = &http.Client{
	Timeout: DefaultRequestTimeout,
	Transport: &http.Transport{
		MaxIdleConns:        8,
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     90 * time.Second,
	},
}

type ProbeOptions struct {
	Endpoint string
	Model    string
	Timeout  time.Duration
}

type noulQuestion struct {
	Type         string `json:"type"`
	Instructions string `json:"instructions"`
}

type s1RequestPayload struct {
	Model     string                  `json:"model"`
	State     string                  `json:"state"`
	Questions map[string]noulQuestion `json:"questions"`
}

type s1ResponsePayload struct {
	Model   string `json:"model"`
	Answers map[string]struct {
		Noul *float64 `json:"noul"`
	} `json:"answers"`
	Usage struct {
		InputTokens *int `json:"input_tokens"`
	} `json:"usage"`
}

// ProbeSystemOne executes a single forward-pass POST /v1/systemone for Godspeed readiness.
func ProbeSystemOne(stateText string, opts ProbeOptions) (*types.ImpulseResult, error) {
	endpoint := strings.TrimSpace(opts.Endpoint)
	if endpoint == "" {
		endpoint = EffectiveDefaultS1URL()
	}
	model := strings.TrimSpace(opts.Model)
	if model == "" {
		model = "clef-flash"
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultRequestTimeout
	}

	bodyBytes, err := json.Marshal(s1RequestPayload{
		Model: model,
		State: stateText,
		Questions: map[string]noulQuestion{
			"godspeed": {Type: "noul", Instructions: GodspeedPrompt},
		},
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("invalid S1 endpoint %s: %w", endpoint, err)
	}
	req.Header.Set("Content-Type", "application/json")

	client := s1HTTPClient
	if timeout != DefaultRequestTimeout {
		client = &http.Client{Timeout: timeout, Transport: s1HTTPClient.Transport}
	}
	t0 := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	latMs := time.Since(t0).Milliseconds()
	rawBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := string(rawBody)
		if len(snippet) > 180 {
			snippet = snippet[:180]
		}
		return nil, fmt.Errorf("S1 HTTP %d: %s", resp.StatusCode, snippet)
	}

	var parsed s1ResponsePayload
	if err := json.Unmarshal(rawBody, &parsed); err != nil {
		return nil, fmt.Errorf("S1 JSON parse error: %w", err)
	}

	ans, ok := parsed.Answers["godspeed"]
	if !ok || ans.Noul == nil {
		return nil, fmt.Errorf("S1 returned no valid godspeed noul answer")
	}

	respModel := parsed.Model
	if respModel == "" {
		respModel = model
	}
	res := BuildGodspeedResult(*ans.Noul, ImpulseMeta{
		Model:       respModel,
		InputTokens: parsed.Usage.InputTokens,
		LatencyMs:   &latMs,
		EvaluatedAt: time.Now().UTC().Format(time.RFC3339),
	})
	if res == nil {
		return nil, fmt.Errorf("S1 returned invalid godspeed probability")
	}
	return res, nil
}

// ProbeLoadBearing executes a Stage 1 noul check to decide whether a single user or agent turn
// is load-bearing for the coding task (returns probability in [0, 1]).
func ProbeLoadBearing(role, text string, opts ProbeOptions) (float64, error) {
	endpoint := strings.TrimSpace(opts.Endpoint)
	if endpoint == "" {
		endpoint = EffectiveFilterS1URL()
	}
	model := strings.TrimSpace(opts.Model)
	if model == "" {
		model = "clef-flash"
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultRequestTimeout
	}
	prompt := UserLoadBearingPrompt
	if role == "agent" {
		prompt = AgentLoadBearingPrompt
	}

	bodyBytes, err := json.Marshal(s1RequestPayload{
		Model: model,
		State: boundTurnForStage1(text, maxStage1TurnRunes),
		Questions: map[string]noulQuestion{
			"load_bearing": {Type: "noul", Instructions: prompt},
		},
	})
	if err != nil {
		return 0, err
	}

	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return 0, fmt.Errorf("invalid S1 filter endpoint %s: %w", endpoint, err)
	}
	req.Header.Set("Content-Type", "application/json")

	client := s1HTTPClient
	if timeout != DefaultRequestTimeout {
		client = &http.Client{Timeout: timeout, Transport: s1HTTPClient.Transport}
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	rawBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := string(rawBody)
		if len(snippet) > 180 {
			snippet = snippet[:180]
		}
		return 0, fmt.Errorf("S1 filter HTTP %d: %s", resp.StatusCode, snippet)
	}

	var parsed s1ResponsePayload
	if err := json.Unmarshal(rawBody, &parsed); err != nil {
		return 0, fmt.Errorf("S1 filter JSON parse error: %w", err)
	}
	ans, ok := parsed.Answers["load_bearing"]
	if !ok || ans.Noul == nil {
		return 0, fmt.Errorf("S1 filter returned no valid load_bearing noul answer")
	}
	p := *ans.Noul
	if p < 0 {
		p = 0
	} else if p > 1 {
		p = 1
	}
	return p, nil
}
