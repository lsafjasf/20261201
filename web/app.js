const state = {
  meta: null,
  articles: [],
  currentId: null,
  detail: null,
  editorAttachments: [],
  dirty: { content: false, attachments: false },
  filter: "open",
  historyOpen: false,
  ignoreFinding: null,
};

const severityLabels = { blocking: "阻断", advisory: "建议" };
const statusLabels = { open: "待处理", ignored: "已忽略", resolved: "已解决" };
const channelLabels = { content: "正文", attachments: "附件" };
const triggerLabels = {
  initial: "首次检查",
  content_update: "仅重查正文",
  attachment_update: "仅重查附件",
  content_and_attachment_update: "重查正文与附件",
  type_or_version_update: "切换类型与规则版本",
  manual_review: "手动重查",
  manual_full_review: "全量重查",
};

const dateTimeFormatter = new Intl.DateTimeFormat("zh-CN", {
  month: "2-digit",
  day: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
});

const dateFormatter = new Intl.DateTimeFormat("zh-CN", {
  year: "numeric",
  month: "2-digit",
  day: "2-digit",
});

const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];

function escapeHTML(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

function formatDateTime(value) {
  if (!value) return "尚未检查";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? "时间未知" : dateTimeFormatter.format(date);
}

function formatDate(value) {
  if (!value) return "—";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? "—" : dateFormatter.format(date);
}

function fileExtension(name) {
  const parts = String(name || "").split(".");
  return parts.length > 1 ? parts.pop().toLowerCase() : "";
}

function ruleNameMap() {
  const map = new Map();
  for (const version of state.meta?.ruleVersions ?? []) {
    for (const rule of version.rules ?? []) {
      map.set(rule.id, rule);
    }
  }
  return map;
}

function setLoading(loading) {
  $(".loading-mask").hidden = !loading;
  $("#save-review-button").disabled = loading;
  $("#full-review-button").disabled = loading;
}

function toast(message, type = "success") {
  const node = document.createElement("div");
  node.className = `toast ${type === "error" ? "error" : ""}`;
  node.textContent = message;
  $("#toast-stack").append(node);
  setTimeout(() => {
    node.style.opacity = "0";
    setTimeout(() => node.remove(), 220);
  }, 3600);
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    ...options,
  });
  let payload = null;
  try {
    payload = await response.json();
  } catch {
    payload = null;
  }
  if (!response.ok) {
    throw new Error(payload?.error?.message || `请求失败（${response.status}）`);
  }
  return payload;
}

function updateSummaryFromDetail() {
  if (!state.detail) return;
  const summary = state.articles.find((item) => item.id === state.detail.article.id);
  if (!summary) return;
  summary.title = state.detail.article.title;
  summary.type = state.detail.article.type;
  summary.typeLabel = state.detail.typeLabel;
  summary.ruleVersionId = state.detail.ruleVersion.id;
  summary.updatedAt = state.detail.article.updatedAt;
  summary.stats = state.detail.stats;
  summary.latestRunId = state.detail.article.latestRunId;
}

async function refreshArticleList() {
  const payload = await api("/api/articles");
  state.articles = payload.articles ?? [];
  renderArticleList();
}

async function initialize() {
  $("#current-date").textContent = dateFormatter.format(new Date());
  try {
    const [meta, list] = await Promise.all([api("/api/meta"), api("/api/articles")]);
    state.meta = meta;
    state.articles = list.articles ?? [];
    $("#model-label").textContent = `${meta.model.name} · ${meta.model.version}`;
    populateTypeSelects();
    renderRules();
    renderArticleList();
    if (state.articles.length > 0) {
      await loadArticle(state.articles[0].id, true);
    }
  } catch (error) {
    toast(error.message, "error");
  }
}

function populateTypeSelects() {
  const options = (state.meta?.articleTypes ?? [])
    .map((type) => `<option value="${escapeHTML(type.type)}">${escapeHTML(type.label)} · 规则 v${type.version}</option>`)
    .join("");
  $("#article-type").innerHTML = options;
  $("#new-article-type").innerHTML = options;
}

