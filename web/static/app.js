"use strict";

const state = {
  documents: [],
  comparison: null,
  filter: "all",
};

const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const resp = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await resp.json().catch(() => ({}));
  if (!resp.ok) {
    throw new Error(data.error || `请求失败：${resp.status}`);
  }
  return data;
}

function toast(message) {
  const el = $("toast");
  el.textContent = message;
  el.classList.remove("hidden");
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => el.classList.add("hidden"), 2600);
}

function escapeHTML(text) {
  return String(text)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

const TYPE_LABEL = {
  same: "相同",
  added: "新增",
  deleted: "删除",
  modified: "表述变化",
  moved: "条款移动",
};

async function loadDocuments() {
  state.documents = await api("/api/documents");
  for (const selectId of ["oldDoc", "newDoc"]) {
    const select = $(selectId);
    select.innerHTML = state.documents
      .map((doc) => `<option value="${doc.id}">${escapeHTML(doc.title)}</option>`)
      .join("");
  }
  if (state.documents.length >= 2) {
    $("newDoc").selectedIndex = 0;
    $("oldDoc").selectedIndex = 1;
  }
}

async function saveDocument() {
  const title = $("docTitle").value.trim();
  const content = $("docContent").value.trim();
  if (!title || !content) {
    toast("请填写制度标题并粘贴正文");
    return;
  }
  await api("/api/documents", {
    method: "POST",
    body: JSON.stringify({ title, content, source: "upload" }),
  });
  $("docTitle").value = "";
  $("docContent").value = "";
  toast("文档已保存");
  await loadDocuments();
}

function readFileAsText(file) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result);
    reader.onerror = reject;
    reader.readAsText(file, "UTF-8");
  });
}

async function handleFile(event) {
  const file = event.target.files[0];
  if (!file) return;
  const text = await readFileAsText(file);
  $("docContent").value = text;
  if (!$("docTitle").value) {
    $("docTitle").value = file.name.replace(/\.[^.]+$/, "");
  }
}

async function runComparison() {
  const oldDocId = $("oldDoc").value;
  const newDocId = $("newDoc").value;
  if (!oldDocId || !newDocId) {
    toast("请先选择两份制度文本");
    return;
  }
  if (oldDocId === newDocId) {
    toast("请选择两份不同的制度文本");
    return;
  }
  $("compareBtn").disabled = true;
  try {
    state.comparison = await api("/api/comparisons", {
      method: "POST",
      body: JSON.stringify({ oldDocId, newDocId }),
    });
    state.filter = "all";
    document.querySelectorAll(".chip").forEach((chip) => {
      chip.classList.toggle("active", chip.dataset.filter === "all");
    });
    renderResult();
    toast("对照完成，AI 说明已生成");
  } catch (err) {
    toast(err.message);
  } finally {
    $("compareBtn").disabled = false;
  }
}

function renderResult() {
  const cmp = state.comparison;
  $("resultSection").classList.remove("hidden");
  renderStats(cmp.stats);
  renderGroups(cmp);
  renderRows(cmp);
}

function renderStats(stats) {
  const pills = [
    ["same", `相同 ${stats.same}`],
    ["modified", `表述变化 ${stats.modified}`],
    ["added", `新增 ${stats.added}`],
    ["deleted", `删除 ${stats.deleted}`],
  ];
  $("statsBar").innerHTML = pills
    .map(([type, text]) => `<span class="stat-pill" style="background:var(--${type}-bg);color:var(--${type})">${text}</span>`)
    .join("");
}

function renderGroups(cmp) {
  const panel = $("groupsPanel");
  if (!cmp.groups.length) {
    panel.innerHTML = '<p class="hint">两份文本条款完全一致，没有变化分组。</p>';
    return;
  }
  panel.innerHTML = cmp.groups
    .map((group) => {
      const pairIds = group.pairIndex.map((i) => `pair-${i}`).join(" ");
      return `
      <article class="group-card ${group.type}" data-pairs="${pairIds}" data-group="${group.id}">
        <div class="group-title">
          <span>${escapeHTML(group.title)} · ${TYPE_LABEL[group.type]}</span>
          <span class="model-tag">AI 来源：${group.source === "model" ? "模型" : "本地 mock"}</span>
        </div>
        <p class="group-summary">${escapeHTML(group.summary)}</p>
        <p class="group-explain">${escapeHTML(group.explanation)}</p>
        <div class="group-detail hidden" id="group-detail-${group.id}"></div>
      </article>`;
    })
    .join("");

  panel.querySelectorAll(".group-card").forEach((card) => {
    card.addEventListener("click", () => {
      const groupId = Number(card.dataset.group);
      toggleGroupDetail(cmp, groupId, card);
      focusPairs(card.dataset.pairs.split(" "));
    });
  });
}

