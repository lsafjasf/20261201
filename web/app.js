"use strict";

const DEFAULT_MESSAGE = "课程还没开课，我现在申请退款还来得及吗？当时承诺 7 天无理由，另外企业发票抬头也填错了。";
const EXAMPLES = [
  { label: "退款期限 · 发票抬头", text: DEFAULT_MESSAGE },
  { label: "优惠券叠加", text: "我有两张优惠券，可以一起用吗？销售说还能叠加会员折扣。" },
  { label: "直播回放时效", text: "课程快结束了，直播回放之后还能看多久？" },
  { label: "降价补差价", text: "刚买完课程就降价了，可以申请补差价吗？" },
];

const state = {
  data: null,
  view: "match",
  message: DEFAULT_MESSAGE,
  match: null,
  matchLoading: false,
  matchDirty: false,
  historyFilter: "all",
  modal: null,
  busy: false,
};

const icons = {
  search: '<svg viewBox="0 0 24 24" fill="none"><circle cx="10.8" cy="10.8" r="6.2" stroke="currentColor" stroke-width="1.8"/><path d="m16 16 4.2 4.2" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/></svg>',
  spark: '<svg viewBox="0 0 24 24" fill="none"><path d="M12 3.8c.7 4.4 2.9 6.6 7.2 7.2-4.3.7-6.5 2.9-7.2 7.2-.7-4.3-2.9-6.5-7.2-7.2 4.3-.6 6.5-2.8 7.2-7.2Z" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/><path d="M19 16.2c.3 1.8 1.2 2.7 3 3-1.8.3-2.7 1.2-3 3-.3-1.8-1.2-2.7-3-3 1.8-.3 2.7-1.2 3-3Z" fill="currentColor" opacity=".55"/></svg>',
  alert: '<svg viewBox="0 0 24 24" fill="none"><path d="M12 3.7 2.6 20h18.8L12 3.7Z" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round"/><path d="M12 9v4.6M12 17.1h.01" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"/></svg>',
  info: '<svg viewBox="0 0 24 24" fill="none"><circle cx="12" cy="12" r="9" stroke="currentColor" stroke-width="1.7"/><path d="M12 11v5M12 8h.01" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"/></svg>',
  clock: '<svg viewBox="0 0 24 24" fill="none"><circle cx="12" cy="12" r="8.5" stroke="currentColor" stroke-width="1.7"/><path d="M12 7.5V12l3 2" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"/></svg>',
  link: '<svg viewBox="0 0 24 24" fill="none"><path d="m9.3 14.7 5.4-5.4M8 17.5l-1.2 1.2a3.7 3.7 0 0 1-5.2-5.2l3.2-3.2a3.7 3.7 0 0 1 5.2 0M16 6.5l1.2-1.2a3.7 3.7 0 0 1 5.2 5.2l-3.2 3.2a3.7 3.7 0 0 1-5.2 0" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>',
  check: '<svg viewBox="0 0 24 24" fill="none"><path d="m5 12.5 4.4 4.4L19 7.3" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>',
  arrow: '<svg viewBox="0 0 24 24" fill="none"><path d="M5 12h14M14 7l5 5-5 5" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>',
  plus: '<svg viewBox="0 0 24 24" fill="none"><path d="M12 5v14M5 12h14" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/></svg>',
  close: '<svg viewBox="0 0 24 24" fill="none"><path d="m6 6 12 12M18 6 6 18" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/></svg>',
  user: '<svg viewBox="0 0 24 24" fill="none"><circle cx="12" cy="8" r="3.5" stroke="currentColor" stroke-width="1.6"/><path d="M5.5 20c.5-4 2.8-6 6.5-6s6 2 6.5 6" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>',
  book: '<svg viewBox="0 0 24 24" fill="none"><path d="M4.5 5.2h5.4c1.7 0 3 1.2 3 2.8v11c0-1.6-1.3-2.8-3-2.8H4.5V5.2Z" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/><path d="M19.5 5.2h-3.6c-1.7 0-3 1.2-3 2.8v11c0-1.6 1.3-2.8 3-2.8h3.6V5.2Z" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/></svg>',
  document: '<svg viewBox="0 0 24 24" fill="none"><path d="M6 3.8h8l4 4V20H6V3.8Z" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/><path d="M14 3.8V8h4M9 12h6M9 15.5h6" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/></svg>',
  refresh: '<svg viewBox="0 0 24 24" fill="none"><path d="M19.5 8A8 8 0 1 0 20 14" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"/><path d="M19.5 3.8V8h-4.2" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"/></svg>',
  quote: '<svg viewBox="0 0 24 24" fill="none"><path d="M6.3 17.5c-1.5-1-2.3-2.5-2.3-4.4 0-3.6 2.1-6 5.6-6.8l.7 1.8c-2 .7-3.2 2-3.4 3.6.3-.1.7-.2 1.1-.2 1.4 0 2.4 1 2.4 2.5s-1.1 2.7-2.8 2.7c-.5 0-1-.1-1.3-.2Zm9.2 0c-1.5-1-2.3-2.5-2.3-4.4 0-3.6 2.1-6 5.6-6.8l.7 1.8c-2 .7-3.2 2-3.4 3.6.3-.1.7-.2 1.1-.2 1.4 0 2.4 1 2.4 2.5s-1.1 2.7-2.8 2.7c-.5 0-1-.1-1.3-.2Z" fill="currentColor"/></svg>',
  shield: '<svg viewBox="0 0 24 24" fill="none"><path d="M12 3.2 19 6v5.3c0 4.2-2.5 7.4-7 9.2-4.5-1.8-7-5-7-9.2V6l7-2.8Z" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/><path d="m8.8 11.8 2.2 2.2 4.4-4.4" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"/></svg>',
  keyboard: '<svg viewBox="0 0 24 24" fill="none"><rect x="3" y="6.5" width="18" height="11" rx="2" stroke="currentColor" stroke-width="1.5"/><path d="M6.5 10h.01M9.8 10h.01M13.1 10h.01M16.4 10h.01M7.5 14h9" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/></svg>',
  layers: '<svg viewBox="0 0 24 24" fill="none"><path d="m12 3.5 8 4.2-8 4.2-8-4.2 8-4.2Z" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"/><path d="m4 12 8 4.2 8-4.2M4 16.2l8 4.2 8-4.2" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
};

function icon(name) {
  return icons[name] || icons.info;
}

function escapeHTML(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

function dateTime(value) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return new Intl.DateTimeFormat("zh-CN", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(date).replaceAll("/", "-");
}

function shortDate(value) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return new Intl.DateTimeFormat("zh-CN", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(date).replaceAll("/", "-");
}

async function request(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    ...options,
  });
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(payload.error || `请求失败（${response.status}）`);
  }
  return payload;
}

