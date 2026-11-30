import { api } from "/api.js";

const dom = {
  metrics: document.querySelector("#metrics"),
  todayLabel: document.querySelector("#todayLabel"),
  fromDate: document.querySelector("#fromDate"),
  toDate: document.querySelector("#toDate"),
  resetRange: document.querySelector("#resetRange"),
  chartMode: document.querySelector("#chartMode"),
  chartLegend: document.querySelector("#chartLegend"),
  trendChart: document.querySelector("#trendChart"),
  distributionList: document.querySelector("#distributionList"),
  multiCalloutTitle: document.querySelector("#multiCalloutTitle"),
  multiCalloutText: document.querySelector("#multiCalloutText"),
  userCount: document.querySelector("#userCount"),
  userSearch: document.querySelector("#userSearch"),
  reasonFilter: document.querySelector("#reasonFilter"),
  refreshUsers: document.querySelector("#refreshUsers"),
  userList: document.querySelector("#userList"),
  detailEmpty: document.querySelector("#detailEmpty"),
  detailContent: document.querySelector("#detailContent"),
  detailCard: document.querySelector("#detailCard"),
  reanalyzeDialog: document.querySelector("#reanalyzeDialog"),
  reanalyzeForm: document.querySelector("#reanalyzeForm"),
  engineStrategy: document.querySelector("#engineStrategy"),
  ruleVersion: document.querySelector("#ruleVersion"),
  modelVersion: document.querySelector("#modelVersion"),
  engineNote: document.querySelector("#engineNote"),
  adjustDialog: document.querySelector("#adjustDialog"),
  adjustForm: document.querySelector("#adjustForm"),
  adjustPrimary: document.querySelector("#adjustPrimary"),
  adjustSecondary: document.querySelector("#adjustSecondary"),
  adjustActor: document.querySelector("#adjustActor"),
  adjustNote: document.querySelector("#adjustNote"),
  toastRegion: document.querySelector("#toastRegion"),
};

const state = {
  meta: null,
  reasonMap: new Map(),
  analytics: null,
  cohort: [],
  selectedUserId: null,
  detail: null,
  selectedVersionId: null,
  detailTab: "conclusion",
  chartMode: "primary",
  diff: null,
  diffFrom: "",
  diffTo: "",
};

let cohortSequence = 0;
let detailSequence = 0;
let loadingCount = 0;
let loadingElement = null;

async function init() {
  dom.todayLabel.textContent = new Intl.DateTimeFormat("zh-CN", {
    year: "numeric", month: "2-digit", day: "2-digit",
  }).format(new Date());
  bindEvents();
  try {
    state.meta = await api.meta();
    state.reasonMap = new Map(state.meta.reasons.map((reason) => [reason.code, reason]));
    populateStaticControls();
    await reloadCohort();
  } catch (error) {
    toast(error.message, true);
    dom.userList.innerHTML = '<div class="list-empty">无法读取数据，请确认服务已启动。</div>';
  }
}

function bindEvents() {
  dom.fromDate.addEventListener("change", reloadCohort);
  dom.toDate.addEventListener("change", reloadCohort);
  dom.resetRange.addEventListener("click", () => {
    dom.fromDate.value = "";
    dom.toDate.value = "";
    reloadCohort();
  });
  dom.refreshUsers.addEventListener("click", reloadCohort);
  dom.userSearch.addEventListener("input", debounce(reloadCohort, 260));
  dom.reasonFilter.addEventListener("change", reloadCohort);
  dom.chartMode.addEventListener("click", (event) => {
    const button = event.target.closest("[data-mode]");
    if (!button) return;
    state.chartMode = button.dataset.mode;
    dom.chartMode.querySelectorAll("button").forEach((item) => {
      item.classList.toggle("active", item === button);
    });
    renderTrend();
  });
  dom.userList.addEventListener("click", (event) => {
    const row = event.target.closest("[data-user-id]");
    if (row) selectUser(row.dataset.userId);
  });
  dom.detailContent.addEventListener("click", handleDetailClick);
  document.querySelectorAll("[data-close-dialog]").forEach((button) => {
    button.addEventListener("click", () => button.closest("dialog").close());
  });
  document.querySelectorAll("dialog").forEach((dialog) => {
    dialog.addEventListener("click", (event) => {
      if (event.target === dialog) dialog.close();
    });
  });
  dom.adjustPrimary.addEventListener("change", syncAdjustPrimary);
  dom.reanalyzeForm.addEventListener("submit", submitReanalyze);
  dom.adjustForm.addEventListener("submit", submitAdjustment);
}

