package agents

import (
	"encoding/json"
	"math"
	"net/http"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"yo-illuminate/backend/internal/s1"
	"yo-illuminate/backend/internal/types"
)

type ollamaPsModel struct {
	Name     string `json:"name"`
	SizeVRAM int64  `json:"size_vram"`
	Details  struct {
		QuantizationLevel string `json:"quantization_level"`
		ParameterSize     string `json:"parameter_size"`
	} `json:"details"`
}

func resolveCWDs(pids []int) map[int]string {
	out := make(map[int]string)
	if len(pids) == 0 {
		return out
	}
	strs := make([]string, len(pids))
	for i, p := range pids {
		strs[i] = strconv.Itoa(p)
	}
	raw, err := exec.Command("lsof", "-a", "-p", strings.Join(strs, ","), "-d", "cwd", "-Fn").Output()
	if err != nil {
		return out
	}
	curPID := 0
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "p") {
			curPID, _ = strconv.Atoi(line[1:])
		} else if strings.HasPrefix(line, "n") && curPID > 0 {
			out[curPID] = line[1:]
		}
	}
	return out
}

func queryOllamaPs() []ollamaPsModel {
	client := &http.Client{Timeout: 350 * time.Millisecond}
	resp, err := client.Get("http://127.0.0.1:11434/api/ps")
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	var parsed struct {
		Models []ollamaPsModel `json:"models"`
	}
	if json.NewDecoder(resp.Body).Decode(&parsed) != nil {
		return nil
	}
	return parsed.Models
}

// FindAgents runs `ps aux` + `lsof` + optional Ollama `/api/ps` and returns live agent & model processes.
func FindAgents() []types.ProcessInfo {
	rawRows := s1.RunPsAux()
	var cliAgents, modelClients, modelServers []types.ProcessInfo
	for _, r := range rawRows {
		c := s1.ClassifyProcess(r)
		if c == nil {
			continue
		}
		switch c.Category {
		case "cli_agent":
			cliAgents = append(cliAgents, *c)
		case "local_model_client":
			modelClients = append(modelClients, *c)
		case "local_model_server":
			modelServers = append(modelServers, *c)
		}
	}

	hasOllama := len(modelClients) > 0
	if !hasOllama {
		for _, s := range modelServers {
			if s.IsOllamaBackend {
				hasOllama = true
				break
			}
		}
	}
	var ollamaModels []ollamaPsModel
	if hasOllama {
		ollamaModels = queryOllamaPs()
	}

	var localModels []types.ProcessInfo
	usedClients := make(map[int]struct{})

	for i, srv := range modelServers {
		var pairedClient *types.ProcessInfo
		if srv.IsOllamaBackend {
			for cIdx := range modelClients {
				if _, used := usedClients[cIdx]; !used {
					usedClients[cIdx] = struct{}{}
					pairedClient = &modelClients[cIdx]
					break
				}
			}
		}
		var psModel *ollamaPsModel
		if srv.IsOllamaBackend && len(ollamaModels) > 0 {
			if i < len(ollamaModels) {
				psModel = &ollamaModels[i]
			} else {
				psModel = &ollamaModels[0]
			}
		}

		resolvedModel := srv.ModelName
		if pairedClient != nil && pairedClient.ModelName != "" {
			resolvedModel = pairedClient.ModelName
		} else if psModel != nil && psModel.Name != "" {
			resolvedModel = psModel.Name
		}
		if resolvedModel == "" {
			if srv.IsOllamaBackend {
				resolvedModel = "ollama-model"
			} else {
				resolvedModel = "llama.cpp"
			}
		}

		entry := srv
		entry.Category = "local_model"
		entry.ModelName = resolvedModel
		if pairedClient != nil {
			entry.CLIPrompt = pairedClient.CLIPrompt
			cpid := pairedClient.PID
			entry.ClientPID = &cpid
			ccmd := pairedClient.Command
			entry.ClientCommand = &ccmd
		}
		if psModel != nil {
			if q := psModel.Details.QuantizationLevel; q != "" {
				entry.Quantization = &q
			}
			if p := psModel.Details.ParameterSize; p != "" {
				entry.ParamSize = &p
			}
			if psModel.SizeVRAM > 0 {
				entry.VRAMMb = int(math.Round(float64(psModel.SizeVRAM) / (1024 * 1024)))
			} else {
				entry.VRAMMb = srv.RSSMb
			}
		} else {
			entry.VRAMMb = srv.RSSMb
		}
		localModels = append(localModels, entry)
	}

	for idx, cli := range modelClients {
		if _, used := usedClients[idx]; used {
			continue
		}
		entry := cli
		entry.Category = "local_model"
		if entry.ModelName == "" {
			entry.ModelName = "ollama-model"
		}
		localModels = append(localModels, entry)
	}

	combined := append(cliAgents, localModels...)
	pids := make([]int, len(combined))
	for i, p := range combined {
		pids[i] = p.PID
	}
	cwdMap := resolveCWDs(pids)
	for i := range combined {
		if cwd, ok := cwdMap[combined[i].PID]; ok && cwd != "" {
			c := cwd
			combined[i].CWD = &c
			if cwd != "/" {
				base := filepath.Base(cwd)
				combined[i].RepoFromCWD = &base
			}
		}
	}

	sort.Slice(combined, func(i, j int) bool {
		if combined[i].Category != combined[j].Category {
			return combined[i].Category == "cli_agent"
		}
		return combined[i].PID > combined[j].PID
	})
	return combined
}