function renderArticleList() {
  $("#article-count").textContent = `${state.articles.length} 篇`;
  const list = $("#article-list");
  if (state.articles.length === 0) {
    list.innerHTML = `<div class="findings-empty">还没有稿件</div>`;
    return;
  }
  list.innerHTML = state.articles.map((article) => {
    const blocker = article.stats?.blockingOpen ?? 0;
    const advisory = article.stats?.advisoryOpen ?? 0;
    return `
      <button class="article-item ${article.id === state.currentId ? "active" : ""}"
              type="button" data-article-id="${escapeHTML(article.id)}">
        <span class="article-item-title">${escapeHTML(article.title)}</span>
        <span class="article-item-meta">
          <span class="mini-type">${escapeHTML(article.typeLabel)}</span>
          <span>v${escapeHTML(ruleVersionNumber(article.ruleVersionId))}</span>
          ${blocker > 0 ? `<span class="mini-count blocking">● ${blocker} 阻断</span>` : ""}
          ${blocker === 0 && advisory > 0 ? `<span class="mini-count">○ ${advisory} 建议</span>` : ""}
        </span>
      </button>`;
  }).join("");
}

function ruleVersionNumber(versionId) {
  const version = state.meta?.ruleVersions?.find((item) => item.id === versionId);
  return version?.version ?? "?";
}

async function loadArticle(id, syncEditor = true) {
  if (state.dirty.content || state.dirty.attachments) {
    if (!window.confirm("当前稿件有未保存的修改，切换后会丢失。确定继续吗？")) {
      return;
    }
  }
  setLoading(true);
  try {
    const detail = await api(`/api/articles/${encodeURIComponent(id)}`);
    state.currentId = id;
    applyDetail(detail, syncEditor);
    renderArticleList();
  } catch (error) {
    toast(error.message, "error");
  } finally {
    setLoading(false);
  }
}

function applyDetail(detail, syncEditor) {
  state.detail = detail;
  state.currentId = detail.article.id;
  if (syncEditor) {
    $("#article-title").value = detail.article.title;
    $("#article-type").value = detail.article.type;
    $("#article-body").value = detail.article.body;
    state.editorAttachments = structuredClone(detail.article.attachments ?? []);
    state.dirty = { content: false, attachments: false };
  }
  $("#empty-state").hidden = true;
  $("#article-view").hidden = false;
  renderArticleHeader();
  renderMetrics();
  renderConflicts();
  renderFindings();
  renderHistory();
  renderAttachments();
  updateDirtyUI();
  updateSummaryFromDetail();
}

function renderArticleHeader() {
  const detail = state.detail;
  const article = detail.article;
  $("#article-heading").textContent = article.title || "未命名稿件";
  $("#type-pill").textContent = detail.typeLabel;
  $("#version-pill").textContent = `规则 v${detail.ruleVersion.version} · ${detail.ruleVersion.id}`;
  $("#article-subline").textContent = `最近检查 ${formatDateTime(article.lastReviewed)} · 更新于 ${formatDateTime(article.updatedAt)}`;
  $("#decision-block").dataset.decision = detail.stats.decision;
  $("#decision-label").textContent = detail.stats.decisionLabel;
  $("#decision-note").textContent = detail.stats.decisionNote;
}

function renderMetrics() {
  const stats = state.detail.stats;
  $("#metric-blocking").textContent = stats.blockingOpen;
  $("#metric-advisory").textContent = stats.advisoryOpen;
  $("#metric-ignored").textContent = stats.ignored;
  $("#metric-resolved").textContent = stats.resolved;
}

function renderConflicts() {
  const conflicts = state.detail.article.conflicts ?? [];
  const rules = ruleNameMap();
  $("#conflict-stack").innerHTML = conflicts.map((conflict) => {
    const winner = rules.get(conflict.winnerRuleId);
    const losers = conflict.ruleIds
      .filter((id) => id !== conflict.winnerRuleId)
      .map((id) => rules.get(id)?.name || id)
      .join("、");
    return `
      <article class="conflict-card">
        <div class="conflict-top">
          <span class="conflict-title">${escapeHTML(conflict.title)}</span>
          <span class="priority-chip">P${conflict.winnerPriority}</span>
        </div>
        <p class="conflict-summary">
          优先执行「${escapeHTML(winner?.name || conflict.winnerRuleId)}」${losers ? `，低优先级建议：${escapeHTML(losers)}` : ""}。
        </p>
      </article>`;
  }).join("");
}

function filterFindings(findings) {
  switch (state.filter) {
    case "advisory":
      return findings.filter((item) => item.status === "open" && item.severity === "advisory");
    case "ignored":
      return findings.filter((item) => item.status === "ignored");
    case "resolved":
      return findings.filter((item) => item.status === "resolved");
    case "all":
      return findings;
    default:
      return findings.filter((item) => item.status === "open");
  }
}

