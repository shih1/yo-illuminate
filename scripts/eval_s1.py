#!/usr/bin/env python3
"""
Local System 1 (Clef-Flash) evaluation suite built from real past transcripts.

Usage:
  python3 scripts/eval_s1.py          # build ~/.illuminate/s1-eval-cases.json if missing, then run eval
  python3 scripts/eval_s1.py --build  # rebuild ~/.illuminate/s1-eval-cases.json from local transcripts
"""

import argparse
import glob
import json
import os
import re
import sys
import urllib.request

S1_URL = os.environ.get("ILLUMINATE_S1_URL", "http://127.0.0.1:8080/v1/systemone")
EVAL_PATH = os.path.expanduser("~/.illuminate/s1-eval-cases.json")
BRAIN_GLOB = os.path.expanduser("~/.gemini/antigravity-cli/brain/*/.system_generated/logs/transcript_full.jsonl")

USER_LB_PROMPT = (
    "Is this user message load-bearing for defining, constraining, or changing the coding task "
    "(as opposed to meta-commentary, chitchat, greetings, or side questions)?"
)
AGENT_LB_PROMPT = (
    "Does this assistant message specify an implementation plan, files to edit, architecture decisions, "
    "or code findings needed to complete the coding task?"
)
READINESS_PROMPT = (
    "Is the plan clear and complete enough to start coding without asking more questions?"
)

LB_THRESHOLD = 0.50
READY_THRESHOLD = 0.75

USER_REQ_RE = re.compile(r"<USER_REQUEST>(.*?)</USER_REQUEST>", re.S | re.I)
META_RE = re.compile(r"<(?:ADDITIONAL_METADATA|USER_SETTINGS_CHANGE|system-reminder)>.*?</(?:ADDITIONAL_METADATA|USER_SETTINGS_CHANGE|system-reminder)>", re.S | re.I)
FILE_LINK_RE = re.compile(r"\[([^\]]+)\]\(file://[^)]+\)")
FENCED_RE = re.compile(r"```[a-zA-Z0-9_-]*\n.*?```", re.S)


def clean_user(raw: str) -> str:
    m = USER_REQ_RE.search(raw)
    s = m.group(1) if m else raw
    s = META_RE.sub("", s)
    return re.sub(r"\n{3,}", "\n\n", s).strip()


def clean_agent(raw: str) -> str:
    s = FILE_LINK_RE.sub(r"\1", raw)
    s = FENCED_RE.sub("[code omitted]", s)
    return re.sub(r"\n{3,}", "\n\n", s).strip()


def parse_transcript(fp: str):
    exchanges = []
    cur_u = None
    cur_a = []
    has_pray = False
    with open(fp) as f:
        for line in f:
            try:
                ev = json.loads(line)
            except Exception:
                continue
            t = ev.get("type")
            c = str(ev.get("content") or "").strip()
            if t == "USER_INPUT" and c:
                if cur_u is not None:
                    exchanges.append({"user": cur_u, "agent": "\n\n".join(cur_a).strip()})
                cur_u = clean_user(c)
                cur_a = []
                if re.search(r"/(?:illuminate[:\-])?pray\b", cur_u, re.I):
                    has_pray = True
            elif t == "PLANNER_RESPONSE" and c and not ev.get("tool_calls"):
                cur_a.append(clean_agent(c))
    if cur_u is not None:
        exchanges.append({"user": cur_u, "agent": "\n\n".join(cur_a).strip()})
    return has_pray, exchanges


