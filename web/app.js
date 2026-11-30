"use strict";

const STATUS_META = {
  pending: { label: "待复核", className: "status-pending", short: "待" },
  reopened: { label: "结论已重开", className: "status-reopened", short: "开" },
  confirmed: { label: "已确认冲突", className: "status-confirmed", short: "确" },
  merged: { label: "重复项已合并", className: "status-merged", short: "并" },
  false_positive: { label: "误报已排除", className: "status-false_positive", short: "误" },
};

const ACTION_META = {
  confirm: {
    title: "确认存在冲突",
    kicker: "CONFIRM CONFLICT",
    description: "确认这段主题配对构成实际冲突，并将人工结论写入记录。系统不会因此选定优先来源。",
    submit: "确认并写入记录",
  },
  merge: {
    title: "合并重复项",
    kicker: "MERGE DUPLICATE",
    description: "当这段配对属于重复收录或同一事实的不同记录时，可记录为“重复项已合并”。双方原文仍会完整保留。",
    submit: "记录为重复项",
  },
  false_positive: {
    title: "标记为误报",
    kicker: "FALSE POSITIVE",
    description: "当双方表述可以同时成立、并不构成事实矛盾时，可标记为误报。后续来源更新仍会重新打开复核。",
    submit: "记录为误报",
  },
};

const app = {
  data: null,
  filter: "all",
  search: "",
  pendingAction: null,
  loading: false,
};

const $ = (selector, scope = document) => scope.querySelector(selector);
const $$ = (selector, scope = document) => Array.from(scope.querySelectorAll(selector));

function escapeHTML(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

function formatDate(value, includeTime = true) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return escapeHTML(value);
  const parts = new Intl.DateTimeFormat("zh-CN", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: includeTime ? "2-digit" : undefined,
    minute: includeTime ? "2-digit" : undefined,
    hour12: false,
  }).formatToParts(date);
  const get = (type) => parts.find((part) => part.type === type)?.value ?? "";
  const base = `${get("year")}.${get("month")}.${get("day")}`;
  return includeTime ? `${base} ${get("hour")}:${get("minute")}` : base;
}

function timeAgo(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  const seconds = Math.round((date.getTime() - Date.now()) / 1000);
  const ranges = [
    ["year", 31536000],
    ["month", 2592000],
    ["day", 86400],
    ["hour", 3600],
    ["minute", 60],
  ];
  const formatter = new Intl.RelativeTimeFormat("zh-CN", { numeric: "auto" });
  for (const [unit, size] of ranges) {
    if (Math.abs(seconds) >= size) {
      return formatter.format(Math.round(seconds / size), unit);
    }
  }
  return "刚刚";
}

function statusBadge(status) {
  const meta = STATUS_META[status] || STATUS_META.pending;
  return `<span class="status-badge ${meta.className}">${meta.label}</span>`;
}

function statusName(status) {
  return (STATUS_META[status] || STATUS_META.pending).label;
}

function authorityBars(value) {
  return `<span class="authority-bars" aria-hidden="true">${[1, 2, 3, 4, 5]
    .map((level) => `<i class="${level <= value ? "on" : ""}"></i>`)
    .join("")}</span>`;
}

function priorityBars(value) {
  return `<span class="priority-bars" aria-hidden="true">${[1, 2, 3, 4, 5]
    .map((level) => `<i class="${level <= value ? "on" : ""}"></i>`)
    .join("")}</span>`;
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    ...options,
  });
  const text = await response.text();
  let payload = {};
  if (text) {
    try {
      payload = JSON.parse(text);
    } catch {
      payload = { error: { message: text } };
    }
  }
  if (!response.ok) {
    throw new Error(payload.error?.message || `请求失败（${response.status}）`);
  }
  return payload;
}

async function refresh({ quiet = false } = {}) {
  try {
    app.data = await api("/api/state");
    renderAll();
    if (!quiet) {
      setConnectionState(true);
    }
  } catch (error) {
    setConnectionState(false);
    showToast("载入失败", error.message, "error");
  }
}

function setConnectionState(connected) {
  const label = $("#modelLabel");
  const pill = $("#modelPill");
  label.textContent = connected ? "本地 Mock 就绪" : "本地 Mock 断开";
  pill.classList.toggle("is-offline", !connected);
}

function renderAll() {
  if (!app.data) return;
  renderStats();
  renderModel();
  renderFilterCounts();
  renderConflicts();
  renderActivity();
  if ($("#docsDialog").open) renderDocuments();
}

