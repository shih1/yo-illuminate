package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"yo-illuminate/backend/internal/agents"
	"yo-illuminate/backend/internal/daemon"
	"yo-illuminate/backend/internal/tasks"
	"yo-illuminate/backend/internal/types"
	"yo-illuminate/backend/internal/workspace"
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
  illuminate <pid>
  illuminate <command> [flags]

COMMANDS:
  <pid>       Run local Clef-Flash Godspeed calculation for a live agy PID
  serve       Start local HTTP daemon + UI server (default 127.0.0.1:17171)
  state       Print live agy agents, Clef-Flash status, and history as JSON (alias: agents)
  procs       List detected live agy PIDs and CWDs
  complete    Record a completed task for an agent conversation (writes directly to disk)
  completed   List completed tasks [--conversation <id>]
  workspace   Manage isolated task worktrees (create | list | status | ship | revert | pr | pr-status | sync | discard)
  bisect      Zero-git regression finder across shipped tasks (start | good | bad | skip | status | reset)
  hook        Handle Antigravity lifecycle hook JSON on stdin (PreToolUse / Stop)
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

EXAMPLES:
  illuminate 1850
  illuminate procs
  illuminate serve --addr 127.0.0.1:17171
  illuminate complete --title "Add green CTA" --summary "Turn left panel green at 75%" --verify "go test ./..."
`)
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		printMainHelp()
		return
	}
	cmd := args[0]

	// Most basic CLI: `illuminate <pid>` runs the local Clef-Flash calculation directly.
	if pid, err := strconv.Atoi(cmd); err == nil && pid > 0 {
		res, err := agents.ScorePIDSync(pid)
		if err != nil {
			printJSON(types.PIDScoreResult{OK: false, PID: pid, Error: err.Error()})
			os.Exit(1)
		}
		printJSON(res)
		return
	}

	switch cmd {
	case "-h", "--help", "help":
		printMainHelp()

	case "serve":
		fs := flag.NewFlagSet("serve", flag.ExitOnError)
		addr := fs.String("addr", "127.0.0.1:17171", "Listen address")
		watchStdin := fs.Bool("watch-stdin", false, "Exit automatically when stdin closes")
		_ = fs.Parse(args[1:])

		ln, err := net.Listen("tcp", *addr)
		if err != nil {
			fmt.Fprintf(os.Stderr, "illuminate daemon error: %v\n", err)
			os.Exit(1)
		}

		srv := daemon.NewServer()
		httpSrv := &http.Server{
			Addr:              *addr,
			Handler:           srv.Handler(),
			ReadHeaderTimeout: 5 * time.Second,
		}

		shutdown := func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = httpSrv.Shutdown(ctx)
		}

		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		go func() {
			<-sigCh
			shutdown()
		}()

		if *watchStdin {
			go func() {
				_, _ = io.Copy(io.Discard, os.Stdin)
				shutdown()
			}()
		}

		fmt.Fprintf(os.Stderr, "illuminate serving http://%s\n", ln.Addr().String())
		if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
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
		if rec.Agent.ConversationID != "" {
			daemon.MarkFinPending(rec.Agent.ConversationID, rec.ID)
		}
		printJSON(rec)

	case "workspace":
		handleWorkspaceCLI(args[1:])

	case "bisect":
		handleBisectCLI(args[1:])

	case "hook":
		if err := daemon.HandleHook(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "illuminate hook error: %v\n", err)
			os.Exit(1)
		}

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

	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		printMainHelp()
		os.Exit(1)
	}
}

func handleWorkspaceCLI(args []string) {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Print(`USAGE:
  illuminate workspace create    [--cwd <repo>] [--conversation <id>] [--slug <name>]
  illuminate workspace list
  illuminate workspace status    <workspace-id>
  illuminate workspace ship      <workspace-id> [--message <commit-msg>]
  illuminate workspace revert    <workspace-id>
  illuminate workspace pr        <workspace-id> [--title <title>] [--body <body>]
  illuminate workspace pr-status <workspace-id>
  illuminate workspace sync      [--cwd <repo>]
  illuminate workspace discard   <workspace-id>