function findKnowledge(id) {
  return state.data.knowledge.find((entry) => entry.id === id);
}

function findAdoption(id) {
  return state.data.adoptions.find((entry) => entry.id === id);
}

function publishedForQuestion(questionId) {
  return state.data.knowledge
    .filter((entry) => entry.question_id === questionId && entry.status === "published")
    .sort((a, b) => versionValue(b.policy_version) - versionValue(a.policy_version));
}

function versionValue(version) {
  return String(version || "")
    .replace(/^v/i, "")
    .split(".")
    .reduce((total, part) => total * 100 + (Number(part) || 0), 0);
}

function scenarioFor(id) {
  return state.data.scenarios.find((scenario) => scenario.id === id);
}

function getLatestKnowledge(questionId) {
  return publishedForQuestion(questionId)[0] || null;
}

function statusMeta(status) {
  const map = {
    needs_review: { label: "待复核", className: "needs-review" },
    current: { label: "当前有效", className: "current" },
    reviewed: { label: "已复核", className: "reviewed" },
    pending_review: { label: "待知识运营审核", className: "needs-review" },
  };
  return map[status] || { label: status, className: "neutral" };
}

function reviewItems() {
  return state.data.adoptions.filter((entry) => entry.review_status === "needs_review");
}

async function init() {
  const now = new Date();
  document.querySelector("#todayLabel").textContent = new Intl.DateTimeFormat("zh-CN", {
    month: "long",
    day: "numeric",
    weekday: "short",
  }).format(now);
  bindEvents();
  try {
    await refreshData();
    const hashView = location.hash.replace("#", "");
    state.view = ["match", "history", "knowledge"].includes(hashView) ? hashView : "match";
    navigate(state.view, false);
    if (state.view === "match") {
      await runMatch(false);
    }
  } catch (error) {
    document.querySelector("#viewRoot").innerHTML = renderFatalState(error.message);
  }
}

async function refreshData() {
  state.data = await request("/api/bootstrap");
  renderChrome();
}

function renderChrome() {
  const stats = state.data.stats;
  const reviewCount = stats.needs_review;
  const topCount = document.querySelector("#topReviewCount");
  topCount.textContent = reviewCount;
  topCount.dataset.zero = String(reviewCount === 0);
  document.querySelector("#reviewShortcut").setAttribute("aria-label", `${reviewCount} 条历史回复待复核`);
  document.querySelector("#navReviewCount").textContent = reviewCount || "";
  document.querySelector("#navConflictCount").textContent = stats.conflicts || "";
  document.querySelectorAll(".nav-item[data-view]").forEach((button) => {
    button.classList.toggle("active", button.dataset.view === state.view);
  });
  const titles = { match: "异议匹配", history: "采纳记录", knowledge: "知识版本" };
  document.querySelector("#pageTitle").textContent = titles[state.view] || "异议匹配";
  const flashRoot = document.querySelector("#flashRoot");
  if (reviewCount > 0 && state.view !== "history") {
    flashRoot.innerHTML = `
      <div class="review-banner">
        <span class="review-banner-icon">${icon("alert")}</span>
        <div class="review-banner-copy">
          <strong>知识版本已变化，${reviewCount} 条历史回复需要复核</strong>
          <p>旧回复仍保留当时的引用号与版本快照，不会被自动覆盖。</p>
        </div>
        <button class="btn btn-sm" type="button" data-review-shortcut>立即查看</button>
      </div>`;
  } else {
    flashRoot.innerHTML = "";
  }
}

function renderFatalState(message) {
  return `
    <div class="empty-state">
      <span class="empty-state-icon">${icon("alert")}</span>
      <h3>无法连接本地服务</h3>
      <p>${escapeHTML(message)}。请确认 Go 服务已启动，并且 data 目录中的 JSON 文件完整。</p>
      <button class="btn btn-outline" type="button" onclick="location.reload()">${icon("refresh")}重新加载</button>
    </div>`;
}

function toast(title, message, type = "success") {
  const root = document.querySelector("#toastRoot");
  const node = document.createElement("div");
  node.className = `toast ${type === "error" ? "error" : ""}`;
  node.innerHTML = `
    <span class="toast-icon">${icon(type === "error" ? "alert" : "check")}</span>
    <div><strong>${escapeHTML(title)}</strong><p>${escapeHTML(message)}</p></div>`;
  root.appendChild(node);
  window.setTimeout(() => {
    node.style.opacity = "0";
    node.style.transform = "translateY(6px)";
    node.style.transition = "opacity .18s ease, transform .18s ease";
    window.setTimeout(() => node.remove(), 200);
  }, 3600);
}

function bindEvents() {
  document.addEventListener("click", (event) => {
    const viewButton = event.target.closest("[data-view]");
    if (viewButton) {
      navigate(viewButton.dataset.view);
      return;
    }
    if (event.target.closest("#reviewShortcut, [data-review-shortcut]")) {
      state.historyFilter = "needs_review";
      navigate("history");
      return;
    }
    if (event.target.closest("#matchButton")) {
      runMatch(true);
      return;
    }
    const example = event.target.closest("[data-example]");
    if (example) {
      state.message = example.dataset.example;
      const input = document.querySelector("#objectionInput");
      if (input) input.value = state.message;
      return;
    }
    const adopt = event.target.closest("[data-adopt]");
    if (adopt) {
      openAdoptModal(adopt.dataset.adopt);
      return;
    }
    const candidate = event.target.closest("[data-candidate]");
    if (candidate) {
      openCandidateModal(candidate.dataset.question, candidate.dataset.candidate || "");
      return;
    }
    const review = event.target.closest("[data-review]");
    if (review) {
      openReviewModal(review.dataset.review);
      return;
    }
    const publish = event.target.closest("[data-publish]");
    if (publish) {
      openPublishModal(publish.dataset.publish);
      return;
    }
    const historyFilter = event.target.closest("[data-history-filter]");
    if (historyFilter) {
      state.historyFilter = historyFilter.dataset.historyFilter;
      renderCurrentView();
      return;
    }
    if (event.target.closest("[data-close-modal]")) {
      closeModal();
      return;
    }
    if (event.target.classList.contains("modal-backdrop")) {
      closeModal();
    }
  });

  document.addEventListener("input", (event) => {
    if (event.target.id === "objectionInput") {
      state.message = event.target.value;
    }
  });

  document.addEventListener("submit", async (event) => {
    if (!event.target.matches("[data-form]")) return;
    event.preventDefault();
    const formType = event.target.dataset.form;
    if (formType === "adopt") await submitAdoption(event.target);
    if (formType === "review") await submitReview(event.target);
    if (formType === "candidate") await submitCandidate(event.target);
    if (formType === "publish") await submitPublish(event.target);
  });

  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && state.modal) {
      closeModal();
      return;
    }
    if ((event.ctrlKey || event.metaKey) && event.key === "Enter" && state.view === "match") {
      event.preventDefault();
      runMatch(true);
    }
    if (!event.target.matches("input, textarea, select") && ["1", "2", "3"].includes(event.key)) {
      navigate(["match", "history", "knowledge"][Number(event.key) - 1]);
    }
  });
}

