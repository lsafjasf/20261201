"use strict";

const CATEGORY_META = {
  product: { label: "产品", color: "#5d6dd8", soft: "#eef0ff", icon: "box" },
  process: { label: "流程", color: "#d8872f", soft: "#fff4e5", icon: "route" },
  environment: { label: "环境", color: "#27876b", soft: "#e9f6f1", icon: "store" },
};

const ICONS = {
  box: '<path d="m12 3 8 4.5v9L12 21l-8-4.5v-9L12 3Zm0 2.3L6.6 8.3 12 11.2l5.4-2.9L12 5.3ZM6 10v5.1l5 2.8V13l-5-3Zm12 0-5 3v4.9l5-2.8V10Z"/>',
  route: '<path d="M6 3a3 3 0 1 1 0 6 3 3 0 0 1 0-6Zm12 12a3 3 0 1 1 0 6 3 3 0 0 1 0-6ZM7 5v5.5c0 1.9 1.6 3.5 3.5 3.5H13a5 5 0 0 1 4.6 3.1l-1.9.7A3 3 0 0 0 13 16h-2.5A5.5 5.5 0 0 1 5 10.5V5h2Z"/>',
  store: '<path d="M4 4h16l1 5H3l1-5Zm1 7h14v9H5v-9Zm3 2v5h3v-5H8Zm5 0v5h3v-5h-3Z"/>',
  note: '<path d="M5 3h14v18H5V3Zm3 4v2h8V7H8Zm0 4v2h8v-2H8Zm0 4v2h5v-2H8Z"/>',
  spark: '<path d="M12 2 9.8 8.3 4 10.5l5.8 2.2L12 19l2.2-6.3L20 10.5l-5.8-2.2L12 2Zm7 12-1 2.9-2.9 1 2.9 1 1 2.9 1-2.9 2.9-1-2.9-1-1-2.9Z"/>',
  arrow: '<path d="m13.2 5.3 6.7 6.7-6.7 6.7-1.4-1.4 4.3-4.3H4v-2h12.1l-4.3-4.3 1.4-1.4Z"/>',
  edit: '<path d="m15.6 5.6 2.8 2.8L8.8 18H6v-2.8L15.6 5.6ZM17 4.2l1.8 1.8c.4.4.4 1 0 1.4l-1 1-3.2-3.2 1-1c.4-.4 1-.4 1.4 0Z"/>',
  merge: '<path d="M7 4h10v4H7V4Zm-3 7h6v3H4v-3Zm10 0h6v3h-6v-3Zm-4 3h2v6h-2v-6Z"/>',
  check: '<path d="M9 16.2 4.8 12l-1.4 1.4L9 19 21 7l-1.4-1.4L9 16.2Z"/>',
  alert: '<path d="M12 2 1 21h22L12 2Zm-1 6h2v7h-2V8Zm0 9h2v2h-2v-2Z"/>',
};

const state = {
  range: "30d",
  from: "",
  to: "",
  dashboard: null,
  category: "all",
  selected: new Set(),
  selectMode: false,
  activeTopic: null,
  importTab: "file",
  importFile: null,
  loading: false,
};

const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));
const numberFormat = new Intl.NumberFormat("zh-CN");

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, (char) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;",
  })[char]);
}

function icon(name, className = "") {
  return `<svg class="${className}" viewBox="0 0 24 24" aria-hidden="true">${ICONS[name] || ""}</svg>`;
}

function formatNumber(value) {
  return numberFormat.format(Number(value) || 0);
}

function formatDate(value, withTime = false) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  const options = withTime
    ? { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hour12: false }
    : { year: "numeric", month: "2-digit", day: "2-digit" };
  return new Intl.DateTimeFormat("zh-CN", options).format(date).replaceAll("/", ".");
}

function relativeDate(value) {
  const date = new Date(value);
  const days = Math.floor((Date.now() - date.getTime()) / 86400000);
  if (days <= 0) return "今天";
  if (days === 1) return "昨天";
  if (days < 7) return `${days} 天前`;
  return formatDate(value);
}

function categoryInfo(category) {
  return CATEGORY_META[category] || { label: "未分类", color: "#74817c", soft: "#f0f2ef", icon: "box" };
}

