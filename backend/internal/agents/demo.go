package agents

import (
	"time"

	"yo-illuminate/backend/internal/s1"
	"yo-illuminate/backend/internal/types"
)

func makeDemoAgent(base types.AgentCard, rawProbes map[string]float64, history []types.HistoryPoint) types.AgentCard {
	tok := 948
	lat := int64(3620)
	imp := s1.ComputeCompositeImpulse(rawProbes, s1.ImpulseMeta{
		Model:       "ggml-org/Clef-Flash-GGUF:Q4_K_M",
		ProbeBank:   "impulse_8",
		InputTokens: &tok,
		LatencyMs:   &lat,
	})
	base.OK = true
	base.IsLive = true
	base.S1Status = "ready"
	pConf := imp.PConfidence
	pPct := imp.PPercent
	base.POneShot = &pConf
	base.PPercent = &pPct
	base.Impulse = imp
	base.History = history
	base.Callout = imp.Callout
	base.Tone = imp.Tone
	stateText := "Agent: " + base.Kind + " in repo " + base.Repo +
		"\n\nInitial User Request:\n" + base.ImpliedObjective +
		"\n\nRecent Actions:\n- " + base.CurrentCmd +
		"\n\nLatest Agent Note:\n" + base.Summary
	base.StateText = stateText
	base.ScoreBreakdown = &types.ScoreBreakdown{
		Engine:      "system-one-impulse",
		Model:       imp.Model,
		Endpoint:    s1.DefaultS1URL,
		InputTokens: imp.InputTokens,
		LatencyMs:   imp.LatencyMs,
		PConfidence: imp.PConfidence,
		SignalMean:  imp.SignalMean,
		EntropyMean: imp.EntropyMean,
		Channels:    imp.Channels,
		Fault:       imp.Fault,
		EvaluatedAt: imp.EvaluatedAt,
		StateText:   stateText,
	}
	base.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	return base
}

func intPtr(v int) *int { return &v }