function renderFindings() {
  const findings = state.detail.article.findings ?? [];
  const tabs = $("#finding-tabs");
  const counts = {
    open: findings.filter((item) => item.status === "open").length,
    advisory: findings.filter((item) => item.status === "open" && item.severity === "advisory").length,
    ignored: findings.filter((item) => item.status === "ignored").length,
    resolved: findings.filter((item) => item.status === "resolved").length,
    all: findings.length,
  };
  $$("button", tabs).forEach((button) => {
    const filter = button.dataset.filter;
    button.classList.toggle("active", filter === state.filter);
    const counter = $("span", button);
    if (counter) counter.textContent = counts[filter] ?? 0;
  });
  const headingMap = {
    open: "待处理问题",
    advisory: "建议问题",
    ignored: "已忽略问题",
    resolved: "已解决问题",
    all: "全部检查项",
  };
  $("#findings-heading").textContent = headingMap[state.filter];
  const items = filterFindings(findings);
  if (items.length === 0) {
    $("#findings-list").innerHTML = `<div class="findings-empty">当前分类没有检查项</div>`;
    return;
  }
  $("#findings-list").innerHTML = items.map(renderFindingCard).join("");
}

function renderFindingCard(finding) {
  const classes = [
    "finding-card",
    finding.severity,
    finding.status === "ignored" ? "is-ignored" : "",
    finding.status === "resolved" ? "is-resolved" : "",
    finding.conflictGroup && !finding.conflictWinner && finding.status === "open" ? "conflict-loser" : "",
  ].filter(Boolean).join(" ");
  const statusBadge = finding.status !== "open"
    ? `<span class="tiny-badge status">${escapeHTML(statusLabels[finding.status])}</span>`
    : "";
  const conflictBadge = !finding.conflictGroup
    ? ""
    : finding.conflictWinner
      ? `<span class="tiny-badge winner">冲突胜出 · P${finding.priority}</span>`
      : `<span class="tiny-badge loser">冲突低优先级 · P${finding.priority}</span>`;
  const action = finding.status === "open"
    ? `<button class="finding-action danger" type="button" data-action="ignore" data-finding-id="${escapeHTML(finding.id)}">忽略并记录理由</button>`
    : finding.status === "ignored"
      ? `<button class="finding-action" type="button" data-action="restore" data-finding-id="${escapeHTML(finding.id)}">撤销忽略</button>`
      : "";
  return `
    <article class="${classes}">
      <div class="finding-top">
        <div class="finding-title">
          <span class="severity-badge ${finding.severity}">${severityLabels[finding.severity]}</span>
          <span class="rule-name">${escapeHTML(finding.ruleName)}</span>
        </div>
        <div class="finding-flags">
          <span class="tiny-badge">P${finding.priority}</span>
          <span class="tiny-badge">${channelLabels[finding.channel] || escapeHTML(finding.channel)}</span>
          ${statusBadge}
          ${conflictBadge}
        </div>
      </div>
      <p class="finding-message">${escapeHTML(finding.message)}</p>
      <p class="finding-detail">${escapeHTML(finding.detail)}</p>
      ${finding.status === "ignored" ? `
        <div class="ignore-reason-box">
          <strong>忽略理由：</strong>${escapeHTML(finding.ignoreReason)}
          <br>${escapeHTML(finding.ignoredBy || "内容编辑")} · ${formatDateTime(finding.ignoredAt)}
        </div>` : ""}
      ${finding.status === "resolved" ? `
        <p class="resolved-note">重跑后保留已解决状态${finding.resolvedAt ? ` · ${formatDateTime(finding.resolvedAt)}` : ""}</p>` : ""}
      <div class="finding-footer">
        <span class="finding-time">最近检查 ${formatDateTime(finding.evaluatedAt)} · 首次 ${formatDateTime(finding.firstSeenAt)}</span>
        <div class="finding-actions">${action}</div>
      </div>
    </article>`;
}

function renderAttachments() {
  const items = state.editorAttachments ?? [];
  $("#attachment-count").textContent = `${items.length} 个`;
  if (items.length === 0) {
    $("#attachment-list").innerHTML = `<div class="attachment-empty">暂无附件。添加附件后，保存时只重查附件规则。</div>`;
    return;
  }
  $("#attachment-list").innerHTML = items.map((attachment) => {
    const extension = attachment.extension || fileExtension(attachment.name) || "file";
    return `
      <div class="attachment-item">
        <span class="attachment-icon">${escapeHTML(extension.slice(0, 4))}</span>
        <div class="attachment-info">
          <div class="attachment-name">${escapeHTML(attachment.name)}</div>
          <div class="attachment-meta">${attachment.sizeKB ? `${attachment.sizeKB} KB` : "大小未填写"} · ${escapeHTML(extension)}</div>
        </div>
        <button class="attachment-remove" type="button" data-remove-attachment="${escapeHTML(attachment.id)}" aria-label="移除附件">×</button>
      </div>`;
  }).join("");
}

