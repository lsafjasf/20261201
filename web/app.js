"use strict";

const state = {
  orders: [],
  detail: null,
  selectedId: null,
  filter: "all",
  search: "",
  loading: false,
};

const elements = {
  stats: document.querySelector("#stats"),
  filters: document.querySelector("#filters"),
  orderList: document.querySelector("#orderList"),
  detail: document.querySelector("#detailPanel"),
  search: document.querySelector("#searchInput"),
  operator: document.querySelector("#operatorInput"),
  refresh: document.querySelector("#refreshButton"),
  toast: document.querySelector("#toast"),
};

const STATUS_LABELS = {
  paid: "已支付",
  shipped: "已发货",
  delivered: "已签收",
  completed: "已完成",
  cancelled: "已取消",
};

const REVIEW_LABELS = {
  pending: "待人工结论",
  superseded: "历史版本",
  approved: "已通过",
  rejected: "已拒绝",
  missing: "待生成审核",
};

const MODEL_LABELS = {
  approve: "建议通过",
  reject: "建议拒绝",
  manual: "建议人工复核",
};

const OUTCOME_LABELS = {
  approve: "人工通过",
  reject: "人工拒绝",
};

const FILTERS = [
  { id: "all", label: "全部" },
  { id: "manual", label: "人工判断" },
  { id: "pending", label: "待处理" },
  { id: "done", label: "已归档" },
];

function escapeHTML(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

function formatMoney(cents, currency = "CNY") {
  return new Intl.NumberFormat("zh-CN", {
    style: "currency",
    currency: currency || "CNY",
    minimumFractionDigits: 2,
  }).format(Number(cents || 0) / 100);
}

function formatDate(value) {
  if (!value) return "未记录";
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) return value;
  return new Intl.DateTimeFormat("zh-CN", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(parsed);
}

function formatShortDate(value) {
  if (!value) return "—";
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) return value;
  return new Intl.DateTimeFormat("zh-CN", {
    month: "2-digit",
    day: "2-digit",
  }).format(parsed);
}

function statusLabel(status) {
  return STATUS_LABELS[status] || status || "未知";
}

function reviewStatusLabel(status) {
  return REVIEW_LABELS[status] || status || "未知";
}

function modelLabel(suggestion) {
  return MODEL_LABELS[suggestion] || suggestion || "未生成";
}

function reviewBadgeClass(status, manualRequired) {
  if (status === "approved") return "badge-green";
  if (status === "rejected") return "badge-red";
  if (status === "superseded") return "badge-neutral";
  if (manualRequired) return "badge-amber";
  return "badge-blue";
}

function modelBadgeClass(suggestion) {
  if (suggestion === "approve") return "badge-green";
  if (suggestion === "reject") return "badge-red";
  return "badge-amber";
}

function currentOperator() {
  return elements.operator.value.trim();
}

function showToast(message, isError = false) {
  elements.toast.textContent = message;
  elements.toast.className = isError ? "toast error show" : "toast show";
  window.clearTimeout(showToast.timer);
  showToast.timer = window.setTimeout(() => {
    elements.toast.className = "toast";
  }, 3200);
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: {
      "Content-Type": "application/json",
      ...(options.headers || {}),
    },
  });
  let payload = null;
  try {
    payload = await response.json();
  } catch {
    payload = null;
  }
  if (!response.ok) {
    throw new Error(payload?.error || `请求失败（HTTP ${response.status}）`);
  }
  return payload;
}

function filteredOrders() {
  const keyword = state.search.trim().toLowerCase();
  return state.orders.filter((order) => {
    const matchesKeyword =
      !keyword ||
      [order.number, order.customerName, order.categoryName, order.id]
        .join(" ")
        .toLowerCase()
        .includes(keyword);
    if (!matchesKeyword) return false;
    if (state.filter === "manual") {
      return order.reviewStatus === "pending" && order.manualRequired;
    }
    if (state.filter === "pending") {
      return order.reviewStatus === "pending";
    }
    if (state.filter === "done") {
      return order.reviewStatus === "approved" || order.reviewStatus === "rejected";
    }
    return true;
  });
}

function renderStats() {
  const pending = state.orders.filter((order) => order.reviewStatus === "pending").length;
  const manual = state.orders.filter(
    (order) => order.reviewStatus === "pending" && order.manualRequired
  ).length;
  const done = state.orders.filter(
    (order) => order.reviewStatus === "approved" || order.reviewStatus === "rejected"
  ).length;
  elements.stats.innerHTML = `
    <div class="stat-card">
      <strong>${pending}</strong>
      <span>待处理</span>
    </div>
    <div class="stat-card alert">
      <strong>${manual}</strong>
      <span>人工判断</span>
    </div>
    <div class="stat-card done">
      <strong>${done}</strong>
      <span>已归档</span>
    </div>
  `;
}

