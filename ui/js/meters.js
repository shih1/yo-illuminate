(() => {
  const HUD = window.HUD;
  const { esc, formatTokens } = HUD;

  // Smooth continuous spectrum: 0% (red) -> 50% (amber) -> 100% (green).
  function spectrumColor(pct, alpha = 1) {
    const p = Math.max(0, Math.min(100, Number(pct) || 0));
    const hue = p <= 50 ? (p / 50) * 42 : 42 + ((p - 50) / 50) * 90;
    const sat = 82;
    const light = p >= 70 ? 40 : 46;
    return alpha < 1
      ? `hsla(${hue.toFixed(0)}, ${sat}%, ${light}%, ${alpha})`
      : `hsl(${hue.toFixed(0)}, ${sat}%, ${light}%)`;
  }

  function renderConfidenceContextMonitor(agent) {
    const hasScore = agent.pPercent !== null && agent.pPercent !== undefined;
    const pts = Array.isArray(agent.history) ? agent.history : [];

    const strokeColor = hasScore ? spectrumColor(agent.pPercent) : 'rgba(24,24,27,0.35)';
    const fillColor = hasScore ? spectrumColor(agent.pPercent, 0.16) : 'rgba(24,24,27,0.05)';

    const latestTok =
      (pts.length > 0 && pts[pts.length - 1].contextTokens) || agent.contextTokens || 0;
    const tokLabel = latestTok > 0 ? `${formatTokens(latestTok)} tok` : '';

    const W = 280;
    const H = 44;
    const padL = 22;
    const padR = 6;
    const padT = 5;
    const padB = 12;
    const plotW = W - padL - padR;
    const plotH = H - padT - padB;
    const baseY = padT + plotH;
    const midY = (padT + plotH / 2).toFixed(1);

    let svgInner;
    if (!hasScore || pts.length === 0) {
      const msg =
        agent.s1Status === 'scoring'
          ? 'probing…'
          : agent.s1Status === 'offline'
            ? 's1 offline'
            : 'no context';
      svgInner = `<text x="${W / 2}" y="${H / 2 + 3}" text-anchor="middle" fill="rgba(24,24,27,0.45)" font-size="8.5" font-family="SF Mono, monospace">${esc(msg)}</text>`;
    } else {
      const tokVals = pts.map((p) => p.contextTokens || 0);
      const minTok = Math.min(...tokVals);
      const maxTok = Math.max(...tokVals);
      const useTokAxis = pts.length > 1 && maxTok > minTok;

      const coords = pts.map((pt, i) => {
        let ratio;
        if (pts.length === 1) {
          ratio = 0.5;
        } else if (useTokAxis) {
          ratio = (pt.contextTokens - minTok) / (maxTok - minTok);
        } else {
          ratio = i / (pts.length - 1);
        }
        const x = padL + ratio * plotW;
        const y = padT + (1 - Math.max(0, Math.min(100, pt.p)) / 100) * plotH;
        return [Number(x.toFixed(1)), Number(y.toFixed(1))];
      });

      const linePoints = coords.map(([x, y]) => `${x},${y}`).join(' ');
      const firstX = coords[0][0];
      const lastX = coords[coords.length - 1][0];
      const lastY = coords[coords.length - 1][1];
      const areaPoints = `${firstX},${baseY} ${linePoints} ${lastX},${baseY}`;

      const xStartLabel = useTokAxis ? formatTokens(minTok) : `T${pts[0].turn}`;
      const xEndLabel = useTokAxis ? `${formatTokens(maxTok)} tok` : `T${pts[pts.length - 1].turn}`;

      svgInner = `
        <line x1="${padL}" y1="${midY}" x2="${W - padR}" y2="${midY}" stroke="rgba(24,24,27,0.12)" stroke-dasharray="2,2" />
        <line x1="${padL}" y1="${baseY}" x2="${W - padR}" y2="${baseY}" stroke="rgba(24,24,27,0.18)" />
        ${pts.length > 1 ? `<polygon points="${areaPoints}" fill="${fillColor}" />` : ''}
        ${pts.length > 1 ? `<polyline points="${linePoints}" fill="none" stroke="${strokeColor}" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round" />` : ''}
        <circle cx="${lastX}" cy="${lastY}" r="2.6" fill="${strokeColor}" />
        <text x="2" y="${padT + 5}" fill="rgba(24,24,27,0.5)" font-size="7" font-family="SF Mono, monospace">100</text>
        <text x="10" y="${baseY}" fill="rgba(24,24,27,0.45)" font-size="7" font-family="SF Mono, monospace">0</text>
        <text x="${padL}" y="${H - 1}" fill="rgba(24,24,27,0.5)" font-size="7" font-family="SF Mono, monospace">${esc(xStartLabel)}</text>
        <text x="${W - padR}" y="${H - 1}" text-anchor="end" fill="rgba(24,24,27,0.5)" font-size="7" font-family="SF Mono, monospace">${esc(xEndLabel)}</text>
      `;
    }

    const promptTip = agent.impulse?.instructions || '';

    return `
      <div class="ccm-wrap" title="${esc(promptTip)}">
        <div class="ccm-head">
          <span>GODSPEED</span>
          <div class="ccm-head-right">
            <span>${esc(tokLabel)}</span>
            <button type="button" class="ccm-close" data-chart-close="${esc(agent.id)}" title="Hide line graph" aria-label="Hide line graph">×</button>
          </div>
        </div>
        <svg class="ccm-svg" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none">${svgInner}</svg>
      </div>
    `;
  }

  function renderVUMeter(agent, isChartOpen = false) {
    const hasScore = agent.pPercent !== null && agent.pPercent !== undefined;
    const pct = hasScore ? Math.max(0, Math.min(100, Number(agent.pPercent) || 0)) : 0;
    const segments = 10;
    const litCount = hasScore ? Math.round((pct / 100) * segments) : 0;
    const bars = [];
    for (let i = segments; i >= 1; i--) {
      const segPct = (i / segments) * 100;
      const isLit = i <= litCount;
      const bg = isLit ? spectrumColor(segPct) : 'rgba(24,24,27,0.08)';
      const glow = isLit && agent.ctaReady ? `box-shadow:0 0 5px ${spectrumColor(segPct, 0.45)};` : '';
      bars.push(`<span class="vu-seg" style="background:${bg};${glow}"></span>`);
    }
    const statusTip = hasScore ? `${pct}%` : agent.s1Status || '—';
    const actionTip = isChartOpen ? 'Right-click to hide line graph' : 'Right-click to show line graph';
    return `
      <div class="vu-meter ${agent.ctaReady ? 'cta-ready' : ''}" title="P(godspeed | context): ${esc(statusTip)} · ${actionTip}">
        <div class="vu-bars">${bars.join('')}</div>
        <span class="vu-label">VU</span>
      </div>
    `;
  }

  Object.assign(HUD, {
    spectrumColor,
    renderConfidenceContextMonitor,
    renderVUMeter,
  });
})();