async function api(path, options = {}) {
  const config = { ...options, headers: { ...(options.headers || {}) } };
  if (config.body && typeof config.body !== "string") {
    config.headers["Content-Type"] = "application/json";
    config.body = JSON.stringify(config.body);
  }
  const response = await fetch(path, config);
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(payload.error || `请求失败（${response.status}）`);
  }
  return payload;
}

function rangeParams() {
  const params = new URLSearchParams();
  if (state.range === "custom") {
    params.set("range", "custom");
    if (state.from) params.set("from", state.from);
    if (state.to) params.set("to", state.to);
  } else {
    params.set("range", state.range);
  }
  return params;
}

async function loadDashboard({ quiet = false } = {}) {
  if (state.loading) return;
  state.loading = true;
  if (!quiet && !state.dashboard) renderSkeletons();
  try {
    const data = await api(`/api/dashboard?${rangeParams()}`);
    state.dashboard = data;
    pruneSelection();
    renderAll();
  } catch (error) {
    showToast(error.message, "error");
    if (!state.dashboard) renderLoadError();
  } finally {
    state.loading = false;
  }
}

function renderAll() {
  renderRange();
  renderStats();
  renderTopics();
  renderSelection();
  renderInsight();
}

function renderSkeletons() {
  $("#topicCount").textContent = "—";
  $("#rangeCaption").textContent = "正在读取投诉数据…";
}

function renderLoadError() {
  $("#statsGrid").innerHTML = "";
  $("#topicGrid").innerHTML = "";
  $("#emptyState").hidden = false;
  $("#emptyState h3").textContent = "暂时无法加载数据";
  $("#emptyState p").textContent = "请确认本地服务仍在运行，然后刷新页面。";
}

function renderRange() {
  const data = state.dashboard;
  if (!data) return;
  const presetLabel = { "7d": "近 7 天", "30d": "近 30 天", "90d": "近 90 天", custom: "自定义范围" }[state.range];
  const total = data.stats?.total || 0;
  $("#rangeCaption").textContent = `${presetLabel} · ${formatDate(data.from)} — ${formatDate(data.to)} · 共 ${formatNumber(total)} 条投诉`;
}

function renderInsight() {
  const insights = state.dashboard?.stats?.categories || [];
  const element = $("#sidebarInsight");
  if (!element) return;
  const total = insights.reduce((sum, item) => sum + item.count, 0);
  if (!total) {
    element.textContent = "当前范围还没有投诉记录，导入数据后即可查看归因洞察。";
    return;
  }
  const leading = insights.reduce((best, item) => item.count > best.count ? item : best, insights[0]);
  const percent = Math.round((leading.count / total) * 100);
  element.textContent = `${leading.label}类问题占比最高（${percent}%），建议优先查看高频主题与代表案例。`;
}

function renderStats() {
  const data = state.dashboard;
  if (!data) return;
  const stats = data.stats;
  const totalShareMax = Math.max(1, ...stats.categories.map((item) => item.share));
  const totalCard = `
    <article class="stat-card stat-total">
      <div class="stat-top">
        <span class="stat-label"><i class="stat-dot"></i>投诉总量</span>
        <span class="stat-icon">${icon("spark")}</span>
      </div>
      <div class="stat-number">${formatNumber(stats.total)}<small>条</small></div>
      <div class="stat-foot">
        <span>本周新增 ${formatNumber(stats.new_this_week)} 条</span>
        <span class="stat-share">${formatNumber(stats.topics)} 个主题</span>
      </div>
      <div class="mini-progress" aria-hidden="true"><i style="--progress:100%"></i></div>
    </article>`;
  const categoryCards = stats.categories.map((item) => {
    const meta = categoryInfo(item.key);
    const percent = Math.round(item.share * 100);
    const bar = totalShareMax ? Math.max(3, (item.share / totalShareMax) * 100) : 0;
    return `
      <article class="stat-card" style="--card-color:${meta.color};--card-soft:${meta.soft}" data-category-card="${item.key}" tabindex="0" role="button" aria-label="查看${meta.label}类主题">
        <div class="stat-top">
          <span class="stat-label"><i class="stat-dot"></i>${meta.label}归因</span>
          <span class="stat-icon">${icon(meta.icon)}</span>
        </div>
        <div class="stat-number">${formatNumber(item.count)}<small>条</small></div>
        <div class="stat-foot">
          <span>占全部投诉 ${percent}%</span>
          <span class="mini-progress"><i style="--progress:${bar}%"></i></span>
        </div>
      </article>`;
  }).join("");
  $("#statsGrid").innerHTML = totalCard + categoryCards;
}