function navigate(view, updateHash = true) {
  if (!["match", "history", "knowledge"].includes(view)) return;
  state.view = view;
  if (updateHash && location.hash !== `#${view}`) {
    history.replaceState(null, "", `#${view}`);
  }
  closeModal();
  renderChrome();
  if (view === "match" && state.matchDirty) {
    state.matchDirty = false;
    runMatch(false);
    window.scrollTo({ top: 0, behavior: "smooth" });
    return;
  }
  renderCurrentView();
  window.scrollTo({ top: 0, behavior: "smooth" });
}

function renderCurrentView() {
  if (!state.data) return;
  if (state.view === "history") {
    renderHistoryView();
  } else if (state.view === "knowledge") {
    renderKnowledgeView();
  } else {
    renderMatchView();
  }
}

async function runMatch(showToast) {
  const message = state.message.trim();
  if (!message) {
    toast("还没有客户原话", "请先粘贴一条客户异议，再进行匹配。", "error");
    document.querySelector("#objectionInput")?.focus();
    return;
  }
  state.matchLoading = true;
  if (state.view !== "match") state.view = "match";
  renderChrome();
  renderMatchView();
  try {
    state.match = await request("/api/match", {
      method: "POST",
      body: JSON.stringify({ message }),
    });
    state.matchLoading = false;
    renderMatchView();
    if (showToast) {
      toast("匹配完成", `按场景命中 ${state.match.result_count} 条应答，其中 ${state.match.conflict_count} 组存在版本冲突。`);
      window.setTimeout(() => {
        document.querySelector(".match-results")?.scrollIntoView({ behavior: "smooth", block: "start" });
      }, 80);
    }
  } catch (error) {
    state.matchLoading = false;
    renderMatchView();
    toast("匹配失败", error.message, "error");
  }
}

function renderMatchView() {
  const stats = state.data.stats;
  const result = state.match;
  const badges = [
    `<span class="pill mock">本地 Mock · ${escapeHTML(state.data.model.model || "规则匹配")}</span>`,
    `<span class="pill">按场景优先级排序</span>`,
  ];
  if (stats.conflicts > 0) {
    badges.push(`<span class="pill conflict">${stats.conflicts} 组版本冲突</span>`);
  }
  document.querySelector("#viewRoot").innerHTML = `
    <section class="workspace-intro">
      <div>
        <div class="section-kicker">从客户原话开始</div>
        <h2>先听懂异议，再给出有依据的回应</h2>
        <p>系统按业务场景排序知识条目；同题存在多个政策版本时，全部并列展示，版本选择始终由销售人工确认。</p>
      </div>
      <div class="intro-badges">${badges.join("")}</div>
    </section>

    <section class="composer-card" aria-label="客户异议输入">
      <div class="composer-head">
        <div class="composer-label"><span class="composer-label-index">01</span>客户原话</div>
        <span class="composer-head-note">不会调用外部模型 · 数据留在本机</span>
      </div>
      <div class="composer-body">
        <textarea class="objection-input" id="objectionInput" aria-label="输入客户异议内容"
          placeholder="粘贴客户发来的原话，例如：课程还没开课，能退款吗？">${escapeHTML(state.message)}</textarea>
      </div>
      <div class="composer-examples">
        <span>示例</span>
        ${EXAMPLES.map((example) => `<button class="example-chip" type="button" data-example="${escapeHTML(example.text)}">${escapeHTML(example.label)}</button>`).join("")}
      </div>
      <div class="composer-foot">
        <div class="composer-foot-hint">
          <span>${icon("shield")}引用号与版本自动固化</span>
          <span>${icon("layers")}同题多版本并列</span>
        </div>
        <div class="composer-actions">
          <span class="shortcut-hint">Ctrl ↵</span>
          <button class="btn btn-primary" id="matchButton" type="button" ${state.matchLoading ? "disabled" : ""}>
            ${state.matchLoading ? '<span class="spinner" style="width:14px;height:14px;margin:0;border-width:1.5px"></span>匹配中…' : `${icon("search")}匹配应答`}
          </button>
        </div>
      </div>
    </section>

    <div id="matchResults">${renderMatchResults(result)}</div>`;
}

function renderMatchResults(result) {
  if (state.matchLoading) {
    return `
      <section class="match-results">
        <div class="loading-state" style="min-height:250px">
          <span class="spinner"></span>
          <p>正在按场景检索本地知识库…</p>
        </div>
      </section>`;
  }
  if (!result) return "";
  if (!result.scenarios?.length) {
    return `
      <section class="match-results">
        <div class="empty-state">
          <span class="empty-state-icon">${icon("search")}</span>
          <h3>暂未找到可引用应答</h3>
          <p>本地 Mock 没有识别到足够明确的场景或关键词。可以补充课程类型、退款时间、订单状态等信息后重试。</p>
        </div>
      </section>`;
  }

  const meta = result.model;
  const keywordTags = (meta.keywords || []).slice(0, 5)
    .map((word) => `<span class="trace-keyword">${escapeHTML(word)}</span>`).join("");
  return `
    <section class="match-results" aria-label="匹配结果">
      <div class="results-toolbar">
        <div class="results-heading">
          <h2>匹配应答</h2>
          <span>${result.scenarios.length} 个场景 · ${result.result_count} 条知识</span>
        </div>
        <div class="results-meta">
          <span class="pill mock">本地 Mock 已分析</span>
          ${result.conflict_count ? `<span class="pill conflict">${result.conflict_count} 组待人工判断</span>` : `<span class="pill current">版本校验通过</span>`}
        </div>
      </div>
      <div class="model-trace">
        <span class="model-trace-glyph">${icon("spark")}</span>
        <span><strong>匹配说明：</strong>${escapeHTML(meta.summary)}</span>
        <div class="trace-keywords">${keywordTags}</div>
      </div>
      <div class="scenario-stack">
        ${result.scenarios.map((scenario, index) => renderScenarioResult(scenario, index)).join("")}
      </div>
    </section>`;
}