function renderHistory() {
  const runs = state.detail.runs ?? [];
  const audits = state.detail.audits ?? [];
  $("#history-summary").textContent = `${runs.length} 次运行${audits.length ? ` · ${audits.length} 条记录` : ""}`;
  $("#history-toggle").setAttribute("aria-expanded", String(state.historyOpen));
  $("#history-body").hidden = !state.historyOpen;
  if (!state.historyOpen) return;
  const runItems = runs.map((run) => `
    <div class="run-item">
      <div class="run-trigger">${escapeHTML(triggerLabels[run.trigger] || run.trigger)}</div>
      <div class="run-time">${formatDateTime(run.startedAt)}</div>
      <div class="run-stats">
        <span class="run-channels">${run.channels.map((channel) => channelLabels[channel] || channel).join(" + ")}</span>
        · 执行 ${run.evaluatedRuleIds.length} 条规则
        · 新增 ${run.newFindings} · 解决 ${run.resolvedNow} · 保留 ${run.preserved}${run.reopened ? ` · 重开 ${run.reopened}` : ""}
        <br>当前：${run.stats.blockingOpen} 阻断 / ${run.stats.advisoryOpen} 建议 / ${run.stats.resolved} 已解决 / ${run.stats.ignored} 已忽略
      </div>
    </div>`).join("");
  const auditItems = audits.map((entry) => `
    <div class="audit-line">
      ${entry.action === "ignored" ? "忽略" : "撤销忽略"} · ${escapeHTML(entry.actor)} · ${formatDateTime(entry.createdAt)}
      <br>${escapeHTML(entry.reason)}
    </div>`).join("");
  $("#history-body").innerHTML = `
    ${runItems || `<div class="findings-empty">还没有检查运行记录</div>`}
    ${auditItems ? `<div class="run-item"><div class="run-trigger">审计记录</div><div class="run-stats">${auditItems}</div></div>` : ""}`;
}

function markDirty(kind) {
  if (kind === "content") state.dirty.content = true;
  if (kind === "attachments") state.dirty.attachments = true;
  if (kind === "type") {
    state.dirty.content = true;
    state.dirty.attachments = true;
  }
  updateDirtyUI();
}

function updateDirtyUI() {
  const dirty = state.dirty.content || state.dirty.attachments;
  const saveState = $("#save-state");
  saveState.textContent = dirty ? "有未保存修改" : "已保存";
  saveState.classList.toggle("dirty", dirty);
  const channels = [];
  if (state.dirty.content) channels.push("正文");
  if (state.dirty.attachments) channels.push("附件");
  const channelNote = $("#channel-note");
  channelNote.textContent = dirty ? `${channels.join(" + ")}待检查` : "未修改";
  channelNote.classList.toggle("dirty", dirty);
}

function collectArticlePayload() {
  return {
    title: $("#article-title").value.trim(),
    type: $("#article-type").value,
    body: $("#article-body").value,
    attachments: state.editorAttachments.map((attachment) => ({
      id: attachment.id?.startsWith("temp-") ? "" : attachment.id,
      name: attachment.name,
      sizeKB: Number(attachment.sizeKB) || 0,
      extension: attachment.extension || fileExtension(attachment.name),
      url: attachment.url || "",
    })),
  };
}

async function saveAndReview() {
  setLoading(true);
  try {
    const result = await api(`/api/articles/${encodeURIComponent(state.currentId)}`, {
      method: "PUT",
      body: JSON.stringify(collectArticlePayload()),
    });
    applyDetail(result.detail, true);
    await refreshArticleList();
    if (result.run) {
      const channelText = result.changedChannels.map((channel) => channelLabels[channel] || channel).join(" + ");
      toast(`${channelText}检查完成：新增 ${result.run.newFindings}，解决 ${result.run.resolvedNow}，保留 ${result.run.preserved}`);
    } else {
      toast("没有检测到稿件变更");
    }
    return true;
  } catch (error) {
    toast(error.message, "error");
    return false;
  } finally {
    setLoading(false);
  }
}