function renderStats() {
  const stats = app.data.stats;
  $("#statActive").textContent = stats.active;
  $("#statPending").textContent = stats.pending;
  $("#statReopened").textContent = stats.reopened;
  $("#statConfirmed").textContent = stats.confirmed;
  $("#statClosed").textContent = stats.merged + stats.falsePositive;
  $("#statMerged").textContent = stats.merged;
  $("#statFalse").textContent = stats.falsePositive;
  $("#statDocuments").textContent = stats.documents;
  $("#statVersions").textContent = stats.versions;
  $("#documentCount").textContent = stats.documents;
}

function renderModel() {
  const model = app.data.model;
  $("#modelVersion").textContent = `${model.mode} ${model.version}`;
  $("#modelChecked").textContent = formatDate(model.checkedAt);
  $("#checkedAt").textContent = `上次检查 ${formatDate(model.checkedAt)}`;
  $("#queueBasis").textContent = app.data.queueBasis;
}

function matchesFilter(conflict) {
  if (app.filter === "active") {
    return conflict.status === "pending" || conflict.status === "reopened";
  }
  if (app.filter === "confirmed") return conflict.status === "confirmed";
  if (app.filter === "closed") {
    return conflict.status === "merged" || conflict.status === "false_positive";
  }
  return true;
}

function matchesSearch(conflict) {
  if (!app.search) return true;
  const haystack = [
    conflict.topic,
    conflict.left.title,
    conflict.left.source,
    conflict.left.text,
    conflict.right.title,
    conflict.right.source,
    conflict.right.text,
    conflict.modelReason,
  ]
    .join(" ")
    .toLowerCase();
  return haystack.includes(app.search.toLowerCase());
}

function renderFilterCounts() {
  const conflicts = app.data.conflicts;
  const counts = {
    all: conflicts.length,
    active: conflicts.filter((item) => ["pending", "reopened"].includes(item.status)).length,
    confirmed: conflicts.filter((item) => item.status === "confirmed").length,
    closed: conflicts.filter((item) => ["merged", "false_positive"].includes(item.status)).length,
  };
  $$("[data-count]").forEach((element) => {
    element.textContent = counts[element.dataset.count] ?? 0;
  });
  $$("#filters .filter").forEach((button) => {
    button.classList.toggle("is-active", button.dataset.filter === app.filter);
  });
}

function renderActivity() {
  const activity = app.data.activity;
  const total = app.data.conflicts.reduce((sum, conflict) => sum + conflict.history.length, 0);
  $("#historyCount").textContent = `${total} 条记录`;
  if (!activity.length) {
    $("#activityList").innerHTML = `<div class="activity-empty">暂无处理记录</div>`;
    return;
  }
  $("#activityList").innerHTML = activity
    .map(
      (item) => `
      <button class="activity-item" type="button" data-history-id="${escapeHTML(item.conflictId)}">
        <strong>${escapeHTML(item.topic)} · ${escapeHTML(item.event.label)}</strong>
        <p>${escapeHTML(item.event.actor)}${item.event.note ? ` · ${escapeHTML(item.event.note)}` : ""}</p>
        <time datetime="${escapeHTML(item.event.at)}">${formatDate(item.event.at)}</time>
      </button>`,
    )
    .join("");
}

function renderConflicts() {
  const visible = app.data.conflicts.filter(
    (conflict) => matchesFilter(conflict) && matchesSearch(conflict),
  );
  const list = $("#conflictList");
  const empty = $("#emptyState");

  if (!visible.length) {
    list.innerHTML = "";
    empty.hidden = false;
    return;
  }
  empty.hidden = true;
  list.innerHTML = visible.map((conflict, index) => conflictTemplate(conflict, index)).join("");
}