function renderScenarioResult(scenario, index) {
  const groupCount = scenario.groups.length;
  const itemCount = scenario.groups.reduce((sum, group) => sum + group.responses.length, 0);
  return `
    <section class="scenario-block">
      <header class="scenario-header">
        <span class="scenario-order">0${index + 1}</span>
        <div class="scenario-title">
          <strong>${escapeHTML(scenario.scenario.name)}</strong>
          <span>${escapeHTML(scenario.scenario.description)}</span>
        </div>
        <span class="scenario-level">${groupCount} 个问题 · ${itemCount} 条应答 · 场景优先级 ${index + 1}</span>
      </header>
      <div class="group-stack">
        ${scenario.groups.map(renderQuestionGroup).join("")}
      </div>
    </section>`;
}

function renderQuestionGroup(group) {
  const conflicted = group.conflict;
  const existingCandidates = state.data.candidates.filter((item) => item.question_id === group.question_id);
  return `
    <article class="question-group ${conflicted ? "conflicted" : ""}">
      <header class="group-head">
        <span class="question-mark">?</span>
        <div class="group-head-copy">
          <h3>${escapeHTML(group.question)}</h3>
          <p>${conflicted ? `${group.responses.length} 个政策版本并列，等待销售人工判断` : "同题仅一个已发布版本"}</p>
        </div>
        <div class="group-head-side">
          ${conflicted ? `<span class="pill conflict">版本冲突</span>` : `<span class="pill current">版本唯一</span>`}
        </div>
      </header>
      ${conflicted ? `
        <div class="conflict-alert">
          ${icon("alert")}
          <span><strong>系统未选择默认版本。</strong>以下版本均与客户问题匹配，请结合生效时间与订单状态人工判断。</span>
          <em>不会自动采纳</em>
        </div>` : ""}
      <div class="response-grid ${conflicted ? "conflict-grid" : ""}">
        ${group.responses.map((response) => renderResponseCard(response, conflicted)).join("")}
      </div>
      ${existingCandidates.length ? `
        <div class="candidate-entry">
          ${icon("document")}
          <span>该问题已有 <strong>${existingCandidates.length} 条应答候选</strong>，最近提交于 ${dateTime(existingCandidates[0].submitted_at)}</span>
          <button class="btn btn-ghost btn-sm" type="button" data-view="history">查看候选</button>
        </div>` : ""}
      <footer class="group-footer">
        ${icon(conflicted ? "alert" : "check")}
        <span>${conflicted ? "并列版本已完整保留，系统不会替销售自动选择。" : "已核对引用号与政策版本，可人工采纳。"}</span>
        <button class="btn btn-outline btn-sm" type="button" data-question="${escapeHTML(group.question_id)}" data-candidate="">${icon("plus")}提交新应答候选</button>
      </footer>
    </article>`;
}

function renderResponseCard(response, conflicted) {
  const relevant = response.score >= 20 ? 3 : response.score >= 10 ? 2 : 1;
  const ownerInitial = String(response.owner || "知").replace(/.*·\s*/, "").slice(0, 1);
  return `
    <section class="response-card">
      <div class="response-topline">
        <span class="version-tag">${escapeHTML(response.policy_version)}</span>
        ${conflicted ? `<span class="pill conflict">并列版本</span>` : `<span class="pill current">已校验</span>`}
        <span class="match-score" title="匹配相关度来自本地规则评分">
          <span class="score-bars">
            ${[1, 2, 3].map((value) => `<i class="${value <= relevant ? "active" : ""}"></i>`).join("")}
          </span>
          ${relevant === 3 ? "高度相关" : "相关"}
        </span>
      </div>
      <p class="response-summary"><strong>政策摘要</strong>${escapeHTML(response.summary)}</p>
      <p class="response-answer">${escapeHTML(response.answer)}</p>
      <div class="response-meta">
        <span class="meta-item">${icon("link")}<strong>${escapeHTML(response.reference)}</strong></span>
        <span class="meta-dot"></span>
        <span class="meta-item">${icon("clock")}更新于 <strong>${dateTime(response.updated_at)}</strong></span>
      </div>
      <div class="response-actions">
        <span class="response-owner"><span class="mini-avatar">${escapeHTML(ownerInitial)}</span>${escapeHTML(response.owner)}</span>
        <button class="btn ${conflicted ? "btn-outline" : "btn-primary"} btn-sm" type="button" data-adopt="${escapeHTML(response.id)}">
          ${icon("check")}采纳此版本
        </button>
      </div>
    </section>`;
}

function setModal(content) {
  state.modal = true;
  const root = document.querySelector("#modalRoot");
  root.innerHTML = `
    <div class="modal-backdrop" role="presentation">
      <section class="modal-panel" role="dialog" aria-modal="true" aria-labelledby="modalTitle">
        ${content}
      </section>
    </div>`;
  document.body.style.overflow = "hidden";
  window.setTimeout(() => root.querySelector("textarea, input, select, button")?.focus(), 40);
}

function closeModal() {
  if (!state.modal) return;
  state.modal = null;
  document.querySelector("#modalRoot").innerHTML = "";
  document.body.style.overflow = "";
}

function modalError(form, message) {
  let node = form.querySelector(".form-error");
  if (!node) {
    node = document.createElement("div");
    node.className = "form-error";
    form.querySelector(".modal-body")?.prepend(node);
  }
  node.textContent = message;
}

function clearModalError(form) {
  form.querySelector(".form-error")?.remove();
}

function setFormBusy(form, busy, label) {
  state.busy = busy;
  const submit = form.querySelector('[type="submit"]');
  if (!submit) return;
  if (busy) {
    submit.dataset.label = submit.innerHTML;
    submit.disabled = true;
    submit.innerHTML = `<span class="spinner" style="width:13px;height:13px;margin:0;border-width:1.5px"></span>${escapeHTML(label)}`;
  } else {
    submit.disabled = false;
    if (submit.dataset.label) submit.innerHTML = submit.dataset.label;
  }
}

