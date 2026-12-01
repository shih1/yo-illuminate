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

  function renderSidebarVU(agent, phase, isPeeked) {
    if (phase === 'idle') return '';
    const hasPct = agent.pPercent !== null && agent.pPercent !== undefined;
    const rawPct = hasPct ? Math.max(0, Math.min(100, Number(agent.pPercent) || 0)) : 0;
    const fillPct = phase === 'godspeed' || phase === 'fin' ? 100 : Math.max(12, rawPct);
    const peekLabel = phase === 'fin' ? '100%' : hasPct ? `${rawPct}%` : '—';

    return `
      <div class="hud-vu" data-vu="${HUD.esc(agent.id)}" title="Double-click to peek %">
        ${isPeeked ? `<span class="hud-vu-peek">${HUD.esc(peekLabel)}</span>` : ''}
        <div class="hud-vu-track">
          <div class="hud-vu-fill" style="height:${fillPct}%"></div>
        </div>
      </div>
    `;
  }

  Object.assign(HUD, {
    prayStyle,
    stateLabel,
    renderSidebarVU,
  });
})();
