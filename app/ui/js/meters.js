(() => {
  const HUD = window.HUD;
  const { esc } = HUD;

  function renderCompositeImpulseMeter(agent) {
    const hasScore = agent.pPercent !== null && agent.pPercent !== undefined;
    const pct = hasScore ? Math.max(4, Math.min(100, agent.pPercent)) : 0;
    const pctLabel = hasScore ? `${agent.pPercent}%` : '—';
    const channels = agent.impulse?.channels || [];
    const fault = agent.impulse?.fault || null;
    const isProbing = agent.s1Status === 'scoring';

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

    const signalRows = channels.filter((c) => c.polarity > 0);
    const entropyRows = channels.filter((c) => c.polarity < 0);

    const renderChannelRow = (ch) => {
      const isFault = fault === ch.key || (ch.key === 'contradiction' && ch.raw >= 0.25);
      let fillClass;
      if (ch.polarity > 0) {
        fillClass = ch.pct >= 60 ? 'sig-good' : ch.pct >= 35 ? 'sig-warn' : 'sig-bad';
      } else {
        const highCut = ch.key === 'contradiction' ? 25 : 45;
        const warnCut = ch.key === 'contradiction' ? 12 : 20;
        fillClass = ch.pct >= highCut ? 'ent-high' : ch.pct >= warnCut ? 'ent-warn' : 'ent-low';
      }
      const barW = Math.max(2, Math.min(100, ch.pct));
      return `
        <div class="imp-row ${isFault ? 'is-fault' : ''}" title="${esc(ch.instructions)} → ${ch.pct}%">
          <span class="imp-key">${esc(ch.short)}</span>
          <div class="imp-track"><div class="imp-fill ${fillClass}" style="width: ${barW}%"></div></div>
          <span class="imp-val">${ch.pct}</span>
        </div>
      `;
    };

    const divider = signalRows.length > 0 && entropyRows.length > 0 ? '<div class="impulse-divider"></div>' : '';

    return `
      <div class="impulse-meter">
        <div class="impulse-composite" title="Composite P(confidence | context) = ${pctLabel}">
          <div class="gauge-fill tone-${esc(agent.tone)}" style="height: ${pct}%"></div>
          <span class="gauge-pct">${pctLabel}</span>
        </div>
        <div class="impulse-spectrum">
          ${signalRows.map(renderChannelRow).join('')}
          ${divider}
          ${entropyRows.map(renderChannelRow).join('')}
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

    const strokeColor =
      agent.tone === 'bad' ? '#ff5c5c' : agent.tone === 'warn' ? '#facc15' : '#22d648';
    const fillColor =
      agent.tone === 'bad'
        ? 'rgba(255,92,92,0.22)'
        : agent.tone === 'warn'
          ? 'rgba(250,204,21,0.22)'
          : 'rgba(34,214,72,0.22)';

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
        <text x="${W - padR}" y="11" text-anchor="end" fill="rgba(255,255,255,0.9)" font-size="9" font-weight="700" font-family="SF Mono, monospace">${agent.pPercent}%</text>
      </svg>
    `;
  }

  Object.assign(HUD, {
    renderCompositeImpulseMeter,
    renderTimeSeriesSvg,
  });
})();
