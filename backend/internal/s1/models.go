package s1

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"yo-illuminate/backend/internal/types"
)

type DiscoveredGGUF struct {
	FilePath  string  `json:"filePath"`
	FileName  string  `json:"fileName"`
	SizeBytes int64   `json:"sizeBytes"`
	SizeGB    float64 `json:"sizeGb"`
	MtimeMs   int64   `json:"mtimeMs"`
	Origin    string  `json:"origin"`
}

type RegistryState struct {
	ActiveID string             `json:"activeId"`
	Models   []types.ModelEntry `json:"models"`
}

var nonAlnumRe = regexp.MustCompile(`[^a-z0-9]+`)

func slugifyID(text string) string {
	s := strings.ToLower(strings.TrimSpace(text))
	s = nonAlnumRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 40 {
		s = s[:40]
	}
	if s == "" {
		return "model"
	}
	return s
}

func DiscoverLocalGGUFs() []DiscoveredGGUF {
	var found []DiscoveredGGUF
	seenReal := make(map[string]struct{})

	addFile := func(fp, origin string) {
		base := filepath.Base(fp)
		lower := strings.ToLower(base)
		if !strings.HasSuffix(lower, ".gguf") || strings.HasPrefix(lower, "mmproj-") {
			return
		}
		realPath, err := filepath.EvalSymlinks(fp)
		if err != nil {
			return
		}
		if _, exists := seenReal[realPath]; exists {
			return
		}
		st, err := os.Stat(fp)
		if err != nil || st.IsDir() {
			return
		}
		seenReal[realPath] = struct{}{}
		gb := math.Round((float64(st.Size())/(1024*1024*1024))*100) / 100
		found = append(found, DiscoveredGGUF{
			FilePath:  fp,
			FileName:  base,
			SizeBytes: st.Size(),
			SizeGB:    gb,
			MtimeMs:   st.ModTime().UnixMilli(),
			Origin:    origin,
		})
	}

	// 1. ~/.illuminate/models/*.gguf (and 1 level deep)
	if entries, err := os.ReadDir(AppPaths.ModelsDir); err == nil {
		for _, e := range entries {
			full := filepath.Join(AppPaths.ModelsDir, e.Name())
			if !e.IsDir() {
				addFile(full, "illuminate")
			} else if subs, err := os.ReadDir(full); err == nil {
				for _, sub := range subs {
					if !sub.IsDir() {
						addFile(filepath.Join(full, sub.Name()), "illuminate")
					}
				}
			}
		}
	}

	// 2. ~/.cache/huggingface/hub/models--*/snapshots/*/*.gguf
	if repos, err := os.ReadDir(AppPaths.HFHubDir); err == nil {
		for _, r := range repos {
			if !r.IsDir() || !strings.HasPrefix(r.Name(), "models--") {
				continue
			}
			snapsDir := filepath.Join(AppPaths.HFHubDir, r.Name(), "snapshots")
			snaps, err := os.ReadDir(snapsDir)
			if err != nil {
				continue
			}
			for _, s := range snaps {
				if !s.IsDir() {
					continue
				}
				snapPath := filepath.Join(snapsDir, s.Name())
				files, _ := os.ReadDir(snapPath)
				for _, f := range files {
					if !f.IsDir() {
						addFile(filepath.Join(snapPath, f.Name()), "hf_cache")
					}
				}
			}
		}
	}

	sort.Slice(found, func(i, j int) bool { return found[i].MtimeMs > found[j].MtimeMs })
	return found
}

func buildDefaultModels() []types.ModelEntry {
	defGGUF := ResolveModelPath("")
	if defGGUF == "" {
		return nil
	}
	mp := defGGUF
	ep := EffectiveDefaultS1URL()
	return []types.ModelEntry{
		{
			ID:               "clef-flash-8p",
			Name:             "Clef-Flash Q4 · 8-probe",
			Source:           "local_gguf",
			ModelPath:        &mp,
			Endpoint:         ep,
			APIModel:         "clef-flash",
			ProbeBank:        "impulse_8",
			BatchSize:        8192,
			SleepIdleSeconds: DefaultSleepIdleSec,
			Builtin:          true,
		},
		{
			ID:               "clef-flash-fast5",
			Name:             "Clef-Flash Q4 · Fast 5-probe",
			Source:           "local_gguf",
			ModelPath:        &mp,
			Endpoint:         ep,
			APIModel:         "clef-flash",
			ProbeBank:        "fast_5",
			BatchSize:        8192,
			SleepIdleSeconds: DefaultSleepIdleSec,
			Builtin:          true,
		},
		{
			ID:               "clef-flash-coding8",
			Name:             "Clef-Flash Q4 · Coding Gate",
			Source:           "local_gguf",
			ModelPath:        &mp,
			Endpoint:         ep,
			APIModel:         "clef-flash",
			ProbeBank:        "coding_8",
			BatchSize:        8192,
			SleepIdleSeconds: DefaultSleepIdleSec,
			Builtin:          true,
		},
	}
}