function conflictTemplate(conflict, index) {
  const latest = conflict.history[conflict.history.length - 1];
  const status = STATUS_META[conflict.status] || STATUS_META.pending;
  const reopenedClass = conflict.status === "reopened" ? " is-reopened" : "";
  const actionButtons = [
    conflict.status !== "confirmed"
      ? `<button class="conflict-action confirm" type="button" data-action="confirm" data-conflict-id="${escapeHTML(conflict.id)}">确认冲突</button>`
      : "",
    conflict.status !== "merged"
      ? `<button class="conflict-action merge" type="button" data-action="merge" data-conflict-id="${escapeHTML(conflict.id)}">合并重复</button>`
      : "",
    conflict.status !== "false_positive"
      ? `<button class="conflict-action false-positive" type="button" data-action="false_positive" data-conflict-id="${escapeHTML(conflict.id)}">标记误报</button>`
      : "",
  ].join("");

  return `
    <article class="conflict-card${reopenedClass}" data-conflict-id="${escapeHTML(conflict.id)}">
      <div class="card-head">
        <div class="topic-index">${String(index + 1).padStart(2, "0")}</div>
        <div class="topic-main">
          <div class="topic-line">
            <h3>${escapeHTML(conflict.topic)}</h3>
            <span class="status-badge ${status.className}">${status.label}</span>
          </div>
          <div class="topic-meta">
            <span>主题配对</span><i></i>
            <span>${escapeHTML(conflict.id.toUpperCase())}</span><i></i>
            <span>配对置信度 ${conflict.confidence}%</span>
          </div>
        </div>
        <div class="queue-priority" title="来源权威度仅用于复核排序">
          <span>来源权威度</span>
          <strong>${priorityBars(conflict.queuePriority)} ${conflict.queuePriority}/5</strong>
        </div>
      </div>
      <div class="evidence-grid">
        ${evidenceTemplate(conflict.left, "left", "证据 A")}
        <div class="compare-axis" aria-hidden="true">
          <span>对照</span><i></i><small>不裁决</small>
        </div>
        ${evidenceTemplate(conflict.right, "right", "证据 B")}
      </div>
      <div class="model-basis">
        <strong>仅配对</strong>
        <span>${escapeHTML(conflict.modelReason)}</span>
      </div>
      <div class="card-foot">
        <div class="latest-event">
          <div class="latest-event-label">最新 · ${escapeHTML(latest?.label || "等待处理")}</div>
          <p>${escapeHTML(latest?.actor || "系统")} · ${timeAgo(latest?.at)}${latest?.note ? ` · ${escapeHTML(latest.note)}` : ""}</p>
        </div>
        <div class="card-actions">
          ${actionButtons}
          <button class="history-button" type="button" data-history-id="${escapeHTML(conflict.id)}">
            处理记录 <span class="record-count">${conflict.history.length}</span>
          </button>
        </div>
      </div>
    </article>`;
}

function evidenceTemplate(claim, side, label) {
  return `
    <article class="evidence ${side}">
      <div class="evidence-source">
        <div class="source-owner">
          <strong>${escapeHTML(claim.source)}</strong>
          <span>${escapeHTML(claim.title)}</span>
        </div>
        <span class="version-tag">v${claim.version}</span>
      </div>
      <blockquote>${escapeHTML(claim.text)}</blockquote>
      <div class="evidence-foot">
        <div class="authority" title="${escapeHTML(claim.authorityLabel)}">
          ${authorityBars(claim.authority)}
          <strong>${claim.authority}/5</strong>
          <span>${escapeHTML(claim.authorityLabel)}</span>
        </div>
        <time class="evidence-time" datetime="${escapeHTML(claim.updatedAt)}">${formatDate(claim.updatedAt)}</time>
      </div>
      <span class="visually-hidden">${label}</span>
    </article>`;
}

function renderDocuments() {
  if (!app.data) return;
  const documents = app.data.documents;
  $("#docsTotal").textContent = `${documents.length} 份资料 · ${app.data.stats.versions} 个版本`;
  $("#docsList").innerHTML = documents
    .map(
      (document) => `
      <article class="doc-card">
        <div class="doc-main">
          <div class="doc-title-row">
            <h3>${escapeHTML(document.title)}</h3>
            <span class="doc-version">v${document.currentVersion}</span>
          </div>
          <div class="doc-meta">
            <span>${escapeHTML(document.source)}</span> ·
            <span>${escapeHTML(document.topic)}</span> ·
            更新于 ${formatDate(document.updatedAt)}
          </div>
          <p class="doc-excerpt">${escapeHTML(document.text)}</p>
        </div>
        <div class="doc-actions">
          <div class="doc-authority" title="来源权威度">
            ${authorityBars(document.authority)}
            <span>${document.authority}/5</span>
          </div>
          <button class="update-doc-button" type="button" data-update-doc="${escapeHTML(document.id)}">
            更新版本
          </button>
        </div>
      </article>`,
    )
    .join("");
}

function findConflict(id) {
  return app.data?.conflicts.find((conflict) => conflict.id === id);
}

function openDialog(id) {
  const dialog = document.getElementById(id);
  if (dialog && !dialog.open) dialog.showModal();
}

