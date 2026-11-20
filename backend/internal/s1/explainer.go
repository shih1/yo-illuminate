package s1

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"yo-illuminate/backend/internal/types"
)

const (
	WhyQuestion        = "why is this context incomplete for a one shot execution?"
	llmRequestTimeout  = 28 * time.Second
	maxWhyCacheEntries = 64
)

type ExplainOptions struct {
	Endpoint string
	Model    string
	Force    bool
}

var (
	whyCacheMu   sync.Mutex
	whyCacheKeys []string
	whyCache     = make(map[string]types.WhyExplanationResult)
)

func ClearExplanationCache() {
	whyCacheMu.Lock()
	whyCacheKeys = nil
	whyCache = make(map[string]types.WhyExplanationResult)
	whyCacheMu.Unlock()
}

func summarizeProbes(channels []types.ChannelScore) string {
	if len(channels) == 0 {
		return "No System-1 probe channels recorded."
	}
	var signal, entropy []types.ChannelScore
	for _, ch := range channels {
		if ch.Polarity > 0 {
			signal = append(signal, ch)
		} else {
			entropy = append(entropy, ch)
		}
	}
	sort.Slice(signal, func(i, j int) bool { return signal[i].Pct < signal[j].Pct })
	sort.Slice(entropy, func(i, j int) bool { return entropy[i].Pct > entropy[j].Pct })

	var weakSig []string
	for _, ch := range signal {
		if ch.Pct < 75 && len(weakSig) < 3 {
			weakSig = append(weakSig, fmt.Sprintf("%s (%s) = %d%%", ch.Short, ch.Label, ch.Pct))
		}
	}
	if len(weakSig) == 0 && len(signal) > 0 {
		limit := 2
		if len(signal) < limit {
			limit = len(signal)
		}
		for i := 0; i < limit; i++ {
			ch := signal[i]
			weakSig = append(weakSig, fmt.Sprintf("%s (%s) = %d%%", ch.Short, ch.Label, ch.Pct))
		}
	}

	var highEnt []string
	for _, ch := range entropy {
		if ch.Pct >= 15 && len(highEnt) < 3 {
			highEnt = append(highEnt, fmt.Sprintf("%s (%s) = %d%%", ch.Short, ch.Label, ch.Pct))
		}
	}

	var parts []string
	if len(weakSig) > 0 {
		parts = append(parts, "Weakest signal probes: "+strings.Join(weakSig, ", "))
	}
	if len(highEnt) > 0 {
		parts = append(parts, "Elevated risk probes: "+strings.Join(highEnt, ", "))
	}
	if len(parts) == 0 {
		return "All probes nominal."
	}
	return strings.Join(parts, " | ")
}

