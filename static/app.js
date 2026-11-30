const kindLabel = { proposed: "提出", decided: "决定", adjusted: "调整", repealed: "废止" };
const state = { events: [], decisions: [], sources: [] };

async function api(path, options) {
  const res = await fetch(path, options);
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error || `请求失败 ${res.status}`);
  return body;
}

async function loadTimeline() {
  const source = document.getElementById("sourceFilter").value;
  const data = await api(`/api/timeline${source ? `?source=${source}` : ""}`);
  state.events = data.events;
  state.decisions = data.decisions;
  state.sources = data.sources;
  render();
}

function claimText(c) {
  const src = state.sources.find((s) => s.id === c.sourceId);
  const name = src ? src.title : c.sourceId;
  return `${c.date}（${name}${c.note ? " · " + c.note : ""}）`;
}

function eventCard(e) {
  const card = document.createElement("div");
  card.className = "event" + (e.superseded ? " superseded" : "");
  const claims = e.claims || [];
  card.innerHTML = `
    <div class="meta">
      <span class="badge kind-${e.kind}">${kindLabel[e.kind]}</span>
      <strong>${e.topic}</strong>
      <span>${e.sourceKind === "meeting" ? "会议" : "任务"} · ${e.sourceName}</span>
      ${e.current ? '<span class="badge current">当前生效</span>' : ""}
      ${e.superseded ? '<span class="badge">已被覆盖</span>' : ""}
      ${e.dateConflict ? '<span class="badge conflict">日期冲突</span>' : ""}
      ${e.missingDate ? '<span class="badge missing">缺失日期</span>' : ""}
    </div>
    <div>${e.summary}</div>
    ${claims.length ? `<ul class="claims">${claims.map((c) => `<li>${claimText(c)}</li>`).join("")}</ul>` : ""}
    ${e.supersedes ? `<div class="meta">覆盖自事件 ${e.supersedes}，沿革已保留</div>` : ""}
    <div class="actions"></div>`;

  const actions = card.querySelector(".actions");
  const up = document.createElement("button");
  up.textContent = "上移";
  up.onclick = () => reorder(e, -1);
  const down = document.createElement("button");
  down.textContent = "下移";
  down.onclick = () => reorder(e, 1);
  const detail = document.createElement("button");
  detail.textContent = "沿革与依据";
  detail.onclick = () => openDecision(e.decisionId);
  actions.append(up, down, detail);

  if (e.dateConflict) {
    const resolve = document.createElement("button");
    resolve.textContent = "裁定日期";
    resolve.onclick = () => resolveDate(e);
    actions.append(resolve);
  }
  return card;
}

function render() {
  const timeline = document.getElementById("timeline");
  const missing = document.getElementById("missingList");
  timeline.innerHTML = "";
  missing.innerHTML = "";
  const dated = state.events.filter((e) => !e.missingDate);
  const undated = state.events.filter((e) => e.missingDate);
  dated.forEach((e) => timeline.append(eventCard(e)));
  undated.forEach((e) => missing.append(eventCard(e)));
  document.getElementById("missingSection").style.display = undated.length ? "" : "none";
}

async function reorder(e, delta) {
  const siblings = state.events.filter((x) => x.missingDate === e.missingDate);
  const idx = siblings.findIndex((x) => x.id === e.id);
  const target = siblings[idx + delta];
  if (!target) return;
  const note = prompt("排序修复说明（可选）", "") ?? "";
  await api("/api/reorder", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ eventId: e.id, toOrder: target.order, note }),
  });
  await loadTimeline();
}

async function openDecision(decisionId) {
  const dec = state.decisions.find((d) => d.id === decisionId);
  if (!dec) return;
  document.getElementById("dlgTopic").textContent = `决策：${dec.topic}${dec.repealed ? "（已废止）" : ""}`;

  const lineage = document.getElementById("dlgLineage");
  lineage.innerHTML = "<h4>沿革</h4>";
  dec.eventIds.forEach((id) => {
    const ev = state.events.find((e) => e.id === id);
    const item = document.createElement("div");
    item.className = "lineage-item";
    if (ev) {
      const date = ev.claims && ev.claims.length ? ev.claims[0].date : "日期缺失";
      item.innerHTML = `<span class="badge kind-${ev.kind}">${kindLabel[ev.kind]}</span> ` +
        `${date} · ${ev.summary}${ev.supersedes ? ' <span class="arrow">↩ 覆盖了旧结论</span>' : ""}` +
        (dec.currentId === id ? ' <span class="badge current">当前</span>' : "");
    } else {
      item.textContent = `事件 ${id}（当前过滤下不可见）`;
    }
    lineage.append(item);
  });

  const list = document.getElementById("dlgRationales");
  const renderRationales = async () => {
    const items = await api(`/api/rationales?decisionId=${decisionId}`);
    list.innerHTML = "";
    items.forEach((ra) => {
      const li = document.createElement("li");
      li.textContent = ra.text + " ";
      const del = document.createElement("button");
      del.textContent = "删除";
      del.onclick = async () => {
        await api(`/api/rationales?id=${ra.id}`, { method: "DELETE" });
        renderRationales();
      };
      li.append(del);
      list.append(li);
    });
  };
  await renderRationales();

  const form = document.getElementById("rationaleForm");
  form.onsubmit = async (ev) => {
    ev.preventDefault();
    const input = document.getElementById("rationaleInput");
    await api("/api/rationales", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ decisionId, text: input.value }),
    });
    input.value = "";
    renderRationales();
  };
  document.getElementById("decisionDialog").showModal();
}

async function openAdjustments() {
  const items = await api("/api/adjustments");
  const list = document.getElementById("adjustmentsList");
  list.innerHTML = "";
  const typeLabel = {
    reorder: "排序修复",
    rationale_add: "新增依据",
    rationale_remove: "删除依据",
    date_resolve: "日期裁定",
  };
  items.forEach((adj) => {
    const li = document.createElement("li");
    li.className = adj.reverted ? "reverted" : "";
    const time = new Date(adj.createdAt).toLocaleString("zh-CN");
    li.innerHTML = `<span>${time} · ${typeLabel[adj.type] || adj.type} · ${adj.targetId}</span>` +
      (adj.note ? `<div class="adj-note">${adj.note}</div>` : "");
    if (!adj.reverted) {
      const btn = document.createElement("button");
      btn.textContent = "恢复";
      btn.onclick = async () => {
        await api("/api/adjustments/revert", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ id: adj.id }),
        });
        await loadTimeline();
        openAdjustments();
      };
      li.append(" ", btn);
    }
    list.append(li);
  });
  document.getElementById("adjustmentsDialog").showModal();
}

document.getElementById("sourceFilter").onchange = loadTimeline;
document.getElementById("adjustmentsBtn").onclick = openAdjustments;
document.getElementById("rebuildBtn").onclick = async () => {
  await api("/api/rebuild", { method: "POST" });
  await loadTimeline();
};
loadTimeline().catch((err) => alert(err.message));

async function resolveDate(e) {
  const options = (e.claims || []).map((c) => c.date);
  const pick = prompt(`并列日期：${options.join(" / ")}\n输入以哪个日期为准：`, options[0]);
  if (!pick) return;
  const note = prompt("裁定依据（可选）", "") ?? "";
  await api("/api/resolve-date", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ eventId: e.id, date: pick.trim(), note }),
  });
  await loadTimeline();
}
