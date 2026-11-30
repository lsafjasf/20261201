"use strict";

const LENGTHS = [
  { id: "short", label: "短摘要" },
  { id: "standard", label: "标准摘要" },
  { id: "bullets", label: "要点列表" },
];

const state = {
  article: null,
  activeLength: "short",
  view: "workspace",
  drafts: loadDrafts(),
  recheckTimer: null,
};

const DRAFT_KEY = "summary-workbench-drafts-v1";

function loadDrafts() {
  try {
    return JSON.parse(localStorage.getItem(DRAFT_KEY)) || {};
  } catch {
    return {};
  }
}

function saveDrafts() {
  localStorage.setItem(DRAFT_KEY, JSON.stringify(state.drafts));
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const payload = await response.json();
  if (!response.ok) {
    throw new Error(payload.error || "请求失败");
  }
  return payload;
}

function $(id) {
  return document.getElementById(id);
}

function esc(text) {
  return String(text ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

function toast(message) {
  const el = $("toast");
  el.textContent = message;
  el.classList.remove("hidden");
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => el.classList.add("hidden"), 2600);
}

function activeSummary() {
  return state.article?.summaries[state.activeLength] || null;
}

function draftFor(length) {
  return state.drafts[length] ?? null;
}

function factBadge(status) {
  const map = {
    supported: ["ok", "事实一致"],
    partial: ["warn", "部分无依据"],
    conflict: ["bad", "事实冲突"],
  };
  const [cls, text] = map[status] || ["muted", "未核查"];
  return `<span class="badge ${cls}">${text}</span>`;
}

function coverageBadge(ratio) {
  const cls = ratio >= 0.8 ? "ok" : ratio >= 0.4 ? "warn" : "bad";
  const percent = Math.round((ratio || 0) * 100);
  return `<span class="badge ${cls}">引用覆盖 ${percent}%</span>`;
}

function renderTabs() {
  $("length-tabs").innerHTML = LENGTHS.map((item) => {
    const summary = state.article.summaries[item.id];
    const marks = [];
    if (summary?.locked) marks.push("🔒");
    if (summary?.stale) marks.push("⏳");
    if (draftFor(item.id) != null) marks.push("✏️");
    return `<button class="tab ${state.activeLength === item.id ? "active" : ""}"
      data-length="${item.id}">${item.label} ${marks.join("")}</button>`;
  }).join("");
  document.querySelectorAll(".tab").forEach((tab) => {
    tab.addEventListener("click", () => switchLength(tab.dataset.length));
  });
}

function renderMeta(summary, hasDraft) {
  const badges = [];
  if (summary.locked) badges.push(`<span class="badge lock">已锁定</span>`);
  if (summary.stale) badges.push(`<span class="badge warn">来源已变化 · 内容过期</span>`);
  if (hasDraft) badges.push(`<span class="badge muted">有未保存草稿</span>`);
  badges.push(factBadge(summary.fact?.status));
  badges.push(coverageBadge(summary.coverage?.ratio));
  $("summary-meta").innerHTML = badges.join("");
}

function renderChecks(live) {
  const summary = activeSummary();
  const fact = live?.fact || summary.fact;
  const coverage = live?.coverage || summary.coverage;
  const issues = (fact.issues || []).map((issue) =>
    `<div class="issue">⚠️ ${esc(issue.reason)}：${esc(issue.text)}</div>`
  ).join("") || `<div class="hint">未发现事实问题，共核查 ${fact.claimCount} 条声明。</div>`;
  const missing = (coverage.missingIds || []).length
    ? `<div class="issue">未覆盖引用：${coverage.missingIds.join("、")}</div>`
    : `<div class="hint">正文引用已全部覆盖。</div>`;
  $("check-panel").innerHTML = `
    <div class="check-grid">
      <div class="check-card">
        <h3>事实核查（得分 ${Math.round((fact.score || 0) * 100)}）</h3>
        ${factBadge(fact.status)}
        ${issues}
      </div>
      <div class="check-card">
        <h3>引用覆盖（${coverage.covered}/${coverage.citationsAll}）</h3>
        ${coverageBadge(coverage.ratio)}
        ${missing}
      </div>
    </div>`;
}

function renderDiff(summary) {
  const diff = summary.lastDiff;
  if (!diff || !diff.changed) {
    $("diff-panel").innerHTML = diff
      ? `<div class="diff-box">最近一次重算与旧版本无差异。</div>`
      : "";
    return;
  }
  const html = diff.segments.map((seg) => {
    if (seg.op === "equal") return esc(seg.text);
    const cls = seg.op === "insert" ? "seg-insert" : "seg-delete";
    return `<span class="${cls}">${esc(seg.text)}</span>`;
  }).join("");
  $("diff-panel").innerHTML = `
    <div class="diff-box"><strong>相对旧版本差异</strong>（新增 ${diff.added} 字 / 删除 ${diff.removed} 字）
    <div>${html}</div></div>`;
}

function renderWorkspace(liveCheck) {
  if (!state.article) return;
  renderTabs();
  const summary = activeSummary();
  const draft = draftFor(state.activeLength);
  const hasDraft = draft != null && draft !== summary.content;

  renderMeta(summary, hasDraft);
  const editor = $("summary-editor");
  editor.value = hasDraft ? draft : summary.content;
  editor.disabled = summary.locked;
  renderChecks(liveCheck);
  renderDiff(summary);

  const lockBtn = $("toggle-lock");
  lockBtn.textContent = summary.locked ? "解锁版本" : "锁定版本";
  lockBtn.className = summary.locked ? "primary" : "";
  $("regenerate").disabled = summary.locked;
  $("save-edit").disabled = summary.locked || !hasDraft;
  $("discard-edit").disabled = !hasDraft;
}

function switchLength(length) {
  persistCurrentDraft();
  state.activeLength = length;
  renderWorkspace();
}

// 输入过程中只刷新按钮可用性与标签角标，避免重建 textarea 导致光标跳回开头。
function updateEditButtons() {
  const summary = activeSummary();
  if (!summary) return;
  const draft = draftFor(state.activeLength);
  const hasDraft = draft != null && draft !== summary.content;
  $("save-edit").disabled = summary.locked || !hasDraft;
  $("discard-edit").disabled = !hasDraft;
  renderTabs();
}

function persistCurrentDraft() {
  const summary = activeSummary();
  if (!summary) return;
  const value = $("summary-editor").value;
  if (value === summary.content) {
    delete state.drafts[state.activeLength];
  } else {
    state.drafts[state.activeLength] = value;
  }
  saveDrafts();
}

function setView(view) {
  persistCurrentDraft();
  state.view = view;
  document.querySelectorAll(".view-btn").forEach((btn) =>
    btn.classList.toggle("active", btn.dataset.view === view));
  document.querySelectorAll(".view").forEach((panel) =>
    panel.classList.toggle("active", panel.id === `view-${view}`));
  if (view === "compare") loadCompare();
  if (view === "activity") loadActivity();
}

function markSourceDirty() {
  $("source-status").textContent = "有未保存修改";
  $("source-status").className = "badge warn";
}

function syncSourcePanel() {
  $("title-input").value = state.article.title;
  $("body-input").value = state.article.body;
  $("source-status").textContent = "未修改";
  $("source-status").className = "badge muted";
}

function lengthOptions(selected) {
  return LENGTHS.map((item) =>
    `<option value="${item.id}" ${item.id === selected ? "selected" : ""}>${item.label}</option>`
  ).join("");
}

async function loadCompare() {
  const left = $("compare-left").value || "short";
  const right = $("compare-right").value || "standard";
  if (!$("compare-left").options.length) {
    $("compare-left").innerHTML = lengthOptions("short");
    $("compare-right").innerHTML = lengthOptions("standard");
  }
  const view = await api(`/api/compare?left=${left}&right=${right}`);
  const diffHtml = view.leftToRight.segments.map((seg) => {
    if (seg.op === "equal") return esc(seg.text);
    const cls = seg.op === "insert" ? "seg-insert" : "seg-delete";
    const prefix = seg.op === "insert" ? "＋" : "－";
    return `<span class="${cls}">${prefix}${esc(seg.text)}</span>`;
  }).join("");
  $("compare-content").innerHTML = `
    <div class="compare-grid">
      <div>
        <h3>${esc(labelOf(view.leftLength))}
          ${view.left.locked ? '<span class="badge lock">已锁定</span>' : ""}
          ${view.left.stale ? '<span class="badge warn">过期</span>' : ""}</h3>
        <div class="compare-col">${esc(view.left.content)}</div>
      </div>
      <div>
        <h3>${esc(labelOf(view.rightLength))}
          ${view.right.locked ? '<span class="badge lock">已锁定</span>' : ""}
          ${view.right.stale ? '<span class="badge warn">过期</span>' : ""}</h3>
        <div class="compare-col">${esc(view.right.content)}</div>
      </div>
    </div>
    <div class="diff-box"><strong>左 → 右 字符级差异</strong><div>${diffHtml}</div></div>`;
}

function labelOf(id) {
  return LENGTHS.find((item) => item.id === id)?.label || id;
}

async function loadActivity() {
  const operations = await api("/api/operations");
  $("activity-list").innerHTML = operations.slice().reverse().map((op) => `
    <li>
      <span><strong>${esc(op.message)}</strong>${op.length ? ` · ${esc(labelOf(op.length))}` : ""}</span>
      <time>${esc(op.at.replace("T", " ").replace("Z", " UTC"))}</time>
    </li>`).join("") || `<li><span>暂无操作</span></li>`;
}

function bindEvents() {
  document.querySelectorAll(".view-btn").forEach((btn) =>
    btn.addEventListener("click", () => setView(btn.dataset.view)));

  ["title-input", "body-input"].forEach((id) =>
    $(id).addEventListener("input", markSourceDirty));

  $("save-body").addEventListener("click", async () => {
    persistCurrentDraft();
    try {
      state.article = await api("/api/article/body", {
        method: "PUT",
        body: JSON.stringify({
          title: $("title-input").value,
          body: $("body-input").value,
        }),
      });
      reconcileDrafts();
      syncSourcePanel();
      renderWorkspace();
      toast("正文已保存，未锁定摘要已重算");
    } catch (err) {
      toast(err.message);
    }
  });

  $("reset-body").addEventListener("click", syncSourcePanel);

  $("summary-editor").addEventListener("input", () => {
    persistCurrentDraft();
    updateEditButtons();
    scheduleRecheck();
  });

  $("regenerate").addEventListener("click", async () => {
    try {
      state.article = await api(`/api/summaries/${state.activeLength}/regenerate`, {
        method: "POST",
        body: JSON.stringify({ force: false }),
      });
      delete state.drafts[state.activeLength];
      saveDrafts();
      renderWorkspace();
      toast("已重新生成并完成双重检查");
    } catch (err) {
      toast(err.message);
    }
  });

  $("toggle-lock").addEventListener("click", async () => {
    const summary = activeSummary();
    try {
      state.article = await api(`/api/summaries/${state.activeLength}/lock`, {
        method: "POST",
        body: JSON.stringify({ locked: !summary.locked }),
      });
      renderWorkspace();
      toast(summary.locked ? "版本已解锁" : "版本已锁定，正文更新时不会重算");
    } catch (err) {
      toast(err.message);
    }
  });

  $("save-edit").addEventListener("click", async () => {
    try {
      state.article = await api(`/api/summaries/${state.activeLength}/edit`, {
        method: "PUT",
        body: JSON.stringify({ content: $("summary-editor").value }),
      });
      delete state.drafts[state.activeLength];
      saveDrafts();
      renderWorkspace();
      toast("编辑已保存，事实与引用检查已更新");
    } catch (err) {
      toast(err.message);
    }
  });

  $("discard-edit").addEventListener("click", () => {
    delete state.drafts[state.activeLength];
    saveDrafts();
    renderWorkspace();
  });

  ["compare-left", "compare-right"].forEach((id) =>
    $(id).addEventListener("change", loadCompare));
  $("refresh-log").addEventListener("click", loadActivity);
}

function reconcileDrafts() {
  for (const length of Object.keys(state.drafts)) {
    const summary = state.article.summaries[length];
    if (summary && !summary.locked && summary.stale === false && state.drafts[length] === summary.content) {
      delete state.drafts[length];
    }
  }
  saveDrafts();
}

function scheduleRecheck() {
  clearTimeout(state.recheckTimer);
  const summary = activeSummary();
  if (!summary || summary.locked) return;
  state.recheckTimer = setTimeout(async () => {
    const requestedLength = state.activeLength;
    try {
      const live = await api(`/api/summaries/${state.activeLength}/recheck`, {
        method: "POST",
        body: JSON.stringify({ content: $("summary-editor").value }),
      });
      if (state.view === "workspace" && state.activeLength === requestedLength) {
        renderChecks(live);
      }
    } catch {
      /* 实时检查失败时保留上次结果 */
    }
  }, 450);
}

async function init() {
  state.article = await api("/api/article");
  bindEvents();
  syncSourcePanel();
  renderWorkspace();
}

init().catch((err) => toast(err.message));