function toggleGroupDetail(cmp, groupId, card) {
  const detail = $(`group-detail-${groupId}`);
  const opened = !detail.classList.contains("hidden");
  document.querySelectorAll(".group-detail").forEach((el) => el.classList.add("hidden"));
  if (opened) return;

  const group = cmp.groups.find((item) => item.id === groupId);
  detail.innerHTML = group.pairIndex
    .map((idx) => {
      const pair = cmp.pairs[idx];
      const oldNo = pair.old ? pair.old.number || "无编号" : "—";
      const newNo = pair.new ? pair.new.number || "无编号" : "—";
      return `<div>${TYPE_LABEL[pair.type]}：旧版 ${oldNo} ↔ 新版 ${newNo}</div>`;
    })
    .join("");
  detail.classList.remove("hidden");
  card.scrollIntoView({ behavior: "smooth", block: "nearest" });
}

function focusPairs(pairIds) {
  document.querySelectorAll(".diff-row").forEach((row) => row.classList.remove("highlight"));
  const first = pairIds.map((id) => document.getElementById(id)).find(Boolean);
  pairIds.forEach((id) => document.getElementById(id)?.classList.add("highlight"));
  first?.scrollIntoView({ behavior: "smooth", block: "center" });
}

function renderSegments(segs, kind) {
  if (!segs || !segs.length) return "";
  return segs
    .map((seg) => {
      if (seg.equal) return escapeHTML(seg.text);
      const cls = kind === "add" ? "seg-add" : "seg-del";
      return `<span class="${cls}">${escapeHTML(seg.text)}</span>`;
    })
    .join("");
}

function clauseCell(clause, segs, segKind) {
  if (!clause) return '<div class="diff-cell"><span class="empty-cell">（无对应条款）</span></div>';
  const text = segs && segs.length ? renderSegments(segs, segKind) : escapeHTML(clause.text);
  const number = clause.number ? escapeHTML(clause.number) : "无编号条款";
  return `<div class="diff-cell"><span class="clause-no">${number}</span><span class="clause-text">${text}</span></div>`;
}

function renderRows(cmp) {
  const table = $("diffTable");
  table.querySelectorAll(".diff-row:not(.diff-head-row)").forEach((row) => row.remove());

  cmp.pairs.forEach((pair, index) => {
    const row = document.createElement("div");
    row.className = `diff-row ${pair.type}`;
    row.id = `pair-${index}`;
    row.dataset.type = pair.type;
    row.innerHTML = `
      <div class="diff-type-col">${TYPE_LABEL[pair.type] || pair.type}</div>
      ${clauseCell(pair.old, pair.oldSegs, "del")}
      ${clauseCell(pair.new, pair.newSegs, "add")}`;
    table.appendChild(row);
  });
  applyFilter();
}

function applyFilter() {
  document.querySelectorAll(".diff-row:not(.diff-head-row)").forEach((row) => {
    const visible = state.filter === "all" || row.dataset.type === state.filter;
    row.classList.toggle("hidden", !visible);
  });
}

function bindEvents() {
  $("compareBtn").addEventListener("click", runComparison);
  $("saveDocBtn").addEventListener("click", saveDocument);
  $("docFile").addEventListener("change", handleFile);
  document.querySelectorAll(".chip").forEach((chip) => {
    chip.addEventListener("click", () => {
      state.filter = chip.dataset.filter;
      document.querySelectorAll(".chip").forEach((item) =>
        item.classList.toggle("active", item === chip),
      );
      applyFilter();
    });
  });
}

document.addEventListener("DOMContentLoaded", async () => {
  bindEvents();
  try {
    await loadDocuments();
  } catch (err) {
    toast(err.message);
  }
});