function renderFilters() {
  const counts = {
    all: state.orders.length,
    manual: state.orders.filter(
      (order) => order.reviewStatus === "pending" && order.manualRequired
    ).length,
    pending: state.orders.filter((order) => order.reviewStatus === "pending").length,
    done: state.orders.filter(
      (order) => order.reviewStatus === "approved" || order.reviewStatus === "rejected"
    ).length,
  };
  elements.filters.innerHTML = FILTERS.map(
    (filter) => `
      <button
        class="filter-button ${state.filter === filter.id ? "active" : ""}"
        type="button"
        data-filter="${filter.id}"
        aria-pressed="${state.filter === filter.id}"
      >
        ${filter.label} ${counts[filter.id]}
      </button>
    `
  ).join("");
}

function renderOrderCard(order) {
  const selected = order.id === state.selectedId ? "selected" : "";
  const percent = Math.max(0, Math.min(100, Number(order.evidencePercent || 0)));
  const progressClass = percent < 100 || order.conflictingCount > 0 ? "warn" : "";
  const flags = [];
  if (order.reviewStatus === "pending" && order.manualRequired) {
    flags.push('<span class="badge badge-amber">进入人工判断</span>');
  }
  if (order.reviewStale) {
    flags.push('<span class="badge badge-red">材料已更新</span>');
  } else if (order.conflictingCount > 0) {
    flags.push(`<span class="badge badge-red">冲突 ${order.conflictingCount}</span>`);
  }
  if (order.modelSuggestion) {
    const modelBadge =
      order.modelSuggestion === "approve"
        ? "badge-green"
        : order.modelSuggestion === "reject"
          ? "badge-red"
          : "badge-blue";
    flags.push(
      `<span class="badge ${modelBadge}">模型 · ${escapeHTML(modelLabel(order.modelSuggestion))}</span>`
    );
  }

  return `
    <button
      class="order-card ${selected}"
      type="button"
      data-order-id="${escapeHTML(order.id)}"
      aria-pressed="${selected === "selected"}"
    >
      <span class="order-card-top">
        <span class="order-number">${escapeHTML(order.number)}</span>
        <span class="badge ${reviewBadgeClass(order.reviewStatus, order.manualRequired)}">
          ${escapeHTML(reviewStatusLabel(order.reviewStatus))}
        </span>
      </span>
      <span class="order-card-main">
        <span class="customer-name">${escapeHTML(order.customerName)}</span>
        <span class="order-amount">${escapeHTML(formatMoney(order.amountCents, order.currency))}</span>
      </span>
      <span class="order-card-meta">
        <span>${escapeHTML(order.categoryName)}</span>
        <span class="meta-separator">/</span>
        <span>${escapeHTML(order.policyVersion)}</span>
        <span class="meta-separator">/</span>
        <span>V${Number(order.reviewVersion || 0)}</span>
      </span>
      <span class="review-line">
        <progress class="mini-progress ${progressClass}" max="100" value="${percent}" aria-label="证据完整度 ${percent}%"></progress>
        <small>${percent}% 证据</small>
      </span>
      <span class="order-card-flags">${flags.join("")}</span>
    </button>
  `;
}

function renderOrderList() {
  const orders = filteredOrders();
  if (orders.length === 0) {
    elements.orderList.innerHTML = '<div class="list-empty">没有符合当前条件的退款申请</div>';
    return;
  }
  elements.orderList.innerHTML = orders.map(renderOrderCard).join("");
}

function renderSidebar() {
  renderStats();
  renderFilters();
  renderOrderList();
}

async function loadOrders() {
  const payload = await api("/api/orders");
  state.orders = payload.orders || [];
  const selectedExists = state.orders.some((order) => order.id === state.selectedId);
  if (!selectedExists) {
    const visible = filteredOrders();
    state.selectedId = visible[0]?.id || state.orders[0]?.id || null;
  }
  renderSidebar();
}

async function loadDetail(orderId) {
  if (!orderId) return;
  state.selectedId = orderId;
  renderOrderList();
  elements.detail.innerHTML = '<div class="empty-detail"><span class="empty-glyph">···</span><h2>正在载入审核详情</h2></div>';
  try {
    state.detail = await api(`/api/orders/${encodeURIComponent(orderId)}`);
    renderDetail();
  } catch (error) {
    elements.detail.innerHTML = `
      <div class="empty-detail">
        <span class="empty-glyph">!</span>
        <h2>详情加载失败</h2>
        <p>${escapeHTML(error.message)}</p>
      </div>
    `;
  }
}

async function refreshAll(orderId = state.selectedId) {
  await loadOrders();
  await loadDetail(orderId || state.selectedId);
}

