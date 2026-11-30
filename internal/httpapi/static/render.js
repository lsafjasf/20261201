// 渲染辅助：评分趋势 SVG、徽标、历史事件。
function scoreClass(score) {
  if (score >= 70) return "hot";
  if (score >= 45) return "warm";
  return "";
}

function leadBadges(lead) {
  const out = [];
  if (lead.frozen) out.push('<span class="badge frozen">人工冻结</span>');
  if (lead.status === "merged") {
    out.push(`<span class="badge merged">已并入 ${esc(lead.mergedInto)}</span>`);
  }
  if (hasDrift(lead)) out.push('<span class="badge drift">评分漂移</span>');
  return out.join(" ");
}

function hasDrift(lead) {
  return (lead.history || []).some((e) => e.drift);
}

function sourceTags(lead) {
  return (lead.sources || [])
    .map((s) => `<span class="source-tag">${esc(s.name)}</span>`)
    .join("");
}

// renderTrend 用原生 SVG 画评分历史折线，漂移点标红。
function renderTrend(history) {
  const w = 680, h = 180, pad = 36;
  if (!history || history.length === 0) return "<p class='hint'>暂无历史</p>";
  const points = history.map((e, i) => ({ ...e, idx: i }));
  const xStep = points.length > 1 ? (w - pad * 2) / (points.length - 1) : 0;
  const x = (i) => pad + i * xStep;
  const y = (v) => h - pad - (v / 100) * (h - pad * 2);
  const path = points.map((p, i) => `${i === 0 ? "M" : "L"}${x(i)},${y(p.score)}`).join(" ");
  const dots = points.map((p, i) => {
    const fill = p.drift ? "#dc2626" : p.trigger === "manual" ? "#d97706" : "#2563eb";
    return `<circle cx="${x(i)}" cy="${y(p.score)}" r="4.5" fill="${fill}">
      <title>${esc(triggerLabel(p.trigger))} ${p.score} 分${p.drift ? "（漂移）" : ""}</title></circle>`;
  }).join("");
  const labels = points.map((p, i) =>
    `<text x="${x(i)}" y="${h - 10}" font-size="9" text-anchor="middle" fill="#6b7280">
      ${esc(triggerLabel(p.trigger))}</text>`).join("");
  const grid = [0, 25, 50, 75, 100].map((v) =>
    `<line x1="${pad}" y1="${y(v)}" x2="${w - pad}" y2="${y(v)}" stroke="#eef2f7"/>
     <text x="6" y="${y(v) + 3}" font-size="9" fill="#94a3b8">${v}</text>`).join("");
  return `<div class="trend-wrap"><svg viewBox="0 0 ${w} ${h}" width="100%" role="img" aria-label="评分趋势">
    ${grid}<path d="${path}" fill="none" stroke="#2563eb" stroke-width="2"/>
    ${dots}${labels}</svg>
    <p class="hint">蓝点=模型评分，橙点=人工改分，红点=漂移事件</p></div>`;
}

function triggerLabel(t) {
  return { init: "初始", auto: "重算", manual: "人工", merge: "合并", undo: "撤销" }[t] || t;
}

function renderEvent(ev) {
  const reasons = (ev.reasons || []).map((r) =>
    `<span class="reason-chip">${esc(r.label)} ${r.points > 0 ? "+" : ""}${r.points}
     ${esc(r.detail.replace(/^[^（]*（/, "（"))}</span>`).join("");
  const cls = ev.drift ? "event drift" : ev.trigger === "manual" ? "event manual" : "event";
  const sign = ev.delta > 0 ? "+" : "";
  return `<div class="${cls}">
    <strong>${fmtTime(ev.time)} · ${esc(triggerLabel(ev.trigger))}</strong>
    ：${ev.score} 分（${sign}${ev.delta}）${ev.drift ? ' <span class="badge drift">超阈值漂移</span>' : ""}
    ${ev.operator ? ` · 操作人 ${esc(ev.operator)}` : ""}
    ${ev.note ? `<div>${esc(ev.note)}</div>` : ""}
    ${reasons ? `<div>${reasons}</div>` : ""}
  </div>`;
}
