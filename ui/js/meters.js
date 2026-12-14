(() => {
  const HUD = window.HUD;

  function lerp(a, b, t) {
    return Math.round(a + (b - a) * t);
  }

  function mixRgb(c1, c2, t) {
    return `rgb(${lerp(c1[0], c2[0], t)}, ${lerp(c1[1], c2[1], t)}, ${lerp(c1[2], c2[2], t)})`;
  }

  // Pure monochrome purple ramp for PRAY tiles (0% -> 75% readiness).
  function prayStyle(pct, theme) {
    const t = Math.max(0, Math.min(1, (Number(pct) || 0) / 75));
    if (theme === 'dark') {
      const bgStart = mixRgb([28, 25, 36], [36, 26, 58], t);
      const bgEnd = mixRgb([32, 28, 42], [50, 34, 84], t);
      const border = mixRgb([76, 65, 102], [139, 92, 246], t);
      const ink = mixRgb([196, 188, 218], [237, 233, 254], t);
      const badge = mixRgb([139, 126, 174], [167, 139, 250], t);
      return `background:linear-gradient(135deg, ${bgStart} 0%, ${bgEnd} 100%);border-color:${border};color:${ink};--pray-badge:${badge};`;
    }
    const bgMid = mixRgb([250, 248, 255], [237, 233, 254], t);
    const bgEnd = mixRgb([245, 243, 255], [221, 214, 254], t);
    const border = mixRgb([196, 181, 253], [124, 58, 237], t);
    const ink = mixRgb([76, 29, 149], [46, 16, 101], t);
    const badge = mixRgb([139, 92, 246], [109, 40, 217], t);
    return `background:linear-gradient(135deg, #ffffff 0%, ${bgMid} 65%, ${bgEnd} 100%);border-color:${border};color:${ink};--pray-badge:${badge};`;
  }

  function stateLabel(phase) {
    if (phase === 'godspeed') return '⚡ GODSPEED';
    if (phase === 'fin') return '✓ FIN';
    if (phase === 'pray') return '◌ PRAY';
    return '';
  }

  function isPendingS1(agent) {
    const hasPct = agent && agent.pPercent !== null && agent.pPercent !== undefined;
    if (hasPct) return false;
    return agent?.s1Status === 'scoring' || agent?.s1Status === 'updating';
  }

  function sidebarPctLabel(agent, phase) {
    const hasPct = agent.pPercent !== null && agent.pPercent !== undefined;
    const rawPct = hasPct ? Math.max(0, Math.min(100, Number(agent.pPercent) || 0)) : 0;
    if (phase === 'fin') return '100%';
    if (hasPct) return `${rawPct}%`;
    if (agent.s1Status === 'scoring' || agent.s1Status === 'updating') return 'pending';
    if (agent.s1Status === 'offline') return 'offline';
    return '—';
  }

  function renderSidebarVU(agent, phase) {
    if (phase === 'idle') return '';
    const hasPct = agent.pPercent !== null && agent.pPercent !== undefined;
    const rawPct = hasPct ? Math.max(0, Math.min(100, Number(agent.pPercent) || 0)) : 0;
    const fillPct = phase === 'godspeed' || phase === 'fin' ? 100 : hasPct ? rawPct : 0;
    const pendingCls = phase === 'pray' && isPendingS1(agent) ? ' is-pending' : '';

    return `
      <div class="hud-vu" aria-hidden="true">
        <div class="hud-vu-track${pendingCls}">
          <div class="hud-vu-fill" style="height:${fillPct}%"></div>
        </div>
      </div>
    `;
  }

  function renderSidebarPctBadge(agent, phase) {
    if (phase === 'idle') return '';
    const hasPct = agent.pPercent !== null && agent.pPercent !== undefined;
    let extraCls = '';
    if (phase === 'pray') {
      if (!hasPct && (agent.s1Status === 'scoring' || agent.s1Status === 'updating')) {
        extraCls = ' is-pending';
      } else if (hasPct && agent.s1Status === 'updating') {
        extraCls = ' is-updating';
      } else if (!hasPct && agent.s1Status === 'offline') {
        extraCls = ' is-offline';
      }
    }
    return `<span class="hud-vu-pct${extraCls}">${HUD.esc(sidebarPctLabel(agent, phase))}</span>`;
  }

  function normalizeTurnHistory(agent) {
    const raw = Array.isArray(agent?.history) ? agent.history : [];
    const byTurn = new Map();
    for (const pt of raw) {
      if (!pt || typeof pt.turn !== 'number' || typeof pt.p !== 'number') continue;
      const turn = Math.max(1, Math.round(pt.turn));
      const p = Math.max(0, Math.min(100, Math.round(pt.p)));
      byTurn.set(turn, { turn, p });
    }
    if (byTurn.size === 0 && agent?.pPercent !== null && agent?.pPercent !== undefined) {
      const turn = Math.max(1, Number(agent.metrics?.steps) || 1);
      const p = Math.max(0, Math.min(100, Math.round(Number(agent.pPercent) || 0)));
      byTurn.set(turn, { turn, p });
    }
    return Array.from(byTurn.values()).sort((a, b) => a.turn - b.turn);
  }

  function renderTurnHistoryChart(agent) {
    const pts = normalizeTurnHistory(agent);
    const latest = pts.length > 0 ? `${pts[pts.length - 1].p}%` : '—';
    const turnRange =
      pts.length > 1
        ? `T${pts[0].turn}–T${pts[pts.length - 1].turn}`
        : pts.length === 1
          ? `T${pts[0].turn}`
          : 'no turns';

    if (pts.length === 0) {
      return `
        <div class="hud-telem-chart">
          <div class="hud-telem-chart-head">
            <span class="hud-telem-label">P(GODSPEED) BY TURN</span>
            <span class="hud-telem-chart-meta">no turn scores recorded yet</span>
          </div>
          <div class="hud-telem-chart-empty">scores will plot here as turns are evaluated</div>
        </div>
      `;
    }

    const W = 600;
    const H = 176;
    const padL = 42;
    const padR = 16;
    const padT = 14;
    const padB = 28;
    const plotW = W - padL - padR;
    const plotH = H - padT - padB;

    const minTurn = pts[0].turn;
    const maxTurn = pts[pts.length - 1].turn;
    const spanTurn = Math.max(1, maxTurn - minTurn);

    const xOf = (turn, idx) => {
      if (pts.length === 1) return padL + plotW * 0.5;
      if (maxTurn === minTurn) return padL + (idx / (pts.length - 1)) * plotW;
      return padL + ((turn - minTurn) / spanTurn) * plotW;
    };
    const yOf = (p) => padT + ((100 - p) / 100) * plotH;

    const coords = pts.map((pt, idx) => ({
      turn: pt.turn,
      p: pt.p,
      x: xOf(pt.turn, idx),
      y: yOf(pt.p),
    }));

    const yTicks = [0, 25, 50, 75, 100];
    const gridHtml = yTicks
      .map((val) => {
        const y = yOf(val).toFixed(1);
        const isThresh = val === 75;
        return `
          <line class="hud-chart-grid ${isThresh ? 'is-threshold' : ''}" x1="${padL}" y1="${y}" x2="${W - padR}" y2="${y}" />
          <text class="hud-chart-axis-y ${isThresh ? 'is-threshold' : ''}" x="${padL - 8}" y="${(Number(y) + 3).toFixed(1)}" text-anchor="end">${val}%</text>
        `;
      })
      .join('');

    const maxLabels = 10;
    const step = Math.max(1, Math.ceil(coords.length / maxLabels));
    const xLabelsHtml = coords
      .map((c, idx) => {
        const isLast = idx === coords.length - 1;
        if (idx % step !== 0 && !isLast) return '';
        if (!isLast && coords.length - 1 - idx < step * 0.5) return '';
        return `
          <line class="hud-chart-tick" x1="${c.x.toFixed(1)}" y1="${padT + plotH}" x2="${c.x.toFixed(1)}" y2="${padT + plotH + 4}" />
          <text class="hud-chart-axis-x" x="${c.x.toFixed(1)}" y="${H - 8}" text-anchor="middle">T${c.turn}</text>
        `;
      })
      .join('');

    let seriesHtml = '';
    if (coords.length >= 2) {
      const linePts = coords.map((c) => `${c.x.toFixed(1)},${c.y.toFixed(1)}`).join(' ');
      const baseY = (padT + plotH).toFixed(1);
      const areaPts = `${coords[0].x.toFixed(1)},${baseY} ${linePts} ${coords[coords.length - 1].x.toFixed(1)},${baseY}`;
      seriesHtml = `
        <polygon class="hud-chart-area" points="${areaPts}" />
        <polyline class="hud-chart-line" points="${linePts}" />
      `;
    } else {
      const c = coords[0];
      seriesHtml = `<line class="hud-chart-single-ref" x1="${padL}" y1="${c.y.toFixed(1)}" x2="${c.x.toFixed(1)}" y2="${c.y.toFixed(1)}" />`;
    }

    const dotsHtml = coords
      .map(
        (c) => `
          <g class="hud-chart-pt">
            <circle class="hud-chart-hit" cx="${c.x.toFixed(1)}" cy="${c.y.toFixed(1)}" r="10">
              <title>Turn ${c.turn}: ${c.p}%</title>
            </circle>
            <circle class="hud-chart-dot" cx="${c.x.toFixed(1)}" cy="${c.y.toFixed(1)}" r="3.5">
              <title>Turn ${c.turn}: ${c.p}%</title>
            </circle>
          </g>
        `
      )
      .join('');

    return `
      <div class="hud-telem-chart">
        <div class="hud-telem-chart-head">
          <span class="hud-telem-label">P(GODSPEED) BY TURN</span>
          <span class="hud-telem-chart-meta">${HUD.esc(turnRange)} · LATEST <strong>${HUD.esc(latest)}</strong></span>
        </div>
        <div class="hud-telem-chart-body">
          <svg class="hud-chart-svg" viewBox="0 0 ${W} ${H}" preserveAspectRatio="xMidYMid meet" role="img" aria-label="Readiness percentage by turn">
            ${gridHtml}
            <line class="hud-chart-axis-line" x1="${padL}" y1="${padT}" x2="${padL}" y2="${padT + plotH}" />
            <line class="hud-chart-axis-line" x1="${padL}" y1="${padT + plotH}" x2="${W - padR}" y2="${padT + plotH}" />
            ${seriesHtml}
            ${dotsHtml}
            ${xLabelsHtml}
          </svg>
        </div>
      </div>
    `;
  }

  Object.assign(HUD, {
    prayStyle,
    stateLabel,
    renderSidebarVU,
    renderSidebarPctBadge,
    renderTurnHistoryChart,
  });
})();