function renderTopics() {
  const data = state.dashboard;
  if (!data) return;
  const allTopics = data.topics || [];
  const topics = state.category === "all"
    ? allTopics
    : allTopics.filter((topic) => topic.category === state.category);
  $("#topicCount").textContent = String(topics.length);
  $$("#categoryTabs button").forEach((button) => {
    const selected = button.dataset.category === state.category;
    button.classList.toggle("active", selected);
    button.setAttribute("aria-selected", selected ? "true" : "false");
  });
  const grid = $("#topicGrid");
  const empty = $("#emptyState");
  if (!topics.length) {
    grid.innerHTML = "";
    grid.hidden = true;
    empty.hidden = false;
    empty.querySelector("h3").textContent = allTopics.length ? "这个分类下暂无主题" : "这个时间范围还没有投诉";
    empty.querySelector("p").textContent = allTopics.length ? "切换到“全部”或调整时间范围查看其他归因。" : "切换时间范围，或导入一批新的客户反馈。";
    return;
  }
  grid.hidden = false;
  empty.hidden = true;
  grid.innerHTML = topics.map(renderTopicCard).join("");
}

function renderTopicCard(topic) {
  const meta = categoryInfo(topic.category);
  const selected = state.selected.has(topic.id);
  const firstCase = topic.representative?.[0];
  const trend = topic.trend?.length ? topic.trend : [0];
  const maxTrend = Math.max(1, ...trend);
  const bars = trend.map((value) => {
    const height = value ? Math.max(13, Math.round((value / maxTrend) * 100)) : 6;
    return `<i style="height:${height}%"></i>`;
  }).join("");
  const keywords = (topic.keywords || []).slice(0, 4).map((keyword) => (
    `<span class="keyword">${escapeHTML(keyword)}</span>`
  )).join("");
  const example = firstCase ? `
    <div class="case-preview">
      <p class="case-quote">${escapeHTML(firstCase.content)}</p>
      <div class="case-meta">
        <span>${escapeHTML(firstCase.customer)} · ${escapeHTML(firstCase.channel)}</span>
        <span>${relativeDate(firstCase.occurred_at)}</span>
      </div>
    </div>` : `
    <div class="case-preview">
      <p class="case-quote">暂无代表案例，等待导入更多反馈。</p>
    </div>`;
  return `
    <article class="topic-card${selected ? " selected" : ""}" data-topic-id="${escapeHTML(topic.id)}" style="--card-color:${meta.color};--card-soft:${meta.soft}">
      <div class="topic-card-head">
        <span class="category-badge"><i></i>${meta.label}归因</span>
        <div class="card-head-actions">
          ${state.selectMode ? `<label class="select-box" title="选择主题"><input type="checkbox" data-select-topic="${escapeHTML(topic.id)}" ${selected ? "checked" : ""} aria-label="选择${escapeHTML(topic.name)}"></label>` : ""}
          <button class="icon-button card-more" type="button" data-action="card-menu" data-topic-id="${escapeHTML(topic.id)}" aria-label="主题操作">
            <svg viewBox="0 0 24 24"><circle cx="5" cy="12" r="1.5"/><circle cx="12" cy="12" r="1.5"/><circle cx="19" cy="12" r="1.5"/></svg>
          </button>
        </div>
      </div>
      <div class="topic-title-row">
        <h3 class="topic-title" data-action="open-topic" data-topic-id="${escapeHTML(topic.id)}">${escapeHTML(topic.name)}</h3>
        <span class="topic-count">${formatNumber(topic.count)}<small>条</small></span>
      </div>
      <p class="topic-summary">${escapeHTML(topic.summary)}</p>
      <div class="topic-meta-row">
        <div class="keyword-list">${keywords || '<span class="keyword">综合反馈</span>'}</div>
        <div class="sparkline" title="近 7 个区间趋势">${bars}</div>
      </div>
      ${example}
      <div class="topic-card-foot">
        <span class="note-count">${icon("note")}${topic.notes?.length ? `${topic.notes.length} 条备注` : "暂无备注"}</span>
        <button class="view-all" type="button" data-action="open-topic" data-topic-id="${escapeHTML(topic.id)}">查看 ${formatNumber(topic.count)} 条案例 ${icon("arrow")}</button>
      </div>
    </article>`;
}