function renderCaseHeader(order, current) {
  const reviewBadge = current
    ? `<span class="badge ${reviewBadgeClass(current.status, current.manualRequired)}">${escapeHTML(reviewStatusLabel(current.status))}</span>`
    : "";
  return `
    <header class="case-header">
      <div class="case-heading">
        <span class="eyebrow">REFUND CASE / ${escapeHTML(order.id)}</span>
        <div class="case-title-row">
          <h2>${escapeHTML(order.number)}</h2>
        </div>
        <div class="case-subline">
          <span>${escapeHTML(order.customer.name)} · ${escapeHTML(order.customer.phoneMasked)}</span>
          <span class="dot"></span>
          <span>${escapeHTML(order.categoryName)}</span>
          <span class="dot"></span>
          <span class="badge badge-neutral">${escapeHTML(statusLabel(order.status))}</span>
          ${reviewBadge}
        </div>
      </div>
      <div class="amount-block">
        <span>REFUND AMOUNT</span>
        <strong>${escapeHTML(formatMoney(order.amountCents, order.currency))}</strong>
      </div>
    </header>
  `;
}

function renderGate(detail) {
  const current = detail.currentReview;
  if (!current) {
    return `
      <div class="gate-banner gate-manual">
        <span class="gate-icon">!</span>
        <div class="gate-copy">
          <strong>等待生成首个审核版本</strong>
          <p>规则引擎和 mock 模型尚未对该订单执行评估。</p>
        </div>
      </div>
    `;
  }
  if (detail.reviewStale) {
    return `
      <div class="gate-banner gate-stale">
        <span class="gate-icon">↻</span>
        <div class="gate-copy">
          <strong>材料已更新，当前审核快照已过期</strong>
          <p>订单材料修订 R${Number(detail.order.evidenceRevision)} 尚未进入审核。重新审核会生成 V${Number(current.version) + 1}，并完整保留 V${Number(current.version)} 的意见。</p>
        </div>
      </div>
    `;
  }
  if (current.decision) {
    const approved = current.decision.outcome === "approve";
    return `
      <div class="gate-banner ${approved ? "gate-clear" : "gate-stale"}">
        <span class="gate-icon">${approved ? "✓" : "×"}</span>
        <div class="gate-copy">
          <strong>${escapeHTML(OUTCOME_LABELS[current.decision.outcome] || "已归档")} · V${Number(current.version)}</strong>
          <p>操作者 ${escapeHTML(current.decision.operator)} · ${escapeHTML(formatDate(current.decision.decidedAt))}。审批意见已按当前版本归档。</p>
        </div>
      </div>
    `;
  }
  if (current.manualRequired) {
    const reasons = (current.manualReasons || [])
      .map((reason) => `<li>${escapeHTML(reason)}</li>`)
      .join("");
    return `
      <div class="gate-banner gate-manual">
        <span class="gate-icon">!</span>
        <div class="gate-copy">
          <strong>已进入人工判断</strong>
          <p>规则命中例外或风险项。模型建议仅供参考，需由审核员给出带操作者与意见的最终结论。</p>
          ${reasons ? `<ul>${reasons}</ul>` : ""}
        </div>
      </div>
    `;
  }
  return `
    <div class="gate-banner gate-clear">
      <span class="gate-icon">✓</span>
      <div class="gate-copy">
        <strong>规则检查通过，等待人工确认</strong>
        <p>订单状态、政策版本和证据完整度均符合当前政策。最终结论仍需记录审核员和审批意见。</p>
      </div>
    </div>
  `;
}

function renderMetaStrip(detail) {
  const current = detail.currentReview;
  const evidenceRevision = current ? current.evidenceRevision : detail.order.evidenceRevision;
  return `
    <div class="meta-strip">
      <div class="meta-item">
        <span>订单状态</span>
        <strong>${escapeHTML(statusLabel(detail.order.status))}</strong>
      </div>
      <div class="meta-item">
        <span>政策版本</span>
        <strong>${escapeHTML(detail.order.policyVersion)}</strong>
      </div>
      <div class="meta-item">
        <span>审核版本</span>
        <strong>${current ? `V${Number(current.version)}` : "未生成"}</strong>
      </div>
      <div class="meta-item">
        <span>证据快照</span>
        <strong>R${Number(evidenceRevision)}</strong>
      </div>
    </div>
  `;
}

function evidenceForRequirement(requirement, evidenceList) {
  const matching = (evidenceList || []).filter((evidence) => evidence.kind === requirement.kind);
  return {
    valid: matching.find((evidence) => evidence.state === "valid") || null,
    conflicting: matching.find((evidence) => evidence.state === "conflicting") || null,
  };
}