async function fullReview() {
  if (state.dirty.content || state.dirty.attachments) {
    const saved = await saveAndReview();
    if (!saved) return;
  }
  setLoading(true);
  try {
    const result = await api(`/api/articles/${encodeURIComponent(state.currentId)}/reviews`, {
      method: "POST",
      body: JSON.stringify({
        channels: ["content", "attachments"],
        trigger: "manual_full_review",
      }),
    });
    applyDetail(result.detail, true);
    await refreshArticleList();
    toast(`全量重跑完成：执行 ${result.run.evaluatedRuleIds.length} 条规则，解决 ${result.run.resolvedNow} 项`);
  } catch (error) {
    toast(error.message, "error");
  } finally {
    setLoading(false);
  }
}

function closeModal(id) {
  const dialog = document.getElementById(id);
  if (dialog?.open) dialog.close();
}

function bindEvents() {
  $("#article-list").addEventListener("click", (event) => {
    const button = event.target.closest("[data-article-id]");
    if (button) loadArticle(button.dataset.articleId, true);
  });

  $("#article-title").addEventListener("input", (event) => {
    markDirty("content");
    $("#article-heading").textContent = event.target.value.trim() || "未命名稿件";
  });
  $("#article-body").addEventListener("input", () => markDirty("content"));
  $("#article-type").addEventListener("change", () => markDirty("type"));
  $("#save-review-button").addEventListener("click", saveAndReview);
  $("#full-review-button").addEventListener("click", fullReview);
  $("#new-article-button").addEventListener("click", openNewArticleModal);

  $("#add-attachment-button").addEventListener("click", () => {
    $("#attachment-form").reset();
    $("#attachment-size").value = "256";
    $("#attachment-modal").showModal();
    setTimeout(() => $("#attachment-name").focus(), 50);
  });
  $("#attachment-form").addEventListener("submit", (event) => {
    event.preventDefault();
    const name = $("#attachment-name").value.trim();
    if (!name) return;
    const extensionInput = $("#attachment-extension").value.trim().replace(/^\./, "");
    state.editorAttachments.push({
      id: `temp-${crypto.randomUUID ? crypto.randomUUID() : Date.now()}`,
      name,
      extension: (extensionInput || fileExtension(name)).toLowerCase(),
      sizeKB: Math.max(0, Number($("#attachment-size").value) || 0),
      url: "",
    });
    closeModal("attachment-modal");
    renderAttachments();
    markDirty("attachments");
    toast("附件已加入草稿，保存后重查附件规则");
  });
  $("#attachment-list").addEventListener("click", (event) => {
    const button = event.target.closest("[data-remove-attachment]");
    if (!button) return;
    const attachment = state.editorAttachments.find((item) => item.id === button.dataset.removeAttachment);
    if (!window.confirm(`移除附件「${attachment?.name || ""}」？保存后会重查附件规则。`)) return;
    state.editorAttachments = state.editorAttachments.filter((item) => item.id !== button.dataset.removeAttachment);
    renderAttachments();
    markDirty("attachments");
  });

  $("#finding-tabs").addEventListener("click", (event) => {
    const button = event.target.closest("[data-filter]");
    if (!button) return;
    state.filter = button.dataset.filter;
    renderFindings();
  });
  $("#findings-list").addEventListener("click", (event) => {
    const button = event.target.closest("[data-action]");
    if (!button) return;
    if (button.dataset.action === "ignore") openIgnoreModal(button.dataset.findingId);
    if (button.dataset.action === "restore") restoreFinding(button.dataset.findingId);
  });
  $("#ignore-form").addEventListener("submit", submitIgnore);
  $("#new-article-form").addEventListener("submit", submitNewArticle);

  $("#history-toggle").addEventListener("click", () => {
    state.historyOpen = !state.historyOpen;
    renderHistory();
  });
  $("#rules-button").addEventListener("click", () => $("#rules-modal").showModal());
  $("#rules-inline-button").addEventListener("click", () => $("#rules-modal").showModal());

  $$("[data-close-modal]").forEach((button) => {
    button.addEventListener("click", () => closeModal(button.dataset.closeModal));
  });

  window.addEventListener("beforeunload", (event) => {
    if (state.dirty.content || state.dirty.attachments) {
      event.preventDefault();
      event.returnValue = "";
    }
  });
}

bindEvents();
initialize();