function populateStaticControls() {
  const { reasons, engines, dateRange } = state.meta;
  dom.reasonFilter.insertAdjacentHTML("beforeend", reasons.map((reason) =>
    `<option value="${h(reason.code)}">${h(reason.label)}</option>`).join(""));
  dom.adjustPrimary.innerHTML = reasons.map((reason) =>
    `<option value="${h(reason.code)}">${h(reason.label)}</option>`).join("");
  dom.adjustSecondary.innerHTML = reasons.map((reason) => `
    <label class="reason-option">
      <input type="checkbox" value="${h(reason.code)}">
      <span>${h(reason.label)}</span>
    </label>`).join("");
  dom.engineStrategy.innerHTML = engines.strategies.map((value) =>
    `<option value="${h(value)}">${h(strategyLabel(value))}</option>`).join("");
  dom.ruleVersion.innerHTML = engines.ruleVersions.map((value) =>
    `<option value="${h(value)}">${h(value)}</option>`).join("");
  dom.modelVersion.innerHTML = engines.modelVersions.map((value) =>
    `<option value="${h(value)}">${h(value)}（本地）</option>`).join("");
  dom.engineStrategy.value = engines.default.strategy;
  dom.ruleVersion.value = engines.default.ruleVersion;
  dom.modelVersion.value = engines.default.modelVersion;
  if (dateRange.earliest) dom.fromDate.min = dateRange.earliest;
  if (dateRange.latest) dom.toDate.max = dateRange.latest;
}

async function reloadCohort() {
  const sequence = ++cohortSequence;
  setLoading(true);
  try {
    const filters = {
      from: dom.fromDate.value,
      to: dom.toDate.value,
      query: dom.userSearch.value.trim(),
      reason: dom.reasonFilter.value,
    };
    const [analytics, usersPayload] = await Promise.all([
      api.analytics({ from: filters.from, to: filters.to }),
      api.users(filters),
    ]);
    if (sequence !== cohortSequence) return;
    state.analytics = analytics;
    state.cohort = usersPayload.users;
    renderMetrics();
    renderTrend();
    renderDistribution();
    renderUsers();
    const selectedVisible = state.cohort.some((record) => record.user.id === state.selectedUserId);
    if (!selectedVisible && state.cohort.length > 0) {
      await selectUser(state.cohort[0].user.id);
    } else if (!selectedVisible) {
      state.selectedUserId = null;
      state.detail = null;
      renderEmptyDetail();
    }
  } catch (error) {
    if (sequence === cohortSequence) toast(error.message, true);
  } finally {
    setLoading(false);
  }
}

async function selectUser(userId, options = {}) {
  if (!userId) return;
  if (!options.force && state.selectedUserId === userId && state.detail?.user?.id === userId) return;
  state.selectedUserId = userId;
  state.selectedVersionId = null;
  state.detailTab = "conclusion";
  state.diff = null;
  state.diffFrom = "";
  state.diffTo = "";
  renderUsers();
  const sequence = ++detailSequence;
  setLoading(true);
  try {
    const detail = await api.detail(userId);
    if (sequence !== detailSequence) return;
    state.detail = detail;
    state.selectedVersionId = detail.latest?.id || null;
    renderDetail();
  } catch (error) {
    if (sequence === detailSequence) toast(error.message, true);
  } finally {
    setLoading(false);
  }
}