function renderEvidencePanel(detail) {
  const current = detail.currentReview;
  const evidenceList = current?.evidence || detail.order.evidence || [];
  const completeness = current?.evidenceCompleteness || {
    requiredCount: detail.policy.requiredEvidence.length,
    validCount: 0,
    conflictingCount: 0,
    missing: detail.policy.requiredEvidence.map((item) => item.label),
    percent: 0,
    complete: false,
  };
  const percent = Number(completeness.percent || 0);
  const progressClass = percent < 100 || completeness.conflictingCount > 0 ? "is-warn" : "";

  const checks = detail.policy.requiredEvidence.map((requirement) => {
    const found = evidenceForRequirement(requirement, evidenceList);
    if (found.valid && found.conflicting) {
      return `
        <div class="check-row conflict">
          <span class="check-mark">!</span>
          <div class="check-copy">
            <strong>${escapeHTML(requirement.label)}</strong>
            <small>已有有效材料，但同时发现冲突材料</small>
          </div>
          <span class="badge badge-red">冲突</span>
        </div>
      `;
    }
    if (found.valid) {
      return `
        <div class="check-row">
          <span class="check-mark">✓</span>
          <div class="check-copy">
            <strong>${escapeHTML(requirement.label)}</strong>
            <small>${escapeHTML(found.valid.fileName || found.valid.note || "已核验")}</small>
          </div>
          <span class="badge badge-green">完整</span>
        </div>
      `;
    }
    if (found.conflicting) {
      return `
        <div class="check-row conflict">
          <span class="check-mark">!</span>
          <div class="check-copy">
            <strong>${escapeHTML(requirement.label)}</strong>
            <small>${escapeHTML(found.conflicting.note || "材料内容存在冲突")}</small>
          </div>
          <span class="badge badge-red">冲突</span>
        </div>
      `;
    }
    return `
      <div class="check-row missing">
        <span class="check-mark">–</span>
        <div class="check-copy">
          <strong>${escapeHTML(requirement.label)}</strong>
          <small>缺少该类必备材料</small>
        </div>
        <span class="badge badge-amber">缺失</span>
      </div>
    `;
  });

  const evidenceRows = evidenceList.map((evidence) => {
    const stateLabel = evidence.state === "conflicting" ? "冲突" : "有效";
    const stateClass = evidence.state === "conflicting" ? "badge-red" : "badge-green";
    return `
      <div class="evidence-row">
        <span class="evidence-kind">${escapeHTML(evidence.label)}</span>
        <span class="evidence-file">${escapeHTML(evidence.fileName || evidence.note || "无文件说明")}</span>
        <span class="badge ${stateClass}">${stateLabel}</span>
        <small>${escapeHTML(evidence.addedBy)} · ${escapeHTML(formatShortDate(evidence.addedAt))}</small>
      </div>
    `;
  });

  const snapshotNote = detail.reviewStale
    ? `当前展示 V${Number(current?.version || 0)} 的历史证据快照。订单已更新至 R${Number(detail.order.evidenceRevision)}，请重新审核。`
    : `证据快照 R${Number(current?.evidenceRevision || detail.order.evidenceRevision)} · 评估于 ${escapeHTML(formatDate(current?.createdAt))}`;

  return `
    <article class="panel evidence-panel">
      <div class="panel-head">
        <div>
          <div class="panel-title">
            <h3>证据完整度</h3>
            <span class="badge ${completeness.conflictingCount > 0 ? "badge-red" : percent === 100 ? "badge-green" : "badge-amber"}">
              ${completeness.conflictingCount > 0 ? `${completeness.conflictingCount} 份冲突` : percent === 100 ? "材料齐全" : "待补充"}
            </span>
          </div>
          <p class="panel-subtitle">按订单绑定政策 ${escapeHTML(detail.order.policyVersion)} 校验必备材料</p>
        </div>
        <div class="score-badge">
          <strong>${percent}</strong><span>%</span>
        </div>
      </div>
      <progress class="completeness-track ${progressClass}" max="100" value="${percent}" aria-label="证据完整度 ${percent}%"></progress>
      <div class="checklist">${checks.join("")}</div>
      <details class="check-disclosure evidence-disclosure">
        <summary>查看材料明细（${evidenceList.length} 份）</summary>
        <div class="evidence-list">${evidenceRows.join("") || '<p class="fine-print">暂无材料</p>'}</div>
      </details>
      <p class="fine-print">${snapshotNote}</p>
    </article>
  `;
}

function renderOrderPanel(detail) {
  const { order, policy } = detail;
  const exceptionText = policy.exceptions.length
    ? policy.exceptions.map((exception) => exception.title).join("、")
    : "无政策例外";
  return `
    <article class="panel order-panel">
      <div class="panel-head">
        <div>
          <div class="panel-title">
            <h3>订单与政策</h3>
          </div>
          <p class="panel-subtitle">退款判断绑定的业务上下文</p>
        </div>
        <span class="panel-kicker">${escapeHTML(order.policyVersion)}</span>
      </div>
      <dl class="detail-list">
        <div><dt>客户</dt><dd>${escapeHTML(order.customer.name)} · ${escapeHTML(order.customer.phoneMasked)}</dd></div>
        <div><dt>下单时间</dt><dd>${escapeHTML(formatDate(order.purchasedAt))}</dd></div>
        <div><dt>签收时间</dt><dd>${escapeHTML(formatDate(order.deliveredAt))}</dd></div>
        <div><dt>材料修订</dt><dd>R${Number(order.evidenceRevision)}</dd></div>
      </dl>
      <div class="policy-callout">
        <span>APPLIED POLICY</span>
        <strong>${escapeHTML(policy.name)}</strong>
        <p>退款窗口 ${Number(policy.refundWindowDays)} 天 · 必备材料 ${Number(policy.requiredEvidence.length)} 类</p>
        <p>政策例外：${escapeHTML(exceptionText)}</p>
      </div>
    </article>
  `;
}