function openAdoptModal(knowledgeId) {
  const knowledge = findKnowledge(knowledgeId);
  if (!knowledge) return;
  const related = publishedForQuestion(knowledge.question_id);
  const conflicted = related.length > 1;
  setModal(`
    <div class="modal-head">
      <span class="modal-icon ${conflicted ? "amber" : "teal"}">${icon(conflicted ? "alert" : "check")}</span>
      <div class="modal-title">
        <h2 id="modalTitle">确认采纳 ${escapeHTML(knowledge.policy_version)}</h2>
        <p>${conflicted ? "同题存在多个版本，这是你的人工选择。" : "采纳后将固化当前引用与版本快照。"}</p>
      </div>
      <button class="icon-button modal-close" type="button" data-close-modal aria-label="关闭">${icon("close")}</button>
    </div>
    <form data-form="adopt">
      <input type="hidden" name="knowledge_id" value="${escapeHTML(knowledge.id)}">
      <div class="modal-body">
        <div class="choice-card">
          <div class="choice-card-top">
            <span class="version-tag">${escapeHTML(knowledge.policy_version)}</span>
            <span class="pill ${conflicted ? "conflict" : "current"}">${conflicted ? "人工选定版本" : "当前有效"}</span>
            <h3>${escapeHTML(knowledge.question)}</h3>
          </div>
          <p>${escapeHTML(knowledge.summary)}</p>
          <div class="choice-grid">
            <div><span>引用编号</span><strong>${escapeHTML(knowledge.reference)}</strong></div>
            <div><span>知识更新时间</span><strong>${dateTime(knowledge.updated_at)}</strong></div>
            <div><span>政策生效时间</span><strong>${dateTime(knowledge.effective_at)}</strong></div>
            <div><span>版本归属</span><strong>${escapeHTML(knowledge.owner)}</strong></div>
          </div>
        </div>
        <div class="form-field">
          <label for="adoptMessage">对应客户原话 <small>将与回复一起归档</small></label>
          <textarea id="adoptMessage" name="customer_message" style="min-height:86px" placeholder="粘贴本次客户异议原话">${escapeHTML(state.message)}</textarea>
        </div>
        <div class="form-field">
          <label for="adoptedBy">采纳人</label>
          <input id="adoptedBy" name="adopted_by" value="陈然" autocomplete="off">
        </div>
        <div class="group-footer" style="margin:0 -20px -17px;padding:10px 20px">
          ${icon(conflicted ? "info" : "shield")}
          <span>${conflicted ? "系统不会自动替换或合并其他并列版本。" : "归档后，后续知识更新会触发这条回复的复核提醒。"}</span>
        </div>
      </div>
      <div class="modal-foot">
        <span class="modal-foot-note">保存引用 <strong>${escapeHTML(knowledge.reference)}</strong></span>
        <button class="btn btn-ghost" type="button" data-close-modal>取消</button>
        <button class="btn btn-accent" type="submit">${icon("check")}确认采纳并归档</button>
      </div>
    </form>`);
}

function openCandidateModal(questionId, knowledgeId) {
  const question = state.data.knowledge.find((entry) => entry.question_id === questionId);
  if (!question) return;
  const versions = publishedForQuestion(questionId);
  const preferred = knowledgeId || "";
  const hasCandidate = state.data.candidates.some((item) => item.question_id === questionId);
  setModal(`
    <div class="modal-head">
      <span class="modal-icon">${icon("document")}</span>
      <div class="modal-title">
        <h2 id="modalTitle">提交新应答候选</h2>
        <p>${hasCandidate ? "该问题已有候选，本次提交将作为新的候选记录。" : "候选不会直接进入知识库，需知识运营复核。"}</p>
      </div>
      <button class="icon-button modal-close" type="button" data-close-modal aria-label="关闭">${icon("close")}</button>
    </div>
    <form data-form="candidate">
      <input type="hidden" name="question_id" value="${escapeHTML(questionId)}">
      <div class="modal-body">
        <div class="choice-card">
          <div class="choice-card-top">
            <span class="question-mark">?</span>
            <h3>${escapeHTML(question.question)}</h3>
          </div>
          <p>请选择一个知识版本作为候选引用。若同题存在冲突，系统不会预选任何版本。</p>
        </div>
        <div class="form-field">
          <label for="candidateKnowledge">引用知识版本 <small>必选</small></label>
          <select id="candidateKnowledge" name="knowledge_id" required>
            <option value="">请选择引用的版本</option>
            ${versions.map((entry) => `<option value="${escapeHTML(entry.id)}" ${entry.id === preferred ? "selected" : ""}>${escapeHTML(entry.policy_version)} · ${escapeHTML(entry.reference)}（更新于 ${dateTime(entry.updated_at)}）</option>`).join("")}
          </select>
        </div>
        <div class="form-field">
          <label for="candidateContent">候选应答内容 <small>至少 8 个字</small></label>
          <textarea id="candidateContent" name="content" required placeholder="写下建议沉淀的新回复，或基于最新政策补充的表达…"></textarea>
        </div>
        <div class="form-field">
          <label for="candidateNote">提交说明 <small>选填</small></label>
          <input id="candidateNote" name="note" placeholder="例如：适用于已购未开课的学员">
        </div>
        <div class="field-hint">提交后保留提交时间、引用号与版本，状态为「待知识运营审核」。</div>
      </div>
      <div class="modal-foot">
        <span class="modal-foot-note">系统不会用候选覆盖现行知识。</span>
        <button class="btn btn-ghost" type="button" data-close-modal>取消</button>
        <button class="btn btn-primary" type="submit">${icon("plus")}提交候选</button>
      </div>
    </form>`);
}

function nextVersionPreview(version) {
  const parts = String(version || "v1.0").replace(/^v/i, "").split(".");
  const major = Number(parts[0]) || 1;
  const minor = Number(parts[1]) || 0;
  return `v${major}.${minor + 1}`;
}

function openReviewModal(adoptionId) {
  const adoption = findAdoption(adoptionId);
  if (!adoption) return;
  const latest = getLatestKnowledge(adoption.question_id);
  const differs = latest && latest.id !== adoption.knowledge_id;
  const relatedCount = state.data.adoptions.filter((item) => item.question_id === adoption.question_id).length;
  setModal(`
    <div class="modal-head">
      <span class="modal-icon amber">${icon("alert")}</span>
      <div class="modal-title">
        <h2 id="modalTitle">复核历史回复</h2>
        <p>知识更新不会改写旧回复；请在核对后记录复核结论。</p>
      </div>
      <button class="icon-button modal-close" type="button" data-close-modal aria-label="关闭">${icon("close")}</button>
    </div>
    <form data-form="review">
      <input type="hidden" name="adoption_id" value="${escapeHTML(adoption.id)}">
      <div class="modal-body">
        <div class="choice-card">
          <div class="choice-card-top">
            <span class="version-tag">${escapeHTML(adoption.policy_version)}</span>
            <span class="reference">${escapeHTML(adoption.reference)}</span>
            <span class="pill needs-review">原回复版本</span>
          </div>
          <p><strong>${escapeHTML(adoption.question)}</strong></p>
          <p style="margin-top:6px">${escapeHTML(adoption.review_reason)}</p>
        </div>
        <div class="compare-box">
          <div class="compare-side">
            <span>采纳时的回复快照</span>
            <p>${escapeHTML(adoption.answer_snapshot)}</p>
          </div>
          <div class="compare-side latest">
            <span>${differs ? `最新知识 · ${escapeHTML(latest.policy_version)}` : "当前最高版本"}</span>
            <p>${escapeHTML(latest?.answer || "当前没有已发布知识版本。")}</p>
          </div>
        </div>
        <div class="form-field">
          <label for="reviewNote">复核结论 <small>会写入采纳记录</small></label>
          <textarea id="reviewNote" name="note" style="min-height:92px">${differs ? "已核对最新政策与客户订单状态，确认是否需要补充回复。" : "已核对当前知识版本，原回复内容仍适用。"}</textarea>
        </div>
        <div class="field-hint">该问题共有 ${relatedCount} 条历史采纳记录；本次操作只复核当前这一条。</div>
      </div>
      <div class="modal-foot">
        <span class="modal-foot-note">旧引用号与版本将永久保留。</span>
        <button class="btn btn-ghost" type="button" data-close-modal>稍后处理</button>
        <button class="btn btn-outline" type="button" data-question="${escapeHTML(adoption.question_id)}" data-candidate="${escapeHTML(latest?.id || "")}">${icon("plus")}提交新候选</button>
        <button class="btn btn-primary" type="submit">${icon("check")}标记已复核</button>
      </div>
    </form>`);
}