function pruneSelection() {
  const ids = new Set((state.dashboard?.topics || []).map((topic) => topic.id));
  for (const id of state.selected) {
    if (!ids.has(id)) state.selected.delete(id);
  }
  if (!state.selected.size) state.selectMode = false;
}

function selectedTopics() {
  return (state.dashboard?.topics || []).filter((topic) => state.selected.has(topic.id));
}

function renderSelection() {
  const bar = $("#selectionBar");
  const topics = selectedTopics();
  if (!state.selectMode || !topics.length) {
    bar.hidden = true;
    return;
  }
  bar.hidden = false;
  $("#selectionCount").textContent = String(topics.length);
  $("#selectionCategory").textContent = `· ${categoryInfo(topics[0].category).label}类`;
  $("[data-action='open-merge']").disabled = topics.length < 2;
}

function setCategory(category) {
  state.category = category;
  renderTopics();
  $("#topics").scrollIntoView({ behavior: "smooth", block: "start" });
}

function toggleSelectionMode(force) {
  state.selectMode = typeof force === "boolean" ? force : !state.selectMode;
  if (!state.selectMode) state.selected.clear();
  renderTopics();
  renderSelection();
}

function updateSelection(id, checked) {
  const topic = (state.dashboard?.topics || []).find((item) => item.id === id);
  if (!topic) return;
  if (checked) {
    const currentCategory = selectedTopics()[0]?.category;
    if (currentCategory && currentCategory !== topic.category) {
      showToast("只能合并同一归因分类下的主题", "error");
      renderTopics();
      return;
    }
    state.selected.add(id);
    state.selectMode = true;
  } else {
    state.selected.delete(id);
    if (!state.selected.size) state.selectMode = false;
  }
  renderTopics();
  renderSelection();
}

function toggleRange(preset) {
  $("#datePopover").hidden = true;
  if (preset === "custom") {
    const data = state.dashboard;
    $("#fromDate").value = state.from || data?.from || "";
    $("#toDate").value = state.to || data?.to || "";
    $("#datePopover").hidden = false;
    return;
  }
  state.range = preset;
  state.from = "";
  state.to = "";
  $$(".segmented button").forEach((button) => {
    button.classList.toggle("active", button.dataset.range === preset);
  });
  loadDashboard();
}

function applyCustomRange() {
  const from = $("#fromDate").value;
  const to = $("#toDate").value;
  if (!from || !to) {
    showToast("请选择完整的开始和结束日期", "error");
    return;
  }
  if (from > to) {
    showToast("开始日期不能晚于结束日期", "error");
    return;
  }
  state.range = "custom";
  state.from = from;
  state.to = to;
  $("#datePopover").hidden = true;
  $$(".segmented button").forEach((button) => {
    button.classList.toggle("active", button.dataset.range === "custom");
  });
  loadDashboard();
}

function showToast(message, type = "success") {
  const toast = document.createElement("div");
  toast.className = `toast ${type === "error" ? "error" : ""}`;
  toast.innerHTML = `${icon(type === "error" ? "alert" : "check")}<span>${escapeHTML(message)}</span>`;
  $("#toastRegion").append(toast);
  window.setTimeout(() => {
    toast.style.opacity = "0";
    toast.style.transform = "translateY(6px)";
    toast.style.transition = "opacity .2s ease, transform .2s ease";
    window.setTimeout(() => toast.remove(), 220);
  }, 3400);
}

function openModal(id) {
  closeActionMenu();
  const modal = document.getElementById(id);
  if (!modal) return;
  modal.hidden = false;
  document.body.style.overflow = "hidden";
  window.setTimeout(() => modal.querySelector("input, textarea, button")?.focus(), 30);
}

function closeModal(id) {
  const modal = document.getElementById(id);
  if (!modal) return;
  modal.hidden = true;
  if (!document.querySelector(".modal-backdrop:not([hidden]), .detail-drawer:not([hidden])")) {
    document.body.style.overflow = "";
  }
}

function closeAllOverlays() {
  closeActionMenu();
  $("#datePopover").hidden = true;
  $$(".modal-backdrop").forEach((modal) => { modal.hidden = true; });
  closeDrawer();
}

