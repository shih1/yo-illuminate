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

	if runes := []rune(stateText); len(runes) > 1800 {
		stateText = string(runes[:750]) + "\n…\n" + string(runes[len(runes)-1000:])
	}

	probeSummary := summarizeProbes(channels)
	pStr := "n/a"
	if agent.PPercent != nil {
		pStr = fmt.Sprintf("%d%%", *agent.PPercent)
	}

	systemPrompt := "You are a senior software engineering assistant reviewing a coding prompt and compressed trajectory context for a software codebase. " +
		`Answer "why is this context incomplete for a one shot execution?" in 3 short, distinct bullet points (1 sentence per bullet, max 65 words total). ` +
		"Focus on concrete missing engineering specs: (1) target files or folder structure, (2) scope & architectural constraints, and (3) verification or test criteria."

	var lines []string
	lines = append(lines, "In software engineering, "+WhyQuestion)
	lines = append(lines, fmt.Sprintf("Repo: %s | S1 Geometric Mean Confidence: %s | %s", agent.Repo, pStr, probeSummary))
	if agent.ImpliedObjective != "" {
		lines = append(lines, fmt.Sprintf("Coding Prompt: %q", agent.ImpliedObjective))
	}
	if stateText != "" {
		lines = append(lines, "Compressed Session Context:\n"+stateText)
	}
	lines = append(lines, "Give 3 short 1-sentence bullet points explaining what is missing from this coding prompt for a one-shot execution (1. Target structure/files, 2. Scope/constraints, 3. Verification steps):")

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
			"keep_alive": "5m",
			"options": map[string]any{
				"num_ctx":        1024,
				"temperature":    0.2,
				"repeat_penalty": 1.18,
				"num_predict":    180,
			},
			"system": systemPrompt,
			"prompt": userPrompt,
		}
	} else {
		payload = map[string]any{
			"model":      model,
			"stream":     false,
			"keep_alive": "5m",
			"options": map[string]any{
				"num_ctx":        1024,
				"temperature":    0.2,
				"repeat_penalty": 1.18,
				"num_predict":    180,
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

	if strings.TrimSpace(agent.StateText) == "" && (agent.ScoreBreakdown == nil || strings.TrimSpace(agent.ScoreBreakdown.StateText) == "") {
		return types.WhyExplanationResult{
			OK:       false,
			Question: WhyQuestion,
			Model:    requestedModel,
			Endpoint: endpoint,
			Error:    "No transcript or prompt context observed yet.",
		}
	}

	if agent.ScoreBreakdown == nil && agent.Impulse == nil && strings.TrimSpace(agent.StateText) != "" {
		if imp, err := ProbeSystemOne(agent.StateText, ProbeOptions{}); err == nil && imp != nil {
			pPct := imp.PPercent
			agent.PPercent = &pPct
			agent.Callout = imp.Callout
			agent.Impulse = imp
		}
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