function handleDetailClick(event) {
  const target = event.target.closest("[data-action]");
  if (!target) return;
  const action = target.dataset.action;
  if (action === "tab") {
    state.detailTab = target.dataset.tab;
    if (state.detailTab === "diff") prepareDiff();
    renderDetail();
  } else if (action === "version") {
    state.selectedVersionId = target.dataset.versionId;
    state.detailTab = "conclusion";
    renderDetail();
  } else if (action === "latest") {
    state.selectedVersionId = state.detail?.latest?.id || null;
    state.detailTab = "conclusion";
    renderDetail();
  } else if (action === "reanalyze") {
    openReanalyze();
  } else if (action === "adjust") {
    openAdjust();
  } else if (action === "compare") {
    loadDiff();
  }
}

function prepareDiff() {
  const history = state.detail?.history || [];
  if (history.length < 2) {
    state.diff = null;
    return;
  }
  if (!state.diffFrom || !state.diffTo) {
    state.diffTo = state.detail.latest?.id || history[0].id;
    state.diffFrom = history.find((version) => version.version < history[0].version)?.id || history[1].id;
  }
  loadDiff();
}

async function loadDiff() {
  if (!state.detail || !state.diffFrom || !state.diffTo) return;
  setLoading(true);
  try {
    state.diff = await api.diff(state.selectedUserId, state.diffFrom, state.diffTo);
    renderDetail();
  } catch (error) {
    toast(error.message, true);
  } finally {
    setLoading(false);
  }
}

function openReanalyze() {
  const latest = state.detail?.latest;
  if (!latest) return;
  if (latest.strategy !== "manual" && latest.ruleVersion && latest.modelVersion) {
    dom.engineStrategy.value = latest.strategy;
    dom.ruleVersion.value = latest.ruleVersion;
    dom.modelVersion.value = latest.modelVersion;
  } else {
    dom.engineStrategy.value = state.meta.engines.default.strategy;
    dom.ruleVersion.value = state.meta.engines.default.ruleVersion;
    dom.modelVersion.value = state.meta.engines.default.modelVersion;
  }
  dom.engineNote.value = "";
  dom.reanalyzeDialog.showModal();
}

function openAdjust() {
  const latest = state.detail?.latest;
  if (!latest) return;
  dom.adjustPrimary.value = latest.primaryReason;
  dom.adjustSecondary.querySelectorAll("input").forEach((input) => {
    input.checked = latest.reasons.some((reason) => reason.rank > 1 && reason.code === input.value);
  });
  syncAdjustPrimary();
  dom.adjustActor.value = "运营人员";
  dom.adjustNote.value = "";
  dom.adjustDialog.showModal();
}

async function submitReanalyze(event) {
  event.preventDefault();
  if (!state.selectedUserId) return;
  setLoading(true);
  try {
    const result = await api.reanalyze(state.selectedUserId, {
      strategy: dom.engineStrategy.value,
      ruleVersion: dom.ruleVersion.value,
      modelVersion: dom.modelVersion.value,
      note: dom.engineNote.value.trim(),
      actor: "运营人员",
    });
    dom.reanalyzeDialog.close();
    applyActionResult(result);
    toast(result.message);
  } catch (error) {
    toast(error.message, true);
  } finally {
    setLoading(false);
  }
}

async function submitAdjustment(event) {
  event.preventDefault();
  if (!state.selectedUserId) return;
  const secondaryReasons = [...dom.adjustSecondary.querySelectorAll("input:checked")]
    .map((input) => input.value);
  if (secondaryReasons.length > 3) {
    toast("除主因外最多选择 3 个次因", true);
    return;
  }
  setLoading(true);
  try {
    const result = await api.adjust(state.selectedUserId, {
      primaryReason: dom.adjustPrimary.value,
      secondaryReasons,
      note: dom.adjustNote.value.trim(),
      actor: dom.adjustActor.value.trim(),
    });
    dom.adjustDialog.close();
    applyActionResult(result);
    toast(result.message);
  } catch (error) {
    toast(error.message, true);
  } finally {
    setLoading(false);
  }
}