function showActionMenu(button, topicId) {
  closeActionMenu();
  const topic = (state.dashboard?.topics || []).find((item) => item.id === topicId);
  if (!topic) return;
  const menu = document.createElement("div");
  menu.className = "action-menu";
  menu.dataset.actionMenu = "1";
  menu.innerHTML = `
    <button type="button" data-menu-action="detail">${icon("arrow")}查看详情</button>
    <button type="button" data-menu-action="select">${icon("check")}${state.selected.has(topicId) ? "移出批量合并" : "加入批量合并"}</button>
    <button type="button" data-menu-action="note">${icon("note")}添加备注</button>`;
  document.body.append(menu);
  const rect = button.getBoundingClientRect();
  const width = 155;
  menu.style.top = `${Math.min(window.innerHeight - 130, rect.bottom + 6)}px`;
  menu.style.left = `${Math.min(window.innerWidth - width - 10, rect.right - width)}px`;
  menu.addEventListener("click", (event) => {
    const action = event.target.closest("[data-menu-action]")?.dataset.menuAction;
    if (!action) return;
    closeActionMenu();
    if (action === "detail") openTopic(topicId);
    if (action === "note") openTopic(topicId, { focusNote: true });
    if (action === "select") {
      const checking = !state.selected.has(topicId);
      updateSelection(topicId, checking);
      if (checking) state.selectMode = true;
      renderTopics();
      renderSelection();
    }
  });
}

function closeActionMenu() {
  $$("[data-action-menu]").forEach((menu) => menu.remove());
}

async function openTopic(id, { focusNote = false } = {}) {
  closeActionMenu();
  state.activeTopic = id;
  const drawer = $("#detailDrawer");
  const backdrop = $("#drawerBackdrop");
  drawer.hidden = false;
  backdrop.hidden = false;
  document.body.style.overflow = "hidden";
  $("#drawerContent").innerHTML = '<div class="drawer-loading">正在加载主题详情…</div>';
  try {
    const data = await api(`/api/topics/${encodeURIComponent(id)}?${rangeParams()}`);
    if (state.activeTopic !== id) return;
    renderDrawer(data.topic);
    if (focusNote) {
      window.setTimeout(() => $("#noteInput")?.focus(), 80);
    }
  } catch (error) {
    showToast(error.message, "error");
    if (state.activeTopic === id) closeDrawer();
  }
}