func normalizeModel(raw types.ModelEntry) types.ModelEntry {
	src := raw.Source
	if src != "local_gguf" && src != "hf_repo" && src != "external_http" {
		if raw.HFRepo != nil && strings.TrimSpace(*raw.HFRepo) != "" {
			src = "hf_repo"
		} else if raw.ModelPath != nil && strings.TrimSpace(*raw.ModelPath) != "" {
			src = "local_gguf"
		} else {
			src = "external_http"
		}
	}
	bank := raw.ProbeBank
	if _, ok := ProbeBanks[bank]; !ok {
		bank = DefaultProbeBank
	}
	ep := strings.TrimSpace(raw.Endpoint)
	if ep == "" {
		ep = EffectiveDefaultS1URL()
	}
	name := strings.TrimSpace(raw.Name)
	if name == "" {
		name = "Unnamed S1 Model"
	}
	id := strings.TrimSpace(raw.ID)
	if id == "" {
		id = slugifyID(name)
	}
	apiModel := strings.TrimSpace(raw.APIModel)
	if apiModel == "" {
		apiModel = "clef-flash"
	}
	batch := raw.BatchSize
	if batch <= 0 {
		batch = 8192
	}
	sleep := raw.SleepIdleSeconds
	if sleep < 0 {
		sleep = DefaultSleepIdleSec
	}

	trimPtr := func(p *string) *string {
		if p == nil {
			return nil
		}
		v := strings.TrimSpace(*p)
		if v == "" {
			return nil
		}
		return &v
	}

	return types.ModelEntry{
		ID:               id,
		Name:             name,
		Source:           src,
		ModelPath:        trimPtr(raw.ModelPath),
		HFRepo:           trimPtr(raw.HFRepo),
		LoraPath:         trimPtr(raw.LoraPath),
		Endpoint:         ep,
		APIModel:         apiModel,
		ProbeBank:        bank,
		BatchSize:        batch,
		SleepIdleSeconds: sleep,
		Builtin:          raw.Builtin,
	}
}

func SaveRegistry(state RegistryState) {
	_ = os.MkdirAll(AppPaths.IlluminateDir, 0o755)
	b, err := json.MarshalIndent(state, "", "  ")
	if err == nil {
		_ = os.WriteFile(AppPaths.RegistryPath, append(b, '\n'), 0o644)
	}
}

func LoadRegistry() RegistryState {
	var saved *RegistryState
	if raw, err := os.ReadFile(AppPaths.RegistryPath); err == nil {
		var parsed RegistryState
		if json.Unmarshal(raw, &parsed) == nil && len(parsed.Models) > 0 {
			saved = &parsed
		}
	}

	var models []types.ModelEntry
	if saved != nil {
		for _, m := range saved.Models {
			models = append(models, normalizeModel(m))
		}
	} else {
		models = buildDefaultModels()
	}
	if len(models) == 0 {
		models = buildDefaultModels()
	}

	discovered := DiscoverLocalGGUFs()
	knownPaths := make(map[string]struct{})
	for _, m := range models {
		if m.ModelPath != nil {
			knownPaths[*m.ModelPath] = struct{}{}
		}
	}
	dirty := saved == nil

	for _, g := range discovered {
		if _, ok := knownPaths[g.FilePath]; ok {
			continue
		}
		knownPaths[g.FilePath] = struct{}{}
		baseLabel := strings.TrimSuffix(strings.TrimSuffix(g.FileName, ".gguf"), ".GGUF")
		id := slugifyID(baseLabel)
		for _, existing := range models {
			if existing.ID == id {
				id = fmt.Sprintf("%s-%d", id, int(g.SizeGB*10))
				break
			}
		}
		fp := g.FilePath
		models = append(models, normalizeModel(types.ModelEntry{
			ID:               id,
			Name:             fmt.Sprintf("%s (%.2fG)", baseLabel, g.SizeGB),
			Source:           "local_gguf",
			ModelPath:        &fp,
			Endpoint:         EffectiveDefaultS1URL(),
			APIModel:         baseLabel,
			ProbeBank:        DefaultProbeBank,
			SleepIdleSeconds: DefaultSleepIdleSec,
			Builtin:          false,
		}))
		dirty = true
	}

	activeID := ""
	if saved != nil && saved.ActiveID != "" {
		activeID = saved.ActiveID
	} else if len(models) > 0 {
		activeID = models[0].ID
	}
	foundActive := false
	for _, m := range models {
		if m.ID == activeID {
			foundActive = true
			break
		}
	}
	if !foundActive && len(models) > 0 {
		activeID = models[0].ID
		dirty = true
	}

	state := RegistryState{ActiveID: activeID, Models: models}
	if dirty {
		SaveRegistry(state)
	}
	return state
}