function renderRulePanel(detail) {
  const current = detail.currentReview;
  if (!current) {
    return `
      <article class="panel rule-panel">
        <div class="panel-head">
          <div class="panel-title"><h3>规则引擎命中</h3></div>
        </div>
        <div class="clear-message">尚未执行规则评估。</div>
      </article>
    `;
  }
  const hits = current.rules.hits || [];
  const checks = current.rules.checks || [];
  const hitCards = hits.map(
    (hit) => `
      <div class="hit-card severity-${escapeHTML(hit.severity)}">
        <span class="hit-code">${escapeHTML(hit.code)}</span>
        <strong>${escapeHTML(hit.title)}</strong>
        <p>${escapeHTML(hit.detail)}</p>
      </div>
    `
  ).join("");
  const checkLines = checks.map(
    (check) => `
      <div class="check-line ${check.passed ? "pass" : "fail"}">
        <span class="state">${check.passed ? "通过" : "未过"}</span>
        <span><strong>${escapeHTML(check.title)}</strong> · ${escapeHTML(check.detail)}</span>
      </div>
    `
  ).join("");
  return `
    <article class="panel rule-panel">
      <div class="panel-head">
        <div>
          <div class="panel-title">
            <h3>规则引擎命中</h3>
            <span class="signal-badge">DETERMINISTIC</span>
          </div>
          <p class="panel-subtitle">订单状态、政策版本与证据完整度联合校验</p>
        </div>
      </div>
      <div class="rule-summary">
        <span class="summary-number ${hits.length === 0 ? "clear" : ""}">${hits.length}</span>
        <p>
          <strong>${hits.length === 0 ? "未命中风险规则" : `命中 ${hits.length} 项规则`}</strong>
          ${hits.length === 0 ? "五项检查全部通过，可按流程进入人工确认。" : "命中项已触发人工判断，需结合模型建议核验。"}
        </p>
      </div>
      <div class="hit-list">
        ${hitCards || '<div class="clear-message">全程规则检查通过，没有例外、缺失或材料冲突。</div>'}
      </div>
      <details class="check-disclosure">
        <summary>查看全部 ${checks.length} 项规则检查</summary>
        <div class="check-list">${checkLines}</div>
      </details>
    </article>
  `;
}

function renderModelPanel(detail) {
  const current = detail.currentReview;
  if (!current) {
    return `
      <article class="panel model-panel">
        <div class="panel-head">
          <div class="panel-title"><h3>模型建议</h3></div>
        </div>
        <div class="clear-message">尚未生成模型建议。</div>
      </article>
    `;
  }
  const model = current.model;
  const confidence = Math.round(Number(model.confidence || 0) * 100);
  const rationale = (model.rationale || [])
    .map((item) => `<li>${escapeHTML(item)}</li>`)
    .join("");
  return `
    <article class="panel model-panel">
      <div class="panel-head">
        <div>
          <div class="panel-title">
            <h3>模型建议</h3>
            <span class="signal-badge">${escapeHTML(model.provider)}</span>
          </div>
          <p class="panel-subtitle">与规则命中独立展示，不作为最终审批结论</p>
        </div>
      </div>
      <div class="model-topline">
        <div class="model-choice">
          <span class="model-orb" aria-hidden="true"></span>
          <div>
            <strong>${escapeHTML(modelLabel(model.suggestion))}</strong>
            <small>${escapeHTML(model.model)}</small>
          </div>
        </div>
        <span class="confidence-value">${confidence}%</span>
      </div>
      <div class="confidence-block">
        <div class="confidence-label"><span>模型置信度</span><span>LOCAL MOCK</span></div>
        <progress class="confidence-track" max="100" value="${confidence}" aria-label="模型置信度 ${confidence}%"></progress>
      </div>
      <ul class="rationale-list">${rationale}</ul>
      <div class="model-note">该建议由本地 mock 生成。出现例外、材料冲突或材料不完整时，规则流程优先进入人工判断。</div>
    </article>
  `;
}

function renderSignalGrid(detail) {
  return `
    <div class="signal-grid">
      ${renderRulePanel(detail)}
      ${renderModelPanel(detail)}
    </div>
  `;
}