function renderRules() {
  const meta = state.meta;
  if (!meta) return;
  const model = meta.model;
  const versions = (meta.ruleVersions ?? [])
    .filter((version) => version.active)
    .map((version) => `
      <article class="rule-version-card">
        <div class="rule-version-head">
          <strong>${escapeHTML(version.typeLabel)} · 规则 v${version.version}</strong>
          <span>${escapeHTML(version.id)} · ${escapeHTML(version.effectiveDate)} 生效</span>
        </div>
        ${version.rules.map((rule) => `
          <div class="rule-line">
            <span class="kind ${rule.severity}">${severityLabels[rule.severity]}</span>
            <span class="name">${escapeHTML(rule.name)}</span>
            <span class="priority">P${rule.priority}</span>
            <span class="desc">${escapeHTML(rule.description)}</span>
          </div>`).join("")}
      </article>`).join("");
  $("#rules-content").innerHTML = `
    <div class="model-card">
      <div>
        <strong>${escapeHTML(model.name)}</strong>
        <br><span>${escapeHTML(model.provider)} · v${escapeHTML(model.version)}</span>
      </div>
      <span>${model.deterministic ? "确定性本地推理" : "非确定性"}</span>
    </div>
    ${versions}`;
}

function openIgnoreModal(findingId) {
  const finding = state.detail.article.findings.find((item) => item.id === findingId);
  if (!finding) return;
  state.ignoreFinding = finding;
  $("#ignore-rule-name").textContent = `忽略「${finding.ruleName}」`;
  $("#ignore-copy").textContent = `${severityLabels[finding.severity]}问题 · ${channelLabels[finding.channel] || finding.channel} · ${finding.message}。忽略理由会写入审计记录。`;
  $("#ignore-reason").value = "";
  $("#ignore-error").textContent = "";
  $("#ignore-modal").showModal();
  setTimeout(() => $("#ignore-reason").focus(), 50);
}

async function submitIgnore(event) {
  event.preventDefault();
  if (!state.ignoreFinding) return;
  const reason = $("#ignore-reason").value.trim();
  if (!reason) {
    $("#ignore-error").textContent = "请填写忽略理由，这是审计留痕的必填项。";
    $("#ignore-reason").focus();
    return;
  }
  setLoading(true);
  try {
    const detail = await api(
      `/api/articles/${encodeURIComponent(state.currentId)}/findings/${encodeURIComponent(state.ignoreFinding.id)}/ignore`,
      {
        method: "POST",
        body: JSON.stringify({
          reason,
          actor: $("#ignore-actor").value.trim() || "内容编辑",
        }),
      },
    );
    applyDetail(detail, false);
    await refreshArticleList();
    $("#ignore-modal").close();
    toast("已忽略，理由已写入审计记录");
  } catch (error) {
    $("#ignore-error").textContent = error.message;
  } finally {
    setLoading(false);
  }
}

async function restoreFinding(findingId) {
  if (!window.confirm("撤销忽略后，该问题会重新计入阻断或建议。确定继续吗？")) return;
  setLoading(true);
  try {
    const detail = await api(
      `/api/articles/${encodeURIComponent(state.currentId)}/findings/${encodeURIComponent(findingId)}/restore`,
      {
        method: "POST",
        body: JSON.stringify({ reason: "编辑确认撤销忽略", actor: "内容编辑" }),
      },
    );
    applyDetail(detail, false);
    await refreshArticleList();
    toast("已撤销忽略，最新检查结果已恢复");
  } catch (error) {
    toast(error.message, "error");
  } finally {
    setLoading(false);
  }
}

function openNewArticleModal() {
  $("#new-article-form").reset();
  $("#new-article-type").value = state.meta?.articleTypes?.[0]?.type || "news";
  $("#new-article-error").textContent = "";
  $("#new-article-modal").showModal();
  setTimeout(() => $("#new-article-title").focus(), 50);
}

async function submitNewArticle(event) {
  event.preventDefault();
  const title = $("#new-article-title").value.trim();
  if (!title) {
    $("#new-article-error").textContent = "请填写文章标题。";
    return;
  }
  setLoading(true);
  try {
    const detail = await api("/api/articles", {
      method: "POST",
      body: JSON.stringify({
        title,
        type: $("#new-article-type").value,
        body: $("#new-article-body").value,
        attachments: [],
      }),
    });
    state.currentId = detail.article.id;
    await refreshArticleList();
    applyDetail(detail, true);
    $("#new-article-modal").close();
    toast(`新稿件已创建，执行 ${detail.latestRun?.evaluatedRuleIds.length || 0} 条规则`);
  } catch (error) {
    $("#new-article-error").textContent = error.message;
  } finally {
    setLoading(false);
  }
}