function renderDrawer(topic) {
  const meta = categoryInfo(topic.category);
  const share = Math.round((topic.share || 0) * 100);
  const cases = (topic.cases || []).map((item) => `
    <article class="case-item">
      <blockquote>${escapeHTML(item.content)}</blockquote>
      <footer>
        <strong>${escapeHTML(item.customer)}</strong><i></i>
        <span>${escapeHTML(item.channel)}</span><i></i>
        <span>${formatDate(item.occurred_at, true)}</span>
        <span style="margin-left:auto">${escapeHTML(item.source_label || "导入")}</span>
      </footer>
    </article>`).join("");
  const notes = (topic.notes || []).slice().reverse().map((note) => `
    <article class="note-item">
      <span class="note-avatar">${escapeHTML((note.author || "运").slice(0, 1))}</span>
      <div class="note-body">
        <div class="note-meta"><strong>${escapeHTML(note.author)}</strong><span>${formatDate(note.created_at, true)}</span></div>
        <p>${escapeHTML(note.content)}</p>
      </div>
    </article>`).join("");
  $("#drawerContent").innerHTML = `
    <div class="drawer-head" style="--card-color:${meta.color};--card-soft:${meta.soft}">
      <div>
        <span class="category-badge" style="--card-color:${meta.color};--card-soft:${meta.soft}"><i></i>${meta.label}归因</span>
        <h2>${escapeHTML(topic.name)}</h2>
        <p>最后更新于 ${formatDate(topic.updated_at, true)}${topic.manual ? " · 已人工校准" : ""}</p>
        <div class="drawer-counts">
          <div><strong>${formatNumber(topic.count)}</strong><span>投诉案例</span></div>
          <div><strong>${share}%</strong><span>当前范围占比</span></div>
          <div><strong>${topic.notes?.length || 0}</strong><span>运营备注</span></div>
        </div>
      </div>
      <button class="icon-button" type="button" data-action="close-drawer" aria-label="关闭详情">
        <svg viewBox="0 0 24 24"><path d="m6.4 5 12.6 12.6-1.4 1.4L5 6.4 6.4 5Zm12.6 0L6.4 18.6 5 17.2 17.6 5 19 6.4Z"/></svg>
      </button>
    </div>
    <div class="drawer-body">
      <section class="drawer-section">
        <div class="drawer-section-head"><h3>${icon("spark")}AI 归因摘要</h3></div>
        <div class="ai-summary">${icon("spark")}${escapeHTML(topic.summary)}</div>
        <div class="keyword-list" style="margin-top:10px">
          ${(topic.keywords || []).map((keyword) => `<span class="keyword">${escapeHTML(keyword)}</span>`).join("") || '<span class="keyword">暂无关键词</span>'}
        </div>
      </section>
      <section class="drawer-section">
        <div class="drawer-section-head"><h3>${icon("edit")}人工校准</h3></div>
        <div class="edit-grid">
          <label><span class="field-label">主题名称</span><input class="input" id="drawerName" maxlength="40" value="${escapeHTML(topic.name)}"></label>
          <label><span class="field-label">归因分类</span>
            <select class="input" id="drawerCategory">
              ${Object.entries(CATEGORY_META).map(([key, value]) => `<option value="${key}" ${key === topic.category ? "selected" : ""}>${value.label}</option>`).join("")}
            </select>
          </label>
          <button class="button button-ghost button-small" type="button" data-action="save-topic" data-topic-id="${escapeHTML(topic.id)}">保存调整</button>
        </div>
      </section>
      <section class="drawer-section">
        <div class="drawer-section-head"><h3>${icon("note")}投诉案例 <span>${formatNumber(topic.cases?.length || 0)} 条</span></h3></div>
        <div class="case-list">${cases || '<div class="note-empty">当前时间范围内没有案例</div>'}</div>
      </section>
      <section class="drawer-section">
        <div class="drawer-section-head"><h3>${icon("edit")}运营备注 <span>${formatNumber(topic.notes?.length || 0)} 条</span></h3></div>
        <div class="notes-list">${notes || '<div class="note-empty">还没有备注。记录处理动作或判断依据，方便团队协作。</div>'}</div>
        <div class="note-form">
          <textarea class="textarea" id="noteInput" maxlength="2000" placeholder="记录判断依据、后续动作或需要协同的事项…"></textarea>
          <div class="note-form-foot">
            <span>将记录为 林晓 · 客户体验运营</span>
            <button class="button button-primary button-small" type="button" data-action="add-note" data-topic-id="${escapeHTML(topic.id)}">添加备注</button>
          </div>
        </div>
      </section>
    </div>`;
}

function closeDrawer() {
  state.activeTopic = null;
  $("#detailDrawer").hidden = true;
  $("#drawerBackdrop").hidden = true;
  $("#drawerContent").innerHTML = "";
  if (!document.querySelector(".modal-backdrop:not([hidden])")) {
    document.body.style.overflow = "";
  }
}