func GetActiveModel() *types.ModelEntry {
	reg := LoadRegistry()
	for i := range reg.Models {
		if reg.Models[i].ID == reg.ActiveID {
			m := reg.Models[i]
			return &m
		}
	}
	if len(reg.Models) > 0 {
		m := reg.Models[0]
		return &m
	}
	return nil
}

type ModelMutationResult struct {
	OK       bool                    `json:"ok"`
	Error    string                  `json:"error,omitempty"`
	SwapMode string                  `json:"swapMode,omitempty"`
	PID      *int                    `json:"pid,omitempty"`
	Model    *types.ModelEntry       `json:"model,omitempty"`
	Registry *types.RegistrySnapshot `json:"registry,omitempty"`
	Telemetry *types.S1Telemetry     `json:"telemetry,omitempty"`
}

func AddModel(input types.ModelEntry) ModelMutationResult {
	reg := LoadRegistry()
	seed := input.ID
	if seed == "" {
		seed = input.Name
	}
	if seed == "" && input.ModelPath != nil {
		seed = filepath.Base(*input.ModelPath)
	}
	baseID := slugifyID(seed)
	id := baseID
	n := 2
	for {
		clash := false
		for _, m := range reg.Models {
			if m.ID == id {
				clash = true
				break
			}
		}
		if !clash {
			break
		}
		id = baseID + "-" + strconv.Itoa(n)
		n++
	}
	input.ID = id
	input.Builtin = false
	if input.SleepIdleSeconds == 0 {
		input.SleepIdleSeconds = DefaultSleepIdleSec
	}
	model := normalizeModel(input)
	reg.Models = append(reg.Models, model)
	if reg.ActiveID == "" {
		reg.ActiveID = model.ID
	}
	SaveRegistry(reg)
	snap := GetRegistrySnapshot(nil, false)
	return ModelMutationResult{OK: true, Model: &model, Registry: &snap}
}

func RemoveModel(modelID string) ModelMutationResult {
	reg := LoadRegistry()
	idx := -1
	for i, m := range reg.Models {
		if m.ID == modelID {
			idx = i
			break
		}
	}
	if idx == -1 {
		snap := GetRegistrySnapshot(nil, false)
		return ModelMutationResult{OK: false, Error: "Model not found: " + modelID, Registry: &snap}
	}
	if len(reg.Models) <= 1 {
		snap := GetRegistrySnapshot(nil, false)
		return ModelMutationResult{OK: false, Error: "Cannot remove the last remaining S1 model.", Registry: &snap}
	}
	reg.Models = append(reg.Models[:idx], reg.Models[idx+1:]...)
	if reg.ActiveID == modelID && len(reg.Models) > 0 {
		reg.ActiveID = reg.Models[0].ID
	}
	SaveRegistry(reg)
	snap := GetRegistrySnapshot(nil, false)
	return ModelMutationResult{OK: true, Registry: &snap}
}

var loraFlagRe = regexp.MustCompile(`(?:^|\s)--lora\s+(\S+)`)

func ClassifySwapMode(target types.ModelEntry, runningProc *types.ProcessInfo) string {
	if target.Source == "external_http" {
		return "instant"
	}
	if runningProc == nil {
		return "start"
	}
	ep := ParseEndpoint(target.Endpoint)
	runningPort := 8080
	if runningProc.Port != nil {
		runningPort = *runningProc.Port
	}
	targetLora := ""
	if target.LoraPath != nil {
		targetLora = *target.LoraPath
	}
	runningLora := ""
	if m := loraFlagRe.FindStringSubmatch(runningProc.Command); len(m) >= 2 {
		runningLora = m[1]
	}
	if runningPort != ep.Port || targetLora != runningLora {
		return "reload"
	}
	if target.Source == "local_gguf" && target.ModelPath != nil {
		if (runningProc.ModelPath != nil && *runningProc.ModelPath == *target.ModelPath) ||
			strings.Contains(runningProc.Command, *target.ModelPath) {
			return "instant"
		}
	}
	if target.Source == "hf_repo" && target.HFRepo != nil {
		if strings.Contains(runningProc.Command, *target.HFRepo) {
			return "instant"
		}
	}
	return "reload"
}