function syncAdjustPrimary() {
  dom.adjustSecondary.querySelectorAll("input").forEach((input) => {
    const isPrimary = input.value === dom.adjustPrimary.value;
    input.disabled = isPrimary;
    if (isPrimary) input.checked = false;
  });
}

function applyActionResult(result) {
  state.detail = result;
  state.selectedVersionId = result.latest?.id || null;
  state.detailTab = "conclusion";
  state.diff = null;
  state.diffFrom = "";
  state.diffTo = "";
  renderDetail();
  reloadCohort();
}

function renderEmptyDetail() {
  dom.detailEmpty.hidden = false;
  dom.detailContent.hidden = true;
  dom.detailContent.innerHTML = "";
}

function setLoading(active) {
  if (active) {
    loadingCount++;
  } else {
    loadingCount = Math.max(0, loadingCount - 1);
  }
  if (loadingCount > 0 && !loadingElement) {
    loadingElement = document.createElement("div");
    loadingElement.className = "loading-line";
    document.body.append(loadingElement);
  } else if (loadingCount === 0 && loadingElement) {
    loadingElement.remove();
    loadingElement = null;
  }
}

function toast(message, isError = false) {
  if (!message) return;
  const item = document.createElement("div");
  item.className = `toast${isError ? " error" : ""}`;
  item.textContent = message;
  dom.toastRegion.append(item);
  setTimeout(() => item.remove(), 3600);
}

function strategyLabel(value) {
  return { hybrid: "规则 + 模型", rules: "仅规则", model: "仅本地模型" }[value] || value;
}

function debounce(fn, wait) {
  let timer;
  return (...args) => {
    clearTimeout(timer);
    timer = setTimeout(() => fn(...args), wait);
  };
}

function h(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

function reasonMeta(code) {
  return state.reasonMap.get(code) || { code, label: code, color: "#8a9498" };
}

function formatCurrency(value) {
  return new Intl.NumberFormat("zh-CN", {
    style: "currency", currency: "CNY", maximumFractionDigits: 0,
  }).format(value || 0);
}

function formatDate(value) {
  if (!value) return "—";
  return value.slice(0, 10).replaceAll("-", ".");
}

function formatDateTime(value) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat("zh-CN", {
    month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit",
  }).format(date);
}

function sourceLabel(strategy) {
  return { manual: "人工复核", hybrid: "规则 + 模型", rules: "规则引擎", model: "本地模型" }[strategy] || strategy;
}

function renderMetrics() {
  const analytics = state.analytics;
  if (!analytics) return;
  const topPrimary = [...analytics.primary].sort((left, right) => right.count - left.count)[0];
  const rangeLabel = `${formatDate(analytics.from)} – ${formatDate(analytics.to)}`;
  dom.metrics.innerHTML = `
    <article class="metric-card" style="--metric-tint: rgba(217, 94, 63, .08)">
      <div class="metric-label">流失用户</div>
      <div class="metric-value">${analytics.totalUsers}<small>户</small></div>
      <div class="metric-foot">${h(rangeLabel)}</div>
    </article>
    <article class="metric-card" style="--metric-tint: rgba(23, 104, 95, .08)">
      <div class="metric-label">多原因用户</div>
      <div class="metric-value">${analytics.multiReasonUsers}<small>户</small></div>
      <div class="metric-foot">占当前人群 <b>${analytics.multiReasonRate}%</b></div>
    </article>
    <article class="metric-card" style="--metric-tint: rgba(78, 142, 232, .08)">
      <div class="metric-label">平均原因数</div>
      <div class="metric-value">${analytics.averageReasons}<small>个 / 人</small></div>
      <div class="metric-foot">主因与次因同时保留</div>
    </article>
    <article class="metric-card" style="--metric-tint: rgba(232, 137, 82, .08)">
      <div class="metric-label">流失 MRR</div>
      <div class="metric-value">${formatCurrency(analytics.totalMrr)}</div>
      <div class="metric-foot">最常见的归因为 <b>${h(topPrimary?.label || "—")}</b></div>
    </article>`;
}

