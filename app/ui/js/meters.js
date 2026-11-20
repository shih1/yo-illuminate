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

  function renderCompositeImpulseMeter(agent) {
    const hasScore = agent.pPercent !== null && agent.pPercent !== undefined;
    const pct = hasScore ? Math.max(4, Math.min(100, agent.pPercent)) : 0;
    const pctLabel = hasScore ? `${agent.pPercent}%` : '—';
    const channels = agent.impulse?.channels || [];
    const fault = agent.impulse?.fault || null;
    const isProbing = agent.s1Status === 'scoring';

    const isGatedOut = agent.s1Status === 'not_applicable' || agent.impulse?.gatePassed === false;
    const gateCh = agent.impulse?.gateChannel || null;

    if (channels.length === 0) {
      const emptyMsg =
        agent.s1Status === 'scoring'
          ? 'probing\nClef-Flash…'
          : agent.s1Status === 'offline'
            ? 'S1 offline\n:8080'
            : agent.s1Status === 's1_engine'
              ? 'local S1\nscorer'
              : 'no context';
      return `
        <div class="impulse-meter ${isProbing ? 'is-probing' : ''}">
          <div class="impulse-composite">
            <div class="gauge-fill tone-none" style="height: 0%"></div>
            <span class="gauge-pct">—</span>
          </div>
          <div class="impulse-spectrum is-empty">
            <div class="impulse-empty-msg">${esc(emptyMsg).replace(/\n/g, '<br/>')}</div>
          </div>
        </div>
      `;
    }

    const displayChannels =
      !isGatedOut && gateCh && !channels.some((c) => c.key === gateCh.key)
        ? [gateCh, ...channels]
        : channels;
    const signalRows = displayChannels.filter((c) => c.polarity > 0);
    const entropyRows = displayChannels.filter((c) => c.polarity < 0);

    const renderChannelRow = (ch) => {
      const isFault = fault === ch.key || (ch.key === 'contradiction' && ch.raw >= 0.25);
      const barColor = isFault ? '#ff5c5c' : spectrumColor(ch.alignedPct);
      const barW = Math.max(2, Math.min(100, ch.pct));
      return `
        <div class="imp-row ${isFault ? 'is-fault' : ''}" title="${esc(ch.instructions)} → raw ${ch.pct}% (aligned ${ch.alignedPct}%)">
          <span class="imp-key">${esc(ch.short)}</span>
          <div class="imp-track"><div class="imp-fill" style="width: ${barW}%; background: ${barColor}"></div></div>
          <span class="imp-val">${ch.pct}</span>
        </div>
      `;
    };

    const divider = signalRows.length > 0 && entropyRows.length > 0 ? '<div class="impulse-divider"></div>' : '';
    const fillTop = hasScore ? spectrumColor(agent.pPercent) : 'rgba(255,255,255,0.2)';
    const fillBot = hasScore ? spectrumColor(Math.max(0, agent.pPercent - 12), 0.85) : 'rgba(255,255,255,0.1)';
    const compTitle = isGatedOut
      ? 'Stage 1 gate: not a code monkey task (Stage 2 skipped)'
      : `N-D Geometric Mean P(conf) = ${pctLabel}`;

    return `
      <div class="impulse-meter">
        <div class="impulse-composite" title="${esc(compTitle)}">
          <div class="gauge-fill ${hasScore ? '' : 'tone-none'}" style="height: ${hasScore ? pct : 0}%; background: linear-gradient(180deg, ${fillTop} 0%, ${fillBot} 100%)"></div>
          <span class="gauge-pct">${pctLabel}</span>
        </div>
        <div class="impulse-spectrum">
          ${signalRows.map(renderChannelRow).join('')}
          ${divider}
          ${entropyRows.map(renderChannelRow).join('')}
          ${isGatedOut ? '<div class="impulse-empty-msg">non-code task</div>' : ''}
        </div>
      </div>
    `;
  }

  function renderTimeSeriesSvg(agent) {
    const W = 130;
    const H = 128;
    const pts = Array.isArray(agent.history) ? agent.history : [];
    if (pts.length === 0 || agent.pPercent === null || agent.pPercent === undefined) {
      return `
        <svg class="ts-svg" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none">
          <text x="${W / 2}" y="${H / 2 + 3}" text-anchor="middle" fill="rgba(255,255,255,0.45)" font-size="9.5" font-family="SF Mono, monospace">no data</text>
        </svg>
      `;
    }
    const padL = 22;
    const padR = 7;
    const padT = 16;
    const padB = 16;
    const plotW = W - padL - padR;
    const plotH = H - padT - padB;

    const strokeColor = spectrumColor(agent.pPercent);
    const fillColor = spectrumColor(agent.pPercent, 0.22);

    const coords = pts.map((pt, i) => {
      const x = pts.length === 1 ? padL + plotW / 2 : padL + (i / (pts.length - 1)) * plotW;
      const y = padT + (1 - Math.max(0, Math.min(100, pt.p)) / 100) * plotH;
      return [Number(x.toFixed(1)), Number(y.toFixed(1))];
    });

    const linePoints = coords.map(([x, y]) => `${x},${y}`).join(' ');
    const firstX = coords[0][0];
    const lastX = coords[coords.length - 1][0];
    const lastY = coords[coords.length - 1][1];
    const baseY = padT + plotH;
    const areaPoints = `${firstX},${baseY} ${linePoints} ${lastX},${baseY}`;
    const midY = (padT + plotH / 2).toFixed(1);
    const firstTurn = pts[0].turn;
    const lastTurn = pts[pts.length - 1].turn;

    return `
      <svg class="ts-svg" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none">
        <line x1="${padL}" y1="${midY}" x2="${W - padR}" y2="${midY}" stroke="rgba(255,255,255,0.16)" stroke-dasharray="2,2" />
        <line x1="${padL}" y1="${baseY}" x2="${W - padR}" y2="${baseY}" stroke="rgba(255,255,255,0.22)" />
        <line x1="${padL}" y1="${padT}" x2="${padL}" y2="${baseY}" stroke="rgba(255,255,255,0.22)" />
        ${pts.length > 1 ? `<polygon points="${areaPoints}" fill="${fillColor}" />` : ''}
        ${pts.length > 1 ? `<polyline points="${linePoints}" fill="none" stroke="${strokeColor}" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round" />` : ''}
        <circle cx="${lastX}" cy="${lastY}" r="2.8" fill="${strokeColor}" />
        <text x="3" y="${padT + 4}" fill="rgba(255,255,255,0.55)" font-size="7.5" font-family="SF Mono, monospace">100</text>
        <text x="7" y="${Number(midY) + 3}" fill="rgba(255,255,255,0.45)" font-size="7.5" font-family="SF Mono, monospace">50</text>
        <text x="11" y="${baseY}" fill="rgba(255,255,255,0.45)" font-size="7.5" font-family="SF Mono, monospace">0</text>
        <text x="${padL}" y="${H - 4}" fill="rgba(255,255,255,0.5)" font-size="7.5" font-family="SF Mono, monospace">T${firstTurn}</text>
        <text x="${W - padR}" y="${H - 4}" text-anchor="end" fill="rgba(255,255,255,0.5)" font-size="7.5" font-family="SF Mono, monospace">T${lastTurn}</text>
        <text x="${W - padR}" y="11" text-anchor="end" fill="${strokeColor}" font-size="9" font-weight="700" font-family="SF Mono, monospace">${agent.pPercent}%</text>
      </svg>
    `;
  }

  // Always-visible Confidence-vs-Context curve + 8 probe components below composite score.
  function renderConfidenceContextMonitor(agent) {
    const hasScore = agent.pPercent !== null && agent.pPercent !== undefined;
    const pts = Array.isArray(agent.history) ? agent.history : [];
    const channels = agent.impulse?.channels || [];
    const fault = agent.impulse?.fault || null;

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
              : 'waiting for context…';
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
      channels.length > 0
        ? `
          <div class="ccm-components">
            ${channels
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
    renderCompositeImpulseMeter,
    renderTimeSeriesSvg,
    renderConfidenceContextMonitor,
  });
})();