function openPublishModal(questionId) {
  const latest = getLatestKnowledge(questionId);
  if (!latest) return;
  const relatedAdoptions = state.data.adoptions.filter((item) => item.question_id === questionId);
  const affected = relatedAdoptions.length;
  setModal(`
    <div class="modal-head">
      <span class="modal-icon amber">${icon("layers")}</span>
      <div class="modal-title">
        <h2 id="modalTitle">发布知识新版本</h2>
        <p>发布后将保留旧版本，并提醒所有引用该问题的历史回复复核。</p>
      </div>
      <button class="icon-button modal-close" type="button" data-close-modal aria-label="关闭">${icon("close")}</button>
    </div>
    <form data-form="publish">
      <input type="hidden" name="question_id" value="${escapeHTML(questionId)}">
      <div class="modal-body">
        <div class="choice-card">
          <div class="choice-card-top">
            <span class="version-tag">${escapeHTML(latest.policy_version)}</span>
            <span class="reference">${escapeHTML(latest.reference)}</span>
            <h3>${escapeHTML(latest.question)}</h3>
          </div>
          <div class="choice-grid">
            <div><span>即将发布</span><strong>${escapeHTML(nextVersionPreview(latest.policy_version))}</strong></div>
            <div><span>受影响的历史回复</span><strong>${affected} 条</strong></div>
            <div><span>当前更新时间</span><strong>${dateTime(latest.updated_at)}</strong></div>
            <div><span>归属</span><strong>${escapeHTML(latest.owner)}</strong></div>
          </div>
        </div>
        <div class="form-field">
          <label for="publishSummary">政策摘要</label>
          <input id="publishSummary" name="summary" value="${escapeHTML(latest.summary)}">
        </div>
        <div class="form-field">
          <label for="publishContent">新版标准应答 <small>必填</small></label>
          <textarea id="publishContent" name="content" required>${escapeHTML(latest.answer)}</textarea>
          <div class="field-hint">保存时写入新的更新时间，旧版本状态改为“已归档”，不再出现在匹配结果中。</div>
        </div>
        <div class="form-field">
          <label for="publishOwner">维护人</label>
          <input id="publishOwner" name="owner" value="知识运营 · 顾清">
        </div>
      </div>
      <div class="modal-foot">
        <span class="modal-foot-note">${affected ? `${affected} 条历史回复将收到复核提醒。` : "暂无历史回复受影响。"}</span>
        <button class="btn btn-ghost" type="button" data-close-modal>取消</button>
        <button class="btn btn-accent" type="submit">${icon("layers")}发布 ${escapeHTML(nextVersionPreview(latest.policy_version))}</button>
      </div>
    </form>`);
}

async function submitAdoption(form) {
  clearModalError(form);
  setFormBusy(form, true, "归档中…");
  try {
    const data = Object.fromEntries(new FormData(form).entries());
    const adoption = await request("/api/adoptions", {
      method: "POST",
      body: JSON.stringify(data),
    });
    await refreshData();
    closeModal();
    renderCurrentView();
    const suffix = adoption.review_status === "needs_review" ? "同时触发了同题版本复核提醒。" : "引用号与版本已冻结。";
    toast("已采纳并归档", `${adoption.reference} · ${adoption.policy_version}。${suffix}`);
  } catch (error) {
    modalError(form, error.message);
  } finally {
    setFormBusy(form, false);
  }
}

async function submitReview(form) {
  clearModalError(form);
  setFormBusy(form, true, "保存中…");
  try {
    const data = Object.fromEntries(new FormData(form).entries());
    await request(`/api/adoptions/${encodeURIComponent(data.adoption_id)}/review`, {
      method: "POST",
      body: JSON.stringify({ note: data.note }),
    });
    await refreshData();
    closeModal();
    renderCurrentView();
    toast("复核已记录", "旧回复快照、引用号与版本仍完整保留。");
  } catch (error) {
    modalError(form, error.message);
  } finally {
    setFormBusy(form, false);
  }
}

async function submitCandidate(form) {
  clearModalError(form);
  const data = Object.fromEntries(new FormData(form).entries());
  if (!data.knowledge_id) {
    modalError(form, "请先选择一个引用版本。");
    return;
  }
  setFormBusy(form, true, "提交中…");
  try {
    const candidate = await request("/api/candidates", {
      method: "POST",
      body: JSON.stringify({ ...data, submitted_by: "陈然" }),
    });
    await refreshData();
    closeModal();
    renderCurrentView();
    toast("候选已提交", `已关联 ${candidate.reference} · ${candidate.policy_version}，提交时间 ${dateTime(candidate.submitted_at)}。`);
  } catch (error) {
    modalError(form, error.message);
  } finally {
    setFormBusy(form, false);
  }
}

async function submitPublish(form) {
  clearModalError(form);
  setFormBusy(form, true, "发布中…");
  try {
    const data = Object.fromEntries(new FormData(form).entries());
    const result = await request(`/api/knowledge/${encodeURIComponent(data.question_id)}/publish`, {
      method: "POST",
      body: JSON.stringify({
        content: data.content,
        summary: data.summary,
        owner: data.owner,
      }),
    });
    await refreshData();
    closeModal();
    state.matchDirty = true;
    state.historyFilter = "needs_review";
    navigate("history", false);
    toast("知识版本已更新", `${result.knowledge.policy_version} 已发布，${result.review_count} 条历史回复进入复核。`);
  } catch (error) {
    modalError(form, error.message);
  } finally {
    setFormBusy(form, false);
  }
}