function renderTrend() {
  const analytics = state.analytics;
  if (!analytics) return;
  const mode = state.chartMode;
  const totals = new Map();
  analytics.trend.forEach((bucket) => {
    const counts = mode === "primary" ? bucket.primary : bucket.secondary;
    const total = Object.values(counts).reduce((sum, value) => sum + value, 0);
    totals.set(bucket.period, total);
  });
  const activeReasons = state.meta.reasons.filter((reason) =>
    analytics.trend.some((bucket) => (bucket[mode]?.[reason.code] || 0) > 0));
  dom.chartLegend.innerHTML = state.meta.reasons.map((reason) => `
    <span class="legend-item" style="--reason-color:${h(reason.color)}">
      <i class="legend-dot"></i>${h(reason.label)}
    </span>`).join("");
  if (!analytics.trend.length) {
    dom.trendChart.innerHTML = '<div class="chart-empty">当前时间段没有可展示数据</div>';
    return;
  }
  dom.trendChart.innerHTML = analytics.trend.map((bucket) => {
    const counts = mode === "primary" ? bucket.primary : bucket.secondary;
    const total = totals.get(bucket.period) || 0;
    const segmentReasons = activeReasons.length ? activeReasons : state.meta.reasons;
    const segments = segmentReasons.map((reason) => {
      const count = counts?.[reason.code] || 0;
      if (!count || !total) return "";
      const share = count / total * 100;
      return `<span class="chart-segment" style="height:${share}%;--reason-color:${h(reason.color)}"
        title="${h(reason.label)}：${count}"></span>`;
    }).join("");
    const tip = state.meta.reasons
      .filter((reason) => (counts?.[reason.code] || 0) > 0)
      .map((reason) => `${reason.label} ${counts[reason.code]}`)
      .join(" · ");
    const unit = mode === "primary" ? "人" : "次";
    return `
      <div class="chart-column" title="${h(tip || "无数据")}">
        <span class="chart-total">${total ? `${total}${unit}` : "—"}</span>
        <div class="chart-bar" style="height:${total ? "158px" : "2px"}">${segments}</div>
        <span class="chart-label">${h(bucket.label)}</span>
      </div>`;
  }).join("");
}

function renderDistribution() {
  const analytics = state.analytics;
  if (!analytics) return;
  const maxCount = Math.max(1, ...analytics.primary.map((item) => item.count));
  dom.distributionList.innerHTML = analytics.primary.map((item) => {
    const meta = reasonMeta(item.code);
    const fill = item.count / maxCount * 100;
    const share = analytics.totalUsers ? item.count / analytics.totalUsers * 100 : 0;
    return `
      <div class="distribution-row">
        <span class="distribution-name" style="--reason-color:${h(meta.color)}"><i></i>${h(item.label)}</span>
        <span class="distribution-track"><span class="distribution-fill"
          style="width:${fill}%;--reason-color:${h(meta.color)}"></span></span>
        <span class="distribution-count" title="占全部用户 ${share.toFixed(1)}%">${item.count}</span>
      </div>`;
  }).join("");
  dom.multiCalloutTitle.textContent = `${analytics.multiReasonUsers} 位多原因用户`;
  dom.multiCalloutText.textContent = analytics.multiReasonUsers
    ? `复合归因占比 ${analytics.multiReasonRate}%，主因与次因均进入趋势统计。`
    : "当前范围内尚未识别到复合归因，继续关注后续分析版本。";
}

