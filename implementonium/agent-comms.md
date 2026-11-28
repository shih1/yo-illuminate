// lets deprio this subsystem for now. lets focus on calculating godsped percentage for now 

# Agent-to-Agent Communication (`backend/internal/comms/bus.go`)

> **Status:** Live v1 — append-only `bus.jsonl` + `illuminate msg send|read` CLI + `GET /api/swarm/messages` + HUD swarm strip.

## Purpose
Illuminate's secondary purpose is **managing agent swarms and parallelizing tasks for speed and cost savings**.

Once a batch of agents reaches high $P(\text{godspeed} \mid \text{context})$ and the human triggers **"full send"** (see [cta.md](./cta.md)), those agents need a lightweight way to **talk to each other while building** without requiring the human to copy-paste context between terminals.

## Target Use Cases
1. **5-Subsystem Feature (Parallel or Stacked PRs):** Five agents modify interdependent subsystems in parallel. When Agent 1 finalizes a shared type or API contract, it notifies Agents 2–5 so they stay aligned.
2. **Cascading Data Analyses:** Five analyses where downstream agents depend on intermediate outputs, schemas, or findings produced by upstream agents.

## Proposed Architecture

```text
                      Human ("Full Send" via CTA)
                                  │
         ┌────────────────────────┼────────────────────────┐
         ▼                        ▼                        ▼
   ┌───────────┐            ┌───────────┐            ┌───────────┐
   │  Agent 1  │            │  Agent 2  │            │  Agent N  │
   │ (subsys A)│            │ (subsys B)│            │ (subsys N)│
   └─────┬─────┘            └─────┬─────┘            └─────┬─────┘
         │  send/read             │  send/read             │  send/read
         └────────────────────────┼────────────────────────┘
                                  ▼
                ┌───────────────────────────────────┐
                │   Swarm Bus (append-only JSONL)   │
                │ ~/.illuminate/swarms/<id>/bus.jsonl│
                └─────────────────┬─────────────────┘
                                  │ tail / stream
                                  ▼
                ┌───────────────────────────────────┐
                │  Illuminate Daemon & HUD (:17171) │
                │  (live comms + swarm telemetry)   │
                └───────────────────────────────────┘
```

## Core Primitives (Proposed)
- **Swarm Scope:** Each parallel batch gets a `<swarm-id>` directory under `~/.illuminate/swarms/<swarm-id>/`.
- **Append-Only Message Bus (`bus.jsonl`):** Simple structured events:
  - `from`, `to` (`<agent-id>` or `all`), `kind` (`contract`, `handoff`, `blocker`, `done`, `note`), `body`, `artifacts[]`, `ts`.
- **CLI / Tool Interface:**
  - `illuminate msg send --swarm <id> --to <agent|all> --kind <kind> "<message>"`
  - `illuminate msg read --swarm <id> [--since <cursor>]`
- **HUD Telemetry:** Illuminate tails `bus.jsonl` and displays live peer messages, blocked/unblocked states, and progress alongside each agent's card.

## Open Questions (Needs Human Input)
1. **Transport & agent ergonomics:** Should agents communicate via a CLI command (`illuminate msg send/read`), an MCP tool, or direct file reads/writes to `bus.jsonl`?
2. **Wakeup / delivery mechanism:** How should a running CLI agent (`agy`, `claude`, `codex`) notice a new message from a peer — polling at checkpoints/turns, or active notification injected by the daemon?
3. **Git workspace isolation:** When 5 agents edit the same repo in parallel, should Illuminate automatically manage `git worktree`s per agent (and stacked PR ordering), or leave branch management to the agents?
4. **Swarm cost optimization:** Should Illuminate's swarm launcher route well-specified leaf tasks to cheaper/faster models and reserve frontier models for high-ambiguity or coordinator tasks?
5. **Conflict & blocker escalation:** If two agents disagree on an interface or hit a mutual blocker while the human is away, should they pause cleanly and flag the HUD, or elect a coordinator agent to break ties?
