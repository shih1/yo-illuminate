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
	"yo-illuminate/backend/internal/comms"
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

func printMainHelp() {
	fmt.Print(`USAGE:
  illuminate <command> [flags]

COMMANDS:
  serve       Start local HTTP daemon + UI server (default 127.0.0.1:17171)
  state       Print live agents, S1 status, conversations, and swarm messages as JSON (alias: agents)
  procs       List detected live CLI agent PIDs and CWDs
  models      List discovered S1 models or hot-swap active model (models [list|use <id>])
  use <id>    Shortcut for 'models use <id>'
  complete    Record a completed task for an agent conversation (writes directly to disk)
  completed   List completed tasks [--conversation <id>]
  msg         Send or read agent-to-agent swarm messages (msg send|read)
  help        Show this help message

FLAGS (serve):
  --addr <host:port>   Listen address (default: 127.0.0.1:17171)
  --watch-stdin        Exit automatically when stdin closes

FLAGS (complete):
  --title <str>        Short task title (required)
  --summary <str>      What changed
  --conversation <id>  Agent conversation ID (auto-detected when possible)
  --plan <path>        Path to implementation_plan.md
  --commit <sha>       Git commit SHA or ref (defaults to HEAD)
  --verify <check>     Verification check run (repeatable)

FLAGS (msg send / read):
  --swarm <id>         Swarm ID (default: default)
  --from <agent>       Sender agent label (send)
  --to <agent|all>     Recipient agent label or 'all' (default: all)
  --kind <kind>        Message kind: contract | handoff | blocker | done | note (send)
  --limit <n>          Max recent messages to return (read, default: 20)

EXAMPLES:
  illuminate serve --addr 127.0.0.1:17171
  illuminate procs
  illuminate models use clef-flash-godspeed
  illuminate complete --title "Add CTA glow" --summary "Highlight ready agents" --verify "go test ./..."
  illuminate msg send --swarm pr-stack --from api --to ui --kind contract "schema locked"
  illuminate msg read --swarm pr-stack --to ui
`)
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		printMainHelp()
		return
	}
	cmd := args[0]

	switch cmd {
	case "-h", "--help", "help":
		printMainHelp()

	case "serve":
		fs := flag.NewFlagSet("serve", flag.ExitOnError)
		addr := fs.String("addr", "127.0.0.1:17171", "Listen address")
		watchStdin := fs.Bool("watch-stdin", false, "Exit automatically when stdin closes")
		_ = fs.Parse(args[1:])

		if *watchStdin {
			go func() {
				_, _ = io.Copy(io.Discard, os.Stdin)
				os.Exit(0)
			}()
		}
		srv := daemon.NewServer()
		httpSrv := &http.Server{
			Addr:              *addr,
			Handler:           srv.Handler(),
			ReadHeaderTimeout: 5 * time.Second,
		}
		fmt.Fprintf(os.Stderr, "illuminate serving http://%s\n", *addr)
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
		fs := flag.NewFlagSet("completed", flag.ExitOnError)
		convID := fs.String("conversation", "", "Filter by conversation ID")
		_ = fs.Parse(args[1:])
		list, err := tasks.LoadCompleted(tasks.DefaultStorePath())
		if err != nil {
			fmt.Fprintf(os.Stderr, "illuminate completed error: %v\n", err)
			os.Exit(1)
		}
		if f := strings.TrimSpace(*convID); f != "" {
			var filtered []types.CompletedTask
			for _, t := range list {
				if t.Agent.ConversationID == f {
					filtered = append(filtered, t)
				}
			}
			if filtered == nil {
				filtered = []types.CompletedTask{}
			}
			list = filtered
		}
		printJSON(list)

	case "msg":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: illuminate msg <send|read> [flags] [body]")
			os.Exit(1)
		}
		sub := args[1]
		switch sub {
		case "send":
			fs := flag.NewFlagSet("msg send", flag.ExitOnError)
			swarmID := fs.String("swarm", "default", "Swarm ID")
			from := fs.String("from", "agent", "Sender agent label")
			to := fs.String("to", "all", "Recipient agent label or 'all'")
			kind := fs.String("kind", "note", "Message kind: contract|handoff|blocker|done|note")
			var artifacts stringSliceFlag
			fs.Var(&artifacts, "artifact", "Linked file path or commit ref (repeatable)")
			_ = fs.Parse(args[2:])
			body := strings.Join(fs.Args(), " ")
			msg, err := comms.Send(comms.DefaultSwarmsDir(), *swarmID, *from, *to, *kind, body, artifacts)
			if err != nil {
				fmt.Fprintf(os.Stderr, "illuminate msg send error: %v\n", err)
				os.Exit(1)
			}
			printJSON(msg)
		case "read":
			fs := flag.NewFlagSet("msg read", flag.ExitOnError)
			swarmID := fs.String("swarm", "default", "Swarm ID")
			to := fs.String("to", "", "Filter messages addressed to this agent (includes 'all')")
			limit := fs.Int("limit", 20, "Max recent messages")
			_ = fs.Parse(args[2:])
			msgs, err := comms.Read(comms.DefaultSwarmsDir(), *swarmID, *to, *limit)
			if err != nil {
				fmt.Fprintf(os.Stderr, "illuminate msg read error: %v\n", err)
				os.Exit(1)
			}
			printJSON(msgs)
		default:
			fmt.Fprintf(os.Stderr, "unknown msg subcommand %q (expected send or read)\n", sub)
			os.Exit(1)
		}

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

	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		printMainHelp()
		os.Exit(1)
	}
}