function renderUsers() {
  dom.userCount.textContent = String(state.cohort.length);
  if (!state.cohort.length) {
    dom.userList.innerHTML = '<div class="list-empty">当前筛选条件下没有用户。</div>';
    return;
  }
  dom.userList.innerHTML = state.cohort.map((record) => {
    const { user, latest } = record;
    const primary = latest?.reasons?.find((reason) => reason.rank === 1);
    const primaryMeta = reasonMeta(primary?.code || latest?.primaryReason);
    const secondary = (latest?.reasons || []).filter((reason) => reason.rank > 1);
    const visibleSecondary = secondary.slice(0, 2);
    const extra = secondary.length - visibleSecondary.length;
    const active = state.selectedUserId === user.id;
    const manual = latest?.strategy === "manual" ? " manual" : "";
    return `
      <button class="user-row${active ? " active" : ""}" type="button" data-user-id="${h(user.id)}">
        <span class="avatar">${h(user.name.slice(0, 1))}</span>
        <span class="user-identity">
          <span class="user-name-line"><strong>${h(user.name)}</strong><span>${h(user.id)}</span></span>
          <span class="user-company">${h(user.company)} · ${h(user.plan)}</span>
          <span class="reason-line">
            ${latest ? `<span class="reason-pill" style="--reason-color:${h(primaryMeta.color)}">${h(primaryMeta.label)}</span>` : ""}
            ${visibleSecondary.map((reason) => {
              const meta = reasonMeta(reason.code);
              return `<span class="reason-pill secondary" style="--reason-color:${h(meta.color)}">${h(meta.label)}</span>`;
            }).join("")}
            ${extra > 0 ? `<span class="reason-more">+${extra}</span>` : ""}
          </span>
        </span>
        <span class="user-side">
          <span class="user-date">${formatDate(user.churnDate)}</span>
          <span class="version-tag${manual}">v${latest?.version || 0}${manual ? " 人工" : ""}</span>
        </span>
      </button>`;
  }).join("");
}

function renderDetail() {
  const detail = state.detail;
  if (!detail) {
    renderEmptyDetail();
    return;
  }
  dom.detailEmpty.hidden = true;
  dom.detailContent.hidden = false;
  const history = detail.history || [];
  const latest = detail.latest || history[0];
  const selected = history.find((version) => version.id === state.selectedVersionId) || latest;
  if (!selected) {
    dom.detailContent.innerHTML = '<div class="detail-empty"><h2>暂无归因版本</h2><p>请先运行一次归因分析。</p></div>';
    return;
  }
  const isHistorical = latest && selected.id !== latest.id;
  const user = detail.user;
  const primary = reasonMeta(selected.primaryReason);
  dom.detailContent.innerHTML = `
    <header class="detail-hero">
      <div class="detail-hero-top">
        <div class="detail-person">
          <span class="avatar">${h(user.name.slice(0, 1))}</span>
          <div>
            <h2>${h(user.name)}</h2>
            <div class="detail-company">${h(user.company)}</div>
            <div class="detail-meta">
              <span>${h(user.id)}</span>
              <span>${h(user.plan)} · ${formatCurrency(user.mrr)} MRR</span>
              <span>流失于 <b>${formatDate(user.churnDate)}</b></span>
              <span>负责人 <b>${h(user.owner)}</b></span>
            </div>
          </div>
        </div>
        <div class="detail-actions">
          <button class="button button-ghost" type="button" data-action="adjust">人工复核</button>
          <button class="button button-accent" type="button" data-action="reanalyze">重新归因</button>
        </div>
      </div>
    </header>
    <nav class="detail-tabs" aria-label="详情视图">
      <button class="detail-tab${state.detailTab === "conclusion" ? " active" : ""}"
        type="button" data-action="tab" data-tab="conclusion">结论详情</button>
      <button class="detail-tab${state.detailTab === "diff" ? " active" : ""}"
        type="button" data-action="tab" data-tab="diff">版本差异<span class="tab-count">${history.length}</span></button>
    </nav>
    <div class="detail-body">
      ${state.detailTab === "diff" ? renderDiffView() : renderConclusion(selected, latest, isHistorical, primary)}
    </div>`;
}

