package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"yo-illuminate/backend/internal/agents"
	"yo-illuminate/backend/internal/daemon"
	"yo-illuminate/backend/internal/s1"
	"yo-illuminate/backend/internal/tasks"
	"yo-illuminate/backend/internal/types"
)

type stringSliceFlag []string

func (s *stringSliceFlag) String() string { return strings.Join(*s, ", ") }
func (s *stringSliceFlag) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func printJSON(v any) {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(b))
}

func main() {
	args := os.Args[1:]
	cmd := "status"
	if len(args) > 0 {
		cmd = args[0]
	}

	switch cmd {
	case "serve":
		addr := "127.0.0.1:17171"
		watchStdin := false
		for i := 1; i < len(args); i++ {
			if args[i] == "--addr" && i+1 < len(args) {
				addr = args[i+1]
				i++
			} else if args[i] == "--watch-stdin" {
				watchStdin = true
			}
		}
		if watchStdin {
			go func() {
				_, _ = io.Copy(io.Discard, os.Stdin)
				os.Exit(0)
			}()
		}
		srv := daemon.NewServer()
		httpSrv := &http.Server{
			Addr:              addr,
			Handler:           srv.Handler(),
			ReadHeaderTimeout: 5 * time.Second,
		}
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Fprintf(os.Stderr, "illuminate daemon error: %v\n", err)
			os.Exit(1)
		}

	case "state", "agents":
		srv := daemon.NewServer()
		printJSON(srv.GetCurrentPayload())

	case "procs":
		printJSON(agents.FindAgents())

	case "complete":
		fs := flag.NewFlagSet("complete", flag.ExitOnError)
		title := fs.String("title", "", "Short title of the completed task (required)")
		summary := fs.String("summary", "", "Summary of what was accomplished")
		planPath := fs.String("plan", "", "Path to implementation_plan.md")
		convID := fs.String("conversation", "", "Originating conversation ID")
		transcript := fs.String("transcript", "", "Path to transcript_full.jsonl")
		commit := fs.String("commit", "", "Git commit SHA or ref (defaults to HEAD)")
		cwd := fs.String("cwd", "", "Repository working directory (defaults to current directory)")
		repo := fs.String("repo", "", "Repository name override")
		agentKind := fs.String("agent", "agy", "Agent kind (default: agy)")
		status := fs.String("status", "completed", "Task status (default: completed)")
		var verif stringSliceFlag
		fs.Var(&verif, "verify", "Verification step/check (repeatable)")
		_ = fs.Parse(args[1:])

		rec, err := tasks.RecordCompleted(tasks.DefaultStorePath(), tasks.DefaultBrainDir(), tasks.RecordInput{
			Title:          *title,
			Summary:        *summary,
			Status:         *status,
			CWD:            *cwd,
			Repo:           *repo,
			PlanPath:       *planPath,
			ConversationID: *convID,
			TranscriptPath: *transcript,
			AgentKind:      *agentKind,
			Commit:         *commit,
			Verification:   verif,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "illuminate complete error: %v\n", err)
			os.Exit(1)
		}
		printJSON(rec)

	case "completed":
		list, err := tasks.LoadCompleted(tasks.DefaultStorePath())
		if err != nil {
			fmt.Fprintf(os.Stderr, "illuminate completed error: %v\n", err)
			os.Exit(1)
		}
		printJSON(list)

	case "models":
		sub := "list"
		var arg string
		if len(args) > 1 {
			sub = args[1]
		}
		if len(args) > 2 {
			arg = args[2]
		}
		switch sub {
		case "use":
			res := s1.HotSwapModel(arg, s1.DefaultSleepIdleSec)
			printJSON(res)
			if !res.OK {
				os.Exit(1)
			}
		default:
			printJSON(s1.GetRegistrySnapshot(nil, false))
		}

	case "use":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: illuminate use <model-id>")
			os.Exit(1)
		}
		res := s1.HotSwapModel(args[1], s1.DefaultSleepIdleSec)
		printJSON(res)
		if !res.OK {
			os.Exit(1)
		}

	case "why":
		srv := daemon.NewServer()
		cfg := daemon.LoadSettings()
		var target *types.AgentCard
		if len(args) > 1 {
			arg := args[1]
			if st, err := os.Stat(arg); err == nil && !st.IsDir() {
				card := agents.ScoreTranscriptFile(arg, agents.ScoreOptions{SkipS1: true})
				if card.StateText != "" {
					if imp, err := s1.ProbeSystemOne(card.StateText, s1.ProbeOptions{Endpoint: cfg.S1Endpoint}); err == nil {
						pPct := imp.PPercent
						card.PPercent = &pPct
						card.Callout = imp.Callout
						card.Impulse = imp
						card.ScoreBreakdown = &types.ScoreBreakdown{
							Engine:      "system-one-impulse",
							Model:       imp.Model,
							Endpoint:    cfg.S1Endpoint,
							PConfidence: imp.PConfidence,
							SignalMean:  imp.SignalMean,
							EntropyMean: imp.EntropyMean,
							Channels:    imp.Channels,
							Fault:       imp.Fault,
							EvaluatedAt: imp.EvaluatedAt,
							StateText:   card.StateText,
						}
					}
				}
				target = &card
			} else {
				payload := srv.GetCurrentPayload()
				for i := range payload.Agents {
					if payload.Agents[i].ID == arg {
						target = &payload.Agents[i]
						break
					}
				}
			}
		}
		if target == nil {
			payload := srv.GetCurrentPayload()
			for i := range payload.Agents {
				if payload.Agents[i].Category != "local_model" && payload.Agents[i].StateText != "" {
					target = &payload.Agents[i]
					break
				}
			}
			if target == nil && len(payload.Agents) > 0 {
				target = &payload.Agents[0]
			}
		}
		if target == nil {
			fmt.Fprintln(os.Stderr, "no active agent context found")
			os.Exit(1)
		}
		if target.ScoreBreakdown == nil && target.StateText != "" {
			if imp, err := s1.ProbeSystemOne(target.StateText, s1.ProbeOptions{Endpoint: cfg.S1Endpoint}); err == nil {
				pPct := imp.PPercent
				target.PPercent = &pPct
				target.Callout = imp.Callout
				target.Impulse = imp
				target.ScoreBreakdown = &types.ScoreBreakdown{
					Engine:      "system-one-impulse",
					Model:       imp.Model,
					Endpoint:    cfg.S1Endpoint,
					PConfidence: imp.PConfidence,
					SignalMean:  imp.SignalMean,
					EntropyMean: imp.EntropyMean,
					Channels:    imp.Channels,
					Fault:       imp.Fault,
					EvaluatedAt: imp.EvaluatedAt,
					StateText:   target.StateText,
				}
			}
		}
		res := s1.ExplainWhyIncomplete(*target, s1.ExplainOptions{
			Endpoint: cfg.LLMEndpoint,
			Model:    cfg.LLMModel,
			Force:    true,
		})
		printJSON(res)
		if !res.OK {
			os.Exit(1)
		}

	case "s1":
		sub := "status"
		if len(args) > 1 {
			sub = args[1]
		}
		srv := daemon.NewServer()
		switch sub {
		case "start":
			res := s1.StartServer(s1.ServerOptions{})
			printJSON(res)
			if !res.OK {
				os.Exit(1)
			}
		case "stop":
			res := s1.StopServer(s1.ServerOptions{})
			printJSON(res)
			if !res.OK {
				os.Exit(1)
			}
		case "restart":
			res := s1.RestartServer(s1.ServerOptions{})
			printJSON(res)
			if !res.OK {
				os.Exit(1)
			}
		case "boot-on":
			res := s1.SetLaunchAtBoot(true, s1.ServerOptions{})
			printJSON(res)
			if !res.OK {
				os.Exit(1)
			}
		case "boot-off":
			res := s1.SetLaunchAtBoot(false, s1.ServerOptions{})
			printJSON(res)
			if !res.OK {
				os.Exit(1)
			}
		default:
			printJSON(srv.GetFullS1Telemetry())
		}

	default:
		srv := daemon.NewServer()
		printJSON(srv.GetFullS1Telemetry())
	}
}