async function saveTopic(id) {
  const button = $("[data-action='save-topic']");
  const name = $("#drawerName").value.trim();
  const category = $("#drawerCategory").value;
  if (!name) {
    showToast("主题名称不能为空", "error");
    return;
  }
  button.disabled = true;
  try {
    await api(`/api/topics/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body: { name, category },
    });
    showToast("主题分类与名称已更新");
    await loadDashboard({ quiet: true });
    await openTopic(id);
  } catch (error) {
    showToast(error.message, "error");
  } finally {
    button.disabled = false;
  }
}

async function addNote(id) {
  const button = $("[data-action='add-note']");
  const input = $("#noteInput");
  const content = input.value.trim();
  if (!content) {
    showToast("请先填写备注内容", "error");
    input.focus();
    return;
  }
  button.disabled = true;
  button.classList.add("loading");
  try {
    await api(`/api/topics/${encodeURIComponent(id)}/notes`, {
      method: "POST",
      body: { content, author: "林晓" },
    });
    input.value = "";
    showToast("备注已添加");
    await loadDashboard({ quiet: true });
    await openTopic(id);
  } catch (error) {
    showToast(error.message, "error");
  } finally {
    button.disabled = false;
    button.classList.remove("loading");
  }
}

function setImportTab(tab) {
  state.importTab = tab;
  $$("[data-import-tab]").forEach((button) => {
    button.classList.toggle("active", button.dataset.importTab === tab);
  });
  $("#filePane").hidden = tab !== "file";
  $("#pastePane").hidden = tab !== "paste";
}

function openImport() {
  setImportTab(state.importTab);
  openModal("importModal");
}

function setImportFile(file) {
  if (!file) return;
  if (file.size > 800 * 1024) {
    showToast("文件不能超过 1 MB", "error");
    return;
  }
  const extension = file.name.split(".").pop()?.toLowerCase() || "file";
  if (!["csv", "tsv", "json", "txt"].includes(extension)) {
    showToast("仅支持 CSV、TSV、JSON 或 TXT 文件", "error");
    return;
  }
  state.importFile = file;
  $("#filePreview").hidden = false;
  $(".file-type").textContent = extension.toUpperCase();
  $("#fileName").textContent = file.name;
  $("#fileSize").textContent = file.size < 1024
    ? `${file.size} B`
    : `${(file.size / 1024).toFixed(1)} KB`;
}

function removeImportFile() {
  state.importFile = null;
  $("#fileInput").value = "";
  $("#filePreview").hidden = true;
}

async function submitImport() {
  const button = $("#importSubmit");
  let content = "";
  let fileName = "手动粘贴";
  if (state.importTab === "file") {
    if (!state.importFile) {
      showToast("请先选择一个投诉文件", "error");
      return;
    }
    content = await state.importFile.text();
    fileName = state.importFile.name;
  } else {
    content = $("#pasteInput").value;
    if (!content.trim()) {
      showToast("请粘贴至少一条投诉记录", "error");
      $("#pasteInput").focus();
      return;
    }
  }
  button.disabled = true;
  button.classList.add("loading");
  button.querySelector("span").textContent = "正在归因…";
  try {
    const result = await api("/api/imports", {
      method: "POST",
      body: { file_name: fileName, content, format: "auto" },
    });
    closeModal("importModal");
    removeImportFile();
    $("#pasteInput").value = "";
    showToast(`已导入 ${result.added} 条投诉，完成本地 AI 归因`);
    await loadDashboard();
  } catch (error) {
    showToast(error.message, "error");
  } finally {
    button.disabled = false;
    button.classList.remove("loading");
    button.querySelector("span").textContent = "开始 AI 归因";
  }
}

function openMerge() {
  const topics = selectedTopics();
  if (topics.length < 2) {
    showToast("请至少选择两个主题", "error");
    return;
  }
  const first = categoryInfo(topics[0].category);
  $("#mergeList").innerHTML = topics.map((topic, index) => {
    const meta = categoryInfo(topic.category);
    return `
      <div class="merge-topic">
        <span class="category-badge" style="--card-color:${meta.color};--card-soft:${meta.soft}"><i></i>${index === 0 ? "主主题" : "并入"}</span>
        <strong>${escapeHTML(topic.name)}</strong>
        <span>${formatNumber(topic.count)} 条</span>
      </div>`;
  }).join("");
  $("#mergeName").value = topics[0].name;
  $("#mergeName").placeholder = `例如：${first.label}体验问题`;
  openModal("mergeModal");
  window.setTimeout(() => $("#mergeName")?.select(), 40);
}

async function submitMerge() {
  const topics = selectedTopics();
  const name = $("#mergeName").value.trim();
  if (topics.length < 2) {
    showToast("选择已失效，请重新选择主题", "error");
    closeModal("mergeModal");
    return;
  }
  if (!name) {
    showToast("请填写合并后的主题名称", "error");
    $("#mergeName").focus();
    return;
  }
  const button = $("#mergeSubmit");
  button.disabled = true;
  button.classList.add("loading");
  button.textContent = "正在合并…";
  try {
    await api("/api/topics/merge", {
      method: "POST",
      body: { topic_ids: topics.map((topic) => topic.id), name },
    });
    closeModal("mergeModal");
    state.selected.clear();
    state.selectMode = false;
    showToast(`已将 ${topics.length} 个主题合并为「${name}」`);
    await loadDashboard();
  } catch (error) {
    showToast(error.message, "error");
  } finally {
    button.disabled = false;
    button.classList.remove("loading");
    button.textContent = "确认合并";
  }
}

document.addEventListener("click", (event) => {
  const target = event.target;
  if (!target.closest(".time-control")) {
    $("#datePopover").hidden = true;
  }
  if (target.closest("[data-range]")) {
    toggleRange(target.closest("[data-range]").dataset.range);
    return;
  }
  if (target.closest("[data-action='apply-dates']")) {
    applyCustomRange();
    return;
  }
  if (target.closest("[data-category]")) {
    setCategory(target.closest("[data-category]").dataset.category);
    return;
  }
  if (target.closest("[data-category-card]")) {
    setCategory(target.closest("[data-category-card]").dataset.categoryCard);
    return;
  }
  if (target.closest("[data-action='toggle-select']")) {
    toggleSelectionMode();
    return;
  }
  if (target.closest("[data-action='clear-selection']")) {
    toggleSelectionMode(false);
    return;
  }
  if (target.closest("[data-action='open-merge']")) {
    openMerge();
    return;
  }
  if (target.closest("[data-action='submit-merge']")) {
    submitMerge();
    return;
  }
  if (target.closest("[data-action='open-import']")) {
    openImport();
    return;
  }
  if (target.closest("[data-action='submit-import']")) {
    submitImport();
    return;
  }
  if (target.closest("[data-action='remove-file']")) {
    removeImportFile();
    return;
  }
  if (target.closest("[data-import-tab]")) {
    setImportTab(target.closest("[data-import-tab]").dataset.importTab);
    return;
  }
  if (target.closest("[data-close]")) {
    closeModal(target.closest("[data-close]").dataset.close);
    return;
  }
  if (target.closest("[data-action='open-topic']")) {
    openTopic(target.closest("[data-action='open-topic']").dataset.topicId);
    return;
  }
  if (target.closest("[data-action='card-menu']")) {
    showActionMenu(target.closest("[data-action='card-menu']"), target.closest("[data-action='card-menu']").dataset.topicId);
    return;
  }
  if (target.closest("[data-action='close-drawer']")) {
    closeDrawer();
    return;
  }
  if (target.closest("[data-action='save-topic']")) {
    saveTopic(target.closest("[data-action='save-topic']").dataset.topicId);
    return;
  }
  if (target.closest("[data-action='add-note']")) {
    addNote(target.closest("[data-action='add-note']").dataset.topicId);
    return;
  }
  if (target.closest("[data-scroll-topics]")) {
    event.preventDefault();
    setCategory("all");
    return;
  }
  if (target.closest(".nav-item[data-nav]")) {
    event.preventDefault();
    $("#sidebar").classList.remove("open");
    showToast("当前版本聚焦投诉归因核心流程");
    return;
  }
  if (!target.closest("[data-action-menu]")) {
    closeActionMenu();
  }
});

document.addEventListener("change", (event) => {
  const checkbox = event.target.closest("[data-select-topic]");
  if (checkbox) {
    updateSelection(checkbox.dataset.selectTopic, checkbox.checked);
  }
});

document.addEventListener("keydown", (event) => {
  if (event.key === "Escape") {
    closeAllOverlays();
    document.body.style.overflow = "";
  }
  if ((event.key === "Enter" || event.key === " ") && event.target.matches("[data-category-card]")) {
    event.preventDefault();
    setCategory(event.target.dataset.categoryCard);
  }
});

$("#fileInput").addEventListener("change", (event) => {
  setImportFile(event.target.files?.[0]);
});

const dropzone = $("#dropzone");
["dragenter", "dragover"].forEach((name) => {
  dropzone.addEventListener(name, (event) => {
    event.preventDefault();
    dropzone.classList.add("dragging");
  });
});
["dragleave", "drop"].forEach((name) => {
  dropzone.addEventListener(name, (event) => {
    event.preventDefault();
    dropzone.classList.remove("dragging");
  });
});
dropzone.addEventListener("drop", (event) => {
  setImportFile(event.dataTransfer.files?.[0]);
});

$("#drawerBackdrop").addEventListener("click", closeDrawer);
$("#mobileMenu").addEventListener("click", () => {
  $("#sidebar").classList.toggle("open");
});
$(".main").addEventListener("click", () => {
  $("#sidebar").classList.remove("open");
});

loadDashboard();