function renderConclusion(selected, latest, isHistorical, primary) {
  const reasons = selected.reasons || [];
  const secondary = reasons.filter((reason) => reason.rank > 1);
  const title = `主因：${primary.label}` +
    (secondary.length ? ` · 次因：${secondary.map((reason) => reasonMeta(reason.code).label).join("、")}` : " · 单一原因");
  const actor = selected.actor ? ` · ${selected.actor}` : "";
  const history = state.detail.history || [];
  return `
    <section class="conclusion-banner${isHistorical ? " historical" : ""}">
      <span class="conclusion-index">v${selected.version}</span>
      <div class="conclusion-copy">
        <div class="conclusion-title">
          <strong>${h(title)}</strong>
          <span class="source-chip">${h(sourceLabel(selected.strategy))}</span>
          <span class="source-chip">${formatDateTime(selected.createdAt)}</span>
        </div>
        <p>${h(selected.changeSummary || "当前生效结论")}${h(actor)}</p>
        ${selected.note ? `<p class="conclusion-note">复核说明：${h(selected.note)}</p>` : ""}
      </div>
      ${isHistorical ? `<button class="return-latest" type="button" data-action="latest">返回最新 v${latest.version}</button>` : ""}
    </section>
    <section class="reason-stack" aria-label="归因原因及依据">
      ${reasons.map(renderReasonCard).join("")}
    </section>
    <section class="version-section">
      <div class="section-title-row">
        <h3>版本时间线</h3>
        <span>历史结论只读 · 共 ${history.length} 个版本</span>
      </div>
      <div class="version-timeline">
        ${history.map((version) => {
          const meta = reasonMeta(version.primaryReason);
          return `
            <button class="version-node${version.id === selected.id ? " active" : ""}" type="button"
              data-action="version" data-version-id="${h(version.id)}"
              title="${h(version.changeSummary || "")}">
              <b>v${version.version} · ${h(meta.label)}</b>
              <span>${h(sourceLabel(version.strategy))} · ${h(version.ruleVersion)}</span>
              <em>${formatDateTime(version.createdAt)}${version.id === latest.id ? " · 最新" : ""}</em>
            </button>`;
        }).join("")}
      </div>
    </section>`;
}

function renderReasonCard(reason) {
  const meta = reasonMeta(reason.code);
  const primary = reason.rank === 1;
  const evidence = reason.evidence || [];
  return `
    <article class="reason-card${primary ? " primary" : ""}" style="--reason-color:${h(meta.color)}">
      <div class="reason-head">
        <span class="rank-chip">${primary ? "主因" : "次因"}</span>
        <div class="reason-title">
          <strong>${h(meta.label)}</strong>
          <p>${h(reason.summary || meta.description)}</p>
        </div>
        <div class="score-wrap" title="归因置信分">
          <b>${reason.score}</b>
          <span class="score-track"><span class="score-fill" style="width:${Math.min(100, reason.score)}%"></span></span>
        </div>
      </div>
      <div class="evidence-list">
        ${evidence.map(renderEvidence).join("")}
      </div>
    </article>`;
}

function renderEvidence(evidence) {
  const source = { rule: "规则", model: "模型", manual: "人工" }[evidence.source] || evidence.source;
  return `
    <div class="evidence-item">
      <span class="evidence-source ${h(evidence.source)}">${h(source)}</span>
      <div class="evidence-copy">
        <strong>${h(evidence.title)}</strong>
        <p>${h(evidence.detail)}</p>
      </div>
    </div>`;
}