function closeDialog(id) {
  const dialog = document.getElementById(id);
  if (dialog?.open) dialog.close();
}

function openActionDialog(conflictId, action) {
  const conflict = findConflict(conflictId);
  const meta = ACTION_META[action];
  if (!conflict || !meta) return;
  app.pendingAction = { conflictId, action };
  $("#actionConflictId").value = conflictId;
  $("#actionType").value = action;
  $("#actionKicker").textContent = meta.kicker;
  $("#actionTitle").textContent = meta.title;
  $("#actionDescription").textContent = meta.description;
  $("#actionSubmit").textContent = meta.submit;
  $("#actionNote").value = "";
  $("#actionTopic").innerHTML = `${escapeHTML(conflict.topic)} ${statusBadge(conflict.status)}`;
  $("#actionCompare").innerHTML = [conflict.left, conflict.right]
    .map(
      (claim, index) => `
      <div class="action-source">
        <span>${index === 0 ? "EVIDENCE A" : "EVIDENCE B"}</span>
        <strong>${escapeHTML(claim.source)} · v${claim.version} · ${claim.authority}/5</strong>
        <p>${escapeHTML(claim.text)}</p>
      </div>`,
    )
    .join("");
  openDialog("actionDialog");
}

async function submitAction(event) {
  event.preventDefault();
  if (!app.pendingAction || app.loading) return;
  const submit = $("#actionSubmit");
  const originalLabel = submit.textContent;
  submit.disabled = true;
  submit.textContent = "正在写入…";
  try {
    const action = $("#actionType").value;
    const conflictId = $("#actionConflictId").value;
    await api(`/api/conflicts/${encodeURIComponent(conflictId)}/actions`, {
      method: "POST",
      body: JSON.stringify({ action, note: $("#actionNote").value.trim() }),
    });
    closeDialog("actionDialog");
    showToast("处理记录已写入", `${ACTION_META[action].title} · 来源更新后仍会重新打开`, "success");
    await refresh({ quiet: true });
  } catch (error) {
    showToast("处理失败", error.message, "error");
  } finally {
    submit.disabled = false;
    submit.textContent = originalLabel;
    app.pendingAction = null;
  }
}

function openHistory(conflictId) {
  const conflict = findConflict(conflictId);
  if (!conflict) return;
  $("#historyTitle").textContent = "处理记录";
  $("#historySummary").innerHTML = `
    <div class="history-summary-topic">
      <strong>${escapeHTML(conflict.topic)}</strong>
      <span>${escapeHTML(conflict.id.toUpperCase())} · ${conflict.history.length} 次记录</span>
    </div>
    ${statusBadge(conflict.status)}`;
  $("#historyTimeline").innerHTML = conflict.history.map(historyEventTemplate).join("");
  openDialog("historyDialog");
}

function historyEventTemplate(event) {
  const short = (STATUS_META[event.toStatus] || {}).short || "系";
  const nodeClass = ["confirmed", "reopened", "false_positive", "merged"].includes(event.toStatus)
    ? event.toStatus
    : "";
  const flow = event.fromStatus
    ? `<span class="event-status-flow">${statusName(event.fromStatus)} → ${statusName(event.toStatus)}</span>`
    : `<span class="event-status-flow">创建 → ${statusName(event.toStatus)}</span>`;
  return `
    <article class="timeline-item">
      <div class="event-node ${nodeClass}">${short}</div>
      <div class="event-body">
        <div class="event-top">
          <strong>${escapeHTML(event.label)}</strong>
          <time datetime="${escapeHTML(event.at)}">${formatDate(event.at)}</time>
          <span class="event-actor">${escapeHTML(event.actor)}</span>
        </div>
        ${event.detail ? `<p>${escapeHTML(event.detail)}</p>` : ""}
        ${event.note ? `<div class="event-note">${escapeHTML(event.note)}</div>` : ""}
        ${flow}
      </div>
    </article>`;
}

function openDocuments() {
  renderDocuments();
  openDialog("docsDialog");
}

function openUpdateDialog(documentId) {
  const document = app.data?.documents.find((item) => item.id === documentId);
  if (!document) return;
  closeDialog("docsDialog");
  $("#updateDocumentId").value = document.id;
  $("#updateContext").innerHTML = `
    <strong>${escapeHTML(document.title)}</strong>
    <span>当前 v${document.currentVersion} · ${escapeHTML(document.source)}</span>`;
  $("#updateTopic").value = document.topic;
  $("#updateSource").value = document.source;
  $("#updateAuthority").value = String(document.authority);
  $("#updateText").value = document.text;
  $("#updateNote").value = "";
  openDialog("updateDialog");
}