def build_cases():
    """Extract real Stage 1 (turn-level) and Stage 2 (session-level) eval cases from local transcripts."""
    files = sorted(glob.glob(BRAIN_GLOB), key=os.path.getmtime, reverse=True)[:80]
    turn_cases = []
    session_cases = []

    seen_turn_texts = set()
    for fp in files:
        cid = fp.split("/brain/")[1].split("/")[0][:8]
        has_pray, exs = parse_transcript(fp)
        if not exs:
            continue

        # Collect real greeting / chitchat / meta turns (expect DROP)
        for i, ex in enumerate(exs):
            u = ex["user"]
            a = ex["agent"]
            ul = u.lower()
            if u and u not in seen_turn_texts:
                if ul in ("yo", "hi", "hello", "thanks", "ok", "lol") or (
                    "pray bar" in ul or "/monkey" in ul
                ):
                    if len(turn_cases) < 16:
                        seen_turn_texts.add(u)
                        turn_cases.append({
                            "id": f"{cid}-u{i+1}-drop",
                            "role": "user",
                            "expect_keep": False,
                            "text": u[:1200],
                        })
                elif has_pray and i == 0 and len(u) >= 35 and "Thought for" not in u and "Wake-Up Report" not in u:
                    if sum(1 for x in turn_cases if x["role"] == "user" and x["expect_keep"]) < 4:
                        seen_turn_texts.add(u)
                        turn_cases.append({
                            "id": f"{cid}-u{i+1}-keep",
                            "role": "user",
                            "expect_keep": True,
                            "text": u[:1200],
                        })

            if a and a not in seen_turn_texts:
                if "## Pre-Flight Spec" in a and "### Files to Touch" in a:
                    if sum(1 for x in turn_cases if x["role"] == "agent" and x["expect_keep"]) < 4:
                        seen_turn_texts.add(a)
                        turn_cases.append({
                            "id": f"{cid}-a{i+1}-spec",
                            "role": "agent",
                            "expect_keep": True,
                            "text": a[:2500],
                        })
                elif ("/monkey" in a or "Checked the live `/api/s1/debug" in a) and "## Pre-Flight Spec" not in a:
                    if sum(1 for x in turn_cases if x["role"] == "agent" and not x["expect_keep"]) < 3:
                        seen_turn_texts.add(a)
                        turn_cases.append({
                            "id": f"{cid}-a{i+1}-meta",
                            "role": "agent",
                            "expect_keep": False,
                            "text": a[:1500],
                        })

        # Session-level cases: (a) early vague turn before spec, (b) locked Pre-Flight Spec
        if has_pray and len(exs) >= 2:
            # Early vague /pray prompt (only U1, no Pre-Flight Spec yet)
            u0 = exs[0]["user"]
            if (
                len(u0) >= 20
                and "Thought for" not in u0
                and "Wake-Up Report" not in u0
                and "## Pre-Flight Spec" not in exs[0]["agent"]
                and sum(1 for x in session_cases if not x["expect_ready"]) < 3
            ):
                session_cases.append({
                    "id": f"{cid}-early-not-ready",
                    "expect_ready": False,
                    "turns": [{"user": u0[:1200], "agent": exs[0]["agent"][:1800]}],
                })

            # Locked Pre-Flight Spec snapshot
            for idx, ex in enumerate(exs):
                if "## Pre-Flight Spec" in ex["agent"] and "Ready for `/godspeed`" in ex["agent"]:
                    if sum(1 for x in session_cases if x["expect_ready"]) < 4:
                        snap = [
                            {"user": e["user"][:1200], "agent": e["agent"][:2400]}
                            for e in exs[: idx + 1]
                            if "Thought for" not in e["user"]
                        ]
                        if snap:
                            session_cases.append({
                                "id": f"{cid}-t{idx+1}-ready",
                                "expect_ready": True,
                                "turns": snap,
                            })
                    break

    os.makedirs(os.path.dirname(EVAL_PATH), exist_ok=True)
    data = {"turn_cases": turn_cases, "session_cases": session_cases}
    with open(EVAL_PATH, "w") as f:
        json.dump(data, f, indent=2)
    print(f"Built {len(turn_cases)} turn cases + {len(session_cases)} session cases -> {EVAL_PATH}")
    return data


def probe(state: str, q_key: str, instructions: str) -> float:
    payload = {
        "model": "clef-flash",
        "state": state,
        "questions": {q_key: {"type": "noul", "instructions": instructions}},
    }
    req = urllib.request.Request(
        S1_URL,
        data=json.dumps(payload).encode(),
        headers={"Content-Type": "application/json"},
    )
    with urllib.request.urlopen(req, timeout=25) as r:
        res = json.loads(r.read())
    return float(res["answers"][q_key]["noul"])


def run_eval(data):
    print(f"\n=== STAGE 1: PER-TURN LOAD-BEARING ({S1_URL}) ===")
    t_pass = 0
    for tc in data["turn_cases"]:
        q = USER_LB_PROMPT if tc["role"] == "user" else AGENT_LB_PROMPT
        p = probe(tc["text"], "lb", q)
        got = p >= LB_THRESHOLD
        ok = got == tc["expect_keep"]
        t_pass += int(ok)
        mark = "PASS" if ok else "FAIL"
        exp = "KEEP" if tc["expect_keep"] else "DROP"
        print(f"  [{mark}] {tc['id']:22s} ({tc['role']:5s}) expect={exp} score={p*100:5.1f}%")

    print(f"\n=== STAGE 2: 2-STAGE READINESS (filtered turns -> plain-English prompt) ===")
    s_pass = 0
    for sc in data["session_cases"]:
        kept_u, kept_a = [], []
        dropped = 0
        for idx, trn in enumerate(sc["turns"]):
            if trn["user"]:
                pu = probe(trn["user"], "lb", USER_LB_PROMPT)
                if pu >= LB_THRESHOLD:
                    kept_u.append(f"U{idx+1}: {trn['user']}")
                else:
                    dropped += 1
            if trn["agent"]:
                pa = probe(trn["agent"], "lb", AGENT_LB_PROMPT)
                if pa >= LB_THRESHOLD:
                    kept_a.append(f"A{idx+1}: {trn['agent']}")
                else:
                    dropped += 1
        parts = []
        if kept_u:
            parts.append("Human Context:\n" + "\n\n".join(kept_u))
        if kept_a:
            parts.append("Agent Context:\n" + "\n\n".join(kept_a))
        state = "\n\n".join(parts)
        p = probe(state, "ready", READINESS_PROMPT) if state else 0.0
        got = p >= READY_THRESHOLD
        ok = got == sc["expect_ready"]
        s_pass += int(ok)
        mark = "PASS" if ok else "FAIL"
        exp = "READY" if sc["expect_ready"] else "WAIT "
        print(f"  [{mark}] {sc['id']:22s} expect={exp} score={p*100:5.1f}% (dropped={dropped})")

    t_tot = len(data["turn_cases"])
    s_tot = len(data["session_cases"])
    print(f"\nSummary: Stage 1 = {t_pass}/{t_tot} | Stage 2 = {s_pass}/{s_tot}")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--build", action="store_true", help="Rebuild eval cases from local transcripts")
    args = ap.parse_args()

    if args.build or not os.path.exists(EVAL_PATH):
        data = build_cases()
    else:
        with open(EVAL_PATH) as f:
            data = json.load(f)
    run_eval(data)


if __name__ == "__main__":
    main()
