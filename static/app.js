const $ = (sel) => document.querySelector(sel);
const stanceLabel = { support: "支持", oppose: "反对", mixed: "混合", neutral: "中立" };

async function api(path) {
  const res = await fetch(path);
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

function esc(s) {
  return s.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

async function initMeta() {
  const meta = await api("/api/meta");
  for (const p of meta.people || []) {
    $("#f-person").insertAdjacentHTML("beforeend", `<option value="${p.id}">${esc(p.name)}（${esc(p.role)}）</option>`);
  }
  for (const t of meta.topics || []) {
    $("#f-topic").insertAdjacentHTML("beforeend", `<option value="${esc(t)}">${esc(t)}</option>`);
  }
}

function relationChips(rels, selfId) {
  return rels.map((r) => {
    const other = r.a === selfId ? r.bPeople : r.aPeople;
    const label = r.kind === "agree" ? "一致" : "冲突";
    return `<span class="rel ${r.kind}" title="${esc(r.topic)}">与 ${esc(other)} ${label}（${esc(r.topic)}）</span>`;
  }).join(" ");
}

function clusterHTML(c) {
  const badges = [
    `<span class="badge stance-${c.stance}">${stanceLabel[c.stance] || c.stance}</span>`,
  ];
  if (c.dupCount > 0) badges.push(`<span class="badge dup">已去重 ×${c.dupCount}</span>`);
  if (c.mergeCount > 1) badges.push(`<span class="badge merge">跨语言/同义归并 ${c.mergeCount} 处表述</span>`);
  const rels = c.relations.length
    ? `<div class="badges">${relationChips(c.relations, c.id)}</div>` : "";
  const members = c.members.map((m) => `
    <div class="member">
      <span class="who">${esc(m.personName)}</span>
      <span class="time">${esc(m.time)}</span>
      <span>${esc(m.text)}</span>
      ${m.duplicate ? '<span class="dup-tag">重复片段</span>' : ""}
      <button data-ctx="${m.segmentId}">上下文</button>
      <button data-add="${m.segmentId}" data-cluster="${c.id}">加入对比</button>
    </div>`).join("");
  return `
  <div class="cluster ${c.stance}" data-cluster-id="${c.id}">
    <div class="cluster-text">${esc(c.text)}</div>
    <div class="badges">${badges.join("")}</div>
    ${rels}
    <div class="members">${members}</div>
  </div>`;
}

async function runSearch() {
  const params = new URLSearchParams();
  const q = $("#q").value.trim();
  if (q) params.set("q", q);
  if ($("#f-person").value) params.set("person", $("#f-person").value);
  if ($("#f-topic").value) params.set("topic", $("#f-topic").value);
  const data = await api("/api/search?" + params);
  const info = $("#expand-info");
  if (q && data.expanded && data.expanded.length > 1) {
    info.textContent = "同义扩展：" + data.expanded.join("、");
    info.classList.remove("hidden");
  } else {
    info.classList.add("hidden");
  }
  const box = $("#results");
  if (!data.groups || data.groups.length === 0) {
    box.innerHTML = '<div class="card">没有匹配的观点。</div>';
    return;
  }
  box.innerHTML = data.groups.map((g) => `
    <div class="person-block">
      <div class="person-head">${esc(g.personName)}<span class="role">${esc(g.role)}</span></div>
      ${g.topics.map((t) => `
        <div class="topic-block">
          <div class="topic-name">主题：${esc(t.topic)}</div>
          ${t.clusters.map(clusterHTML).join("")}
        </div>`).join("")}
    </div>`).join("");
}

async function loadRelations() {
  const topic = $("#f-topic").value;
  const data = await api("/api/relations" + (topic ? "?topic=" + encodeURIComponent(topic) : ""));
  const byTopic = {};
  for (const r of data.relations || []) {
    (byTopic[r.topic] = byTopic[r.topic] || []).push(r);
  }
  $("#relations").innerHTML = Object.entries(byTopic).map(([topic, rels]) => `
    <div class="topic-rel">
      <h3>${esc(topic)}</h3>
      ${rels.map((r) => `
        <div>
          <span class="rel ${r.kind}">${r.kind === "agree" ? "一致" : "冲突"}</span>
          ${esc(r.aPeople)}（${stanceLabel[r.aStance]}） ↔ ${esc(r.bPeople)}（${stanceLabel[r.bStance]}）
        </div>`).join("")}
    </div>`).join("") || '<p class="hint">暂无关系数据</p>';
}

$("#btn-search").addEventListener("click", () => { runSearch(); loadRelations(); });
$("#q").addEventListener("keydown", (e) => { if (e.key === "Enter") { runSearch(); loadRelations(); } });
$("#f-person").addEventListener("change", runSearch);
$("#f-topic").addEventListener("change", () => { runSearch(); loadRelations(); });

initMeta().then(() => { runSearch(); loadRelations(); });