function renderActionPanel(detail) {
  const current = detail.currentReview;
  const completeness = current?.evidenceCompleteness;
  const canApprove = Boolean(completeness?.complete);
  const currentVersion = Number(current?.version || 0);
  const nextVersion = currentVersion + 1;
  const rerunCopy = detail.reviewStale
    ? `材料已变更为 R${Number(detail.order.evidenceRevision)}，请重新评估并生成 V${nextVersion}`
    : `重新审核会固化当前材料快照，生成 V${nextVersion}，历史版本及意见不会覆盖`;
  const rerunLabel = detail.reviewStale ? `重新审核 → V${nextVersion}` : "重新审核";

  const kindOptions = detail.policy.requiredEvidence
    .map(
      (requirement) =>
        `<option value="${escapeHTML(requirement.kind)}">${escapeHTML(requirement.label)}</option>`
    )
    .join("");

  let decisionContent = "";
  if (detail.reviewStale) {
    decisionContent = `
      <div class="decision-locked">
        当前审核快照已过期。请先重新审核，确保最终意见绑定最新材料与政策版本。
      </div>
    `;
  } else if (current?.decision) {
    decisionContent = `
      <div class="decision-locked">
        该版本已形成“${escapeHTML(OUTCOME_LABELS[current.decision.outcome] || "已归档")}”结论，审批意见已归档，不能在当前版本上覆盖。
      </div>
    `;
  } else {
    decisionContent = `
      <label class="field">
        <span>审批意见（必填，按版本归档）</span>
        <textarea id="opinionInput" maxlength="600" placeholder="写明判断依据、例外处理或冲突核验结论"></textarea>
      </label>
      <div class="decision-actions">
        <button class="button button-approve" type="button" data-action="decide" data-outcome="approve" ${canApprove ? "" : "disabled"}>通过退款</button>
        <button class="button button-reject" type="button" data-action="decide" data-outcome="reject">拒绝退款</button>
      </div>
      <p class="decision-hint">
        操作者：<strong class="decision-operator-preview">${escapeHTML(currentOperator() || "未填写")}</strong>
        · 通过和拒绝都会记录操作者、时间与意见。
        ${canApprove ? "" : " 证据不完整时仅允许拒绝或补材料。"}
      </p>
    `;
  }

  return `
    <section class="panel action-panel">
      <div class="panel-head">
        <div>
          <div class="panel-title"><h3>审核操作</h3></div>
          <p class="panel-subtitle">所有结论绑定当前审核版本，操作留痕不可覆盖</p>
        </div>
        <span class="panel-kicker">V${currentVersion || "—"}</span>
      </div>
      <div class="rerun-bar">
        <div>
          <strong>${detail.reviewStale ? "需要重新审核" : `当前快照 R${Number(current?.evidenceRevision || 0)}`}</strong>
          <span>${escapeHTML(rerunCopy)}</span>
        </div>
        <button class="button ${detail.reviewStale ? "button-accent" : "button-secondary"}" type="button" data-action="re-review">
          ${escapeHTML(rerunLabel)}
        </button>
      </div>
      <div class="action-grid">
        <form class="action-card" id="evidenceForm">
          <h4>补充材料</h4>
          <p>新增材料会提升订单证据修订号，并要求重新审核。原审核意见仍保留在历史版本中。</p>
          <div class="form-grid">
            <label class="field">
              <span>材料类型</span>
              <select id="evidenceKind" required>${kindOptions}</select>
            </label>
            <label class="field">
              <span>材料状态</span>
              <select id="evidenceState">
                <option value="valid">有效 · 核验通过</option>
                <option value="conflicting">冲突 · 待人工核验</option>
              </select>
            </label>
            <label class="field full">
              <span>文件名</span>
              <input id="evidenceFile" maxlength="120" placeholder="例如 refund-receipt.pdf">
            </label>
            <label class="field full">
              <span>材料说明</span>
              <textarea id="evidenceNote" maxlength="300" placeholder="说明材料内容、差异点或核验结果"></textarea>
            </label>
          </div>
          <button class="button button-primary form-submit" type="submit">提交材料并标记待重新审核</button>
        </form>
        <div class="action-card decision-card">
          <h4>人工结论</h4>
          <p>例外、冲突及模型不确定项均在此由审核员判断；审批意见随版本永久保留。</p>
          ${decisionContent}
        </div>
      </div>
    </section>
  `;
}

function renderReviewSnapshotDetails(review) {
  const hits = review.rules?.hits || [];
  const rationale = review.model?.rationale || [];
  const hitItems = hits.length
    ? hits
        .map(
          (hit) =>
            `<li><strong>${escapeHTML(hit.title)}</strong>：${escapeHTML(hit.detail)}</li>`
        )
        .join("")
    : "<li>无规则风险命中</li>";
  const rationaleItems = rationale
    .map((item) => `<li>${escapeHTML(item)}</li>`)
    .join("");
  return `
    <details class="review-details">
      <summary>查看 V${Number(review.version)} 规则与模型快照</summary>
      <div class="review-details-body">
        <div>
          <p><strong>规则命中 ${hits.length} 项</strong></p>
          <ul>${hitItems}</ul>
        </div>
        <div>
          <p><strong>模型建议：${escapeHTML(modelLabel(review.model?.suggestion))}</strong></p>
          <ul>${rationaleItems}</ul>
        </div>
      </div>
    </details>
  `;
}