func GetModelManagerOptions(model types.ModelEntry, fallbackSleepSec int) ServerOptions {
	sleep := model.SleepIdleSeconds
	if sleep <= 0 && fallbackSleepSec > 0 {
		sleep = fallbackSleepSec
	}
	var mp, hf, lora string
	if model.ModelPath != nil {
		mp = *model.ModelPath
	}
	if model.HFRepo != nil {
		hf = *model.HFRepo
	}
	if model.LoraPath != nil {
		lora = *model.LoraPath
	}
	return ServerOptions{
		Source:           model.Source,
		Endpoint:         model.Endpoint,
		ModelPath:        mp,
		HFRepo:           hf,
		LoraPath:         lora,
		BatchSize:        model.BatchSize,
		SleepIdleSeconds: &sleep,
	}
}

func HotSwapModel(modelID string, fallbackSleepSec int) ModelMutationResult {
	reg := LoadRegistry()
	var target *types.ModelEntry
	for i := range reg.Models {
		if reg.Models[i].ID == modelID {
			m := reg.Models[i]
			target = &m
			break
		}
	}
	if target == nil {
		snap := GetRegistrySnapshot(nil, false)
		return ModelMutationResult{OK: false, Error: "Unknown S1 model id: " + modelID, Registry: &snap}
	}

	runningProc := FindS1Process(target.Endpoint, nil)
	swapMode := ClassifySwapMode(*target, runningProc)

	reg.ActiveID = target.ID
	SaveRegistry(reg)
	ResetCache()

	if swapMode == "instant" {
		snap := GetRegistrySnapshot(runningProc, true)
		return ModelMutationResult{OK: true, SwapMode: "instant", Model: target, Registry: &snap}
	}

	mgrOpts := GetModelManagerOptions(*target, fallbackSleepSec)
	var srvRes ServerActionResult
	if swapMode == "start" {
		srvRes = StartServer(mgrOpts)
	} else {
		srvRes = RestartServer(mgrOpts)
	}
	snap := GetRegistrySnapshot(nil, false)
	if !srvRes.OK {
		errMsg := srvRes.Error
		if errMsg == "" {
			errMsg = "Failed to load model"
		}
		return ModelMutationResult{OK: false, SwapMode: swapMode, Error: errMsg, Model: target, Registry: &snap}
	}
	return ModelMutationResult{OK: true, SwapMode: swapMode, PID: srvRes.PID, Model: target, Registry: &snap}
}

func RunGoldenBenchmark(modelID string) GoldenSuiteRun {
	reg := LoadRegistry()
	var target *types.ModelEntry
	if modelID != "" {
		for i := range reg.Models {
			if reg.Models[i].ID == modelID {
				m := reg.Models[i]
				target = &m
				break
			}
		}
	} else {
		target = GetActiveModel()
	}
	if target == nil {
		snap := GetRegistrySnapshot(nil, false)
		return GoldenSuiteRun{OK: false, Error: "No S1 model selected.", Registry: &snap}
	}
	res := RunGoldenSuite(*target, GoldenSuiteOptions{Persist: true})
	snap := GetRegistrySnapshot(nil, false)
	res.Registry = &snap
	return res
}

func GetRegistrySnapshot(runningProc *types.ProcessInfo, procProvided bool) types.RegistrySnapshot {
	reg := LoadRegistry()
	benchmarks := LoadBenchmarks()
	proc := runningProc
	if !procProvided {
		proc = FindS1Process("", nil)
	}

	views := make([]types.ModelEntryView, 0, len(reg.Models))
	for _, m := range reg.Models {
		bankLabel := m.ProbeBank
		if b, ok := ProbeBanks[m.ProbeBank]; ok {
			bankLabel = b.Label
		}
		var benchPtr *types.BenchmarkSummary
		if b, ok := benchmarks[m.ID]; ok {
			bCopy := b
			benchPtr = &bCopy
		}
		exists := true
		if m.Source == "local_gguf" {
			exists = false
			if m.ModelPath != nil {
				if _, err := os.Stat(*m.ModelPath); err == nil {
					exists = true
				}
			}
		}
		views = append(views, types.ModelEntryView{
			ModelEntry:     m,
			IsActive:       m.ID == reg.ActiveID,
			SwapMode:       ClassifySwapMode(m, proc),
			ProbeBankLabel: bankLabel,
			Benchmark:      benchPtr,
			ExistsOnDisk:   exists,
		})
	}

	return types.RegistrySnapshot{
		ActiveID:     reg.ActiveID,
		Models:       views,
		ProbeBanks:   ListProbeBankSummaries(),
		ModelsDir:    AppPaths.ModelsDir,
		RegistryPath: AppPaths.RegistryPath,
		Benchmarks:   benchmarks,
	}
}