function renderHistoryView() {
  const adoptions = state.data.adoptions;
  const candidates = state.data.candidates;
  const needsReview = adoptions.filter((item) => item.review_status === "needs_review").length;
  const current = adoptions.filter((item) => item.review_status === "current").length;
  const filters = [
    { id: "all", label: "全部", count: adoptions.length },
    { id: "needs_review", label: "待复核", count: needsReview },
    { id: "current", label: "当前有效", count: current },
    { id: "reviewed", label: "已复核", count: adoptions.filter((item) => item.review_status === "reviewed").length },
  ];
  const filtered = state.historyFilter === "all"
    ? adoptions
    : adoptions.filter((item) => item.review_status === state.historyFilter);

  document.querySelector("#viewRoot").innerHTML = `
    <section class="page-intro">
      <div>
        <div class="section-kicker">可追溯的销售选择</div>
        <h2>每一次采纳，都留下当时的依据</h2>
        <p>历史回复保存客户原话、应答快照、引用编号和政策版本。知识更新只触发复核，不改写旧记录。</p>
      </div>
      <div class="intro-badges">
        <span class="pill neutral">引用冻结</span>
        <span class="pill ${needsReview ? "needs-review" : "current"}">${needsReview} 条待复核</span>
      </div>
    </section>

    <section class="summary-grid" aria-label="采纳统计">
      ${renderStatCard("累计采纳", adoptions.length, "条归档回复", "document")}
      ${renderStatCard("待复核", needsReview, "知识版本已变化", "alert", needsReview > 0)}
      ${renderStatCard("当前有效", current, "无需处理", "check")}
      ${renderStatCard("应答候选", candidates.length, "等待知识运营审核", "plus")}
    </section>

    <div class="content-toolbar">
      <div class="content-toolbar-copy">
        <h3>采纳记录</h3>
        <span>${filtered.length} 条 · 按采纳时间倒序</span>
      </div>
      <div class="filter-tabs" role="tablist" aria-label="筛选采纳记录">
        ${filters.map((filter) => `
          <button class="filter-tab ${state.historyFilter === filter.id ? "active" : ""}" type="button"
            data-history-filter="${filter.id}" role="tab" aria-selected="${state.historyFilter === filter.id}">
            ${filter.label}${filter.id === "needs_review" && filter.count ? ` ${filter.count}` : ""}
          </button>`).join("")}
      </div>
    </div>

    <div class="history-list">
      ${filtered.length ? filtered.map(renderHistoryCard).join("") : renderHistoryEmpty()}
    </div>

    <div class="content-toolbar" style="margin-top:28px">
      <div class="content-toolbar-copy">
        <h3>应答候选</h3>
        <span>${candidates.length} 条 · 不覆盖现行知识</span>
      </div>
      <span class="pill neutral">仅销售提报</span>
    </div>
    <div class="candidate-list">
      ${candidates.length ? candidates.map(renderCandidateCard).join("") : `
        <div class="empty-state" style="min-height:150px">
          <span class="empty-state-icon">${icon("document")}</span>
          <h3>暂无应答候选</h3>
          <p>在匹配结果或复核记录中，可以提交基于指定知识版本的新应答候选。</p>
        </div>`}
    </div>`;
}

function renderStatCard(label, value, note, iconName, warn = false) {
  return `
    <div class="stat-card">
      <div class="stat-card-top">
        <span>${escapeHTML(label)}</span>
        <span class="stat-icon ${warn ? "warn" : ""}">${icon(iconName)}</span>
      </div>
      <strong>${value}</strong>
      <small>${escapeHTML(note)}</small>
    </div>`;
}

function renderHistoryEmpty() {
  return `
    <div class="empty-state">
      <span class="empty-state-icon">${icon("check")}</span>
      <h3>当前筛选下没有记录</h3>
      <p>切换筛选条件查看其他采纳记录，或者返回异议匹配开始一次新的应答。</p>
      <button class="btn btn-outline btn-sm" type="button" data-view="match">${icon("search")}前往异议匹配</button>
    </div>`;
}

function renderHistoryCard(adoption) {
  const status = statusMeta(adoption.review_status);
  const stale = adoption.review_status === "needs_review";
  return `
    <article class="history-card ${stale ? "stale" : ""}">
      <header class="history-head">
        <span class="question-mark">?</span>
        <div class="history-question">
          <h4>${escapeHTML(adoption.question)}</h4>
          <p>客户原话：「${escapeHTML(adoption.customer_message || "未记录客户原话")}」</p>
        </div>
        <div class="history-status">
          <span class="version-tag">${escapeHTML(adoption.policy_version)}</span>
          <span class="pill ${status.className}">${status.label}</span>
        </div>
      </header>
      ${stale ? `
        <div class="stale-note">
          ${icon("alert")}
          <strong>复核提醒</strong>
          <span>${escapeHTML(adoption.review_reason)}</span>
        </div>` : ""}
      <div class="history-body">
        <div class="history-answer">
          <div class="history-answer-label">当时采纳的应答快照</div>
          <p>${escapeHTML(adoption.answer_snapshot)}</p>
        </div>
        <div class="history-trace">
          <div class="trace-row"><span>引用编号</span><strong>${escapeHTML(adoption.reference)}</strong></div>
          <div class="trace-row"><span>政策版本</span><strong>${escapeHTML(adoption.policy_version)}</strong></div>
          <div class="trace-row"><span>知识更新于</span><strong>${dateTime(adoption.source_updated_at)}</strong></div>
          <div class="trace-row"><span>采纳时间</span><strong>${dateTime(adoption.adopted_at)}</strong></div>
        </div>
      </div>
      <footer class="history-foot">
        <span class="history-owner">
          <span class="mini-avatar">${escapeHTML(String(adoption.adopted_by).slice(0, 1))}</span>
          ${escapeHTML(adoption.adopted_by)} 采纳
        </span>
        ${adoption.review_note ? `<span class="meta-item">${icon("check")}${escapeHTML(adoption.review_note)}</span>` : ""}
        <div class="history-foot-actions">
          <button class="btn btn-outline btn-sm" type="button"
            data-question="${escapeHTML(adoption.question_id)}" data-candidate="${escapeHTML(adoption.knowledge_id)}">
            ${icon("plus")}提交候选
          </button>
          ${stale ? `<button class="btn btn-primary btn-sm" type="button" data-review="${escapeHTML(adoption.id)}">${icon("alert")}复核回复</button>` : ""}
        </div>
      </footer>
    </article>`;
}