function renderDecisionRecord(review, versionById) {
  if (review.decision) {
    const approved = review.decision.outcome === "approve";
    return `
      <div class="decision-record ${approved ? "approve" : "reject"}">
        <div class="decision-record-head">
          <strong>${escapeHTML(OUTCOME_LABELS[review.decision.outcome] || "人工结论")}</strong>
          <span>${escapeHTML(formatDate(review.decision.decidedAt))}</span>
        </div>
        <p>${escapeHTML(review.decision.opinion)}</p>
        <div class="decision-operator">操作者 · ${escapeHTML(review.decision.operator)}</div>
      </div>
    `;
  }
  if (review.status === "superseded") {
    const nextVersion = versionById.get(review.supersededBy);
    return `
      <div class="decision-record superceded">
        <div class="decision-record-head">
          <strong>该版本未形成审批结论</strong>
          <span>${nextVersion ? `已由 V${nextVersion} 替代` : "已被新版本替代"}</span>
        </div>
        <p>前次版本仍保留规则、模型和证据快照，但未写入人工意见。</p>
      </div>
    `;
  }
  if (review.status === "pending") {
    return `
      <div class="decision-record superceded">
        <div class="decision-record-head">
          <strong>${review.manualRequired ? "等待人工判断" : "等待人工确认"}</strong>
          <span>当前尚未写入审批意见</span>
        </div>
      </div>
    `;
  }
  return "";
}

function renderTimeline(detail) {
  const reviews = detail.reviews || [];
  const current = detail.currentReview;
  const versionById = new Map(reviews.map((review) => [review.id, review.version]));
  const items = reviews.map((review) => {
    const isCurrent = review.id === current?.id;
    const completeness = review.evidenceCompleteness || {};
    return `
      <article class="timeline-item ${isCurrent ? "current" : ""}">
        <div class="timeline-marker">V${Number(review.version)}</div>
        <div class="timeline-content">
          <div class="timeline-head">
            <div>
              <div class="timeline-title">
                <strong>${isCurrent ? "当前审核版本" : `历史审核版本 V${Number(review.version)}`}</strong>
                <span class="badge ${reviewBadgeClass(review.status, review.manualRequired)}">
                  ${escapeHTML(reviewStatusLabel(review.status))}
                </span>
                ${review.manualRequired ? '<span class="badge badge-amber">人工判断</span>' : ""}
              </div>
              <p class="timeline-meta">
                <span>创建者 ${escapeHTML(review.createdBy)}</span>
                <span>政策 ${escapeHTML(review.policyVersion)}</span>
                <span>订单 ${escapeHTML(statusLabel(review.orderStatus))}</span>
                <span>材料 R${Number(review.evidenceRevision)}</span>
              </p>
            </div>
            <time class="timeline-time">${escapeHTML(formatDate(review.createdAt))}</time>
          </div>
          <div class="timeline-snapshot">
            <span class="snapshot-chip">证据 ${Number(completeness.percent || 0)}%</span>
            <span class="snapshot-chip">规则命中 ${Number((review.rules?.hits || []).length)}</span>
            <span class="snapshot-chip">冲突 ${Number(completeness.conflictingCount || 0)}</span>
            <span class="snapshot-chip">模型 · ${escapeHTML(modelLabel(review.model?.suggestion))}</span>
          </div>
          ${renderDecisionRecord(review, versionById)}
          ${renderReviewSnapshotDetails(review)}
        </div>
      </article>
    `;
  });

  return `
    <section class="panel timeline-panel">
      <div class="timeline-heading">
        <div>
          <h3>审批意见与版本归档</h3>
          <p class="panel-subtitle">每次重新审核追加版本，历史意见只读保留</p>
        </div>
        <span>共 ${reviews.length} 个版本</span>
      </div>
      <div class="timeline">${items.join("") || '<div class="clear-message">尚无审核版本。</div>'}</div>
    </section>
  `;
}

function renderDetail() {
  const detail = state.detail;
  if (!detail) return;
  const { order } = detail;
  elements.detail.innerHTML = `
    <div class="detail-wrap">
      ${renderCaseHeader(order, detail.currentReview)}
      ${renderMetaStrip(detail)}
      ${renderGate(detail)}
      <div class="context-grid">
        ${renderEvidencePanel(detail)}
        ${renderOrderPanel(detail)}
      </div>
      ${renderSignalGrid(detail)}
      ${renderActionPanel(detail)}
      ${renderTimeline(detail)}
    </div>
  `;
}

function setButtonBusy(button, busy, busyLabel = "处理中…") {
  if (!button) return;
  if (busy) {
    button.dataset.originalLabel = button.textContent.trim();
    button.disabled = true;
    button.textContent = busyLabel;
    return;
  }
  button.disabled = false;
  if (button.dataset.originalLabel) {
    button.textContent = button.dataset.originalLabel;
    delete button.dataset.originalLabel;
  }
}

async function afterMutation(detail, message) {
  state.detail = detail;
  await loadOrders();
  renderSidebar();
  renderDetail();
  showToast(message);
}

