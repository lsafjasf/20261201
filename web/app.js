const app = document.getElementById("app");

const state = {
  data: null,
  selectedId: null,
  ticket: null,
  assessment: null,
  history: null,
  filter: "all",
  busy: "",
  loadingDetail: false,
  simulateFailure: false,
  modal: null,
  requestSeq: 0,
  error: "",
};

const STATUS_LABELS = {
  new: "待分派",
  assigned: "已分派",
  in_progress: "处理中",
  waiting_customer: "等待客户",
  resolved: "已解决",
  closed: "已关闭",
  reopened: "已重开",
};

const MODE_LABELS = { auto: "自动分派", manual: "人工改派" };
const PRIORITY_RANK = { P1: 1, P2: 2, P3: 3 };

const ICONS = {
  spark: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="m12 3 1.7 5.3L19 10l-5.3 1.7L12 17l-1.7-5.3L5 10l5.3-1.7L12 3Z"/><path d="m19 16 .8 2.2L22 19l-2.2.8L19 22l-.8-2.2L16 19l2.2-.8L19 16Z"/></svg>',
  refresh: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M20 7v5h-5"/><path d="M19 12a7 7 0 1 0-1.7 4.6"/></svg>',
  arrow: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M5 12h14M13 6l6 6-6 6"/></svg>',
  check: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="m5 12 4 4L19 6"/></svg>',
  alert: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M12 9v4m0 4h.01"/><path d="M10.3 3.8 2.6 17a2 2 0 0 0 1.7 3h15.4a2 2 0 0 0 1.7-3L13.7 3.8a2 2 0 0 0-3.4 0Z"/></svg>',
  shuffle: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M16 3h5v5M4 20 21 3M21 16v5h-5M15 15l6 6M4 4l5 5"/></svg>',
  clock: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>',
  user: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="12" cy="8" r="3.5"/><path d="M5 20a7 7 0 0 1 14 0"/></svg>',
};