function renderCandidateCard(candidate) {
  const question = state.data.knowledge.find((entry) => entry.question_id === candidate.question_id);
  const status = statusMeta(candidate.status);
  return `
    <article class="candidate-card">
      <div class="candidate-card-head">
        <span class="modal-icon" style="width:27px;height:27px;border-radius:7px">${icon("document")}</span>
        <h4>${escapeHTML(question?.question || candidate.question_id)}</h4>
        <span class="pill ${status.className}">${status.label}</span>
      </div>
      <p class="candidate-content">${escapeHTML(candidate.content)}</p>
      ${candidate.note ? `<div class="candidate-note">提交说明：${escapeHTML(candidate.note)}</div>` : ""}
      <div class="candidate-meta">
        <span>${escapeHTML(candidate.reference)} · ${escapeHTML(candidate.policy_version)}</span>
        <span>${escapeHTML(candidate.submitted_by)} 提交于 ${dateTime(candidate.submitted_at)}</span>
      </div>
    </article>`;
}

function renderKnowledgeView() {
  const knowledge = state.data.knowledge;
  const groups = new Map();
  knowledge.forEach((entry) => {
    if (!groups.has(entry.question_id)) groups.set(entry.question_id, []);
    groups.get(entry.question_id).push(entry);
  });
  const scenarioOrder = new Map(state.data.scenarios.map((scenario) => [scenario.id, scenario.order]));
  const questionGroups = [...groups.entries()]
    .map(([questionId, entries]) => {
      const sorted = [...entries].sort((a, b) => versionValue(b.policy_version) - versionValue(a.policy_version));
      const published = sorted.filter((entry) => entry.status === "published");
      return {
        questionId,
        entries: sorted,
        published,
        latest: sorted.reduce((newest, entry) => !newest || new Date(entry.updated_at) > new Date(newest.updated_at) ? entry : newest, null),
        scenarioId: latestScenario(sorted),
      };
    })
    .sort((a, b) => {
      const scenarioDiff = (scenarioOrder.get(a.scenarioId) || 99) - (scenarioOrder.get(b.scenarioId) || 99);
      return scenarioDiff || String(a.questionId).localeCompare(String(b.questionId));
    });
  const publishedTotal = knowledge.filter((entry) => entry.status === "published").length;
  const lastUpdated = knowledge.reduce((newest, entry) => !newest || new Date(entry.updated_at) > new Date(newest) ? entry.updated_at : newest, null);
  const conflictQuestions = questionGroups.filter((group) => group.published.length > 1).length;

  document.querySelector("#viewRoot").innerHTML = `
    <section class="page-intro">
      <div>
        <div class="section-kicker">版本是应答的一部分</div>
        <h2>知识版本总览</h2>
        <p>同题多个发布版本会进入冲突状态，并全部出现在销售匹配结果中。更新知识不会自动改写历史回复。</p>
      </div>
      <div class="intro-badges">
        <span class="pill mock">JSON 本地持久化</span>
        <span class="pill ${conflictQuestions ? "conflict" : "current"}">${conflictQuestions} 组冲突</span>
      </div>
    </section>

    <section class="summary-grid" aria-label="知识库统计">
      ${renderStatCard("已发布条目", publishedTotal, "当前可参与匹配", "book")}
      ${renderStatCard("知识问题", questionGroups.length, "按业务场景分组", "layers")}
      ${renderStatCard("版本冲突", conflictQuestions, "并列展示，不自动选择", "alert", conflictQuestions > 0)}
      ${renderStatCard("最近更新", shortDate(lastUpdated), "本地 JSON 写入时间", "clock")}
    </section>

    <div class="content-toolbar">
      <div class="content-toolbar-copy">
        <h3>问题与版本</h3>
        <span>${questionGroups.length} 个问题 · ${knowledge.length} 个版本记录</span>
      </div>
      <span class="pill neutral">更新会触发旧回复复核</span>
    </div>

    <div class="knowledge-list">
      ${questionGroups.map(renderKnowledgeQuestion).join("")}
    </div>`;
}

function latestScenario(entries) {
  const published = entries.find((entry) => entry.status === "published");
  return (published || entries[0])?.scenario_id || "";
}

function renderKnowledgeQuestion(group) {
  const conflicted = group.published.length > 1;
  const scenario = scenarioFor(group.scenarioId);
  return `
    <article class="knowledge-question ${conflicted ? "conflicted" : ""}">
      <header class="knowledge-head">
        <span class="scenario-order" style="width:24px;height:24px">${escapeHTML(String(scenario?.order || 0).padStart(2, "0"))}</span>
        <div>
          <h4>${escapeHTML(group.entries[0].question)}</h4>
          <span>${escapeHTML(scenario?.name || "未分类")} · ${group.entries.length} 个版本记录</span>
        </div>
        <div class="group-head-side">
          ${conflicted ? `<span class="pill conflict">${group.published.length} 个发布版本冲突</span>` : `<span class="pill current">版本唯一</span>`}
        </div>
      </header>
      ${conflicted ? `
        <div class="conflict-alert">
          ${icon("alert")}
          <span><strong>同题存在多个已发布版本。</strong>匹配时并列返回，系统不设置默认版本，必须由销售人工采纳。</span>
          <em>等待政策收敛</em>
        </div>` : ""}
      <div class="knowledge-versions">
        ${group.entries.map(renderKnowledgeVersion).join("")}
      </div>
      <footer class="knowledge-foot">
        <span class="knowledge-foot-note">${icon("clock")}最近更新 ${dateTime(group.latest?.updated_at)}</span>
        <button class="btn btn-outline btn-sm" type="button" data-publish="${escapeHTML(group.questionId)}">
          ${icon("layers")}发布新版
        </button>
      </footer>
    </article>`;
}

function renderKnowledgeVersion(entry) {
  const published = entry.status === "published";
  return `
    <section class="knowledge-version">
      <div class="knowledge-version-top">
        <span class="version-tag">${escapeHTML(entry.policy_version)}</span>
        <span class="reference">${escapeHTML(entry.reference)}</span>
        <span class="pill ${published ? "current" : "neutral"}">${published ? "已发布" : "已归档"}</span>
      </div>
      <h5>${escapeHTML(entry.summary)}</h5>
      <p>${escapeHTML(entry.answer)}</p>
      <div class="knowledge-version-meta">
        <span>更新 ${dateTime(entry.updated_at)}</span>
        <span>生效 ${shortDate(entry.effective_at)}</span>
        <span>${escapeHTML(entry.owner)}</span>
      </div>
    </section>`;
}

init();