async function submitEvidence(form) {
  const button = form.querySelector('button[type="submit"]');
  const operator = currentOperator();
  if (!operator) {
    showToast("请先在右上角填写当前审核员", true);
    elements.operator.focus();
    return;
  }
  const fileName = form.querySelector("#evidenceFile").value.trim();
  const note = form.querySelector("#evidenceNote").value.trim();
  if (!fileName && !note) {
    showToast("文件名和材料说明不能同时为空", true);
    form.querySelector("#evidenceFile").focus();
    return;
  }

  setButtonBusy(button, true, "提交中…");
  try {
    const detail = await api(`/api/orders/${encodeURIComponent(state.selectedId)}/evidence`, {
      method: "POST",
      body: JSON.stringify({
        kind: form.querySelector("#evidenceKind").value,
        state: form.querySelector("#evidenceState").value,
        fileName,
        note,
        addedBy: operator,
      }),
    });
    await afterMutation(detail, "材料已补充，当前审核快照已标记为过期");
  } catch (error) {
    showToast(error.message, true);
    setButtonBusy(button, false);
  }
}

async function runReReview(button) {
  const operator = currentOperator();
  if (!operator) {
    showToast("请先在右上角填写当前审核员", true);
    elements.operator.focus();
    return;
  }
  setButtonBusy(button, true, "评估中…");
  try {
    const payload = await api(`/api/orders/${encodeURIComponent(state.selectedId)}/reviews`, {
      method: "POST",
      body: JSON.stringify({ operator }),
    });
    await afterMutation(
      payload.detail,
      `已生成 V${payload.review.version}，历史审核意见完整保留`
    );
  } catch (error) {
    showToast(error.message, true);
    setButtonBusy(button, false);
  }
}

async function submitDecision(button, outcome) {
  const operator = currentOperator();
  const opinionInput = elements.detail.querySelector("#opinionInput");
  const opinion = opinionInput?.value.trim() || "";
  if (!operator) {
    showToast("请先在右上角填写当前审核员", true);
    elements.operator.focus();
    return;
  }
  if (!opinion) {
    showToast("请填写审批意见后再提交", true);
    opinionInput?.focus();
    return;
  }
  setButtonBusy(button, true, "归档中…");
  try {
    const payload = await api(`/api/orders/${encodeURIComponent(state.selectedId)}/decisions`, {
      method: "POST",
      body: JSON.stringify({ outcome, operator, opinion }),
    });
    await afterMutation(
      payload.detail,
      `V${payload.review.version} 已归档为${outcome === "approve" ? "通过" : "拒绝"}，操作者：${operator}`
    );
  } catch (error) {
    showToast(error.message, true);
    setButtonBusy(button, false);
  }
}

function bindEvents() {
  elements.filters.addEventListener("click", (event) => {
    const button = event.target.closest("[data-filter]");
    if (!button) return;
    state.filter = button.dataset.filter;
    renderFilters();
    renderOrderList();
  });

  elements.search.addEventListener("input", () => {
    state.search = elements.search.value;
    renderOrderList();
  });

  elements.orderList.addEventListener("click", (event) => {
    const card = event.target.closest("[data-order-id]");
    if (!card || card.dataset.orderId === state.selectedId) return;
    loadDetail(card.dataset.orderId).catch((error) => showToast(error.message, true));
  });

  elements.operator.addEventListener("input", () => {
    const operator = currentOperator();
    localStorage.setItem("refundReviewer", operator);
    elements.detail.querySelectorAll(".decision-operator-preview").forEach((element) => {
      element.textContent = operator || "未填写";
    });
  });

  elements.refresh.addEventListener("click", async () => {
    setButtonBusy(elements.refresh, true, "…");
    try {
      await refreshAll();
      showToast("退款队列已刷新");
    } catch (error) {
      showToast(error.message, true);
    } finally {
      setButtonBusy(elements.refresh, false);
    }
  });

  elements.detail.addEventListener("click", (event) => {
    const button = event.target.closest("[data-action]");
    if (!button) return;
    if (button.dataset.action === "re-review") {
      runReReview(button);
    }
    if (button.dataset.action === "decide") {
      submitDecision(button, button.dataset.outcome);
    }
  });

  elements.detail.addEventListener("submit", (event) => {
    if (event.target.id !== "evidenceForm") return;
    event.preventDefault();
    submitEvidence(event.target);
  });
}

async function init() {
  elements.operator.value = localStorage.getItem("refundReviewer") || "林晨";
  bindEvents();
  try {
    await loadOrders();
    if (state.selectedId) {
      await loadDetail(state.selectedId);
    } else {
      elements.detail.innerHTML = `
        <div class="empty-detail">
          <span class="empty-glyph">∅</span>
          <h2>暂无退款申请</h2>
          <p>JSON 数据目录中还没有订单。</p>
        </div>
      `;
    }
  } catch (error) {
    elements.orderList.innerHTML = `<div class="list-empty">${escapeHTML(error.message)}</div>`;
    elements.detail.innerHTML = `
      <div class="empty-detail">
        <span class="empty-glyph">!</span>
        <h2>无法载入退款审核台</h2>
        <p>${escapeHTML(error.message)}</p>
      </div>
    `;
  }
}

init();