`)
		return
	}

	mgr := workspace.DefaultManager()
	sub := args[0]
	switch sub {
	case "create", "ensure":
		fs := flag.NewFlagSet("workspace create", flag.ExitOnError)
		cwd := fs.String("cwd", "", "Target git repository directory (defaults to current directory)")
		convID := fs.String("conversation", "", "Originating conversation ID (idempotent reuse)")
		slug := fs.String("slug", "", "Short task slug for branch/worktree naming")
		_ = fs.Parse(args[1:])
		ws, err := mgr.Ensure(workspace.EnsureInput{
			RepoCWD:        *cwd,
			ConversationID: *convID,
			Slug:           *slug,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "illuminate workspace create error: %v\n", err)
			os.Exit(1)
		}
		printJSON(ws)

	case "list", "ls":
		list, err := mgr.List()
		if err != nil {
			fmt.Fprintf(os.Stderr, "illuminate workspace list error: %v\n", err)
			os.Exit(1)
		}
		if list == nil {
			list = []types.Workspace{}
		}
		printJSON(list)

	case "status":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "illuminate workspace status requires <workspace-id>")
			os.Exit(1)
		}
		ws, err := mgr.Get(args[1])
		if err != nil {
			fmt.Fprintf(os.Stderr, "illuminate workspace status error: %v\n", err)
			os.Exit(1)
		}
		printJSON(ws)

	case "ship":
		fs := flag.NewFlagSet("workspace ship", flag.ExitOnError)
		msg := fs.String("message", "", "Squash-merge commit message")
		_ = fs.Parse(args[1:])
		id := ""
		if fs.NArg() > 0 {
			id = fs.Arg(0)
		}
		ws, err := mgr.Ship(id, *msg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "illuminate workspace ship error: %v\n", err)
			os.Exit(1)
		}
		printJSON(ws)

	case "revert":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "illuminate workspace revert requires <workspace-id>")
			os.Exit(1)
		}
		ws, err := mgr.Revert(args[1])
		if err != nil {
			fmt.Fprintf(os.Stderr, "illuminate workspace revert error: %v\n", err)
			os.Exit(1)
		}
		printJSON(ws)

	case "pr":
		fs := flag.NewFlagSet("workspace pr", flag.ExitOnError)
		title := fs.String("title", "", "Pull request title")
		body := fs.String("body", "", "Pull request body")
		_ = fs.Parse(args[1:])
		id := ""
		if fs.NArg() > 0 {
			id = fs.Arg(0)
		}
		ws, err := mgr.OpenPR(id, *title, *body)
		if err != nil {
			fmt.Fprintf(os.Stderr, "illuminate workspace pr error: %v\n", err)
			os.Exit(1)
		}
		printJSON(ws)

	case "pr-status":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "illuminate workspace pr-status requires <workspace-id>")
			os.Exit(1)
		}
		ws, err := mgr.PRStatus(args[1])
		if err != nil {
			fmt.Fprintf(os.Stderr, "illuminate workspace pr-status error: %v\n", err)
			os.Exit(1)
		}
		printJSON(ws)

	case "sync":
		fs := flag.NewFlagSet("workspace sync", flag.ExitOnError)
		cwd := fs.String("cwd", "", "Target git repository directory (defaults to current directory)")
		_ = fs.Parse(args[1:])
		branch, err := mgr.SyncBase(*cwd)
		if err != nil {
			fmt.Fprintf(os.Stderr, "illuminate workspace sync error: %v\n", err)
			os.Exit(1)
		}
		printJSON(map[string]any{"ok": true, "branch": branch})

	case "discard":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "illuminate workspace discard requires <workspace-id>")
			os.Exit(1)
		}
		ws, err := mgr.Discard(args[1])
		if err != nil {
			fmt.Fprintf(os.Stderr, "illuminate workspace discard error: %v\n", err)
			os.Exit(1)
		}
		printJSON(ws)

	default:
		fmt.Fprintf(os.Stderr, "unknown workspace subcommand %q\n", sub)
		os.Exit(1)
	}
}

func handleBisectCLI(args []string) {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Print(`USAGE:
  illuminate bisect start  --good <workspace-id|ref> [--bad <workspace-id|ref>] [--cwd <repo>]
  illuminate bisect good   [--cwd <repo>]
  illuminate bisect bad    [--cwd <repo>]
  illuminate bisect skip   [--cwd <repo>]
  illuminate bisect status [--cwd <repo>]
  illuminate bisect reset  [--cwd <repo>]
`)
		return
	}

	mgr := workspace.DefaultManager()
	sub := args[0]
	switch sub {
	case "start":
		fs := flag.NewFlagSet("bisect start", flag.ExitOnError)
		cwd := fs.String("cwd", "", "Target git repository directory (defaults to current directory)")
		good := fs.String("good", "", "Known-good workspace ID or git ref (required)")
		bad := fs.String("bad", "", "Known-bad workspace ID or git ref (defaults to HEAD)")
		_ = fs.Parse(args[1:])
		sess, err := mgr.BisectStart(*cwd, *bad, *good)
		if err != nil {
			fmt.Fprintf(os.Stderr, "illuminate bisect start error: %v\n", err)
			os.Exit(1)
		}
		printJSON(sess)

	case "good", "bad", "skip":
		fs := flag.NewFlagSet("bisect "+sub, flag.ExitOnError)
		cwd := fs.String("cwd", "", "Target git repository directory (defaults to current directory)")
		_ = fs.Parse(args[1:])
		sess, err := mgr.BisectStep(*cwd, sub)
		if err != nil {
			fmt.Fprintf(os.Stderr, "illuminate bisect %s error: %v\n", sub, err)
			os.Exit(1)
		}
		printJSON(sess)

	case "status":
		fs := flag.NewFlagSet("bisect status", flag.ExitOnError)
		cwd := fs.String("cwd", "", "Target git repository directory (defaults to current directory)")
		_ = fs.Parse(args[1:])
		sess, err := mgr.BisectStatus(*cwd)
		if err != nil {
			fmt.Fprintf(os.Stderr, "illuminate bisect status error: %v\n", err)
			os.Exit(1)
		}
		printJSON(sess)

	case "reset":
		fs := flag.NewFlagSet("bisect reset", flag.ExitOnError)
		cwd := fs.String("cwd", "", "Target git repository directory (defaults to current directory)")
		_ = fs.Parse(args[1:])
		sess, err := mgr.BisectReset(*cwd)
		if err != nil {
			fmt.Fprintf(os.Stderr, "illuminate bisect reset error: %v\n", err)
			os.Exit(1)
		}
		printJSON(sess)

	default:
		fmt.Fprintf(os.Stderr, "unknown bisect subcommand %q\n", sub)
		os.Exit(1)
	}
}