function escapeHTML(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

function formatTime(value, includeYear = false) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return new Intl.DateTimeFormat("zh-CN", {
    ...(includeYear ? { year: "numeric" } : {}),
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(date).replaceAll("/", ".");
}

function shortTime(value) {
  if (!value) return "";
  const date = new Date(value);
  const diff = Date.now() - date.getTime();
  if (diff >= 0 && diff < 60 * 60 * 1000) return `${Math.max(1, Math.floor(diff / 60000))} 分钟前`;
  if (diff >= 0 && diff < 24 * 60 * 60 * 1000) return `${Math.floor(diff / 3600000)} 小时前`;
  return formatTime(value).slice(5);
}

function statusPill(status) {
  return `<span class="status-pill status-${escapeHTML(status)}">${escapeHTML(STATUS_LABELS[status] || status)}</span>`;
}

function priorityTag(priority) {
  return `<span class="priority ${escapeHTML(priority.toLowerCase())}">${escapeHTML(priority)}</span>`;
}

function icon(name) {
  return ICONS[name] || "";
}

function findTeam(teamId) {
  return state.data?.teams?.find((team) => team.id === teamId) || null;
}

function findQueue(teamId, queueId) {
  return findTeam(teamId)?.queues?.find((queue) => queue.id === queueId) || null;
}

function findCandidate(assessment, teamId, queueId) {
  return assessment?.candidates?.find((item) => item.teamId === teamId && item.queueId === queueId) || null;
}

function activeTicket(ticket) {
  return ["new", "assigned", "in_progress", "waiting_customer", "reopened"].includes(ticket.status);
}

function sortTickets(tickets) {
  return [...tickets].sort((a, b) => {
    const activeDiff = Number(activeTicket(b)) - Number(activeTicket(a));
    if (activeDiff) return activeDiff;
    const priorityDiff = (PRIORITY_RANK[a.priority] || 9) - (PRIORITY_RANK[b.priority] || 9);
    if (priorityDiff) return priorityDiff;
    return new Date(a.createdAt) - new Date(b.createdAt);
  });
}

class RequestError extends Error {
  constructor(message, status, payload) {
    super(message);
    this.status = status;
    this.payload = payload;
  }
}

async function request(path, options = {}) {
  const response = await fetch(path, {
    method: options.method || "GET",
    headers: options.body ? { "Content-Type": "application/json" } : {},
    body: options.body ? JSON.stringify(options.body) : undefined,
  });
  let payload = null;
  try {
    payload = await response.json();
  } catch {
    payload = null;
  }
  if (!response.ok) {
    throw new RequestError(payload?.error?.message || "请求失败，请稍后重试", response.status, payload);
  }
  return payload;
}

function showToast(message, type = "success") {
  let root = document.querySelector(".toast-root");
  if (!root) {
    root = document.createElement("div");
    root.className = "toast-root";
    root.setAttribute("aria-live", "polite");
    document.body.append(root);
  }
  const toast = document.createElement("div");
  toast.className = `toast ${type}`;
  toast.textContent = message;
  root.append(toast);
  window.setTimeout(() => {
    toast.style.opacity = "0";
    toast.style.transform = "translateY(5px)";
    toast.style.transition = "opacity .18s, transform .18s";
    window.setTimeout(() => toast.remove(), 200);
  }, 4200);
}

function chooseInitialTicket() {
  const tickets = sortTickets(state.data?.tickets || []);
  return tickets[0]?.id || null;
}

async function loadTicket(ticketId, { render = true } = {}) {
  if (!ticketId) return;
  const seq = ++state.requestSeq;
  state.loadingDetail = true;
  if (render) renderApp();
  try {
    const [candidatePayload, history] = await Promise.all([
      request(`/api/tickets/${encodeURIComponent(ticketId)}/candidates`),
      request(`/api/tickets/${encodeURIComponent(ticketId)}/history`),
    ]);
    if (seq !== state.requestSeq) return;
    state.ticket = candidatePayload.ticket;
    state.assessment = candidatePayload.assessment;
    state.history = history;
    state.error = "";
  } catch (error) {
    if (seq !== state.requestSeq) return;
    state.error = error.message;
    showToast(error.message, "error");
  } finally {
    if (seq === state.requestSeq) {
      state.loadingDetail = false;
      if (render) renderApp();
    }
  }
}

async function refreshAll() {
  const selectedId = state.selectedId;
  try {
    const [data, candidatePayload, history] = await Promise.all([
      request("/api/bootstrap"),
      request(`/api/tickets/${encodeURIComponent(selectedId)}/candidates`),
      request(`/api/tickets/${encodeURIComponent(selectedId)}/history`),
    ]);
    state.data = data;
    state.ticket = candidatePayload.ticket;
    state.assessment = candidatePayload.assessment;
    state.history = history;
    state.error = "";
  } catch (error) {
    state.error = error.message;
    showToast(error.message, "error");
  }
  renderApp();
}

async function selectTicket(ticketId) {
  if (!ticketId || ticketId === state.selectedId && state.ticket) return;
  state.selectedId = ticketId;
  state.ticket = null;
  state.assessment = null;
  state.history = null;
  await loadTicket(ticketId);
}

function renderApp() {
  if (!state.data) return;
  app.innerHTML = `
    ${renderTopbar()}
    <main class="app-shell">
      <div class="layout">
        ${renderSidebar()}
        ${renderWorkspace()}
      </div>
    </main>
    <div id="modal-root">${renderModal()}</div>`;
}

function renderTopbar() {
  const summary = state.data.summary || {};
  const totalCapacity = summary.totalCapacity || 0;
  const loadPercent = totalCapacity
    ? Math.round(((summary.currentLoad || 0) / totalCapacity) * 100)
    : 0;
  return `
    <header class="topbar">
      <div class="topbar-inner">
        <div class="brand">
          <div class="brand-mark" aria-hidden="true"></div>
          <div>
            <div class="brand-name">Dispatch OS</div>
            <div class="brand-sub">客服工单智能调度台</div>
          </div>
          <span class="mock-badge">LOCAL MOCK</span>
        </div>
        <div class="top-stats" aria-label="调度概览">
          <div class="top-stat">
            <div class="top-stat-label">活跃工单</div>
            <div class="top-stat-value">${summary.activeTickets || 0}<small>单</small></div>
          </div>
          <div class="top-stat">
            <div class="top-stat-label">已承接</div>
            <div class="top-stat-value">${summary.assignedTickets || 0}<small>单</small></div>
          </div>
          <div class="top-stat">
            <div class="top-stat-label">可用余量</div>
            <div class="top-stat-value">${summary.availableCapacity || 0}<small>席</small></div>
          </div>
          <div class="top-stat">
            <div class="top-stat-label">需关注</div>
            <div class="top-stat-value ${summary.atRiskTickets ? "warn" : ""}">
              ${summary.atRiskTickets || 0}<small>单</small>
            </div>
          </div>
        </div>
        <div class="server-state" title="队列总体负载 ${loadPercent}%">
          <span class="live-dot"></span>
          JSON 已连接 · ${escapeHTML(formatTime(state.data.serverTime).slice(5))}
        </div>
      </div>
    </header>`;
}

function renderSidebar() {
  const allTickets = state.data.tickets || [];
  const counts = {
    all: allTickets.length,
    active: allTickets.filter(activeTicket).length,
    open: allTickets.filter((ticket) => activeTicket(ticket) && !ticket.assignedQueueId).length,
  };
  let tickets = allTickets.filter((ticket) => {
    if (state.filter === "active") return activeTicket(ticket);
    if (state.filter === "open") return activeTicket(ticket) && !ticket.assignedQueueId;
    return true;
  });
  tickets = sortTickets(tickets);

  return `
    <aside class="ticket-panel" aria-label="工单队列">
      <div class="panel-heading">
        <div class="eyebrow">WORK QUEUE</div>
        <div class="panel-title-row">
          <div class="panel-title">工单队列</div>
          <span class="count-chip">${tickets.length}</span>
        </div>
      </div>
      <div class="filter-row" role="group" aria-label="筛选工单">
        ${filterButton("all", "全部", counts.all)}
        ${filterButton("active", "进行中", counts.active)}
        ${filterButton("open", "待承接", counts.open)}
      </div>
      <div class="ticket-list">
        ${tickets.length ? tickets.map(renderTicketItem).join("") : '<div class="empty-list">当前筛选下没有工单</div>'}
      </div>
    </aside>`;
}

function filterButton(value, label, count) {
  const active = state.filter === value ? "active" : "";
  return `<button class="filter-btn ${active}" type="button" data-action="filter" data-filter="${value}">
    ${label} ${count}
  </button>`;
}

function renderTicketItem(ticket) {
  const selected = ticket.id === state.selectedId ? "selected" : "";
  const priorityClass = ticket.priority === "P1" ? "p1" : "";
  const team = findTeam(ticket.assignedTeamId);
  return `
    <button class="ticket-item ${priorityClass} ${selected}" type="button" data-action="select-ticket" data-ticket-id="${escapeHTML(ticket.id)}">
      <div class="ticket-item-top">
        <span class="ticket-id">${escapeHTML(ticket.id)} · ${priorityTag(ticket.priority)}</span>
        <span class="ticket-time">${escapeHTML(shortTime(ticket.updatedAt))}</span>
      </div>
      <div class="ticket-subject">${escapeHTML(ticket.subject)}</div>
      <div class="ticket-meta">
        ${statusPill(ticket.status)}
        <span class="mini-dot"></span>
        <span class="ticket-customer">${escapeHTML(ticket.customer)} · ${escapeHTML(ticket.customerTier)}</span>
        ${team ? `<span class="assigned-short">→ ${escapeHTML(team.shortName)}</span>` : ""}
      </div>
    </button>`;
}

function renderWorkspace() {
  if (state.loadingDetail && !state.ticket) {
    return `<section class="workspace"><div class="surface loading">正在读取分派上下文…</div></section>`;
  }
  if (!state.ticket) {
    return `<section class="workspace"><div class="surface loading error-state">
      ${escapeHTML(state.error || "请选择一张工单")}
    </div></section>`;
  }
  return `
    <section class="workspace">
      ${renderHero()}
      ${renderContext()}
      ${renderCandidates()}
      ${renderHistory()}
    </section>`;
}

function renderHero() {
  const ticket = state.ticket;
  const queue = findQueue(ticket.assignedTeamId, ticket.assignedQueueId);
  const skills = (ticket.requiredSkills || [])
    .map((skill) => `<span class="tag">${escapeHTML(skill)}</span>`)
    .join("");
  return `
    <section class="surface ticket-hero">
      <div class="hero-kicker">
        <span>${escapeHTML(ticket.id)}</span>
        <span>${escapeHTML(ticket.channel)}</span>
        <span>V${ticket.version}</span>
      </div>
      <div class="hero-main">
        <div class="hero-copy">
          <h1 class="hero-title">${escapeHTML(ticket.subject)}</h1>
          <div class="hero-tags">
            <span class="tag priority-tag">${escapeHTML(ticket.priority)} · ${ticket.priority === "P1" ? "优先响应" : "标准 SLA"}</span>
            ${statusPill(ticket.status)}
            ${queue ? `<span class="tag">${escapeHTML(queue.name)}</span>` : ""}
            ${skills}
          </div>
        </div>
        <div class="hero-actions">
          <button class="icon-btn" type="button" data-action="revalidate" title="重新校验分派条件" aria-label="重新校验分派条件" ${state.busy ? "disabled" : ""}>
            ${icon("refresh")}
          </button>
          <button class="icon-btn" type="button" data-action="status-modal" title="变更工单状态" aria-label="变更工单状态" ${state.busy ? "disabled" : ""}>
            ${icon("shuffle")}
          </button>
        </div>
      </div>
      <div class="hero-meta">
        <div>
          <div class="meta-label">客户</div>
          <div class="meta-value">
            <span class="customer-dot">${escapeHTML(ticket.customer.slice(0, 1))}</span>
            ${escapeHTML(ticket.customer)} · ${escapeHTML(ticket.customerTier)}
          </div>
        </div>
        <div>
          <div class="meta-label">来源渠道</div>
          <div class="meta-value">${escapeHTML(ticket.channel)}</div>
        </div>
        <div>
          <div class="meta-label">创建时间</div>
          <div class="meta-value">${escapeHTML(formatTime(ticket.createdAt, true))}</div>
        </div>
        <div>
          <div class="meta-label">质检状态</div>
          <div class="meta-value">${escapeHTML(ticket.revalidationNote ? "已留痕" : "待校验")} · V${ticket.version}</div>
        </div>
      </div>
      <p class="ticket-description">${escapeHTML(ticket.description)}</p>
    </section>`;
}

function renderContext() {
  const ticket = state.ticket;
  const team = findTeam(ticket.assignedTeamId);
  const queue = findQueue(ticket.assignedTeamId, ticket.assignedQueueId);
  const recommendedTarget = (state.assessment?.candidates || [])
    .find((candidate) => candidate.recommended);
  const canAssign = activeTicket(ticket) && Boolean(recommendedTarget) && !state.busy;
  const autoBusy = state.busy === "auto";
  const modeLabel = MODE_LABELS[ticket.assignment?.mode] || "未分派";
  const current = team && queue
    ? `<div class="current-assignment">
        <div class="team-avatar" style="--accent:${escapeHTML(team.accent)}">${escapeHTML(team.shortName)}</div>
        <div class="assignment-copy">
          <div class="assignment-label">
            ${team ? "当前承接队列" : "尚未分派"}
            <span class="count-chip">${escapeHTML(modeLabel)}</span>
          </div>
          <div class="assignment-team">${escapeHTML(team.name)} · ${escapeHTML(queue.name)}</div>
          <div class="assignment-reason" title="${escapeHTML(ticket.assignment?.reason || "")}">
            ${escapeHTML(ticket.assignment?.reason || "等待选择候选团队")}
          </div>
        </div>
      </div>`
    : `<div class="current-assignment">
        <div class="team-avatar" style="--accent:#8a93a4">${icon("user")}</div>
        <div class="assignment-copy">
          <div class="assignment-label">当前承接队列</div>
          <div class="assignment-team">尚未分派</div>
          <div class="assignment-reason">系统将按技能、容量与负载综合推荐候选团队</div>
        </div>
      </div>`;

  return `
    <section class="surface">
      <div class="context-bar">
        ${current}
        <div class="context-actions">
          ${activeTicket(ticket) ? `
            <label class="simulate-switch" title="用于验证执行失败时的事务回滚">
              <input type="checkbox" data-action="toggle-simulation" ${state.simulateFailure ? "checked" : ""} ${state.busy ? "disabled" : ""}>
              模拟执行失败
            </label>` : ""}
          <button class="btn" type="button" data-action="revalidate" ${state.busy ? "disabled" : ""}>
            ${icon("refresh")} 重新校验
          </button>
          <button class="btn btn-primary" type="button" data-action="auto-assign" ${canAssign ? "" : "disabled"}
            title="${recommendedTarget ? `推荐 ${recommendedTarget.teamName}，综合评分 ${recommendedTarget.score}` : "当前没有更优的可承接候选"}">
            ${autoBusy ? '<span class="spinner"></span> 正在分派…' : `${icon("spark")} ${ticket.assignedQueueId ? "自动改派" : "自动分派"}`}
          </button>
        </div>
      </div>
      ${renderRevalidationNote()}
    </section>`;
}

function renderRevalidationNote() {
  const ticket = state.ticket;
  const current = findCandidate(state.assessment, ticket.assignedTeamId, ticket.assignedQueueId);
  const invalidCurrent = ticket.assignedQueueId && current && !current.eligible;
  const note = ticket.revalidationNote;
  if (!note && !invalidCurrent) return "";
  const text = invalidCurrent && !note
    ? `当前队列已不满足条件：${current.conflicts?.[0] || "需要重新校验"}`
    : note;
  const warn = /未通过|失败|不可|已满|暂停/.test(text);
  const okay = /通过|已释放|校验完成/.test(text) && !warn;
  return `<div class="revalidation-note ${warn ? "warn" : okay ? "ok" : "info"}">
    ${escapeHTML(text)}
  </div>`;
}

function renderCandidates() {
  const assessment = state.assessment;
  const candidates = assessment?.candidates || [];
  const eligible = candidates.filter((candidate) => candidate.eligible);
  const recommended = candidates.find((candidate) => candidate.recommended);
  const canInteract = activeTicket(state.ticket) && !state.busy;
  let banner;
  if (!eligible.length) {
    banner = `<div class="assessment-banner">
      ${icon("alert")}
      <span><strong>自动分派已被阻断。</strong> 没有团队同时满足技能覆盖和队列余量要求；系统不会将工单静默降级到超容量队列。请扩容、调整技能或暂停后重试。</span>
    </div>`;
  } else if (!recommended) {
    banner = `<div class="assessment-banner ok">
      ${icon("check")}
      <span><strong>当前队列校验通过。</strong> 未发现综合评分更高的可改派目标，可继续在当前队列处理；人工改派仍可使用。</span>
    </div>`;
  } else {
    banner = `<div class="assessment-banner ok">
      ${icon("check")}
      <span><strong>${eligible.length} 支团队具备承接条件。</strong> 综合评分已同时计入技能覆盖、队列余量和当前负载；超容量候选仅展示冲突，不允许分派。</span>
    </div>`;
  }

  return `
    <section class="surface section-card">
      <div class="section-head">
        <div class="section-title-wrap">
          <h2 class="section-title">候选团队对比</h2>
          <div class="section-sub">${candidates.length} 支团队参与评估 · 按综合评分排序 · 数据来自本地 mock</div>
        </div>
        <div class="legend">
          <span class="legend-item"><span class="legend-dot match"></span>匹配理由</span>
          <span class="legend-item"><span class="legend-dot conflict"></span>阻断冲突</span>
        </div>
      </div>
      ${banner}
      <div class="candidate-grid">
        ${candidates.map((candidate) => renderCandidate(candidate, canInteract)).join("")}
      </div>
    </section>`;
}

function renderCandidate(candidate, canInteract) {
  const classes = [
    "candidate-card",
    candidate.recommended ? "recommended" : "",
    candidate.isCurrent ? "current" : "",
    candidate.eligible ? "" : "blocked",
  ].filter(Boolean).join(" ");
  const reasons = (candidate.reasons || [])
    .map((reason) => `<li>${escapeHTML(reason)}</li>`)
    .join("");
  const conflicts = (candidate.conflicts || [])
    .map((conflict) => `<li class="conflict">${escapeHTML(conflict)}</li>`)
    .join("");
  const loadClass = candidate.loadPercent >= 85 ? "hot" : "";
  let action;
  if (candidate.isCurrent) {
    action = `<button class="btn btn-sm" type="button" disabled>${icon("check")} 当前承接队列</button>`;
  } else if (!candidate.eligible) {
    action = `<button class="btn btn-sm" type="button" disabled>不可分派 · 冲突未解决</button>`;
  } else if (!activeTicket(state.ticket)) {
    action = `<button class="btn btn-sm" type="button" disabled>工单已结束</button>`;
  } else {
    action = `<button class="btn btn-sm ${candidate.recommended ? "btn-dark" : ""}" type="button"
      data-action="manual-assign"
      data-team-id="${escapeHTML(candidate.teamId)}"
      data-queue-id="${escapeHTML(candidate.queueId)}"
      ${canInteract ? "" : "disabled"}>
      ${candidate.recommended ? "选择推荐团队" : "选择并改派"}
    </button>`;
  }

  return `
    <article class="${classes}" style="--accent:${escapeHTML(candidate.accent)}">
      <div class="candidate-top">
        <div class="team-avatar">${escapeHTML(candidate.teamShortName)}</div>
        <div class="candidate-identity">
          <div class="candidate-name">${escapeHTML(candidate.teamName)}</div>
          <div class="candidate-queue">${escapeHTML(candidate.queueName)} · ${escapeHTML(candidate.channel)}</div>
        </div>
        ${candidate.isCurrent ? '<span class="candidate-badge current-badge">当前承接</span>' : candidate.recommended ? '<span class="candidate-badge">推荐</span>' : ""}
      </div>
      <div class="score-row">
        <div class="score-ring" style="--score:${Number(candidate.score) || 0}" aria-label="综合评分 ${Number(candidate.score) || 0}">
          <div class="score-ring-inner">
            <div class="score-value">${Number(candidate.score) || 0}</div>
            <div class="score-unit">SCORE</div>
          </div>
        </div>
        <div class="score-copy">
          <div class="score-label">综合匹配度</div>
          <div class="score-desc">${candidate.eligible ? "技能与容量准入通过" : "准入校验未通过"} · 技能权重 60%</div>
        </div>
      </div>
      <div class="metric-grid">
        <div class="metric">
          <div class="metric-label">技能覆盖</div>
          <div class="metric-value">${candidate.skillCoverage}%</div>
        </div>
        <div class="metric">
          <div class="metric-label">队列余量</div>
          <div class="metric-value">${candidate.headroom}</div>
        </div>
        <div class="metric">
          <div class="metric-label">当前负载</div>
          <div class="metric-value">${candidate.loadPercent}%</div>
        </div>
      </div>
      <div class="capacity-track">
        <div class="capacity-fill ${loadClass}" style="width:${Math.min(100, Math.max(0, candidate.loadPercent))}%"></div>
      </div>
      <div class="capacity-caption">
        <span>负载 ${candidate.load} / ${candidate.capacity}</span>
        <span>${candidate.headroom > 0 ? `剩余 ${candidate.headroom} 席` : "已满"}</span>
      </div>
      <ul class="candidate-reasons">
        ${reasons}${conflicts}
      </ul>
      <div class="candidate-footer">
        ${!candidate.eligible ? '<div class="candidate-disabled-note">该候选不会被自动选中</div>' : ""}
        ${action}
      </div>
    </article>`;
}

function renderHistory() {
  const records = [...(state.history?.assignments || [])]
    .sort((a, b) => new Date(b.createdAt) - new Date(a.createdAt));
  const events = [...(state.history?.events || [])]
    .sort((a, b) => new Date(b.at) - new Date(a.at));
  return `
    <div class="history-grid">
      <section class="surface section-card">
        <div class="section-head">
          <div class="section-title-wrap">
            <h2 class="section-title">分派记录</h2>
            <div class="section-sub">执行失败保留原记录并标记回滚</div>
          </div>
          <span class="count-chip">${records.length}</span>
        </div>
        <div class="record-list">
          ${records.length ? records.map(renderRecord).join("") : '<div class="empty-list">尚无分派记录</div>'}
        </div>
      </section>
      <section class="surface section-card">
        <div class="section-head">
          <div class="section-title-wrap">
            <h2 class="section-title">审计事件</h2>
            <div class="section-sub">状态变更与校验结果自动留痕</div>
          </div>
        </div>
        <div class="event-list">
          ${events.length ? events.map(renderEvent).join("") : '<div class="empty-list">尚无审计事件</div>'}
        </div>
      </section>
    </div>`;
}

function renderRecord(record) {
  const fromTeam = findTeam(record.fromTeamId);
  const toTeam = findTeam(record.toTeamId);
  const fromQueue = findQueue(record.fromTeamId, record.fromQueueId);
  const originalTeam = findTeam(record.original?.assignedTeamId);
  const originalQueue = findQueue(record.original?.assignedTeamId, record.original?.assignedQueueId);
  const rolledBack = record.status === "rolled_back";
  return `
    <article class="record-item ${rolledBack ? "rollback" : ""}">
      <div class="record-top">
        <div class="record-path">
          ${escapeHTML(fromTeam?.shortName || fromQueue?.name || "待分派")}
          <span class="arrow">→</span>
          ${escapeHTML(toTeam?.shortName || record.toTeamId)}
        </div>
        <span class="record-status ${rolledBack ? "rollback" : ""}">${rolledBack ? "已回退" : "成功"}</span>
      </div>
      <div class="record-reason">${escapeHTML(record.reason || "未填写原因")}</div>
      <div class="record-foot">
        <span>${escapeHTML(MODE_LABELS[record.mode] || record.mode)}</span>
        <span>·</span>
        <span>${escapeHTML(formatTime(record.createdAt, true))}</span>
        ${rolledBack ? `<span>·</span><span><strong>原队列：</strong>${escapeHTML(originalTeam?.shortName || originalQueue?.name || "待分派")}</span>` : ""}
      </div>
      ${rolledBack ? `<div class="record-reason"><strong>失败原因：</strong>${escapeHTML(record.failureReason || "执行失败")}</div>` : ""}
    </article>`;
}

function renderEvent(event) {
  return `
    <article class="event-item ${escapeHTML(event.kind)}">
      <div class="event-summary">${escapeHTML(event.summary)}</div>
      ${event.detail ? `<div class="event-detail">${escapeHTML(event.detail)}</div>` : ""}
      <div class="event-time">${escapeHTML(formatTime(event.at, true))}</div>
    </article>`;
}

function renderModal() {
  if (!state.modal) return "";
  if (state.modal.type === "assign") return renderAssignModal();
  if (state.modal.type === "status") return renderStatusModal();
  return "";
}

function renderAssignModal() {
  const candidate = state.modal.candidate;
  const ticket = state.ticket;
  const currentTeam = findTeam(ticket.assignedTeamId);
  const currentQueue = findQueue(ticket.assignedTeamId, ticket.assignedQueueId);
  const isReassign = Boolean(ticket.assignedQueueId);
  return `
    <div class="modal-backdrop" data-action="backdrop-close">
      <section class="modal" role="dialog" aria-modal="true" aria-labelledby="assign-modal-title">
        <div class="modal-header">
          <div class="modal-icon">${icon("arrow")}</div>
          <div>
            <h2 class="modal-title" id="assign-modal-title">${isReassign ? "确认人工改派" : "确认人工分派"}</h2>
            <div class="modal-sub">${isReassign
              ? `工单将离开 ${escapeHTML(currentTeam?.name || "当前队列")}，转入新的承接队列。`
              : "选择后立即写入分派记录，并占用目标队列一个席位。"}</div>
          </div>
          <button class="modal-close" type="button" data-action="close-modal" aria-label="关闭">×</button>
        </div>
        <form id="assign-form">
          <div class="modal-body">
            <div class="target-card">
              <div class="team-avatar" style="--accent:${escapeHTML(candidate.accent)}">${escapeHTML(candidate.teamShortName)}</div>
              <div class="target-copy">
                <div class="target-name">${escapeHTML(candidate.teamName)} · ${escapeHTML(candidate.queueName)}</div>
                <div class="target-meta">综合评分 ${candidate.score} · 技能 ${candidate.skillCoverage}% · 余量 ${candidate.headroom} · 负载 ${candidate.loadPercent}%</div>
              </div>
              <span class="candidate-badge" style="--accent:${escapeHTML(candidate.accent)}">可承接</span>
            </div>
            ${isReassign ? `<div class="modal-warning">
              原队列：${escapeHTML(currentQueue?.name || ticket.assignedQueueId)}。改派成功后原队列会释放一个席位，操作与原因将永久写入分派记录。
            </div>` : ""}
            <div class="field">
              <label class="field-label" for="assign-reason">
                ${isReassign ? "改派原因" : "人工分派原因"} <span class="required">必填 · 写入审计记录</span>
              </label>
              <textarea id="assign-reason" name="reason" required maxlength="300"
                placeholder="${isReassign ? "例如：客户要求原团队跟进，且目标队列具备对应技能" : "例如：客户为专属企业客户，需要企服团队直接承接"}"></textarea>
              <div class="field-help">至少输入 2 个字符，禁止仅使用空白字符。</div>
            </div>
            <label class="modal-check">
              <input type="checkbox" name="simulateFailure" ${state.simulateFailure ? "checked" : ""}>
              <span>故障演练：模拟目标队列执行失败。提交后将触发原子回滚，工单与容量恢复到操作前，并保留这条失败记录。</span>
            </label>
          </div>
          <div class="modal-footer">
            <button class="btn" type="button" data-action="close-modal">取消</button>
            <button class="btn btn-dark" type="submit">${isReassign ? "确认改派" : "确认分派"} ${icon("arrow")}</button>
          </div>
        </form>
      </section>
    </div>`;
}

function renderStatusModal() {
  const ticket = state.ticket;
  const options = Object.entries(STATUS_LABELS).map(([value, label]) => `
    <option value="${escapeHTML(value)}" ${ticket.status === value ? "selected" : ""}>${escapeHTML(label)}</option>
  `).join("");
  return `
    <div class="modal-backdrop" data-action="backdrop-close">
      <section class="modal" role="dialog" aria-modal="true" aria-labelledby="status-modal-title">
        <div class="modal-header">
          <div class="modal-icon warn">${icon("shuffle")}</div>
          <div>
            <h2 class="modal-title" id="status-modal-title">变更工单状态</h2>
            <div class="modal-sub">状态提交后会自动重新校验当前分派条件。</div>
          </div>
          <button class="modal-close" type="button" data-action="close-modal" aria-label="关闭">×</button>
        </div>
        <form id="status-form">
          <div class="modal-body">
            <div class="field" style="margin-top:2px">
              <label class="field-label" for="status-select">目标状态</label>
              <select id="status-select" name="status">${options}</select>
            </div>
            <div class="field">
              <label class="field-label" for="status-note">变更说明 <span class="required">可选 · 写入审计记录</span></label>
              <textarea id="status-note" name="note" maxlength="300" placeholder="补充本次状态变更的依据或客户反馈"></textarea>
              <div class="field-help">已解决 / 已关闭会释放当前队列席位；重开或恢复处理时不会静默自动分派。</div>
            </div>
            <div class="modal-warning">
              校验未通过时，系统会明确标记冲突并保留当前记录，不会静默切换团队或降级到满容量队列。
            </div>
          </div>
          <div class="modal-footer">
            <button class="btn" type="button" data-action="close-modal">取消</button>
            <button class="btn btn-dark" type="submit">应用并重新校验 ${icon("refresh")}</button>
          </div>
        </form>
      </section>
    </div>`;
}

async function runAssignment(payload) {
  if (state.busy) return;
  state.busy = payload.mode;
  state.modal = null;
  renderApp();
  try {
    const result = await request(`/api/tickets/${encodeURIComponent(state.ticket.id)}/assign`, {
      method: "POST",
      body: payload,
    });
    const team = findTeam(result.record?.toTeamId);
    showToast(`${payload.mode === "auto" ? "自动分派" : "人工改派"}成功：${team?.name || "目标队列"}`, "success");
  } catch (error) {
    if (error.payload?.result?.rolledBack) {
      showToast("执行失败，工单与原队列容量已原子回滚；失败记录已保留。", "error");
    } else {
      showToast(error.message, error.status === 409 ? "warn" : "error");
    }
  } finally {
    state.busy = "";
    state.simulateFailure = false;
    await refreshAll();
  }
}

function openAssignModal(teamId, queueId) {
  const candidate = findCandidate(state.assessment, teamId, queueId);
  if (!candidate) {
    showToast("候选已失效，请重新校验", "warn");
    return;
  }
  if (!candidate.eligible || candidate.isCurrent) {
    showToast(candidate.conflicts?.[0] || "该候选当前不可分派", "warn");
    return;
  }
  state.modal = { type: "assign", candidate };
  renderApp();
  window.setTimeout(() => document.getElementById("assign-reason")?.focus(), 30);
}

async function revalidateTicket() {
  if (state.busy) return;
  state.busy = "revalidate";
  renderApp();
  try {
    const result = await request(`/api/tickets/${encodeURIComponent(state.ticket.id)}/revalidate`, {
      method: "POST",
      body: { by: "客服 0832" },
    });
    showToast(
      result.valid ? "重新校验通过，分派条件仍有效" : "重新校验未通过，冲突已标记，请处理",
      result.valid ? "success" : "warn",
    );
  } catch (error) {
    showToast(error.message, "error");
  } finally {
    state.busy = "";
    await refreshAll();
  }
}

async function applyStatus(status, note) {
  if (state.busy) return;
  state.busy = "status";
  state.modal = null;
  renderApp();
  try {
    const result = await request(`/api/tickets/${encodeURIComponent(state.ticket.id)}/status`, {
      method: "POST",
      body: { status, note, by: "客服 0832" },
    });
    if (result.released) {
      showToast("状态已更新，原队列席位已释放", "success");
    } else if (result.valid) {
      showToast("状态已更新，并已重新校验分派条件", "success");
    } else {
      showToast("状态已更新，但分派校验未通过，请处理冲突", "warn");
    }
  } catch (error) {
    showToast(error.message, "error");
  } finally {
    state.busy = "";
    await refreshAll();
  }
}

function handleClick(event) {
  const trigger = event.target.closest("[data-action]");
  if (!trigger) return;
  const action = trigger.dataset.action;
  if (action === "filter") {
    state.filter = trigger.dataset.filter || "all";
    renderApp();
    return;
  }
  if (action === "select-ticket") {
    selectTicket(trigger.dataset.ticketId);
    return;
  }
  if (action === "revalidate") {
    revalidateTicket();
    return;
  }
  if (action === "auto-assign") {
    if (!state.busy && activeTicket(state.ticket)) {
      runAssignment({
        mode: "auto",
        simulateFailure: state.simulateFailure,
        assignedBy: "客服 0832",
      });
    }
    return;
  }
  if (action === "manual-assign") {
    openAssignModal(trigger.dataset.teamId, trigger.dataset.queueId);
    return;
  }
  if (action === "status-modal") {
    if (!state.busy) {
      state.modal = { type: "status" };
      renderApp();
    }
    return;
  }
  if (action === "toggle-simulation") {
    state.simulateFailure = Boolean(trigger.checked);
    return;
  }
  if (action === "close-modal" || action === "backdrop-close") {
    if (action === "backdrop-close" && trigger !== event.target) return;
    state.modal = null;
    renderApp();
  }
}

function handleSubmit(event) {
  if (event.target.id === "assign-form") {
    event.preventDefault();
    const form = event.target;
    const reason = String(new FormData(form).get("reason") || "").trim();
    if (reason.length < 2) {
      showToast("请填写至少 2 个字符的改派原因", "warn");
      form.querySelector("textarea")?.focus();
      return;
    }
    const candidate = state.modal?.candidate;
    if (!candidate) return;
    runAssignment({
      teamId: candidate.teamId,
      queueId: candidate.queueId,
      mode: "manual",
      reason,
      simulateFailure: Boolean(new FormData(form).get("simulateFailure")),
      assignedBy: "客服 0832",
    });
    return;
  }
  if (event.target.id === "status-form") {
    event.preventDefault();
    const formData = new FormData(event.target);
    applyStatus(
      String(formData.get("status") || ""),
      String(formData.get("note") || "").trim(),
    );
  }
}

document.addEventListener("click", handleClick);
document.addEventListener("submit", handleSubmit);
document.addEventListener("keydown", (event) => {
  if (event.key === "Escape" && state.modal) {
    state.modal = null;
    renderApp();
  }
});

async function init() {
  try {
    state.data = await request("/api/bootstrap");
    state.selectedId = chooseInitialTicket();
    await loadTicket(state.selectedId, { render: false });
    renderApp();
  } catch (error) {
    app.innerHTML = `
      <main class="loading error-state">
        <strong>调度台加载失败</strong>
        <p>${escapeHTML(error.message)}</p>
        <button class="btn" onclick="location.reload()">重新加载</button>
      </main>`;
  }
}

document.addEventListener("DOMContentLoaded", init);
