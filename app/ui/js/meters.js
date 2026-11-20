(() => {
  const HUD = window.HUD;
  const { esc, formatTokens } = HUD;

  // Smooth continuous spectrum: 0% (red) -> 50% (amber) -> 100% (green).
  function spectrumColor(pct, alpha = 1) {
    const p = Math.max(0, Math.min(100, Number(pct) || 0));
    const hue = p <= 50 ? (p / 50) * 42 : 42 + ((p - 50) / 50) * 90;
    const sat = 86;
    const light = p >= 70 ? 48 : 54;
    return alpha < 1
      ? `hsla(${hue.toFixed(0)}, ${sat}%, ${light}%, ${alpha})`
      : `hsl(${hue.toFixed(0)}, ${sat}%, ${light}%)`;
  }

  // Single unified meter: Confidence-vs-Context curve + probe component bars below.
  function renderConfidenceContextMonitor(agent) {
    const hasScore = agent.pPercent !== null && agent.pPercent !== undefined;
    const pts = Array.isArray(agent.history) ? agent.history : [];
    const channels = agent.impulse?.channels || [];
    const gateCh = agent.impulse?.gateChannel || null;
    const isGatedOut = agent.s1Status === 'not_applicable' || agent.impulse?.gatePassed === false;
    const fault = agent.impulse?.fault || null;

    const displayChannels =
      !isGatedOut && gateCh && !channels.some((c) => c.key === gateCh.key)
        ? [gateCh, ...channels]
        : channels;

    const strokeColor = hasScore ? spectrumColor(agent.pPercent) : 'rgba(255,255,255,0.35)';
    const fillColor = hasScore ? spectrumColor(agent.pPercent, 0.2) : 'rgba(255,255,255,0.06)';

    let deltaHtml = '';
    if (pts.length >= 2) {
      const diff = pts[pts.length - 1].p - pts[pts.length - 2].p;
      if (diff !== 0) {
        const sign = diff > 0 ? '+' : '';
        const cls = diff > 0 ? 'is-up' : 'is-down';
        deltaHtml = `<span class="ccm-delta ${cls}">${sign}${diff}%</span>`;
      }
    }

    const latestTok =
      (pts.length > 0 && pts[pts.length - 1].contextTokens) || agent.contextTokens || 0;
    const tokLabel = latestTok > 0 ? `${formatTokens(latestTok)} tok` : '';
    const pctText = hasScore ? `${agent.pPercent}%` : '—';

    const W = 280;
    const H = 48;
    const padL = 22;
    const padR = 6;
    const padT = 6;
    const padB = 13;
    const plotW = W - padL - padR;
    const plotH = H - padT - padB;
    const baseY = padT + plotH;
    const midY = (padT + plotH / 2).toFixed(1);

    let svgInner;
    if (!hasScore || pts.length === 0) {
      const msg =
        agent.s1Status === 'not_applicable'
          ? 'not a code monkey task (stage 1)'
          : agent.s1Status === 'scoring'
            ? 'probing Clef-Flash…'
            : agent.s1Status === 'offline'
              ? 's1 offline (:8080)'
              : 'no context';
      svgInner = `<text x="${W / 2}" y="${H / 2 + 3}" text-anchor="middle" fill="rgba(255,255,255,0.45)" font-size="8.5" font-family="SF Mono, monospace">${esc(msg)}</text>`;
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
        <line x1="${padL}" y1="${midY}" x2="${W - padR}" y2="${midY}" stroke="rgba(255,255,255,0.12)" stroke-dasharray="2,2" />
        <line x1="${padL}" y1="${baseY}" x2="${W - padR}" y2="${baseY}" stroke="rgba(255,255,255,0.2)" />
        ${pts.length > 1 ? `<polygon points="${areaPoints}" fill="${fillColor}" />` : ''}
        ${pts.length > 1 ? `<polyline points="${linePoints}" fill="none" stroke="${strokeColor}" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round" />` : ''}
        <circle cx="${lastX}" cy="${lastY}" r="2.6" fill="${strokeColor}" />
        <text x="2" y="${padT + 5}" fill="rgba(255,255,255,0.48)" font-size="7" font-family="SF Mono, monospace">100</text>
        <text x="10" y="${baseY}" fill="rgba(255,255,255,0.42)" font-size="7" font-family="SF Mono, monospace">0</text>
        <text x="${padL}" y="${H - 2}" fill="rgba(255,255,255,0.48)" font-size="7" font-family="SF Mono, monospace">${esc(xStartLabel)}</text>
        <text x="${W - padR}" y="${H - 2}" text-anchor="end" fill="rgba(255,255,255,0.48)" font-size="7" font-family="SF Mono, monospace">${esc(xEndLabel)}</text>
      `;
    }

    const componentsHtml =
      displayChannels.length > 0
        ? `
          <div class="ccm-components">
            ${displayChannels
              .map((ch) => {
                const isFault = fault === ch.key || (ch.key === 'contradiction' && ch.raw >= 0.25);
                const barColor = isFault ? '#ff5c5c' : spectrumColor(ch.alignedPct);
                const dir = ch.polarity > 0 ? '↑' : '↓';
                const w = Math.max(2, Math.min(100, ch.pct));
                return `
                  <div class="ccm-chip ${isFault ? 'is-fault' : ''}" title="${esc(ch.instructions)} → ${ch.pct}% (aligned ${ch.alignedPct}%)">
                    <div class="ccm-chip-head">
                      <span class="ccm-chip-key">${esc(ch.short)}<em>${dir}</em></span>
                      <span class="ccm-chip-val">${ch.pct}%</span>
                    </div>
                    <div class="ccm-chip-track"><div class="ccm-chip-fill" style="width:${w}%; background:${barColor}"></div></div>
                  </div>
                `;
              })
              .join('')}
          </div>
        `
        : '';

    return `
      <div class="ccm-wrap">
        <div class="ccm-head">
          <span class="ccm-title">CONFIDENCE vs CONTEXT</span>
          <span class="ccm-stats">
            <strong style="color:${strokeColor}">${pctText}</strong>
            ${deltaHtml}
            ${tokLabel ? `<span class="ccm-tok">${esc(tokLabel)}</span>` : ''}
          </span>
        </div>
        <svg class="ccm-svg" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none">${svgInner}</svg>
        ${componentsHtml}
      </div>
    `;
  }

  Object.assign(HUD, {
    spectrumColor,
    renderConfidenceContextMonitor,
  });
})();