func buildExplainMessages(agent types.AgentCard) (string, string, string) {
	var channels []types.ChannelScore
	stateText := agent.StateText
	if agent.ScoreBreakdown != nil {
		channels = agent.ScoreBreakdown.Channels
		if stateText == "" {
			stateText = agent.ScoreBreakdown.StateText
		}
	} else if agent.Impulse != nil {
		channels = agent.Impulse.Channels
	}

	if stateText == "" {
		var fallbackParts []string
		if agent.Header != "" {
			fallbackParts = append(fallbackParts, "Agent: "+agent.Header)
		}
		if agent.ImpliedObjective != "" {
			fallbackParts = append(fallbackParts, "Implied Objective: "+agent.ImpliedObjective)
		}
		if agent.CurrentCmd != "" {
			fallbackParts = append(fallbackParts, "Current CMD: "+agent.CurrentCmd)
		}
		if agent.Summary != "" {
			fallbackParts = append(fallbackParts, "Summary: "+agent.Summary)
		}
		stateText = strings.Join(fallbackParts, "\n")
	}
	if len(stateText) > 1600 {
		stateText = stateText[:1600]
	}

	probeSummary := summarizeProbes(channels)
	pStr := "n/a"
	if agent.PPercent != nil {
		pStr = fmt.Sprintf("%d%%", *agent.PPercent)
	}

	systemPrompt := "You are a senior software engineering assistant reviewing a coding agent prompt and trajectory context. " +
		`Answer the question "why is this context incomplete for a one shot execution?" directly in 3 concise bullet points (max 75 words total). ` +
		"Cite the specific missing software engineering details in the prompt (such as missing target files/folder taxonomy, undefined scope boundaries, unstated constraints, or missing verification tests/commands) that explain the low System-1 probe scores."

	var lines []string
	lines = append(lines, "In software engineering, "+WhyQuestion)
	lines = append(lines, "")
	lines = append(lines, fmt.Sprintf("System-1 Composite Confidence: %s (%s)", pStr, agent.Callout))
	lines = append(lines, "System-1 Probe Diagnostics: "+probeSummary)
	if agent.ImpliedObjective != "" {
		lines = append(lines, fmt.Sprintf("Active User Objective: %q", agent.ImpliedObjective))
	}
	lines = append(lines, "")
	lines = append(lines, "Serialized Agent Context:")
	lines = append(lines, stateText)
	lines = append(lines, "")
	lines = append(lines, "List 3 specific software engineering reasons why this context is incomplete for a one-shot execution:")

	return systemPrompt, strings.Join(lines, "\n"), probeSummary
}

func extractTextFromLLMJSON(data map[string]any) (string, string, bool) {
	modelName, _ := data["model"].(string)
	if doneVal, hasDone := data["done"].(bool); hasDone && !doneVal {
		return "", modelName, false
	}
	if msg, ok := data["message"].(map[string]any); ok {
		if c, ok := msg["content"].(string); ok && strings.TrimSpace(c) != "" {
			return strings.TrimSpace(c), modelName, true
		}
	}
	if resp, ok := data["response"].(string); ok && strings.TrimSpace(resp) != "" {
		return strings.TrimSpace(resp), modelName, true
	}
	if choices, ok := data["choices"].([]any); ok && len(choices) > 0 {
		if first, ok := choices[0].(map[string]any); ok {
			if msg, ok := first["message"].(map[string]any); ok {
				if c, ok := msg["content"].(string); ok && strings.TrimSpace(c) != "" {
					return strings.TrimSpace(c), modelName, true
				}
			}
			if txt, ok := first["text"].(string); ok && strings.TrimSpace(txt) != "" {
				return strings.TrimSpace(txt), modelName, true
			}
		}
	}
	return "", modelName, false
}

func callLLMOnce(endpoint, model, systemPrompt, userPrompt string) (string, string, int64, error) {
	lowerEp := strings.ToLower(endpoint)
	isOpenAICompat := strings.Contains(lowerEp, "/v1/chat/completions")
	isOllamaGenerate := strings.Contains(lowerEp, "/api/generate")

	var payload map[string]any
	if isOpenAICompat {
		payload = map[string]any{
			"model":       model,
			"temperature": 0.2,
			"max_tokens":  160,
			"messages": []map[string]string{
				{"role": "system", "content": systemPrompt},
				{"role": "user", "content": userPrompt},
			},
		}
	} else if isOllamaGenerate {
		payload = map[string]any{
			"model":      model,
			"stream":     false,
			"keep_alive": "10m",
			"options": map[string]any{
				"num_ctx":     1536,
				"temperature": 0.2,
				"num_predict": 160,
			},
			"system": systemPrompt,
			"prompt": userPrompt,
		}
	} else {
		payload = map[string]any{
			"model":      model,
			"stream":     false,
			"keep_alive": "10m",
			"options": map[string]any{
				"num_ctx":     1536,
				"temperature": 0.2,
				"num_predict": 160,
			},
			"messages": []map[string]string{
				{"role": "system", "content": systemPrompt},
				{"role": "user", "content": userPrompt},
			},
		}
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", model, 0, err
	}

	client := &http.Client{Timeout: llmRequestTimeout}
	t0 := time.Now()
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", model, 0, fmt.Errorf("invalid LLM endpoint %s: %w", endpoint, err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", model, 0, err
	}
	defer resp.Body.Close()

	latencyMs := time.Since(t0).Milliseconds()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := string(raw)
		if len(snippet) > 180 {
			snippet = snippet[:180]
		}
		return "", model, latencyMs, fmt.Errorf("LLM HTTP %d: %s", resp.StatusCode, snippet)
	}

	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", model, latencyMs, fmt.Errorf("LLM JSON parse error: %w", err)
	}

	txt, usedModel, ok := extractTextFromLLMJSON(parsed)
	if !ok || txt == "" {
		return "", model, latencyMs, fmt.Errorf("model %q returned empty response (check VRAM / model availability)", model)
	}
	if usedModel == "" {
		usedModel = model
	}
	return txt, usedModel, latencyMs, nil
}

