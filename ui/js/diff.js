(() => {
  const HUD = window.HUD;
  const { state, esc } = HUD;

  // Compute common prefix/suffix intra-line highlight spans for a paired del/add line.
  function computeInlineDiff(oldStr, newStr) {
    const a = String(oldStr ?? '');
    const b = String(newStr ?? '');
    if (a === b || a.length > 600 || b.length > 600) {
      return { oldHtml: esc(a), newHtml: esc(b) };
    }
    let prefix = 0;
    const minLen = Math.min(a.length, b.length);
    while (prefix < minLen && a.charCodeAt(prefix) === b.charCodeAt(prefix)) {
      prefix += 1;
    }
    let suffix = 0;
    while (
      suffix < minLen - prefix &&
      a.charCodeAt(a.length - 1 - suffix) === b.charCodeAt(b.length - 1 - suffix)
    ) {
      suffix += 1;
    }
    const aMid = a.slice(prefix, a.length - suffix);
    const bMid = b.slice(prefix, b.length - suffix);
    // Avoid noisy full-line highlight when lines are completely unrelated.
    if (prefix === 0 && suffix === 0 && a.length > 0 && b.length > 0) {
      return { oldHtml: esc(a), newHtml: esc(b) };
    }
    const oldHtml =
      esc(a.slice(0, prefix)) +
      (aMid ? `<mark class="hud-diff-mark-del">${esc(aMid)}</mark>` : '') +
      esc(a.slice(a.length - suffix));
    const newHtml =
      esc(b.slice(0, prefix)) +
      (bMid ? `<mark class="hud-diff-mark-add">${esc(bMid)}</mark>` : '') +
      esc(b.slice(b.length - suffix));
    return { oldHtml, newHtml };
  }

  // Pair contiguous del/add runs in a hunk so both Unified and Split can show intra-line highlights.
  function pairHunkLines(lines) {
    const rows = [];
    let i = 0;
    while (i < lines.length) {
      if (lines[i].type === 'ctx') {
        rows.push({ kind: 'ctx', oldLine: lines[i], newLine: lines[i], oldHtml: esc(lines[i].text), newHtml: esc(lines[i].text) });
        i += 1;
        continue;
      }
      const dels = [];
      const adds = [];
      while (i < lines.length && lines[i].type === 'del') {
        dels.push(lines[i]);
        i += 1;
      }
      while (i < lines.length && lines[i].type === 'add') {
        adds.push(lines[i]);
        i += 1;
      }
      const pairCount = Math.max(dels.length, adds.length);
      for (let k = 0; k < pairCount; k += 1) {
        const d = dels[k] || null;
        const a = adds[k] || null;
        if (d && a) {
          const hl = computeInlineDiff(d.text, a.text);
          rows.push({ kind: 'pair', oldLine: d, newLine: a, oldHtml: hl.oldHtml, newHtml: hl.newHtml });
        } else if (d) {
          rows.push({ kind: 'del', oldLine: d, newLine: null, oldHtml: esc(d.text), newHtml: '' });
        } else if (a) {
          rows.push({ kind: 'add', oldLine: null, newLine: a, oldHtml: '', newHtml: esc(a.text) });
        }
      }
    }
    return rows;
  }

  function renderDiffStatBar(add, del) {
    const total = add + del;
    if (total <= 0) return '';
    const blocks = 5;
    let green = Math.round((add / total) * blocks);
    let red = Math.round((del / total) * blocks);
    if (add > 0 && green === 0) green = 1;
    if (del > 0 && red === 0) red = 1;
    while (green + red > blocks) {
      if (green >= red && green > 1) green -= 1;
      else if (red > 1) red -= 1;
      else break;
    }
    const neutral = Math.max(0, blocks - green - red);
    return (
      '<span class="hud-diff-statbar" aria-hidden="true">' +
      '<i class="is-add"></i>'.repeat(green) +
      '<i class="is-del"></i>'.repeat(red) +
      '<i class="is-neu"></i>'.repeat(neutral) +
      '</span>'
    );
  }

  function renderUnifiedHunks(hunks) {
    const rowsHtml = [];
    hunks.forEach((h) => {
      rowsHtml.push(
        `<tr class="hud-diff-hunk-row"><td class="hud-diff-num" colspan="2">…</td><td class="hud-diff-hunk-hdr">${esc(h.header)}</td></tr>`
      );
      const paired = pairHunkLines(h.lines || []);
      paired.forEach((r) => {
        if (r.kind === 'ctx') {
          rowsHtml.push(
            `<tr class="hud-diff-line is-ctx"><td class="hud-diff-num">${r.oldLine.oldNum || ''}</td><td class="hud-diff-num">${r.newLine.newNum || ''}</td><td class="hud-diff-code"><span class="hud-diff-sign"> </span>${r.oldHtml}</td></tr>`
          );
          return;
        }
        if (r.oldLine) {
          rowsHtml.push(
            `<tr class="hud-diff-line is-del"><td class="hud-diff-num">${r.oldLine.oldNum || ''}</td><td class="hud-diff-num"></td><td class="hud-diff-code"><span class="hud-diff-sign">-</span>${r.oldHtml}</td></tr>`
          );
        }
        if (r.newLine) {
          rowsHtml.push(
            `<tr class="hud-diff-line is-add"><td class="hud-diff-num"></td><td class="hud-diff-num">${r.newLine.newNum || ''}</td><td class="hud-diff-code"><span class="hud-diff-sign">+</span>${r.newHtml}</td></tr>`
          );
        }
      });
    });
    return `<table class="hud-diff-table is-unified"><tbody>${rowsHtml.join('')}</tbody></table>`;
  }

  function renderSplitHunks(hunks) {
    const rowsHtml = [];
    hunks.forEach((h) => {
      rowsHtml.push(
        `<tr class="hud-diff-hunk-row"><td class="hud-diff-num">…</td><td class="hud-diff-hunk-hdr" colspan="3">${esc(h.header)}</td></tr>`
      );
      const paired = pairHunkLines(h.lines || []);
      paired.forEach((r) => {
        if (r.kind === 'ctx') {
          rowsHtml.push(
            `<tr class="hud-diff-line is-ctx">` +
              `<td class="hud-diff-num">${r.oldLine.oldNum || ''}</td>` +
              `<td class="hud-diff-code hud-diff-split-left"><span class="hud-diff-sign"> </span>${r.oldHtml}</td>` +
              `<td class="hud-diff-num">${r.newLine.newNum || ''}</td>` +
              `<td class="hud-diff-code hud-diff-split-right"><span class="hud-diff-sign"> </span>${r.newHtml}</td>` +
              `</tr>`
          );
          return;
        }
        const leftCls = r.oldLine ? 'is-del' : 'is-empty';
        const rightCls = r.newLine ? 'is-add' : 'is-empty';
        rowsHtml.push(
          `<tr class="hud-diff-line">` +
            `<td class="hud-diff-num ${leftCls}">${r.oldLine ? r.oldLine.oldNum || '' : ''}</td>` +
            `<td class="hud-diff-code hud-diff-split-left ${leftCls}">${r.oldLine ? `<span class="hud-diff-sign">-</span>${r.oldHtml}` : ''}</td>` +
            `<td class="hud-diff-num ${rightCls}">${r.newLine ? r.newLine.newNum || '' : ''}</td>` +
            `<td class="hud-diff-code hud-diff-split-right ${rightCls}">${r.newLine ? `<span class="hud-diff-sign">+</span>${r.newHtml}` : ''}</td>` +
            `</tr>`
        );
      });
    });
    return `<table class="hud-diff-table is-split"><tbody>${rowsHtml.join('')}</tbody></table>`;
  }

  function diffScopeKey(d) {
    if (!d) return '';
    return `${d.workspaceId || d.repo || 'repo'}::${d.headRef || ''}`;
  }

  function isFileViewed(scopeKey, filePath) {
    return state.diff.viewedFiles.has(`${scopeKey}::${filePath}`);
  }

  function splitDirAndBase(p) {
    const idx = p.lastIndexOf('/');
    if (idx < 0) return { dir: '', base: p };
    return { dir: p.slice(0, idx + 1), base: p.slice(idx + 1) };
  }

  function statusBadgeClass(st) {
    if (st === 'A') return 'st-add';
    if (st === 'D') return 'st-del';
    if (st === 'R') return 'st-ren';
    return 'st-mod';
  }

  function renderDiffHtml(agent) {
    const df = state.diff;
    const expanded = Boolean(df.expanded);

    if (df.loading && !df.data) {
      return `
        <div class="hud-diff-root ${expanded ? 'is-expanded' : ''}">
          <div class="hud-empty">loading git diff…</div>
        </div>
      `;
    }
    if (df.error && !df.data) {
      return `
        <div class="hud-diff-root ${expanded ? 'is-expanded' : ''}">
          <div class="hud-phase-card">
            <div class="hud-ws-err">${esc(df.error)}</div>
            <div style="margin-top:8px">
              <button type="button" class="hud-inspect-btn" data-diff-refresh>↻ Retry</button>
            </div>
          </div>
        </div>
      `;
    }

    const d = df.data;
    const files = Array.isArray(d?.files) ? d.files : [];
    const scopeKey = diffScopeKey(d);
    const filterQ = String(df.filter || '').trim().toLowerCase();
    const visibleFiles = filterQ
      ? files.filter(
          (f) =>
            String(f.path || '').toLowerCase().includes(filterQ) ||
            String(f.oldPath || '').toLowerCase().includes(filterQ)
        )
      : files;

    const viewedCount = files.reduce((acc, f) => acc + (isFileViewed(scopeKey, f.path) ? 1 : 0), 0);
    const refLabel =
      d && d.baseRef && d.headRef
        ? `${d.baseRef} ← ${d.headRef}`
        : d?.headRef || d?.repo || 'git diff';
    const sourceBadge =
      d?.source === 'workspace'
        ? '⑂ WORKSPACE'
        : d?.source === 'commit'
          ? '● COMMIT'
          : d?.source === 'working_tree'
            ? '✎ WORKING TREE'
            : 'NO REPO';

    const showTree = df.showTree !== false && (expanded || df.showTree === true) && files.length > 0;
    const wsActive =
      d?.workspaceId && (d.workspaceStatus === 'isolated' || d.workspaceStatus === 'conflict');
    const defaultCommitMsg = df.commitMsg || (agent?.repo ? `ship(${agent.repo}): ${d?.headRef?.replace(/^illuminate\//, '') || 'task'}` : '');

    const toolbarHtml = `
      <div class="hud-diff-toolbar">
        <div class="hud-diff-toolbar-left">
          <button
            type="button"
            class="hud-diff-btn ${expanded ? 'is-active' : ''}"
            data-diff-expand
            title="${expanded ? 'Collapse diff (Esc)' : 'Expand diff to full window'}"
          >${expanded ? '⤡ Collapse' : '⤢ Expand'}</button>
          <span class="hud-diff-source">${esc(sourceBadge)}</span>
          <span class="hud-diff-ref" title="${esc(refLabel)}">${esc(refLabel)}</span>
          <span class="hud-diff-totals">
            <strong>${files.length}</strong> file${files.length === 1 ? '' : 's'}
            <span class="hud-diff-add">+${d?.totalAdd || 0}</span>
            <span class="hud-diff-del">-${d?.totalDel || 0}</span>
          </span>
          ${
            files.length > 0
              ? `<span class="hud-diff-viewed-pill">${viewedCount}/${files.length} viewed</span>`
              : ''
          }
        </div>
        <div class="hud-diff-toolbar-right">
          <div class="hud-diff-seg" role="group" aria-label="Diff view mode">
            <button type="button" class="hud-diff-seg-btn ${df.viewMode !== 'split' ? 'is-active' : ''}" data-diff-mode="unified">Unified</button>
            <button type="button" class="hud-diff-seg-btn ${df.viewMode === 'split' ? 'is-active' : ''}" data-diff-mode="split">Split</button>
          </div>
          ${
            files.length > 0
              ? `<button type="button" class="hud-diff-btn ${showTree ? 'is-active' : ''}" data-diff-tree title="Toggle file tree">☰ Files</button>`
              : ''
          }
          ${
            files.length > 0
              ? `<button type="button" class="hud-diff-btn" data-diff-collapse-all title="Collapse or expand all files">${df.allCollapsed ? '⊞ Expand all' : '⊟ Collapse all'}</button>`
              : ''
          }
          <button type="button" class="hud-diff-btn" data-diff-refresh title="Refresh git diff">↻</button>
        </div>
      </div>
    `;

    const wsShipBarHtml = !wsActive
      ? ''
      : `
        <div class="hud-diff-shipbar ${d.workspaceStatus === 'conflict' ? 'is-conflict' : ''}">
          <span class="hud-ws-badge ${d.workspaceStatus === 'conflict' ? 'is-conflict' : 'is-isolated'}">
            ${d.workspaceStatus === 'conflict' ? '⚠ CONFLICT' : '⑂ ISOLATED'}
          </span>
          <input
            type="text"
            class="hud-diff-msg-input"
            data-diff-commit-msg
            value="${esc(defaultCommitMsg)}"
            placeholder="Squash commit message…"
            aria-label="Squash commit message"
          />
          <button
            type="button"
            class="hud-ws-btn hud-ws-btn-ship"
            data-ws-ship="${esc(d.workspaceId)}"
            data-ws-msg-input="true"
            ${files.length === 0 ? 'disabled' : ''}
          >↑ Ship to ${esc(d.baseRef || 'main')}</button>
          <button
            type="button"
            class="hud-ws-btn hud-ws-btn-discard"
            data-ws-discard="${esc(d.workspaceId)}"
          >✕ Discard</button>
        </div>
      `;

    if (files.length === 0) {
      const emptyMsg =
        d?.workspaceStatus === 'discarded'
          ? 'isolated workspace was discarded — base branch untouched'
          : d?.source === 'none'
            ? 'not a git repository'
            : `no changes against ${d?.baseRef || 'HEAD'}`;
      return `
        <div class="hud-diff-root ${expanded ? 'is-expanded' : ''}">
          ${toolbarHtml}
          ${wsShipBarHtml}
          <div class="hud-empty">${esc(emptyMsg)}</div>
        </div>
      `;
    }

    const treeHtml = !showTree
      ? ''
      : `
        <aside class="hud-diff-tree" aria-label="Changed files">
          <div class="hud-diff-tree-head">
            <input
              type="text"
              class="hud-diff-filter"
              data-diff-filter
              value="${esc(df.filter || '')}"
              placeholder="Filter files…"
              aria-label="Filter changed files"
            />
          </div>
          <div class="hud-diff-tree-list">
            ${visibleFiles
              .map((f) => {
                const viewed = isFileViewed(scopeKey, f.path);
                const { dir, base } = splitDirAndBase(f.path);
                const active = df.focusedFile === f.path;
                return `
                  <button
                    type="button"
                    class="hud-diff-tree-item ${viewed ? 'is-viewed' : ''} ${active ? 'is-active' : ''}"
                    data-diff-jump="${esc(f.path)}"
                    title="${esc(f.path)}"
                  >
                    <span class="hud-status-tag ${statusBadgeClass(f.status)}">${esc(f.status)}</span>
                    <span class="hud-diff-tree-name">
                      <span class="hud-diff-tree-base">${esc(base)}</span>
                      ${dir ? `<span class="hud-diff-tree-dir">${esc(dir)}</span>` : ''}
                    </span>
                    <span class="hud-diff-tree-counts">
                      ${viewed ? '<span class="hud-diff-tree-check">✓</span>' : ''}
                      ${f.insertions ? `<span class="hud-diff-add">+${f.insertions}</span>` : ''}
                      ${f.deletions ? `<span class="hud-diff-del">-${f.deletions}</span>` : ''}
                    </span>
                  </button>
                `;
              })
              .join('')}
          </div>
        </aside>
      `;

    const filesHtml = visibleFiles
      .map((f, idx) => {
        const viewed = isFileViewed(scopeKey, f.path);
        const collapsed = df.collapsedFiles.has(f.path);
        const pathLabel =
          f.oldPath && f.oldPath !== f.path ? `${f.oldPath} → ${f.path}` : f.path;
        let bodyHtml = '';
        if (!collapsed) {
          if (f.binary) {
            bodyHtml = '<div class="hud-diff-notice">Binary file not shown.</div>';
          } else if (!Array.isArray(f.hunks) || f.hunks.length === 0) {
            bodyHtml = '<div class="hud-diff-notice">No textual changes in this file.</div>';
          } else {
            bodyHtml =
              df.viewMode === 'split'
                ? renderSplitHunks(f.hunks)
                : renderUnifiedHunks(f.hunks);
          }
          if (f.truncated) {
            bodyHtml +=
              '<div class="hud-diff-notice is-warn">Diff truncated for performance (large file).</div>';
          }
        }

        return `
          <section
            class="hud-diff-file ${collapsed ? 'is-collapsed' : ''} ${viewed ? 'is-viewed' : ''}"
            data-diff-file-card="${esc(f.path)}"
            id="diff-file-${idx}"
          >
            <header class="hud-diff-file-head">
              <div class="hud-diff-file-left">
                <button
                  type="button"
                  class="hud-diff-chev"
                  data-diff-toggle-file="${esc(f.path)}"
                  title="${collapsed ? 'Expand file' : 'Collapse file'}"
                >${collapsed ? '▸' : '▾'}</button>
                <span class="hud-status-tag ${statusBadgeClass(f.status)}">${esc(f.status)}</span>
                <span class="hud-diff-filepath" title="${esc(pathLabel)}">${esc(pathLabel)}</span>
                ${f.untracked ? '<span class="hud-diff-pill">new</span>' : ''}
                <button
                  type="button"
                  class="hud-diff-copy-path"
                  data-diff-copy-path="${esc(f.path)}"
                  title="Copy file path"
                >⧉</button>
              </div>
              <div class="hud-diff-file-right">
                <span class="hud-diff-file-counts">
                  ${f.insertions ? `<span class="hud-diff-add">+${f.insertions}</span>` : ''}
                  ${f.deletions ? `<span class="hud-diff-del">-${f.deletions}</span>` : ''}
                </span>
                ${renderDiffStatBar(f.insertions || 0, f.deletions || 0)}
                <label class="hud-diff-viewed-lbl">
                  <input
                    type="checkbox"
                    data-diff-viewed="${esc(f.path)}"
                    data-diff-scope="${esc(scopeKey)}"
                    ${viewed ? 'checked' : ''}
                  />
                  <span>Viewed</span>
                </label>
              </div>
            </header>
            ${collapsed ? '' : `<div class="hud-diff-file-body">${bodyHtml}</div>`}
          </section>
        `;
      })
      .join('');

    return `
      <div class="hud-diff-root ${expanded ? 'is-expanded' : ''}">
        ${toolbarHtml}
        ${wsShipBarHtml}
        <div class="hud-diff-body ${showTree ? 'has-tree' : ''}">
          ${treeHtml}
          <div class="hud-diff-stream">
            ${
              d?.truncated
                ? '<div class="hud-diff-notice is-warn">Global diff size limit reached — some lines were truncated.</div>'
                : ''
            }
            ${
              visibleFiles.length === 0
                ? `<div class="hud-empty">no files matching "${esc(df.filter)}"</div>`
                : filesHtml
            }
          </div>
        </div>
      </div>
    `;
  }

  HUD.renderDiffHtml = renderDiffHtml;
})();