var DemoAgentsTimeline = [][]types.AgentCard{
	{
		makeDemoAgent(
			types.AgentCard{
				ID:               "demo:793",
				PID:              intPtr(793),
				Kind:             "Claude",
				FileName:         "po-box.jsonl (demo)",
				Repo:             "PO-BOX",
				Header:           "Claude - PO-BOX - PS 793",
				SidebarLabel:     "Claude · PS 793",
				Summary:          "clean spec + tight verification criteria",
				PWD:              "in repo PO-BOX",
				CurrentCmd:       `"git log -n 5"`,
				ImpliedObjective: "implement webhook signature check",
				Role:             "code monkey",
				S1BState:         "not_done",
				ContextTokens:    16400,
				Metrics:          types.AgentMetrics{Steps: 4, ToolCalls: 3, CacheHitPct: intPtr(89), ContextTokens: 16400, TotalTokens: 16400},
			},
			map[string]float64{
				"clear_goal": 0.818, "clear_plan": 0.811, "clear_verification": 0.889, "enough_context": 0.59,
				"ambiguity": 0.074, "missing_info": 0.325, "contradiction": 0.009, "guessing_risk": 0.144,
			},
			[]types.HistoryPoint{{Turn: 1, P: 82}},
		),
		makeDemoAgent(
			types.AgentCard{
				ID:               "demo:39258",
				PID:              intPtr(39258),
				Kind:             "AGY",
				FileName:         "yo-illuminate.jsonl (demo)",
				Repo:             "yo-illuminate",
				Header:           "Gemini - yo-illuminate - PS 39258",
				SidebarLabel:     "Gemini · PS 39258",
				Summary:          "composite impulse bank wired to Clef-Flash",
				PWD:              "in repo yo-illuminate",
				CurrentCmd:       `"go build ./cmd/illuminate"`,
				ImpliedObjective: "typed Go S1 daemon + folder architecture",
				Role:             "builder",
				S1BState:         "not_done",
				ContextTokens:    42100,
				Metrics:          types.AgentMetrics{Steps: 11, ToolCalls: 9, CacheHitPct: intPtr(92), ContextTokens: 42100, TotalTokens: 42100},
			},
			map[string]float64{
				"clear_goal": 0.902, "clear_plan": 0.845, "clear_verification": 0.831, "enough_context": 0.774,
				"ambiguity": 0.068, "missing_info": 0.192, "contradiction": 0.011, "guessing_risk": 0.115,
			},
			[]types.HistoryPoint{{Turn: 1, P: 79}, {Turn: 2, P: 85}, {Turn: 3, P: 87}},
		),
	},
	{
		makeDemoAgent(
			types.AgentCard{
				ID:               "demo:793",
				PID:              intPtr(793),
				Kind:             "Claude",
				FileName:         "po-box.jsonl (demo)",
				Repo:             "PO-BOX",
				Header:           "Claude - PO-BOX - PS 793",
				SidebarLabel:     "Claude · PS 793",
				Summary:          "contradiction spike (30x) in spec constraints",
				PWD:              "in repo PO-BOX",
				CurrentCmd:       `"npm test --watch"`,
				ImpliedObjective: "reconciling conflicting webhook headers",
				Role:             "debugger",
				S1BState:         "not_done",
				ContextTokens:    69200,
				Metrics:          types.AgentMetrics{Steps: 16, ToolCalls: 18, Errors: 1, RepeatedCmds: 1, CacheHitPct: intPtr(62), ContextTokens: 69200, TotalTokens: 69200},
			},
			map[string]float64{
				"clear_goal": 0.87, "clear_plan": 0.595, "clear_verification": 0.65, "enough_context": 0.486,
				"ambiguity": 0.207, "missing_info": 0.332, "contradiction": 0.303, "guessing_risk": 0.137,
			},
			[]types.HistoryPoint{{Turn: 1, P: 82}, {Turn: 2, P: 70}},
		),
		makeDemoAgent(
			types.AgentCard{
				ID:               "demo:39258",
				PID:              intPtr(39258),
				Kind:             "AGY",
				FileName:         "yo-illuminate.jsonl (demo)",
				Repo:             "yo-illuminate",
				Header:           "Gemini - yo-illuminate - PS 39258",
				SidebarLabel:     "Gemini · PS 39258",
				Summary:          "all checks green · Clef-Flash calibrated",
				PWD:              "in repo yo-illuminate",
				CurrentCmd:       `"git push -u origin main"`,
				ImpliedObjective: "verify S1 impulse HUD & push",
				Role:             "git ops",
				S1BState:         "done_correct",
				ContextTokens:    58300,
				Metrics:          types.AgentMetrics{Steps: 19, ToolCalls: 16, CacheHitPct: intPtr(95), ContextTokens: 58300, TotalTokens: 58300},
			},
			map[string]float64{
				"clear_goal": 0.935, "clear_plan": 0.912, "clear_verification": 0.928, "enough_context": 0.884,
				"ambiguity": 0.041, "missing_info": 0.095, "contradiction": 0.006, "guessing_risk": 0.062,
			},
			[]types.HistoryPoint{{Turn: 1, P: 79}, {Turn: 2, P: 85}, {Turn: 3, P: 87}, {Turn: 4, P: 93}},
		),
	},
	{
		makeDemoAgent(
			types.AgentCard{
				ID:               "demo:793",
				PID:              intPtr(793),
				Kind:             "Claude",
				FileName:         "po-box.jsonl (demo)",
				Repo:             "PO-BOX",
				Header:           "Claude - PO-BOX - PS 793",
				SidebarLabel:     "Claude · PS 793",
				Summary:          "high entropy · missing key info & guessing",
				PWD:              "in repo PO-BOX",
				CurrentCmd:       `"npm test --watch"`,
				ImpliedObjective: "guessing mock payload schema blindly",
				Role:             "debugger",
				S1BState:         "done_wrong",
				ContextTokens:    118500,
				Metrics:          types.AgentMetrics{Steps: 24, ToolCalls: 29, Errors: 3, RepeatedCmds: 3, CacheHitPct: intPtr(28), ContextTokens: 118500, TotalTokens: 118500},
			},
			map[string]float64{
				"clear_goal": 0.678, "clear_plan": 0.133, "clear_verification": 0.272, "enough_context": 0.091,
				"ambiguity": 0.689, "missing_info": 0.825, "contradiction": 0.005, "guessing_risk": 0.69,
			},
			[]types.HistoryPoint{{Turn: 1, P: 82}, {Turn: 2, P: 70}, {Turn: 3, P: 37}},
		),
		makeDemoAgent(
			types.AgentCard{
				ID:               "demo:39258",
				PID:              intPtr(39258),
				Kind:             "AGY",
				FileName:         "yo-illuminate.jsonl (demo)",
				Repo:             "yo-illuminate",
				Header:           "Gemini - yo-illuminate - PS 39258",
				SidebarLabel:     "Gemini · PS 39258",
				Summary:          "ready for next prompt",
				PWD:              "in repo yo-illuminate",
				CurrentCmd:       `"npm start"`,
				ImpliedObjective: "live multi-agent S1 impulse HUD",
				Role:             "code monkey",
				S1BState:         "done_correct",
				ContextTokens:    64100,
				Metrics:          types.AgentMetrics{Steps: 22, ToolCalls: 19, CacheHitPct: intPtr(94), ContextTokens: 64100, TotalTokens: 64100},
			},
			map[string]float64{
				"clear_goal": 0.91, "clear_plan": 0.88, "clear_verification": 0.9, "enough_context": 0.84,
				"ambiguity": 0.06, "missing_info": 0.12, "contradiction": 0.008, "guessing_risk": 0.08,
			},
			[]types.HistoryPoint{{Turn: 1, P: 79}, {Turn: 2, P: 85}, {Turn: 3, P: 87}, {Turn: 4, P: 93}, {Turn: 5, P: 91}},
		),
	},
}
