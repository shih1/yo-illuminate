(() => {
  const HUD = window.HUD;
  const { state, esc, formatDurationMs, formatTimestamp, agentDisplayName, showToast } = HUD;

  function classifyToolKind(span) {
    if (String(span.status || '').toUpperCase() === 'ERROR') return 'ERR';
    const n = String(span.name || '').toLowerCase();
    if (n.includes('command') || n === 'bash' || n === 'shell' || n === 'exec') return 'CMD';
    return 'TOOL';
  }

  function isCommandTool(name) {
    const n = String(name || '').toLowerCase();
    return n.includes('command') || n === 'bash' || n === 'shell' || n === 'exec';
  }

  // Flatten TraceTurns into prompt groups (each turn = collapsible user prompt + indented tool spans).
  function buildTraceGroups(turns) {
    const flat = [];
    const groups = [];
    (turns || []).forEach((turn, tIdx) => {
      const promptRaw = String(turn.userPrompt || '').trim() || `prompt ${turn.turnIndex || tIdx + 1}`;
      const promptOneLine = promptRaw.replace(/\s+/g, ' ');
      const headIdx = flat.length;
      const headSpan = {
        kind: 'USER',
        name: 'user input',
        title: promptOneLine.toLowerCase(),
        input: promptRaw,
        output: String(turn.assistantOutput || '').trim() || '—',
      };
      flat.push(headSpan);

      const children = [];
      (turn.toolSpans || []).forEach((sp) => {
        const childIdx = flat.length;
        const kind = classifyToolKind(sp);
        const name = String(sp.name || 'tool');
        const target = String(sp.summary || '').trim();
        const childSpan = {
          kind,
          name,
          title: target ? `${name} · ${target}` : name,
          input: String(sp.argsPreview || sp.summary || name),
          output: String(sp.outputPreview || sp.status || '—'),
        };
        flat.push(childSpan);
        children.push({ span: childSpan, idx: childIdx, rawSpan: sp });
      });

      groups.push({
        key: turn.turnIndex || tIdx + 1,
        turn,
        head: { span: headSpan, idx: headIdx },
        children,
      });
    });
    return { flat, groups };
  }

  // Match an explicit /godspeed (or legacy /illuminate:godspeed / /illuminate-godspeed) invocation (ignoring quoted/pasted '>' lines).
  function isExplicitGodspeedTurn(turn) {
    const lines = String(turn?.userPrompt || '').split(/\r?\n/);
    return lines.some((line) => {
      const trimmed = line.trim();
      if (!trimmed || trimmed.startsWith('>')) return false;
      return /(?:^|\s)\/(?:illuminate[:\-])?godspeed\b/i.test(trimmed);
    });
  }

  // Partition turns into Pray (planning) vs Godspeed (execution) segments.
  // Explicit /godspeed (or /illuminate:godspeed) skill invocation is required to enter Godspeed.
  function splitPhaseTurns(turns) {
    const list = Array.isArray(turns) ? turns : [];
    if (list.length === 0) return { prayTurns: [], godspeedTurns: [] };

    let gsIdx = -1;
    for (let i = list.length - 1; i >= 0; i -= 1) {
      if (isExplicitGodspeedTurn(list[i])) {
        gsIdx = i;
        break;
      }
    }
    if (gsIdx >= 0) {
      return {
        prayTurns: list.slice(0, gsIdx),
        godspeedTurns: list.slice(gsIdx),
      };
    }

    return {
      prayTurns: list,
      godspeedTurns: [],
    };
  }

  function findCompletedTaskForAgent(agent) {
    const tasks = state.latestPayload.completedTasks || [];
    if (!agent || tasks.length === 0) return null;
    if (agent.completedTaskId) {
      const exact = tasks.find((t) => t.id === agent.completedTaskId);
      if (exact) return exact;
    }
    if (agent.conversationId) {
      const byConv = tasks.find((t) => t.agent && t.agent.conversationId === agent.conversationId);
      if (byConv) return byConv;
    }
    return null;
  }

  function findGodspeedRunForAgent(agent) {
    const runs = state.latestPayload.godspeedRuns || [];
    if (!agent || !agent.conversationId) return null;
    return (
      runs.find((r) => r.conversationId === agent.conversationId && r.status === 'fin') ||
      runs.find((r) => r.conversationId === agent.conversationId) ||
      null
    );
  }

  function isFileEditTool(name) {
    const n = String(name || '').toLowerCase();
    return (
      n === 'edit_file' ||
      n === 'write_file' ||
      n === 'write_to_file' ||
      n === 'replace_file_content' ||
      n === 'multi_replace_file_content' ||
      n === 'create_file' ||
      n === 'apply_patch' ||
      n === 'str_replace'
    );
  }

  function isNewFileTool(name) {
    const n = String(name || '').toLowerCase();
    return n === 'write_file' || n === 'write_to_file' || n === 'create_file';
  }

  function extractFilePathFromSpan(sp) {
    const args = String(sp.argsPreview || '');
    const m = args.match(/"(?:Path|path|TargetFile|target_file|file_path)"\s*:\s*"([^"]+)"/);
    if (m && m[1]) return m[1];
    const sum = String(sp.summary || '').trim();
    if (sum && (sum.includes('/') || /\.[a-z0-9]{1,5}$/i.test(sum))) {
      return sum.split(/\s+/)[0];
    }
    return '';
  }

  function extractCommandFromSpan(sp) {
    const args = String(sp.argsPreview || '');
    const m = args.match(/"(?:CommandLine|command|cmd)"\s*:\s*"((?:[^"\\]|\\.)*)"/);
    if (m && m[1]) {
      return m[1]
        .replace(/\\u0026/g, '&')
        .replace(/\\n/g, ' ')
        .replace(/\\"/g, '"')
        .replace(/\\\\/g, '\\')
        .trim();
    }
    return String(sp.summary || sp.name || 'command').trim();
  }

  function shortDisplayPath(p) {
    const s = String(p || '').replace(/\/+$/, '');
    const parts = s.split('/').filter(Boolean);
    if (parts.length <= 3) return s;
    return parts.slice(-3).join('/');
  }

  function parseDiffFromOutput(out) {
    const s = String(out || '');
    const m = s.match(/\(\+(\d+)\s*\/\s*-(\d+)(?:\s*lines?)?\)/i);
    if (!m) return null;
    return { add: Number(m[1]) || 0, del: Number(m[2]) || 0 };
  }

  function stripMdLinks(text) {
    return String(text || '').replace(/\[([^\]]+)\]\((?:file:\/\/|https?:\/\/)[^)]+\)/g, '$1');
  }

  // Safe inline markdown formatter (escapes HTML first, then formats links, code, and bold).
  function formatInlineMd(raw) {
    let s = esc(String(raw || ''));
    s = s.replace(/\[([^\]]+)\]\((?:file:\/\/|https?:\/\/)[^)]+\)/g, '<span class="hud-inline-code">$1</span>');
    s = s.replace(/`([^`]+)`/g, '<span class="hud-inline-code">$1</span>');
    s = s.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
    return s;
  }

  // Lightweight zero-dependency markdown block renderer (fallback for unstructured Pray / Fin text).
  function renderMarkdownHtml(raw) {
    const lines = String(raw || '').replace(/\r\n/g, '\n').split('\n');
    const out = [];
    let inCode = false;
    let codeBuf = [];
    let listType = null;
    let listItems = [];

    const flushList = () => {
      if (!listType || listItems.length === 0) return;
      out.push(
        `<ul class="hud-kv-list">${listItems
          .map(
            (item) =>
              `<li><span class="hud-kv-bullet">${esc(item.marker)}</span><span>${formatInlineMd(item.text)}</span></li>`
          )
          .join('')}</ul>`
      );
      listType = null;
      listItems = [];
    };

    for (let i = 0; i < lines.length; i += 1) {
      const line = lines[i];
      const trimmed = line.trim();

      if (trimmed.startsWith('```')) {
        flushList();
        if (inCode) {
          out.push(`<pre class="hud-pre">${esc(codeBuf.join('\n'))}</pre>`);
          inCode = false;
          codeBuf = [];
        } else {
          inCode = true;
          codeBuf = [];
        }
        continue;
      }

      if (inCode) {
        codeBuf.push(line);
        continue;
      }

      if (!trimmed) {
        flushList();
        continue;
      }

      if (/^-{3,}$/.test(trimmed)) {
        flushList();
        out.push('<hr class="hud-md-hr" />');
        continue;
      }

      const hMatch = trimmed.match(/^(#{1,4})\s+(.+)$/);
      if (hMatch) {
        flushList();
        out.push(`<div class="hud-md-h">${formatInlineMd(hMatch[2])}</div>`);
        continue;
      }

      const ulMatch = trimmed.match(/^[-*•]\s+(.+)$/);
      if (ulMatch) {
        listType = 'ul';
        listItems.push({ marker: '•', text: ulMatch[1] });
        continue;
      }

      const olMatch = trimmed.match(/^(\d+\.)\s+(.+)$/);
      if (olMatch) {
        listType = 'ol';
        listItems.push({ marker: olMatch[1], text: olMatch[2] });
        continue;
      }

      flushList();
      out.push(`<p class="hud-md-p">${formatInlineMd(trimmed)}</p>`);
    }

    if (inCode && codeBuf.length > 0) {
      out.push(`<pre class="hud-pre">${esc(codeBuf.join('\n'))}</pre>`);
    }
    flushList();
    return out.join('');
  }

  function splitPathAndDesc(raw) {
    const clean = stripMdLinks(raw).replace(/^\*\*|\*\*$/g, '').trim();
    const m = clean.match(/^`?([A-Za-z0-9_./-]+\.[A-Za-z0-9]{1,8}|[A-Za-z0-9_.-]+\/[A-Za-z0-9_./-]+)`?\*?\*?\s*(?:—|–|-|:)\s*(.+)$/);
    if (m) {
      return { path: m[1].replace(/^`|`$/g, ''), desc: m[2].trim() };
    }
    return { path: '', desc: clean };
  }

  // Parse structured sections from a Pre-Flight Spec markdown message.
  function parsePraySpec(text) {
    const src = String(text || '').replace(/\r\n/g, '\n');
    const lines = src.split('\n');

    let goal = '';
    let scope = [];
    let nonGoals = '';
    const files = [];
    const plan = [];
    const verifyLocal = [];
    const verifyHuman = [];

    let section = '';
    let verifySub = '';

    for (let i = 0; i < lines.length; i += 1) {
      const trimmed = lines[i].trim();
      if (!trimmed) continue;

      const goalM = trimmed.match(/^\*\*Goal:\*\*\s*(.+)$/i);
      if (goalM) {
        goal = goalM[1].trim();
        continue;
      }

      const scopeM = trimmed.match(/^\*\*Folder Scope:\*\*\s*(.+)$/i);
      if (scopeM) {
        const rawScope = scopeM[1].replace(/\*.*?\*/g, '').trim();
        const backticks = Array.from(rawScope.matchAll(/`([^`]+)`/g)).map((m) => m[1].trim());
        scope = backticks.length > 0
          ? backticks
          : rawScope.split(/[,;]+/).map((s) => s.trim()).filter(Boolean);
        continue;
      }

      const ngM = trimmed.match(/^\*\*Non-Goals:\*\*\s*(.+)$/i);
      if (ngM) {
        nonGoals = ngM[1].trim();
        continue;
      }

      const secM = trimmed.match(/^(?:#{2,4}\s+|\*\*)([^*#]+?)(?:\*\*)?:?$/);
      if (secM) {
        const h = secM[1].trim().toLowerCase();
        if (h.includes('files to touch')) { section = 'files'; continue; }
        if (h.includes('execution plan')) { section = 'plan'; continue; }
        if (h.includes('verification split') || h === 'verification') { section = 'verify'; verifySub = ''; continue; }
        if (h.includes('default assumptions') || h.includes('locked assumptions') || h.includes('open questions')) {
          section = 'other';
          continue;
        }
      }

      if (section === 'files') {
        const bm = trimmed.match(/^[-*•]\s+(.+)$/);
        if (bm) files.push(splitPathAndDesc(bm[1]));
      } else if (section === 'plan') {
        const pm = trimmed.match(/^(?:\d+\.|[-*•])\s+(.+)$/);
        if (pm) plan.push(pm[1].trim());
      } else if (section === 'verify') {
        const lm = trimmed.match(/^[-*•]?\s*\*\*Local[^:]*:\*\*\s*(.*)$/i);
        if (lm) {
          verifySub = 'local';
          if (lm[1].trim()) verifyLocal.push(lm[1].trim());
          continue;
        }
        const hm = trimmed.match(/^[-*•]?\s*\*\*Human[^:]*:\*\*\s*(.*)$/i);
        if (hm) {
          verifySub = 'human';
          if (hm[1].trim()) verifyHuman.push(hm[1].trim());
          continue;
        }
        const bm = trimmed.match(/^[-*•]\s+(.+)$/);
        if (bm) {
          if (verifySub === 'human') verifyHuman.push(bm[1].trim());
          else verifyLocal.push(bm[1].trim());
        }
      }
    }

    const isStructured = Boolean(goal || files.length > 0 || plan.length > 0);
    return {
      isStructured,
      goal,
      scope,
      nonGoals,
      files,
      plan,
      verifyLocal,
      verifyHuman,
    };
  }

  function renderPrayHtml(agent) {
    const tr = state.trace;
    if (tr.loading && tr.agentId === agent.id) {
      return '<div class="hud-empty">loading pray spec…</div>';
    }
    if (tr.error && tr.agentId === agent.id && !tr.data) {
      return `<div class="hud-empty">${esc(tr.error.toLowerCase())}</div>`;
    }

    const turns = Array.isArray(tr.data?.turns) ? tr.data.turns : [];
    const { prayTurns } = splitPhaseTurns(turns);
    if (prayTurns.length === 0) {
      return '<div class="hud-empty">no planning turns recorded before godspeed</div>';
    }

    let specTurn = null;
    for (let i = prayTurns.length - 1; i >= 0; i -= 1) {
      if (/pre-flight spec/i.test(String(prayTurns[i].assistantOutput || ''))) {
        specTurn = prayTurns[i];
        break;
      }
    }
    if (!specTurn) {
      for (let i = prayTurns.length - 1; i >= 0; i -= 1) {
        if (String(prayTurns[i].assistantOutput || '').trim()) {
          specTurn = prayTurns[i];
          break;
        }
      }
    }
    if (!specTurn) specTurn = prayTurns[prayTurns.length - 1];

    const initialPrompt = String(prayTurns[0].userPrompt || '').trim();
    const specText = String(specTurn.assistantOutput || '').trim();
    const parsed = parsePraySpec(specText);
    const pctBadge =
      agent.pPercent != null
        ? `<span class="hud-phase-chip is-purple">P(godspeed) ${esc(agent.pPercent)}%</span>`
        : '';

    const earlierTurns = prayTurns.filter((t) => t !== specTurn);
    const dialKey = `pray-dial:${agent.id}`;
    const dialOpen = state.expandedDrawers.has(dialKey);
    const dialogueHtml =
      earlierTurns.length === 0
        ? ''
        : `
          <div>
            <button type="button" class="hud-drawer-toggle" data-drawer="${esc(dialKey)}">
              <span>${dialOpen ? '▾' : '▸'} Planning Dialogue (${earlierTurns.length} earlier turn${earlierTurns.length === 1 ? '' : 's'})</span>
              <span class="hud-phase-meta">${dialOpen ? 'collapse' : 'expand'}</span>
            </button>
            ${
              dialOpen
                ? `
                  <div class="hud-dialogue-list">
                    ${earlierTurns
                      .map((t, i) => {
                        const q = String(t.userPrompt || '').replace(/\s+/g, ' ').trim();
                        const a = String(t.assistantOutput || '').trim();
                        return `
                          <div class="hud-dialogue-item">
                            <div class="hud-dialogue-q">T${t.turnIndex || i + 1} · ${esc(q.slice(0, 220))}</div>
                            ${a ? `<div class="hud-dialogue-a">${renderMarkdownHtml(a)}</div>` : ''}
                          </div>
                        `;
                      })
                      .join('')}
                  </div>
                `
                : ''
            }
          </div>
        `;

    let bodyHtml = '';
    if (parsed.isStructured) {
      const scopeHtml =
        parsed.scope.length > 0 || parsed.nonGoals
          ? `
            <div class="hud-phase-card">
              <div class="hud-section-label">SCOPE &amp; NON-GOALS</div>
              <div class="hud-scope-row">
                <div class="hud-scope-chips">
                  ${parsed.scope.map((s) => `<span class="hud-phase-chip">${esc(s)}</span>`).join('')}
                </div>
                ${
                  parsed.nonGoals
                    ? `<div class="hud-nongoal"><strong>NON-GOALS</strong>${formatInlineMd(parsed.nonGoals)}</div>`
                    : ''
                }
              </div>
            </div>
          `
          : '';

      const filesCard =
        parsed.files.length > 0
          ? `
            <div class="hud-phase-card">
              <div class="hud-section-label">FILES TO TOUCH (${parsed.files.length})</div>
              <ul class="hud-kv-list">
                ${parsed.files
                  .map(
                    (f) => `
                      <li>
                        <span class="hud-kv-bullet">•</span>
                        <span>${f.path ? `<span class="hud-inline-code">${esc(f.path)}</span> <span class="hud-kv-desc">— ${formatInlineMd(f.desc)}</span>` : formatInlineMd(f.desc)}</span>
                      </li>
                    `
                  )
                  .join('')}
              </ul>
            </div>
          `
          : '';

      const planCard =
        parsed.plan.length > 0
          ? `
            <div class="hud-phase-card">
              <div class="hud-section-label">EXECUTION PLAN (${parsed.plan.length})</div>
              <ul class="hud-kv-list">
                ${parsed.plan
                  .map(
                    (step, i) => `
                      <li>
                        <span class="hud-kv-bullet">${i + 1}.</span>
                        <span>${formatInlineMd(step)}</span>
                      </li>
                    `
                  )
                  .join('')}
              </ul>
            </div>
          `
          : '';

      const twoColHtml =
        filesCard && planCard
          ? `<div class="hud-phase-2col">${filesCard}${planCard}</div>`
          : `${filesCard}${planCard}`;

      const verifyHtml =
        parsed.verifyLocal.length > 0 || parsed.verifyHuman.length > 0
          ? `
            <div class="hud-phase-card">
              <div class="hud-section-label">VERIFICATION SPLIT</div>
              <div class="hud-verify-split">
                <div class="hud-verify-box">
                  <div class="hud-verify-tag">LOCAL (AUTONOMOUS)</div>
                  <div>${parsed.verifyLocal.length > 0 ? parsed.verifyLocal.map((v) => formatInlineMd(v)).join('<br />') : '—'}</div>
                </div>
                <div class="hud-verify-box">
                  <div class="hud-verify-tag">HUMAN CHECK</div>
                  <div>${parsed.verifyHuman.length > 0 ? parsed.verifyHuman.map((v) => formatInlineMd(v)).join('<br />') : '—'}</div>
                </div>
              </div>
            </div>
          `
          : '';

      bodyHtml = `
        ${
          parsed.goal
            ? `<div class="hud-phase-card">
                 <div class="hud-section-label">GOAL</div>
                 <div class="hud-phase-goal">${formatInlineMd(parsed.goal)}</div>
               </div>`
            : ''
        }
        ${scopeHtml}
        ${twoColHtml}
        ${verifyHtml}
      `;
    } else {
      bodyHtml = `
        ${
          initialPrompt
            ? `<div class="hud-phase-card">
                 <div class="hud-section-label">INITIAL PROMPT</div>
                 <div class="hud-phase-goal">${formatInlineMd(initialPrompt)}</div>
               </div>`
            : ''
        }
        <div class="hud-phase-card">
          <div class="hud-section-label">PLANNING SUMMARY</div>
          <div class="hud-md-body">${specText ? renderMarkdownHtml(specText) : '<span class="hud-phase-meta">—</span>'}</div>
        </div>
      `;
    }

    const ws = findWorkspaceForAgent(agent, null);
    return `
      <div class="hud-phase-view">
        <div class="hud-phase-bar">
          <div class="hud-phase-bar-left">
            <span class="hud-phase-badge badge-pray">◌ PRAY</span>
            ${pctBadge}
            ${renderWorkspaceBadgeHtml(ws)}
            <span class="hud-phase-meta">${prayTurns.length} turn${prayTurns.length === 1 ? '' : 's'}</span>
          </div>
          ${specTurn.timestamp ? `<span class="hud-phase-meta">Locked ${esc(formatTimestamp(specTurn.timestamp))}</span>` : ''}
        </div>

        ${bodyHtml}
        ${dialogueHtml}
      </div>
    `;
  }

  // Build Godspeed Execution Ledger with exact flat Trace span indices for ↗ Trace jumping.
  function buildGodspeedLedger(agent, allTurns, gsTurns) {
    const { groups } = buildTraceGroups(allTurns);
    const spanLoc = new WeakMap();
    groups.forEach((g) => {
      const expandKey = `${agent.id}:${g.key}`;
      g.children.forEach((c) => {
        if (c.rawSpan) {
          spanLoc.set(c.rawSpan, { flatIdx: c.idx, expandKey });
        }
      });
    });

    const fileMap = new Map();
    const commands = [];
    const recoveries = [];
    let firstTs = 0;
    let lastTs = 0;

    const recordTs = (iso) => {
      if (!iso) return;
      const ms = Date.parse(iso);
      if (!Number.isFinite(ms)) return;
      if (firstTs === 0 || ms < firstTs) firstTs = ms;
      if (ms > lastTs) lastTs = ms;
    };

    (gsTurns || []).forEach((turn) => {
      recordTs(turn.timestamp);
      (turn.toolSpans || []).forEach((sp) => {
        recordTs(sp.startedAt);
        recordTs(sp.completedAt);
        const loc = spanLoc.get(sp) || null;
        const isErr = String(sp.status || '').toUpperCase() === 'ERROR';

        if (isFileEditTool(sp.name)) {
          const fp = extractFilePathFromSpan(sp);
          if (fp) {
            let entry = fileMap.get(fp);
            if (!entry) {
              entry = {
                path: fp,
                displayPath: shortDisplayPath(fp),
                status: isNewFileTool(sp.name) ? 'A' : 'M',
                edits: 0,
                add: 0,
                del: 0,
                hasDiff: false,
                details: [],
                traceLoc: loc,
              };
              fileMap.set(fp, entry);
            }
            entry.edits += 1;
            const diff = parseDiffFromOutput(sp.outputPreview);
            if (diff) {
              entry.hasDiff = true;
              entry.add += diff.add;
              entry.del += diff.del;
            }
            const snippet = String(sp.outputPreview || sp.summary || sp.argsPreview || '').trim();
            if (snippet) entry.details.push(`${sp.name}: ${snippet}`);
          }
        }

        if (isCommandTool(sp.name)) {
          const cmd = extractCommandFromSpan(sp);
          let durMs = 0;
          if (sp.startedAt && sp.completedAt) {
            const s = Date.parse(sp.startedAt);
            const e = Date.parse(sp.completedAt);
            if (Number.isFinite(s) && Number.isFinite(e) && e > s) durMs = e - s;
          }
          commands.push({
            ok: !isErr,
            cmd,
            dur: durMs > 0 ? formatDurationMs(durMs) : '—',
            output: String(sp.outputPreview || sp.status || '—').trim(),
            traceLoc: loc,
          });
        }

        if (isErr) {
          const errOut = String(sp.outputPreview || sp.summary || 'Tool error').trim();
          const firstLine = errOut.split('\n').find((l) => l.trim()) || errOut;
          recoveries.push({
            tool: String(sp.name || 'tool'),
            error: firstLine.slice(0, 220),
            traceLoc: loc,
          });
        }
      });
    });

    // Mark failed commands as retried if a later command passed.
    const lastOkCmdIdx = commands.reduce((acc, c, i) => (c.ok ? i : acc), -1);
    commands.forEach((c, i) => {
      if (!c.ok && lastOkCmdIdx > i) c.tag = 'retried';
    });

    let durationMs = lastTs > firstTs ? lastTs - firstTs : 0;
    const run = findGodspeedRunForAgent(agent);
    if (run && run.startedAt && run.finishedAt) {
      const startMs = Date.parse(run.startedAt);
      const endMs = Date.parse(run.finishedAt);
      if (Number.isFinite(startMs) && Number.isFinite(endMs) && endMs > startMs) {
        durationMs = endMs - startMs;
      }
    }

    return {
      files: Array.from(fileMap.values()),
      commands,
      recoveries,
      duration: formatDurationMs(durationMs),
    };
  }

  function renderGodspeedHtml(agent) {
    const tr = state.trace;
    if (tr.loading && tr.agentId === agent.id) {
      return '<div class="hud-empty">loading godspeed ledger…</div>';
    }
    if (tr.error && tr.agentId === agent.id && !tr.data) {
      return `<div class="hud-empty">${esc(tr.error.toLowerCase())}</div>`;
    }

    const turns = Array.isArray(tr.data?.turns) ? tr.data.turns : [];
    const { godspeedTurns } = splitPhaseTurns(turns);
    if (godspeedTurns.length === 0) {
      return '<div class="hud-empty">no godspeed execution turns recorded</div>';
    }

    const ledger = buildGodspeedLedger(agent, turns, godspeedTurns);
    const errLabel =
      ledger.recoveries.length === 0
        ? '0 errors'
        : `${ledger.recoveries.length} error${ledger.recoveries.length === 1 ? '' : 's'}`;

    const filesHtml =
      ledger.files.length === 0
        ? '<div class="hud-phase-card"><div class="hud-phase-meta">No file edit tool calls recorded in Godspeed turns.</div></div>'
        : `
          <div class="hud-ledger-list">
            ${ledger.files
              .map((f, i) => {
                const key = `gs-file:${agent.id}:${i}`;
                const isOpen = state.expandedDrawers.has(key);
                const diffBadge = f.hasDiff
                  ? `<span class="hud-diff-stat">+${f.add} / -${f.del}</span>`
                  : f.status === 'A'
                    ? '<span class="hud-diff-stat">new</span>'
                    : '';
                const jumpBtn = f.traceLoc
                  ? `<button type="button" class="hud-inspect-btn" data-jump-span="${f.traceLoc.flatIdx}" data-jump-expand="${esc(f.traceLoc.expandKey)}" title="Jump to span in Trace">↗ Trace</button>`
                  : '';
                return `
                  <div class="hud-ledger-row">
                    <div class="hud-ledger-main">
                      <div class="hud-ledger-left">
                        <span class="hud-status-tag ${f.status === 'A' ? 'st-add' : 'st-mod'}">${esc(f.status)}</span>
                        <span class="hud-ledger-path" title="${esc(f.path)}">${esc(f.displayPath)}</span>
                      </div>
                      <div class="hud-ledger-right">
                        ${diffBadge}
                        <span>${f.edits} edit${f.edits === 1 ? '' : 's'}</span>
                        <button type="button" class="hud-inspect-btn ${isOpen ? 'is-open' : ''}" data-drawer="${esc(key)}">
                          inspect ${isOpen ? '▾' : '▸'}
                        </button>
                        ${jumpBtn}
                      </div>
                    </div>
                    ${
                      isOpen
                        ? `<div class="hud-ledger-detail"><pre class="hud-pre">${esc(f.details.join('\n\n') || f.path)}</pre></div>`
                        : ''
                    }
                  </div>
                `;
              })
              .join('')}
          </div>
        `;

    const cmdsHtml =
      ledger.commands.length === 0
        ? '<div class="hud-phase-card"><div class="hud-phase-meta">No shell commands recorded in Godspeed turns.</div></div>'
        : `
          <div class="hud-ledger-list">
            ${ledger.commands
              .map((c, i) => {
                const key = `gs-cmd:${agent.id}:${i}`;
                const isOpen = state.expandedDrawers.has(key);
                const jumpBtn = c.traceLoc
                  ? `<button type="button" class="hud-inspect-btn" data-jump-span="${c.traceLoc.flatIdx}" data-jump-expand="${esc(c.traceLoc.expandKey)}" title="Jump to command in Trace">↗ Trace</button>`
                  : '';
                return `
                  <div class="hud-ledger-row">
                    <div class="hud-ledger-main">
                      <div class="hud-ledger-left">
                        <span class="hud-status-tag ${c.ok ? 'st-ok' : 'st-err'}">${c.ok ? '✓' : '✗'}</span>
                        <span class="hud-ledger-path" title="${esc(c.cmd)}">${esc(c.cmd)}</span>
                        ${c.tag ? `<span class="hud-status-tag st-err">${esc(c.tag)}</span>` : ''}
                      </div>
                      <div class="hud-ledger-right">
                        <span>${esc(c.dur)}</span>
                        <button type="button" class="hud-inspect-btn ${isOpen ? 'is-open' : ''}" data-drawer="${esc(key)}">
                          output ${isOpen ? '▾' : '▸'}
                        </button>
                        ${jumpBtn}
                      </div>
                    </div>
                    ${
                      isOpen
                        ? `<div class="hud-ledger-detail"><pre class="hud-pre">${esc(c.output)}</pre></div>`
                        : ''
                    }
                  </div>
                `;
              })
              .join('')}
          </div>
        `;

    const recHtml =
      ledger.recoveries.length === 0
        ? '<div class="hud-phase-card"><div class="hud-phase-meta">✓ Clean run — 0 errors or retries during Godspeed.</div></div>'
        : ledger.recoveries
            .map((r) => {
              const jumpBtn = r.traceLoc
                ? `<button type="button" class="hud-inspect-btn" data-jump-span="${r.traceLoc.flatIdx}" data-jump-expand="${esc(r.traceLoc.expandKey)}">↗ Trace</button>`
                : '';
              return `
                <div class="hud-recovery-box">
                  <div class="hud-recovery-top">
                    <span class="hud-recovery-err">! [${esc(r.tool)}] ${esc(r.error)}</span>
                    ${jumpBtn}
                  </div>
                </div>
              `;
            })
            .join('');

    const ws = findWorkspaceForAgent(agent, null);
    return `
      <div class="hud-phase-view">
        <div class="hud-phase-bar">
          <div class="hud-phase-bar-left">
            <span class="hud-phase-badge badge-godspeed">⚡ GODSPEED</span>
            <span class="hud-phase-chip">${esc(ledger.duration)}</span>
            ${renderWorkspaceBadgeHtml(ws)}
            <span class="hud-phase-meta">${ledger.files.length} file${ledger.files.length === 1 ? '' : 's'} · ${ledger.commands.length} cmd${ledger.commands.length === 1 ? '' : 's'} · ${errLabel}</span>
          </div>
        </div>

        <div>
          <div class="hud-section-label">FILES MODIFIED (${ledger.files.length})</div>
          ${filesHtml}
        </div>

        <div>
          <div class="hud-section-label">COMMANDS &amp; VERIFICATION (${ledger.commands.length})</div>
          ${cmdsHtml}
        </div>

        <div>
          <div class="hud-section-label">ERRORS &amp; RECOVERIES (${ledger.recoveries.length})</div>
          ${recHtml}
        </div>
      </div>
    `;
  }

  // Parse Wake-Up Report sections (What Changed, Verified Locally, Human Check, Assumptions).
  function parseWakeupSections(text) {
    const lines = String(text || '').replace(/\r\n/g, '\n').split('\n');
    const whatChanged = [];
    const verifiedLocally = [];
    const humanChecks = [];
    const assumptions = [];
    let section = '';

    for (let i = 0; i < lines.length; i += 1) {
      const trimmed = lines[i].trim();
      if (!trimmed) continue;

      const secM = trimmed.match(/^(?:#{1,4}\s+|\*\*)([^*#]+?)(?:\*\*)?:?$/);
      if (secM) {
        const h = secM[1].trim().toLowerCase();
        if (h.includes('what changed')) { section = 'changed'; continue; }
        if (h.includes('verified locally') || h === 'verification' || h === 'verified') { section = 'verified'; continue; }
        if (h.includes('human check') || h.includes('action needed') || h.includes('next steps')) { section = 'human'; continue; }
        if (h.includes('assumption')) { section = 'assumptions'; continue; }
        if (h.includes('wake-up report')) { section = ''; continue; }
      }

      const bm = trimmed.match(/^(?:[-*•]|\d+\.)\s+(.+)$/);
      if (!bm) continue;
      const item = bm[1].trim();
      if (section === 'changed') whatChanged.push(splitPathAndDesc(item));
      else if (section === 'verified') verifiedLocally.push(item);
      else if (section === 'human') humanChecks.push(item);
      else if (section === 'assumptions') assumptions.push(item);
    }

    const hasStructured =
      whatChanged.length > 0 ||
      verifiedLocally.length > 0 ||
      humanChecks.length > 0 ||
      assumptions.length > 0;

    return { hasStructured, whatChanged, verifiedLocally, humanChecks, assumptions };
  }

  function findWorkspaceForAgent(agent, task) {
    if (!agent) return null;
    const all = Array.isArray(state.latestPayload?.workspaces) ? state.latestPayload.workspaces : [];
    const candidate = agent.workspace || task?.workspace || null;
    if (candidate?.id) {
      const latest = all.find((w) => w.id === candidate.id);
      return latest || candidate;
    }
    const cid = String(agent.conversationId || task?.agent?.conversationId || '').trim();
    if (cid) {
      const match = all.find((w) => w.conversationId === cid);
      if (match) return match;
    }
    return null;
  }

  function renderWorkspaceBadgeHtml(ws) {
    if (!ws) return '';
    const status = String(ws.status || 'isolated');
    const title = `${ws.repo || ''} · ${ws.worktreePath || ws.branch || ws.id}`;
    if (status === 'shipped') {
      return `<span class="hud-ws-badge is-shipped" title="${esc(title)}">✓ SHIPPED</span>`;
    }
    if (status === 'discarded') {
      return `<span class="hud-ws-badge is-discarded" title="${esc(title)}">✕ DISCARDED</span>`;
    }
    if (status === 'conflict') {
      return `<span class="hud-ws-badge is-conflict" title="${esc(ws.lastError || title)}">⚠ CONFLICT</span>`;
    }
    return `<span class="hud-ws-badge is-isolated" title="${esc(title)}">⑂ ISOLATED</span>`;
  }

  function renderWorkspaceActionBarHtml(ws, defaultTitle) {
    if (!ws) return '';
    const status = String(ws.status || 'isolated');
    const base = ws.baseBranch || 'main';
    const diffText =
      ws.filesChanged || ws.insertions || ws.deletions
        ? `${ws.filesChanged || 0} file${ws.filesChanged === 1 ? '' : 's'} · +${ws.insertions || 0} / -${ws.deletions || 0}`
        : ws.hasChanges
          ? 'uncommitted changes'
          : 'no changes';

    if (status === 'shipped') {
      return `
        <div class="hud-ws-bar is-shipped">
          <div class="hud-ws-bar-info">
            <span class="hud-ws-badge is-shipped">✓ SHIPPED</span>
            <span class="hud-ws-bar-meta">Squash-merged into <strong>${esc(base)}</strong>${ws.shippedCommit ? ` · <code>${esc(ws.shippedCommit)}</code>` : ''}</span>
          </div>
        </div>
      `;
    }
    if (status === 'discarded') {
      return `
        <div class="hud-ws-bar is-discarded">
          <div class="hud-ws-bar-info">
            <span class="hud-ws-badge is-discarded">✕ DISCARDED</span>
            <span class="hud-ws-bar-meta">Isolated workspace removed; <strong>${esc(base)}</strong> untouched.</span>
          </div>
        </div>
      `;
    }

    const errHtml = ws.lastError ? `<div class="hud-ws-err">${esc(ws.lastError)}</div>` : '';
    return `
      <div class="hud-ws-bar ${status === 'conflict' ? 'is-conflict' : 'is-isolated'}">
        <div class="hud-ws-bar-top">
          <div class="hud-ws-bar-info">
            ${renderWorkspaceBadgeHtml(ws)}
            <span class="hud-ws-bar-meta">
              Ready to squash-merge into <strong>${esc(base)}</strong> · ${esc(diffText)}
            </span>
          </div>
          <div class="hud-ws-actions">
            <button type="button" class="hud-ws-btn hud-ws-btn-ship" data-ws-ship="${esc(ws.id)}" data-ws-msg="${esc(defaultTitle || '')}">
              ↑ Ship
            </button>
            <button type="button" class="hud-ws-btn hud-ws-btn-discard" data-ws-discard="${esc(ws.id)}">
              ✕ Discard
            </button>
          </div>
        </div>
        ${errHtml}
      </div>
    `;
  }

  const FIN_HANDOFF_PRESETS = [
    {
      id: 'continue',
      label: 'Continue Work',
      hint: 'Compact, action-oriented prompt to resume follow-up work in a fresh agent window',
    },
    {
      id: 'full',
      label: 'Full Handoff',
      hint: 'Complete session metadata, Pre-Flight Spec, and verbatim wake-up report',
    },
    {
      id: 'review',
      label: 'Review / QA',
      hint: 'Fresh code review & verification brief with diff target and focus areas',
    },
  ];

  function normalizeHandoffPreset(preset) {
    const p = String(preset || 'continue').toLowerCase();
    return FIN_HANDOFF_PRESETS.some((item) => item.id === p) ? p : 'continue';
  }

  function renderFinHandoffStripHtml(agent, opts = {}) {
    const copiedPreset = String(opts.copiedPreset || '');
    const previewPreset = normalizeHandoffPreset(opts.previewPreset || 'continue');
    const previewKey = `fin-handoff:${agent.id}`;
    const previewOpen = state.expandedDrawers.has(previewKey);
    const activeInfo = getFinHandoffInfo(agent, previewPreset);

    const buttonsHtml = FIN_HANDOFF_PRESETS.map((p) => {
      const info = p.id === previewPreset ? activeInfo : getFinHandoffInfo(agent, p.id);
      const isCopied = copiedPreset === p.id;
      const isPreviewed = previewOpen && previewPreset === p.id;
      return `
        <button
          type="button"
          class="hud-fin-handoff-btn ${isCopied ? 'is-copied' : ''} ${isPreviewed ? 'is-previewed' : ''}"
          data-copy-handoff="1"
          data-handoff-preset="${p.id}"
          title="${esc(p.hint)}"
          ${info.text ? '' : 'disabled'}
        >${isCopied ? '✓ Copied' : `⧉ ${esc(p.label)}`}</button>
      `;
    }).join('');

    const previewHtml = !previewOpen
      ? ''
      : `
        <div class="hud-fin-handoff-preview">
          <div class="hud-fin-handoff-preview-meta">
            <span>${esc(activeInfo.presetLabel)} · ${activeInfo.text.length.toLocaleString()} chars</span>
            <div class="hud-fin-handoff-preview-tabs">
              ${FIN_HANDOFF_PRESETS.map(
                (p) => `
                  <button
                    type="button"
                    class="hud-fin-handoff-tab ${p.id === previewPreset ? 'active' : ''}"
                    data-handoff-preview-preset="${p.id}"
                  >${esc(p.label)}</button>
                `
              ).join('')}
            </div>
          </div>
          <pre class="hud-pre hud-s1-pre">${esc(activeInfo.text || '(empty handoff)')}</pre>
        </div>
      `;

    return `
      <div class="hud-fin-handoff-strip">
        <div class="hud-fin-handoff-bar">
          <div class="hud-fin-handoff-left">
            <span class="hud-fin-handoff-label">HANDOFF</span>
            <div class="hud-fin-handoff-btns">
              ${buttonsHtml}
            </div>
          </div>
          <button
            type="button"
            class="hud-inspect-btn ${previewOpen ? 'is-open' : ''}"
            data-drawer="${esc(previewKey)}"
            title="Preview handoff prompt"
          >Preview ${previewOpen ? '▾' : '▸'}</button>
        </div>
        ${previewHtml}
      </div>
    `;
  }

  function renderFinHtml(agent, opts = {}) {
    const task = findCompletedTaskForAgent(agent);
    const ws = findWorkspaceForAgent(agent, task);
    const run = findGodspeedRunForAgent(agent);
    const tr = state.trace.agentId === agent.id ? state.trace.data : null;
    const turns = Array.isArray(tr?.turns) ? tr.turns : [];
    const lastTurn = turns.length > 0 ? turns[turns.length - 1] : null;
    const wakeupText = String(lastTurn?.assistantOutput || '').trim();
    const parsed = parseWakeupSections(wakeupText);

    const title = task?.title || `${agentDisplayName(agent)} completed`;
    const completedAt = task?.completedAt || run?.finishedAt || agent.completedAt || '';
    const summary = task?.summary || run?.summary || '';
    const resultUrl = agent.resultUrl || run?.resultUrl || '';
    const taskKey = task?.id || agent.conversationId || agent.id;

    // Prefer parsed Verified Locally; fall back to completedTasks.verification if empty.
    const taskChecks = Array.isArray(task?.verification)
      ? task.verification.filter((v) => String(v || '').trim())
      : [];
    const verifiedItems = parsed.verifiedLocally.length > 0 ? parsed.verifiedLocally : taskChecks;

    const git = task?.git || {};
    const branch = git.branch || '';
    const shortSha =
      git.shortSha ||
      (git.commit ? git.commit.slice(0, 7) : '') ||
      (run?.commitSha ? run.commitSha.slice(0, 7) : '');
    const hasDiffCounts = Boolean(git.filesChanged || git.insertions || git.deletions);
    const hasGit = Boolean(branch || shortSha || hasDiffCounts);
    const diffLabel = hasDiffCounts
      ? `${git.filesChanged || 0} file${git.filesChanged === 1 ? '' : 's'} · +${git.insertions || 0} / -${git.deletions || 0}`
      : '—';
    const linkLabel = resultUrl.includes('/pull/') ? '↗ View PR' : '↗ View Commit';

    const gitHtml = !hasGit
      ? ''
      : `
        <div class="hud-fin-git-grid">
          <div class="hud-fin-git-cell">
            <span class="hud-telem-label">BRANCH</span>
            <span class="hud-fin-git-val">${esc(branch || '—')}</span>
          </div>
          <div class="hud-fin-git-cell">
            <span class="hud-telem-label">COMMIT</span>
            <span class="hud-fin-git-val">${esc(shortSha || '—')}</span>
          </div>
          <div class="hud-fin-git-cell">
            <span class="hud-telem-label">DIFF</span>
            <span class="hud-fin-git-val">${esc(diffLabel)}</span>
          </div>
        </div>
      `;

    const changedCard =
      parsed.whatChanged.length > 0
        ? `
          <div class="hud-phase-card">
            <div class="hud-section-label">WHAT CHANGED</div>
            <ul class="hud-kv-list">
              ${parsed.whatChanged
                .map(
                  (item) => `
                    <li>
                      <span class="hud-kv-bullet">•</span>
                      <span>${item.path ? `<span class="hud-inline-code">${esc(item.path)}</span> <span class="hud-kv-desc">— ${formatInlineMd(item.desc)}</span>` : formatInlineMd(item.desc)}</span>
                    </li>
                  `
                )
                .join('')}
            </ul>
          </div>
        `
        : '';

    const verifiedCard =
      verifiedItems.length > 0
        ? `
          <div class="hud-phase-card">
            <div class="hud-section-label">VERIFIED LOCALLY</div>
            <ul class="hud-kv-list">
              ${verifiedItems
                .map(
                  (v) => `
                    <li>
                      <span class="hud-kv-bullet">✓</span>
                      <span>${formatInlineMd(v)}</span>
                    </li>
                  `
                )
                .join('')}
            </ul>
          </div>
        `
        : '';

    const twoColHtml =
      changedCard && verifiedCard
        ? `<div class="hud-phase-2col">${changedCard}${verifiedCard}</div>`
        : `${changedCard}${verifiedCard}`;

    const humanHtml =
      parsed.humanChecks.length > 0
        ? `
          <div class="hud-human-box">
            <div class="hud-human-head">⚑ HUMAN CHECK (ACTION NEEDED)</div>
            ${parsed.humanChecks
              .map((hc, i) => {
                const chkKey = `${taskKey}:hc:${i}`;
                const checked = state.checkedHuman.has(chkKey);
                return `
                  <label class="hud-human-item ${checked ? 'is-done' : ''}">
                    <input type="checkbox" data-human-check="${esc(chkKey)}" ${checked ? 'checked' : ''} />
                    <span>${formatInlineMd(hc)}</span>
                  </label>
                `;
              })
              .join('')}
          </div>
        `
        : '';

    const assumptionsHtml =
      parsed.assumptions.length > 0
        ? `
          <div class="hud-phase-card">
            <div class="hud-section-label">ASSUMPTIONS</div>
            <ul class="hud-kv-list">
              ${parsed.assumptions
                .map(
                  (a) => `
                    <li>
                      <span class="hud-kv-bullet">·</span>
                      <span class="hud-kv-desc">${formatInlineMd(a)}</span>
                    </li>
                  `
                )
                .join('')}
            </ul>
          </div>
        `
        : '';

    let fallbackHtml = '';
    if (!parsed.hasStructured) {
      if (wakeupText) {
        fallbackHtml = `
          <div class="hud-phase-card">
            <div class="hud-section-label">WAKE-UP REPORT</div>
            <div class="hud-md-body">${renderMarkdownHtml(wakeupText)}</div>
          </div>
        `;
      } else if (state.trace.loading && state.trace.agentId === agent.id) {
        fallbackHtml = `
          <div class="hud-phase-card">
            <div class="hud-section-label">WAKE-UP REPORT</div>
            <div class="hud-phase-meta">loading wake-up report…</div>
          </div>
        `;
      }
    }

    return `
      <div class="hud-phase-view">
        <div class="hud-phase-bar">
          <div class="hud-phase-bar-left">
            <span class="hud-phase-badge badge-fin">✓ FIN</span>
            ${completedAt ? `<span class="hud-phase-meta">Sealed ${esc(formatTimestamp(completedAt))}</span>` : ''}
          </div>
          ${
            resultUrl
              ? `<button type="button" class="hud-fin-link" data-open-url="${esc(resultUrl)}" title="${esc(resultUrl)}">${linkLabel}</button>`
              : ''
          }
        </div>

        <div>
          <h2 class="hud-fin-title">${esc(title)}</h2>
          ${summary ? `<p class="hud-fin-subtitle">${esc(summary)}</p>` : ''}
        </div>

        ${renderFinHandoffStripHtml(agent, opts)}
        ${renderWorkspaceActionBarHtml(ws, title)}
        ${gitHtml}
        ${twoColHtml}
        ${humanHtml}
        ${assumptionsHtml}
        ${fallbackHtml}
      </div>
    `;
  }

  // Build a paste-ready markdown handoff prompt + compact display metadata for a /fin session.
  // Supports presets: 'continue' (compact resume), 'full' (zero-loss transfer), 'review' (code review / QA).
  function getFinHandoffInfo(agent, preset = 'continue') {
    const normalizedPreset = normalizeHandoffPreset(preset);
    const presetMeta =
      FIN_HANDOFF_PRESETS.find((item) => item.id === normalizedPreset) || FIN_HANDOFF_PRESETS[0];

    if (!agent) {
      return {
        preset: normalizedPreset,
        presetLabel: presetMeta.label,
        text: '',
        repo: '',
        branch: '',
        shortSha: '',
        hasWakeup: false,
        wsStatus: '',
      };
    }

    const task = findCompletedTaskForAgent(agent);
    const ws = findWorkspaceForAgent(agent, task);
    const run = findGodspeedRunForAgent(agent);
    const tr = state.trace && state.trace.agentId === agent.id ? state.trace.data : null;
    const turns = Array.isArray(tr?.turns) ? tr.turns : [];
    const lastTurn = turns.length > 0 ? turns[turns.length - 1] : null;
    const wakeupText = String(lastTurn?.assistantOutput || '').trim();
    const parsed = parseWakeupSections(wakeupText);

    let praySpec = null;
    if (turns.length > 0) {
      const { prayTurns } = splitPhaseTurns(turns);
      for (let i = prayTurns.length - 1; i >= 0; i -= 1) {
        const candidate = parsePraySpec(prayTurns[i]?.assistantOutput || '');
        if (candidate.isStructured) {
          praySpec = candidate;
          break;
        }
      }
    }

    const repo = String(task?.repo || ws?.repo || run?.repo || agent.repo || '').trim();
    const wsStatus = ws ? String(ws.status || 'isolated').trim() : '';
    const wsWorktree = ws ? String(ws.worktreePath || '').trim() : '';
    const wsBase = ws ? String(ws.baseBranch || 'main').trim() : 'main';
    const wsBranch = ws ? String(ws.branch || '').trim() : '';
    const wsRepoRoot = ws ? String(ws.repoRoot || '').trim() : '';

    const isUnshippedWs = Boolean(ws && (wsStatus === 'isolated' || wsStatus === 'conflict') && wsWorktree);
    const cwd = String(
      (isUnshippedWs ? wsWorktree : '') ||
        (wsStatus === 'shipped' && wsRepoRoot ? wsRepoRoot : '') ||
        task?.cwd ||
        run?.cwd ||
        agent.cwdFull ||
        agent.pwd ||
        ''
    ).trim();

    let wsLine = '';
    if (ws) {
      if (wsStatus === 'isolated') {
        wsLine = `Isolated worktree (unshipped) at \`${wsWorktree}\`${wsBranch ? ` on branch \`${wsBranch}\`` : ''} (base \`${wsBase}\`)`;
      } else if (wsStatus === 'conflict') {
        wsLine = `Isolated worktree (merge conflict) at \`${wsWorktree}\`${wsBranch ? ` on branch \`${wsBranch}\`` : ''} vs \`${wsBase}\``;
      } else if (wsStatus === 'shipped') {
        wsLine = `Shipped — squash-merged into \`${wsBase}\`${ws.shippedCommit ? ` at \`${ws.shippedCommit}\`` : ''}`;
      } else if (wsStatus === 'discarded') {
        wsLine = `Discarded (\`${wsBase}\` untouched)`;
      }
    }

    const git = task?.git || {};
    const branch = String(git.branch || (wsStatus === 'shipped' ? wsBase : wsBranch) || '').trim();
    const shortSha = String(
      git.shortSha ||
        (git.commit ? git.commit.slice(0, 7) : '') ||
        (wsStatus === 'shipped' && ws?.shippedCommit ? ws.shippedCommit.slice(0, 7) : '') ||
        (run?.commitSha ? run.commitSha.slice(0, 7) : '')
    ).trim();
    const filesChanged = git.filesChanged || ws?.filesChanged || 0;
    const insertions = git.insertions || ws?.insertions || 0;
    const deletions = git.deletions || ws?.deletions || 0;
    const hasDiff = Boolean(filesChanged || insertions || deletions);
    const diffStat = hasDiff
      ? `${filesChanged} file${filesChanged === 1 ? '' : 's'}, +${insertions} / -${deletions}`
      : '';

    const resultUrl = String(agent.resultUrl || run?.resultUrl || '').trim();
    const convId = String(agent.conversationId || task?.agent?.conversationId || run?.conversationId || '').trim();
    const transcriptPath = String(tr?.transcriptPath || task?.agent?.transcriptPath || agent.filePath || '').trim();
    const planPath = String(task?.plan?.path || '').trim();
    const completedAt = String(task?.completedAt || run?.finishedAt || agent.completedAt || '').trim();
    const title = String(task?.title || '').trim();
    const summary = String(task?.summary || run?.summary || agent.summary || '').trim();
    const taskKey = task?.id || agent.conversationId || agent.id;

    const taskChecks = Array.isArray(task?.verification)
      ? task.verification.map((v) => String(v || '').trim()).filter(Boolean)
      : [];
    const verifiedItems = parsed.verifiedLocally.length > 0 ? parsed.verifiedLocally : taskChecks;

    const formatChangedItem = (item) =>
      item.path ? `- \`${item.path}\`${item.desc ? ` — ${item.desc}` : ''}` : `- ${item.desc}`;

    const openHumanChecks = [];
    const allHumanChecks = [];
    parsed.humanChecks.forEach((hc, i) => {
      const done = state.checkedHuman.has(`${taskKey}:hc:${i}`);
      allHumanChecks.push(`- [${done ? 'x' : ' '}] ${hc}`);
      if (!done) openHumanChecks.push(`- [ ] ${hc}`);
    });

    const sections = [];

    if (normalizedPreset === 'continue') {
      sections.push(
        'Continuing work after a finished `/godspeed` → `/fin` run. Do not re-litigate completed decisions below. Inspect the referenced files/branch, briefly confirm your understanding of the current state, and wait for my next instruction.'
      );

      const stateLines = [];
      if (title) stateLines.push(`- **Task:** ${title}`);
      if (praySpec?.goal) stateLines.push(`- **Goal:** ${praySpec.goal}`);
      else if (summary && summary !== title) stateLines.push(`- **Summary:** ${summary}`);
      if (repo) stateLines.push(`- **Repo:** \`${repo}\``);
      if (cwd) stateLines.push(`- **Working Path:** \`${cwd}\``);
      if (wsLine) stateLines.push(`- **Workspace:** ${wsLine}`);
      if (branch) stateLines.push(`- **Branch:** \`${branch}\``);
      if (shortSha) {
        stateLines.push(`- **Commit:** \`${shortSha}\`${diffStat ? ` (${diffStat})` : ''}`);
      } else if (diffStat) {
        stateLines.push(`- **Diff:** ${diffStat}`);
      }
      if (stateLines.length > 0) {
        sections.push(`## Current State\n${stateLines.join('\n')}`);
      }

      if (parsed.whatChanged.length > 0) {
        sections.push(`## Files Changed\n${parsed.whatChanged.map(formatChangedItem).join('\n')}`);
      } else if (summary && !stateLines.some((l) => l.includes(summary))) {
        sections.push(`## What Changed\n${summary}`);
      }

      if (openHumanChecks.length > 0) {
        sections.push(`## Open Human Checks\n${openHumanChecks.join('\n')}`);
      }

      if (parsed.assumptions.length > 0) {
        sections.push(
          `## Locked Assumptions\n${parsed.assumptions.map((a) => `- ${a}`).join('\n')}`
        );
      }

      const refLines = [];
      if (convId) refLines.push(`- **Prior Conversation:** \`${convId}\``);
      if (transcriptPath) refLines.push(`- **Transcript:** \`${transcriptPath}\``);
      if (refLines.length > 0) {
        sections.push(`## Reference\n${refLines.join('\n')}`);
      }
    } else if (normalizedPreset === 'review') {
      sections.push(
        'Please perform a fresh code review and QA verification pass on the completed `/godspeed` → `/fin` changes below. Check for bugs, edge cases, regressions, missing tests, and unverified assumptions.'
      );

      const targetLines = [];
      if (title) targetLines.push(`- **Task:** ${title}`);
      if (repo) targetLines.push(`- **Repo:** \`${repo}\``);
      if (cwd) targetLines.push(`- **Working Path:** \`${cwd}\``);
      if (wsLine) targetLines.push(`- **Workspace:** ${wsLine}`);
      if (branch) targetLines.push(`- **Branch:** \`${branch}\``);
      if (wsBase) targetLines.push(`- **Base Branch:** \`${wsBase}\``);
      if (shortSha) {
        targetLines.push(`- **Commit:** \`${shortSha}\`${diffStat ? ` (${diffStat})` : ''}`);
      } else if (diffStat) {
        targetLines.push(`- **Diff:** ${diffStat}`);
      }
      if (branch && wsBase && branch !== wsBase) {
        targetLines.push(`- **Inspect Diff:** \`git diff ${wsBase}...HEAD\``);
      } else if (shortSha) {
        targetLines.push(`- **Inspect Commit:** \`git show ${shortSha}\``);
      }
      if (resultUrl) targetLines.push(`- **Result URL:** ${resultUrl}`);
      if (targetLines.length > 0) {
        sections.push(`## Review Target\n${targetLines.join('\n')}`);
      }

      if (summary || praySpec?.goal) {
        const sumLines = [];
        if (praySpec?.goal) sumLines.push(`**Goal:** ${praySpec.goal}`);
        if (summary && summary !== praySpec?.goal) sumLines.push(summary);
        sections.push(`## Summary\n${sumLines.join('\n\n')}`);
      }

      if (parsed.whatChanged.length > 0) {
        sections.push(`## Files Changed\n${parsed.whatChanged.map(formatChangedItem).join('\n')}`);
      }

      if (verifiedItems.length > 0) {
        sections.push(
          `## Already Verified Locally\n${verifiedItems.map((v) => `- ${v}`).join('\n')}`
        );
      }

      const focusLines = [...allHumanChecks];
      parsed.assumptions.forEach((a) => focusLines.push(`- *Assumption to verify:* ${a}`));
      if (focusLines.length > 0) {
        sections.push(`## Focus Areas & Human Checks\n${focusLines.join('\n')}`);
      }
    } else {
      // 'full' preset — comprehensive zero-loss context transfer
      sections.push(
        'Full session handoff from a finished `/godspeed` → `/fin` run. Use the complete context below to answer my questions or continue the work with zero context loss (inspect recent git commits or the prior transcript if you need deeper details).'
      );

      const metaLines = [];
      if (repo) metaLines.push(`- **Repo:** \`${repo}\``);
      if (cwd) metaLines.push(`- **CWD:** \`${cwd}\``);
      if (wsLine) metaLines.push(`- **Workspace:** ${wsLine}`);
      if (branch) metaLines.push(`- **Branch:** \`${branch}\``);
      if (shortSha) {
        metaLines.push(`- **Commit:** \`${shortSha}\`${diffStat ? ` (${diffStat})` : ''}`);
      } else if (diffStat) {
        metaLines.push(`- **Diff:** ${diffStat}`);
      }
      if (resultUrl) metaLines.push(`- **Result URL:** ${resultUrl}`);
      if (convId) metaLines.push(`- **Prior Conversation:** \`${convId}\``);
      if (transcriptPath) metaLines.push(`- **Transcript:** \`${transcriptPath}\``);
      if (planPath) metaLines.push(`- **Plan:** \`${planPath}\``);
      if (completedAt) metaLines.push(`- **Completed At:** ${completedAt}`);
      if (metaLines.length > 0) {
        sections.push(`## Session Context\n${metaLines.join('\n')}`);
      }

      if (praySpec) {
        const specLines = [];
        if (praySpec.goal) specLines.push(`- **Goal:** ${praySpec.goal}`);
        if (praySpec.scope.length > 0) {
          specLines.push(`- **Folder Scope:** ${praySpec.scope.map((s) => `\`${s}\``).join(', ')}`);
        }
        if (praySpec.nonGoals) specLines.push(`- **Non-Goals:** ${praySpec.nonGoals}`);
        if (specLines.length > 0) {
          sections.push(`## Original Pre-Flight Spec\n${specLines.join('\n')}`);
        }
      }

      if (wakeupText) {
        sections.push(`## Wake-Up Report\n${wakeupText}`);
      } else {
        const fallbackLines = [];
        if (title) fallbackLines.push(`**Title:** ${title}`);
        if (summary) fallbackLines.push(summary);
        if (verifiedItems.length > 0) {
          fallbackLines.push(
            `**Verified Locally:**\n${verifiedItems.map((c) => `- ${c}`).join('\n')}`
          );
        }
        if (fallbackLines.length > 0) {
          sections.push(`## Completion Summary\n${fallbackLines.join('\n\n')}`);
        }
      }
    }

    return {
      preset: normalizedPreset,
      presetLabel: presetMeta.label,
      text: sections.join('\n\n').trim(),
      repo,
      branch,
      shortSha,
      hasWakeup: Boolean(wakeupText),
      wsStatus,
    };
  }

  function buildFinHandoffText(agent, preset = 'continue') {
    return getFinHandoffInfo(agent, preset).text;
  }

  async function openResultUrl(url) {
    if (!url) return;
    try {
      const resp = await fetch('/api/open-url', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ url }),
      });
      const res = await resp.json().catch(() => ({}));
      if (resp.ok && res.ok) {
        showToast('↗ Opened result in browser');
      } else {
        showToast(`↗ Open failed: ${res.error || 'invalid url'}`);
      }
    } catch (err) {
      showToast(`↗ Open failed: ${err.message || String(err)}`);
    }
  }

  HUD.classifyToolKind = classifyToolKind;
  HUD.buildTraceGroups = buildTraceGroups;
  HUD.splitPhaseTurns = splitPhaseTurns;
  HUD.parsePraySpec = parsePraySpec;
  HUD.parseWakeupSections = parseWakeupSections;
  HUD.buildGodspeedLedger = buildGodspeedLedger;
  HUD.renderMarkdownHtml = renderMarkdownHtml;
  HUD.renderPrayHtml = renderPrayHtml;
  HUD.renderGodspeedHtml = renderGodspeedHtml;
  HUD.FIN_HANDOFF_PRESETS = FIN_HANDOFF_PRESETS;
  HUD.renderFinHtml = renderFinHtml;
  HUD.getFinHandoffInfo = getFinHandoffInfo;
  HUD.buildFinHandoffText = buildFinHandoffText;
  HUD.openResultUrl = openResultUrl;
})();