function renderDiffView() {
  const history = state.detail?.history || [];
  if (history.length < 2) {
    return '<div class="list-empty">当前只有一个版本，产生新版本后即可比较差异。</div>';
  }
  const ascending = [...history].sort((left, right) => left.version - right.version);
  if (!state.diffFrom || !state.diffTo) {
    state.diffTo = history[0].id;
    state.diffFrom = history[1].id;
  }
  const optionFor = (version, selectedID) => {
    const label = `v${version.version} · ${sourceLabel(version.strategy)} · ${formatDateTime(version.createdAt)}`;
    return `<option value="${h(version.id)}"${version.id === selectedID ? " selected" : ""}>${h(label)}</option>`;
  };
  const fromOptions = ascending.map((version) => optionFor(version, state.diffFrom)).join("");
  const toOptions = ascending.map((version) => optionFor(version, state.diffTo)).join("");
  let content = '<div class="list-empty">选择两个版本后查看差异。</div>';
  if (state.diff) {
    content = renderDiffResult(state.diff);
  }
  return `
    <div class="diff-toolbar">
      <label>起始版本<select id="diffFrom">${fromOptions}</select></label>
      <span class="diff-arrow">→</span>
      <label>目标版本<select id="diffTo">${toOptions}</select></label>
      <button class="button button-primary" type="button" data-action="compare">比较</button>
    </div>
    <div id="diffResult">${content}</div>`;
}

function renderDiffResult(diff) {
  const primaryFrom = reasonMeta(diff.from.primaryReason);
  const primaryTo = reasonMeta(diff.to.primaryReason);
  const secondaryAdded = diff.addedSecondary.map((item) => item.label).join("、") || "无";
  const secondaryRemoved = diff.removedSecondary.map((item) => item.label).join("、") || "无";
  const scoreRows = diff.scoreChanges.filter((change) =>
    change.fromRank !== change.toRank || change.fromScore !== change.toScore);
  return `
    <div class="diff-summary">${h(diff.summary)}</div>
    <div class="diff-grid">
      <section class="diff-panel">
        <h3>主次因结构</h3>
        <div class="diff-role"><span>主因</span><span>${h(primaryFrom.label)} → ${h(primaryTo.label)}</span></div>
        <div class="diff-role"><span>新增次因</span><span class="${diff.addedSecondary.length ? "up" : ""}">${h(secondaryAdded)}</span></div>
        <div class="diff-role"><span>移除次因</span><span class="${diff.removedSecondary.length ? "down" : ""}">${h(secondaryRemoved)}</span></div>
      </section>
      <section class="diff-panel">
        <h3>排序与置信分</h3>
        ${scoreRows.length ? scoreRows.map((change) => `
          <div class="diff-role">
            <span>${h(change.label)} · ${rankLabel(change.fromRank)} → ${rankLabel(change.toRank)}</span>
            <span class="${change.toScore > change.fromScore ? "up" : "down"}">${change.fromScore} → ${change.toScore}</span>
          </div>`).join("") : '<p class="diff-empty">原因排序与置信分无变化。</p>'}
      </section>
      <section class="diff-panel wide">
        <h3>依据变化</h3>
        ${renderEvidenceDiff(diff.evidenceAdded, "added", "新增依据")}
        ${renderEvidenceDiff(diff.evidenceRemoved, "removed", "移除依据")}
        ${!diff.evidenceAdded.length && !diff.evidenceRemoved.length ? '<p class="diff-empty">证据集合无变化。</p>' : ""}
      </section>
    </div>`;
}

function renderEvidenceDiff(groups, className, emptyLabel) {
  if (!groups.length) return "";
  return `<div class="evidence-diff-group"><strong>${emptyLabel}</strong>${groups.map((group) =>
    group.items.map((item) =>
      `<div class="evidence-diff-line ${className}">${h(group.reason)} · ${h(item.title)}</div>`).join("")
  ).join("")}</div>`;
}

function rankLabel(rank) {
  if (!rank) return "未入选";
  return rank === 1 ? "主因" : `次因 ${rank - 1}`;
}

// Keep dialog inputs in sync when the diff tab is re-rendered.
document.addEventListener("change", (event) => {
  if (event.target.id === "diffFrom") state.diffFrom = event.target.value;
  if (event.target.id === "diffTo") state.diffTo = event.target.value;
});

init();