async function submitDocumentUpdate(event) {
  event.preventDefault();
  if (app.loading) return;
  const submit = $("#updateSubmit");
  const documentId = $("#updateDocumentId").value;
  submit.disabled = true;
  submit.textContent = "保存并检查中…";
  try {
    const result = await api(`/api/documents/${encodeURIComponent(documentId)}/versions`, {
      method: "POST",
      body: JSON.stringify({
        topic: $("#updateTopic").value.trim(),
        source: $("#updateSource").value.trim(),
        authority: Number($("#updateAuthority").value),
        text: $("#updateText").value.trim(),
        note: $("#updateNote").value.trim(),
      }),
    });
    closeDialog("updateDialog");
    const check = result.check || {};
    const changes = [];
    if (check.reopened) changes.push(`${check.reopened} 个已处理结论重新打开`);
    if (check.created) changes.push(`新增 ${check.created} 个配对`);
    showToast(
      `资料已更新至 v${result.document.currentVersion}`,
      changes.length ? `检查完成：${changes.join("，")}` : "检查完成，关联结论已刷新",
      "success",
    );
    await refresh({ quiet: true });
  } catch (error) {
    showToast("版本更新失败", error.message, "error");
  } finally {
    submit.disabled = false;
    submit.textContent = "保存并重新检查";
  }
}

async function runCheck() {
  const button = $("#checkButton");
  const label = $(".button-label", button);
  if (button.disabled) return;
  button.disabled = true;
  label.textContent = "检查中…";
  try {
    const result = await api("/api/check", { method: "POST", body: "{}" });
    const parts = [];
    if (result.created) parts.push(`新增 ${result.created} 个候选`);
    if (result.updated) parts.push(`刷新 ${result.updated} 个配对`);
    if (result.reopened) parts.push(`重新打开 ${result.reopened} 个结论`);
    showToast(
      "检查完成",
      parts.length ? parts.join("，") : `已对照 ${result.pairs} 个主题配对，没有新的版本变化`,
      "success",
    );
    await refresh({ quiet: true });
  } catch (error) {
    showToast("检查失败", error.message, "error");
  } finally {
    button.disabled = false;
    label.textContent = "重新检查";
  }
}

function showToast(title, message, type = "success") {
  const toast = document.createElement("div");
  toast.className = `toast ${type}`;
  toast.innerHTML = `<div><strong>${escapeHTML(title)}</strong><p>${escapeHTML(message)}</p></div>`;
  $("#toastStack").append(toast);
  window.setTimeout(() => {
    toast.style.opacity = "0";
    toast.style.transform = "translateY(6px)";
    window.setTimeout(() => toast.remove(), 200);
  }, 4500);
}

function bindEvents() {
  $("#checkButton").addEventListener("click", runCheck);
  $("#openDocsButton").addEventListener("click", openDocuments);
  $("#actionForm").addEventListener("submit", submitAction);
  $("#updateForm").addEventListener("submit", submitDocumentUpdate);

  $("#searchInput").addEventListener("input", (event) => {
    app.search = event.target.value.trim();
    renderConflicts();
  });

  $("#filters").addEventListener("click", (event) => {
    const button = event.target.closest("[data-filter]");
    if (!button) return;
    app.filter = button.dataset.filter;
    renderFilterCounts();
    renderConflicts();
  });

  document.addEventListener("click", (event) => {
    const close = event.target.closest("[data-close]");
    if (close) {
      closeDialog(close.dataset.close);
      return;
    }

    const update = event.target.closest("[data-update-doc]");
    if (update) {
      openUpdateDialog(update.dataset.updateDoc);
      return;
    }

    const history = event.target.closest("[data-history-id]");
    if (history) {
      openHistory(history.dataset.historyId);
      return;
    }

    const action = event.target.closest("[data-action]");
    if (action) {
      openActionDialog(action.dataset.conflictId, action.dataset.action);
    }
  });

  $$("dialog").forEach((dialog) => {
    dialog.addEventListener("click", (event) => {
      const rect = dialog.getBoundingClientRect();
      const outside =
        event.clientX < rect.left ||
        event.clientX > rect.right ||
        event.clientY < rect.top ||
        event.clientY > rect.bottom;
      if (event.target === dialog && outside) dialog.close();
    });
  });
}

function init() {
  bindEvents();
  refresh();
}

init();
