package s1

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"yo-illuminate/backend/internal/types"
)

const DefaultRequestTimeout = 30 * time.Second

type ProbeOptions struct {
	Endpoint  string
	Model     string
	ProbeBank string
	Timeout   time.Duration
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

// ProbeSystemOne executes a single forward-pass POST to /v1/systemone.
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

	bank := GetProbeBank(opts.ProbeBank)
	questions := make(map[string]noulQuestion, len(bank.Probes))
	for _, p := range bank.Probes {
		questions[p.Key] = noulQuestion{Type: "noul", Instructions: p.Instructions}
	}

	bodyBytes, err := json.Marshal(s1RequestPayload{
		Model:     model,
		State:     stateText,
		Questions: questions,
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("invalid S1 endpoint %s: %w", endpoint, err)
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: timeout}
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

	rawProbes := make(map[string]float64, len(bank.Probes))
	for _, def := range bank.Probes {
		if ans, ok := parsed.Answers[def.Key]; ok && ans.Noul != nil {
			rawProbes[def.Key] = *ans.Noul
		}
	}

	respModel := parsed.Model
	if respModel == "" {
		respModel = model
	}
	res := ComputeCompositeImpulse(rawProbes, ImpulseMeta{
		Model:       respModel,
		ProbeBank:   bank.ID,
		InputTokens: parsed.Usage.InputTokens,
		LatencyMs:   &latMs,
		EvaluatedAt: time.Now().UTC().Format(time.RFC3339),
	})
	if res == nil {
		return nil, fmt.Errorf("S1 returned no valid noul probe answers")
	}
	return res, nil
}

func CheckHealth(endpoint string, timeout time.Duration) types.HealthStatus {
	if timeout <= 0 {
		timeout = 700 * time.Millisecond
	}
	ep := ParseEndpoint(endpoint)
	client := &http.Client{Timeout: timeout}
	resp, err := client.Get(ep.BaseURL + "/health")
	if err != nil {
		msg := err.Error()
		return types.HealthStatus{
			Reachable:  false,
			HTTPStatus: 0,
			State:      "offline",
			StatusText: "unreachable",
			Error:      &msg,
		}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode == 200 {
		statusText := "ok"
		var parsed struct {
			Status string `json:"status"`
		}
		if json.Unmarshal(body, &parsed) == nil && parsed.Status != "" {
			statusText = parsed.Status
		}
		return types.HealthStatus{
			Reachable:  true,
			HTTPStatus: 200,
			State:      "online",
			StatusText: statusText,
			Error:      nil,
		}
	}
	if resp.StatusCode == 503 {
		statusText := "loading model"
		var parsed struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(body, &parsed) == nil && parsed.Error.Message != "" {
			statusText = parsed.Error.Message
		}
		return types.HealthStatus{
			Reachable:  true,
			HTTPStatus: 503,
			State:      "loading",
			StatusText: statusText,
			Error:      nil,
		}
	}
	msg := fmt.Sprintf("HTTP %d", resp.StatusCode)
	return types.HealthStatus{
		Reachable:  false,
		HTTPStatus: resp.StatusCode,
		State:      "offline",
		StatusText: msg,
		Error:      &msg,
	}
}

var promLineRe = regexp.MustCompile(`^([a-zA-Z_:][a-zA-Z0-9_:]*)(?:\{[^}]*\})?\s+([-+]?(?:\d+\.?\d*|\.\d+)(?:[eE][-+]?\d+)?|NaN|[+-]?Inf)`)

func ParsePrometheusMetrics(text string) map[string]float64 {
	out := make(map[string]float64)
	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		m := promLineRe.FindStringSubmatch(line)
		if len(m) < 3 {
			continue
		}
		val, err := strconv.ParseFloat(m[2], 64)
		if err == nil && !math.IsNaN(val) && !math.IsInf(val, 0) {
			out[m[1]] = val
		}
	}
	return out
}

func FetchPrometheusMetrics(endpoint string, timeout time.Duration) *types.PromMetrics {
	if timeout <= 0 {
		timeout = 800 * time.Millisecond
	}
	ep := ParseEndpoint(endpoint)
	client := &http.Client{Timeout: timeout}
	resp, err := client.Get(ep.BaseURL + "/metrics")
	if err != nil {
		return &types.PromMetrics{Available: false, Reason: err.Error()}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		reason := fmt.Sprintf("HTTP %d", resp.StatusCode)
		if resp.StatusCode == 501 {
			reason = "disabled (--metrics not set)"
		}
		return &types.PromMetrics{Available: false, Reason: reason}
	}
	body, _ := io.ReadAll(resp.Body)
	raw := ParsePrometheusMetrics(string(body))
	ptr := func(k string) *float64 {
		if v, ok := raw[k]; ok {
			val := v
			return &val
		}
		return nil
	}
	return &types.PromMetrics{
		Available:            true,
		PromptTokensTotal:    ptr("llamacpp:prompt_tokens_total"),
		PromptSecondsTotal:   ptr("llamacpp:prompt_seconds_total"),
		PromptTokensPerSec:   ptr("llamacpp:prompt_tokens_seconds"),
		TokensPredictedTotal: ptr("llamacpp:tokens_predicted_total"),
		RequestsProcessing:   ptr("llamacpp:requests_processing"),
		RequestsDeferred:     ptr("llamacpp:requests_deferred"),
		KVCacheUsageRatio:    ptr("llamacpp:kv_cache_usage_ratio"),
		KVCacheTokens:        ptr("llamacpp:kv_cache_tokens"),
	}
}