// ExplainWhyIncomplete generates an on-demand System-2 LLM `str` answer to:
// "why is this context incomplete for a one shot execution?"
func ExplainWhyIncomplete(agent types.AgentCard, opts ExplainOptions) types.WhyExplanationResult {
	endpoint := strings.TrimSpace(opts.Endpoint)
	if endpoint == "" {
		endpoint = EffectiveDefaultLLMURL()
	}
	requestedModel := strings.TrimSpace(opts.Model)
	if requestedModel == "" {
		requestedModel = EffectiveDefaultLLMModel()
	}

	systemPrompt, userPrompt, probeSummary := buildExplainMessages(agent)
	h := sha1.Sum([]byte(endpoint + "\n" + requestedModel + "\n" + userPrompt))
	cacheKey := hex.EncodeToString(h[:])

	if !opts.Force {
		whyCacheMu.Lock()
		if cached, ok := whyCache[cacheKey]; ok {
			whyCacheMu.Unlock()
			cached.Cached = true
			return cached
		}
		whyCacheMu.Unlock()
	}

	txt, usedModel, latencyMs, err := callLLMOnce(endpoint, requestedModel, systemPrompt, userPrompt)
	if err != nil && strings.Contains(endpoint, "11434") && requestedModel != "deepseek-coder:latest" {
		// Retry with compact local model if larger local model hit Metal VRAM limits alongside Clef-Flash
		if fallbackTxt, fallbackModel, fallbackLat, fallbackErr := callLLMOnce(endpoint, "deepseek-coder:latest", systemPrompt, userPrompt); fallbackErr == nil {
			txt = fallbackTxt
			usedModel = fallbackModel
			latencyMs = fallbackLat
			err = nil
		}
	}

	if err != nil {
		return types.WhyExplanationResult{
			OK:           false,
			Question:     WhyQuestion,
			Model:        requestedModel,
			Endpoint:     endpoint,
			ProbeSummary: probeSummary,
			Error:        err.Error(),
		}
	}

	out := types.WhyExplanationResult{
		OK:           true,
		Question:     WhyQuestion,
		Response:     txt,
		Model:        usedModel,
		Endpoint:     endpoint,
		LatencyMs:    latencyMs,
		ProbeSummary: probeSummary,
		EvaluatedAt:  time.Now().UTC().Format(time.RFC3339),
		Cached:       false,
	}

	whyCacheMu.Lock()
	if _, exists := whyCache[cacheKey]; !exists {
		if len(whyCacheKeys) >= maxWhyCacheEntries {
			oldest := whyCacheKeys[0]
			whyCacheKeys = whyCacheKeys[1:]
			delete(whyCache, oldest)
		}
		whyCacheKeys = append(whyCacheKeys, cacheKey)
	}
	whyCache[cacheKey] = out
	whyCacheMu.Unlock()

	return out
}
