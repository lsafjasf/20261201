"use strict";

const FIELD_DEFS = [
  {
    key: "summary",
    label: "工单摘要",
    hint: "用于内部交接与检索",
    rows: 3,
    icon: '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="M4.5 5h11M4.5 10h11M4.5 15h7"/></svg>'
  },
  {
    key: "suggestion",
    label: "处理建议",
    hint: "面向客服的下一步行动",
    rows: 5,
    icon: '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="M10 3.2 11.5 7l3.8 1.5-3.8 1.5L10 13.8 8.5 10 4.7 8.5 8.5 7 10 3.2Z"/><path d="m15 13 .7 1.8 1.8.7-1.8.7L15 18l-.7-1.8-1.8-.7 1.8-.7L15 13Z"/></svg>'
  },
  {
    key: "reply",
    label: "客户回复",
    hint: "发送前请核对措辞与承诺",
    rows: 4,
    icon: '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="M4 5.5h12v8H9l-3.5 2.7v-2.7H4v-8Z"/><path d="M7 8.5h6M7 11h4"/></svg>'
  }
];

const ICONS = {
  history: '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="M4.5 6.5A6.5 6.5 0 1 1 3.5 10"/><path d="M4.5 3.5v3h3M10 6.5V10l2.5 1.5"/></svg>',
  spark: '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="m10 3 1.8 4.7L16.5 9.5l-4.7 1.8L10 16l-1.8-4.7L3.5 9.5l4.7-1.8L10 3Z"/></svg>',
  save: '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="M5 3.5h8l2 2v11H5v-13Z"/><path d="M7.5 3.5v4h5v-4M7.5 13h5"/></svg>',
  send: '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="m3.5 9.5 13-5-4.5 12-2-4-4.5-1.5 8-4"/></svg>',
  lock: '<svg viewBox="0 0 20 20" aria-hidden="true"><rect x="4.5" y="8.5" width="11" height="8" rx="2"/><path d="M7 8.5V6a3 3 0 0 1 6 0v2.5"/></svg>',
  clock: '<svg viewBox="0 0 20 20" aria-hidden="true"><circle cx="10" cy="10" r="7"/><path d="M10 6v4.5l3 1.7"/></svg>',
  alert: '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="M10 3 18 17H2L10 3Z"/><path d="M10 7.5V11M10 14v.2"/></svg>',
  arrow: '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="m5 10 5-5 5 5M10 5v10"/></svg>',
  check: '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="m4.5 10 3.5 3.5 7.5-8"/></svg>',
  doc: '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="M5 3.5h7l3 3v10H5v-13Z"/><path d="M12 3.5v3h3M7.5 10h5M7.5 13h3.5"/></svg>',
  people: '<svg viewBox="0 0 20 20" aria-hidden="true"><circle cx="7" cy="8" r="2.5"/><path d="M3.5 15a3.5 3.5 0 0 1 7 0M12 6.2a2.5 2.5 0 0 1 0 4.6M13 12a3.5 3.5 0 0 1 3.5 3"/></svg>',
  link: '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="m8.5 11.5 3-3M7 14l-1 1a2.8 2.8 0 0 1-4-4l2-2a2.8 2.8 0 0 1 4 0M13 6l1-1a2.8 2.8 0 0 1 4 4l-2 2a2.8 2.8 0 0 1-4 0"/></svg>'
};

const app = {
  state: null,
  actorId: null,
  busy: new Set(),
  dirty: {},
  expandedHistory: new Set(),
  conflictSelection: {},
  lostSnapshots: new Set(),
  acceptMutationId: null,
  sendBusy: null,
  sync: "idle",
  modalSnapshot: null,
  syncing: false
};

const dom = {
  workspace: document.getElementById("workspace"),
  actorSelect: document.getElementById("actor-select"),
  agentCluster: document.getElementById("agent-cluster"),
  syncState: document.getElementById("sync-state"),
  topTicketId: document.getElementById("top-ticket-id"),
  toastRegion: document.getElementById("toast-region"),
  modalRoot: document.getElementById("modal-root")
};

document.addEventListener("DOMContentLoaded", init);

async function init() {
  bindEvents();
  const params = new URLSearchParams(location.search);
  const ticketParam = params.get("ticket");
  const actorParam = params.get("actor");
  if (actorParam) sessionStorage.setItem("relay:actor", actorParam);
  try {
    app.state = await fetchState(ticketParam);
    app.actorId = chooseActor(actorParam || sessionStorage.getItem("relay:actor"));
    restoreLocalDrafts();
    render();
    setInterval(() => syncState(), 4000);
  } catch (error) {
    renderFatal(error);
  }
}

function chooseActor(preferred) {
  const agents = app.state?.agents || [];
  return agents.find(agent => agent.id === preferred)?.id || agents[0]?.id;
}

function currentTicketId() {
  return app.state?.ticket?.id || "";
}

async function fetchState(ticketId) {
  const query = ticketId ? `?ticket=${encodeURIComponent(ticketId)}` : "";
  return request(`/api/state${query}`, { method: "GET" }, false);
}

async function refreshState({ force = false, silent = false } = {}) {
  if (app.syncing) return;
  const hasDirty = Object.keys(app.dirty).length > 0;
  const editing = ["TEXTAREA", "INPUT", "SELECT"].includes(document.activeElement?.tagName);
  if (!force && (hasDirty || editing)) return;
  app.syncing = true;
  try {
    const next = await fetchState(currentTicketId());
    app.state = next;
    app.actorId = chooseActor(app.actorId);
    if (!silent) setSync("idle", "已同步");
    if (app.modalSnapshot && !app.state.snapshots.find(item => item.id === app.modalSnapshot)) {
      app.modalSnapshot = null;
    }
    render();
  } catch (error) {
    if (!silent) toast(error.message || "同步失败，请稍后重试", "error");
  } finally {
    app.syncing = false;
  }
}

async function syncState() {
  await refreshState({ silent: true });
}

async function request(url, options = {}, reportSync = true) {
  if (reportSync) setSync("saving", "同步中");
  let response;
  try {
    response = await fetch(url, {
      ...options,
      headers: { "Content-Type": "application/json", ...(options.headers || {}) }
    });
  } catch (cause) {
    if (reportSync) setSync("error", "网络中断");
    const error = new Error("网络连接中断，操作可能已提交，请重试核对");
    error.network = true;
    error.cause = cause;
    throw error;
  }
  let body = null;
  try {
    body = await response.json();
  } catch {
    body = null;
  }
  if (!response.ok) {
    if (reportSync) setSync("error", "同步失败");
    const error = new Error(body?.error?.message || `请求失败（${response.status}）`);
    error.status = response.status;
    error.code = body?.error?.code;
    error.body = body;
    throw error;
  }
  if (reportSync) setSync("idle", "已同步");
  return body;
}

function postJSON(url, body) {
  return request(url, { method: "POST", body: JSON.stringify(body) });
}

function setSync(kind, label) {
  app.sync = kind;
  dom.syncState.className = `sync-state${kind === "idle" ? "" : ` ${kind}`}`;
  dom.syncState.querySelector("span:last-child").textContent = label;
}

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, char => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;"
  })[char]);
}

function timeAgo(value) {
  if (!value) return "刚刚";
  const date = new Date(value);
  const diff = Math.max(0, Date.now() - date.getTime());
  const minutes = Math.floor(diff / 60000);
  if (minutes < 1) return "刚刚";
  if (minutes < 60) return `${minutes} 分钟前`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours} 小时前`;
  return formatDateTime(value);
}

function formatDateTime(value) {
  if (!value) return "—";
  return new Intl.DateTimeFormat("zh-CN", {
    month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit"
  }).format(new Date(value));
}

function formatTime(value) {
  if (!value) return "";
  return new Intl.DateTimeFormat("zh-CN", { hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}

function actorById(id) {
  return app.state?.agents?.find(agent => agent.id === id);
}

function currentActor() {
  return actorById(app.actorId) || app.state?.agents?.[0] || { id: "", name: "客服", initials: "客", color: "#285844" };
}

function newMutationId() {
  if (window.crypto?.randomUUID) return crypto.randomUUID();
  return `m-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

function render() {
  if (!app.state) return;
  const { ticket, work, agents } = app.state;
  dom.topTicketId.textContent = ticket.id;

  dom.actorSelect.innerHTML = agents.map(agent => (
    `<option value="${escapeHTML(agent.id)}"${agent.id === app.actorId ? " selected" : ""}>${escapeHTML(agent.name)}</option>`
  )).join("");

  dom.agentCluster.innerHTML = agents.map(agent => (
    `<span class="mini-avatar" style="background:${escapeHTML(agent.color)}" title="${escapeHTML(agent.name)} · ${escapeHTML(agent.role)}">${escapeHTML(agent.initials)}</span>`
  )).join("");

  dom.workspace.innerHTML = [
    ticketColumn(ticket),
    editorColumn(ticket, work),
    sendColumn(work)
  ].join("");

  document.querySelectorAll(".field-textarea").forEach(autoResize);
  renderModal();
}

function ticketColumn(ticket) {
  const messages = ticket.messages.map(message => {
    const roleClass = message.role === "customer" ? "customer" : "agent";
    return `
      <article class="message ${roleClass}">
        <div class="message-meta">
          <strong>${escapeHTML(message.author)}</strong>
          <time>${escapeHTML(formatTime(message.createdAt))}</time>
        </div>
        <p>${escapeHTML(message.body)}</p>
      </article>`;
  }).join("");

  const replies = ticket.replies.length
    ? ticket.replies.slice().reverse().map(reply => `
        <div class="sent-record">
          <strong><span>回复已写入工单</span><span>${escapeHTML(formatTime(reply.createdAt))}</span></strong>
          <span>${escapeHTML(reply.agent.name)} · ${escapeHTML(reply.id)}</span>
        </div>`).join("")
    : `<div class="record-empty">${ICONS.doc}<span>接受并发送后，回复记录会写入工单，且不会重复创建。</span></div>`;

  const target = new Date(new Date(ticket.createdAt).getTime() + 4 * 60 * 60 * 1000);
  return `
    <aside class="ticket-column panel" aria-label="工单上下文">
      <div class="ticket-head">
        <div class="ticket-kicker">
          <span class="ticket-id">${escapeHTML(ticket.id)}</span>
          <span class="priority-pill ${ticket.priority === "urgent" ? "" : "normal"}">${ticket.priority === "urgent" ? "紧急" : "常规"}</span>
        </div>
        <h1 class="ticket-title">${escapeHTML(ticket.subject)}</h1>
        <div class="customer-row">
          <span class="customer-avatar">${escapeHTML(ticket.customer.initials)}</span>
          <div class="customer-meta">
            <strong>${escapeHTML(ticket.customer.name)}</strong>
            <span>${escapeHTML(ticket.customer.tier)} · ${escapeHTML(ticket.customer.email)}</span>
          </div>
        </div>
        <dl class="ticket-facts">
          <div><dt>来源渠道</dt><dd>${escapeHTML(ticket.channel)}</dd></div>
          <div><dt>创建时间</dt><dd>${escapeHTML(formatTime(ticket.createdAt))}</dd></div>
        </dl>
        <div class="sla-note">${ICONS.clock}<span>SLA 目标 ${escapeHTML(formatTime(target.toISOString()))} 前完成首次响应</span></div>
      </div>
      <div class="conversation-head">
        <h2>客户对话</h2>
        <span>${ticket.messages.length} 条消息</span>
      </div>
      <div class="conversation">${messages}</div>
      <div class="record-strip">
        <h3>工单写入记录</h3>
        ${replies}
      </div>
    </aside>`;
}

function editorColumn(ticket, work) {
  const dirtyCount = Object.keys(app.dirty).length;
  let notice = "";
  if (work.openConflicts > 0) {
    notice = `
      <div class="collab-notice">
        <span class="notice-icon">${ICONS.alert}</span>
        <div><strong>${work.openConflicts} 个字段需要裁决。</strong>
        <span>两位客服基于同一 AI 版本提交了修改，系统已按字段保留双方版本。</span></div>
      </div>`;
  } else if (dirtyCount > 0) {
    notice = `
      <div class="collab-notice recovery">
        <span class="notice-icon">${ICONS.clock}</span>
        <div><strong>浏览器中有 ${dirtyCount} 处未确认编辑。</strong>
        <span>已从本地恢复；保存时会按字段基线合并，不会覆盖其他客服的不同字段。</span></div>
      </div>`;
  }

  return `
    <section class="editor-column" aria-label="AI 协作草稿">
      <div class="editor-header">
        <div class="editor-title">
          <span class="eyebrow">Copilot workspace</span>
          <h1>协同草稿</h1>
          <p>${escapeHTML(ticket.id)} · 摘要、建议与回复独立生成并保留版本</p>
        </div>
        <div class="revision-meta">
          <span>按字段合并</span>
          <span class="revision-badge">r${work.revision}</span>
          <span>${escapeHTML(timeAgo(work.updatedAt))}</span>
        </div>
      </div>
      ${notice}
      <div class="field-list">
        ${FIELD_DEFS.map(def => fieldCard(def, work)).join("")}
      </div>
    </section>`;
}

function fieldCard(def, work) {
  const field = work.fields[def.key];
  if (!field) return "";
  const dirty = app.dirty[def.key];
  const value = dirty ? dirty.value : field.value;
  const conflict = field.openConflict;
  const isReadonly = Boolean(conflict);
  const historyOpen = app.expandedHistory.has(def.key);
  const source = sourcePill(field.source, field.author);
  return `
    <article class="field-card${conflict ? " conflicted" : ""}${dirty ? " dirty" : ""}" data-field="${def.key}">
      <div class="field-head">
        <div class="field-heading">
          <span class="field-icon">${def.icon}</span>
          <div class="field-title"><h2>${escapeHTML(def.label)}</h2><p>${escapeHTML(def.hint)}</p></div>
        </div>
        <div class="field-meta">
          ${source}
          <span class="version-pill" title="当前字段版本">v${field.version}</span>
        </div>
      </div>
      <div class="field-body">
        <label class="sr-only" for="field-${def.key}">${escapeHTML(def.label)}</label>
        <textarea
          class="field-textarea"
          id="field-${def.key}"
          rows="${def.rows}"
          ${isReadonly ? "readonly" : ""}
          placeholder="输入${escapeHTML(def.label)}…"
          aria-describedby="provenance-${def.key}"
        >${escapeHTML(value)}</textarea>
      </div>
      <div class="field-foot">
        <div class="field-provenance" id="provenance-${def.key}">
          <span title="${escapeHTML(field.source.label)}">来源 ${escapeHTML(field.source.label)}</span>
          <span class="dot"></span>
          <span>${escapeHTML(field.author.name)}</span>
          <span class="dot"></span>
          <span>${escapeHTML(timeAgo(field.updatedAt))}</span>
          <span class="dot"></span>
          <span class="chars">${value.length} 字</span>
        </div>
        ${dirty ? '<button class="text-button" type="button" data-action="discard-draft">放弃</button>' : ""}
        <button class="text-button" type="button" data-action="toggle-history" aria-expanded="${historyOpen}">${ICONS.history}历史 ${field.history.length}</button>
        <button class="icon-button" type="button" data-action="generate-field" title="重新生成${escapeHTML(def.label)}" aria-label="重新生成${escapeHTML(def.label)}" ${conflict ? "disabled" : ""}>${ICONS.spark}</button>
        <button class="primary-button save-field" type="button" data-action="save-field" ${dirty ? "" : "disabled"}>${ICONS.save}<span>保存</span></button>
      </div>
      ${conflict ? conflictPanel(conflict) : ""}
      ${historyOpen ? historyPanel(field, conflict) : ""}
    </article>`;
}

function sourcePill(source, author) {
  if (source.type === "ai") {
    const label = source.label.includes("Mock") ? "Mock AI" : source.label;
    return `<span class="source-pill ai" title="${escapeHTML(source.label)}${source.model ? ` · ${escapeHTML(source.model)}` : ""}"><span class="spark">✦</span>${escapeHTML(label)}</span>`;
  }
  if (source.type === "agent") {
    return `<span class="source-pill agent" title="${escapeHTML(source.label)}">${escapeHTML(author.name)}编辑</span>`;
  }
  return `<span class="source-pill system" title="${escapeHTML(source.label)}">${escapeHTML(source.label)}</span>`;
}

function avatar(agent, className = "tiny-avatar") {
  return `<span class="${className}" style="background:${escapeHTML(agent.color || "#285844")}">${escapeHTML(agent.initials || "客")}</span>`;
}

function conflictPanel(conflict) {
  const selected = app.conflictSelection[conflict.id] || "current";
  const versions = [
    { key: "current", label: "当前版本", version: conflict.current },
    { key: "incoming", label: "并发修改", version: conflict.incoming }
  ];
  const options = versions.map(option => {
    const version = option.version;
    return `
      <label class="conflict-option">
        <input type="radio" name="conflict-${escapeHTML(conflict.id)}" value="${option.key}"
          data-conflict-choice="${escapeHTML(conflict.id)}" ${selected === option.key ? "checked" : ""}>
        <span class="conflict-option-body">
          <span class="conflict-option-top">
            <strong>${option.label} · v${version.number}</strong>
            <span>${escapeHTML(formatTime(version.createdAt))}</span>
          </span>
          <p>${escapeHTML(version.value)}</p>
          <span class="conflict-option-author">
            ${avatar(version.author)}
            ${escapeHTML(version.author.name)} · ${escapeHTML(sourceShort(version.source))}
          </span>
        </span>
      </label>`;
  }).join("");

  return `
    <section class="conflict-panel" data-conflict-panel="${escapeHTML(conflict.id)}">
      <div class="conflict-head">
        <span class="alert-mark">${ICONS.alert}</span>
        <div>
          <strong>字段并发冲突</strong>
          <p>${escapeHTML(conflict.createdBy.name)} 基于旧版本提交了修改；两个版本均不会被丢弃。</p>
        </div>
      </div>
      <div class="conflict-options">${options}</div>
      <div class="conflict-actions">
        <span>采用后将写入当前字段，历史版本仍可回切。</span>
        <button class="danger-button" type="button" data-action="resolve-conflict" data-conflict="${escapeHTML(conflict.id)}">采用所选版本</button>
      </div>
    </section>`;
}

function historyPanel(field, openConflict) {
  const versions = field.history.slice().sort((a, b) => b.number - a.number);
  const rows = versions.map(version => {
    const active = version.id === field.versionId;
    const conflictVersion = Boolean(version.conflictId);
    const kind = changeKind(version);
    return `
      <div class="version-row${active ? " active" : ""}${conflictVersion ? " conflict" : ""}">
        <span class="version-number">v${version.number}</span>
        <div class="version-copy">
          <div>
            <strong>${escapeHTML(version.author.name)}</strong>
            <span class="micro-label ${conflictVersion ? "conflict" : version.source.type === "ai" ? "ai" : ""}">${escapeHTML(kind)}</span>
            <span class="micro-label">${escapeHTML(sourceShort(version.source))}</span>
          </div>
          <p title="${escapeHTML(version.value)}">${escapeHTML(version.value)}</p>
          <p>${escapeHTML(formatDateTime(version.createdAt))}${version.restoredFrom ? ` · 回切自 ${escapeHTML(version.restoredFrom)}` : ""}</p>
        </div>
        ${active
          ? '<span class="version-current">当前</span>'
          : `<button class="text-button" type="button" data-action="activate-version" data-version="${escapeHTML(version.id)}" ${openConflict ? "disabled" : ""}>回切</button>`}
      </div>`;
  }).join("");

  return `
    <section class="history-panel">
      <div class="history-head">
        <strong>版本历史</strong>
        <span>回切会生成新版本，旧版本永久保留</span>
      </div>
      <div class="history-list">${rows}</div>
    </section>`;
}

function changeKind(version) {
  return ({
    generated: "AI 生成",
    edit: "人工编辑",
    conflict: "冲突版本",
    restored: "回切版本"
  })[version.changeKind] || "版本";
}

function sourceShort(source) {
  if (!source) return "未知来源";
  if (source.type === "ai") return "Mock AI";
  if (source.type === "agent") return "人工编辑";
  return source.label || "系统";
}

function sendColumn(work) {
  const snapshots = app.state.snapshots.slice().sort((a, b) => new Date(b.createdAt) - new Date(a.createdAt));
  const pending = work.pendingSends;
  const blocked = work.openConflicts > 0;
  const fields = FIELD_DEFS.map(def => {
    const field = work.fields[def.key];
    return `<div class="snapshot-field-chip"><span>${escapeHTML(def.label)}</span><strong>v${field.version} · ${escapeHTML(sourceShort(field.source))}</strong></div>`;
  }).join("");

  return `
    <aside class="send-column" aria-label="发送工作台">
      <section class="send-panel panel">
        <div class="send-head">
          <div class="send-head-row">
            <h2>发送工作台</h2>
            <span class="send-status${blocked ? " blocked" : ""}">${blocked ? "冲突待处理" : "可接受"}</span>
          </div>
          <p class="send-copy">接受三个字段的当前版本，冻结为不可变快照。草稿仍可继续协作编辑。</p>
          <div class="snapshot-summary">${fields}</div>
          <button class="primary-button accept-button" type="button" data-action="accept-snapshot" ${blocked ? "disabled" : ""}>
            ${ICONS.lock}<span>${blocked ? "处理冲突后接受" : "接受并生成待发送快照"}</span>
          </button>
          <div class="accept-note">${ICONS.lock}<span>${blocked ? "同一字段需要先选定一个版本" : "快照固化来源与版本，发送失败可安全重试"}</span></div>
        </div>
        <div class="queue-head">
          <h2>发送队列</h2>
          <span class="queue-count">${pending}</span>
        </div>
        <div class="snapshot-list">
          ${snapshots.length ? snapshots.map(snapshotCard).join("") : `
            <div class="empty-queue">还没有待发送快照。<br>先处理当前草稿，再点击“接受”。</div>`}
        </div>
        <div class="send-footnote">
          <div>${ICONS.clock}<span>每 <b>4 秒</b>同步一次协作状态</span></div>
          <div>${ICONS.check}<span>发送以快照 ID 幂等，重试不会重复写入</span></div>
          <div>${ICONS.history}<span>摘要、建议、回复分别保留来源与版本</span></div>
        </div>
      </section>
      <section class="demo-card">
        <h3>${ICONS.people} 协作演练</h3>
        <p>在新标签页以林乔身份打开同一工单，双方基于同一版本保存，即可看到服务端按字段合并并标记冲突。</p>
        <div class="demo-actions">
          <button class="secondary-button" type="button" data-action="open-second-agent">以林乔身份打开</button>
          <button class="secondary-button" type="button" data-action="refresh-now">立即同步</button>
        </div>
      </section>
    </aside>`;
}

function snapshotCard(snapshot) {
  const lost = app.lostSnapshots.has(snapshot.id);
  const sending = app.sendBusy === snapshot.id;
  const sent = snapshot.status === "sent";
  const statusClass = sent ? "sent" : lost ? "error" : "";
  const statusLabel = sent ? "已写入工单" : lost ? "响应待复核" : sending ? "发送中" : "待发送";
  const versions = FIELD_DEFS.map(def => {
    const field = snapshot.fields[def.key];
    return `<span>${escapeHTML(def.label)} v${field.versionNumber}</span>`;
  }).join("");
  let actions = "";
  if (sent) {
    actions = `<button class="text-button" type="button" data-action="view-snapshot" data-snapshot="${escapeHTML(snapshot.id)}">查看快照</button>`;
  } else {
    actions = `
      <button class="primary-button" type="button" data-action="send-snapshot" data-snapshot="${escapeHTML(snapshot.id)}" ${sending ? "disabled" : ""}>
        ${ICONS.send}<span>${sending ? "发送中…" : lost ? "重试发送" : "发送到工单"}</span>
      </button>
      <button class="text-button" type="button" data-action="view-snapshot" data-snapshot="${escapeHTML(snapshot.id)}">查看</button>
      <button class="text-button" type="button" data-action="simulate-loss" data-snapshot="${escapeHTML(snapshot.id)}" title="提交后再返回网络错误，用于验证幂等重试">演练断网</button>`;
  }
  return `
    <article class="snapshot-card${sent ? " sent" : ""}" data-snapshot-card="${escapeHTML(snapshot.id)}">
      <div class="snapshot-top">
        <div>
          <strong title="${escapeHTML(snapshot.id)}">${escapeHTML(shortId(snapshot.id))}</strong>
          <span>${escapeHTML(formatDateTime(snapshot.createdAt))} · ${escapeHTML(snapshot.createdBy.name)}${snapshot.attempts ? ` · 尝试 ${snapshot.attempts} 次` : ""}</span>
        </div>
        <span class="status-chip ${statusClass}">${statusLabel}</span>
      </div>
      <div class="snapshot-versions">${versions}</div>
      ${lost ? '<p class="lost-banner">网络响应中断。服务端可能已经写入，点击“重试发送”会核对同一快照，不会重复创建回复。</p>' : ""}
      <div class="snapshot-actions">${actions}</div>
    </article>`;
}

function shortId(id) {
  if (!id) return "";
  if (id.length <= 24) return id;
  return `${id.slice(0, 15)}…${id.slice(-5)}`;
}

function renderModal() {
  if (!app.modalSnapshot || !app.state) {
    dom.modalRoot.innerHTML = "";
    return;
  }
  const snapshot = app.state.snapshots.find(item => item.id === app.modalSnapshot);
  if (!snapshot) {
    dom.modalRoot.innerHTML = "";
    return;
  }
  const fields = FIELD_DEFS.map(def => {
    const field = snapshot.fields[def.key];
    return `
      <section class="snapshot-detail-field">
        <div class="snapshot-detail-head">
          <strong>${escapeHTML(def.label)}</strong>
          <span>v${field.versionNumber} · ${escapeHTML(field.author.name)} · ${escapeHTML(field.source.label)}</span>
        </div>
        <p>${escapeHTML(field.value)}</p>
      </section>`;
  }).join("");
  const status = snapshot.status === "sent" ? "已写入工单" : "待发送";
  dom.modalRoot.innerHTML = `
    <div class="modal-backdrop" data-action="close-modal">
      <div class="modal-card" role="dialog" aria-modal="true" aria-labelledby="snapshot-modal-title">
        <div class="modal-head">
          <div>
            <span class="eyebrow">Immutable snapshot</span>
            <h2 id="snapshot-modal-title">待发送快照</h2>
          </div>
          <button class="icon-button modal-close" type="button" data-action="close-modal" aria-label="关闭">×</button>
        </div>
        <div class="modal-body">
          <div class="accept-note">${ICONS.lock}<span>${escapeHTML(shortId(snapshot.id))} · ${status} · ${escapeHTML(snapshot.createdBy.name)} · ${escapeHTML(formatDateTime(snapshot.createdAt))}</span></div>
          ${fields}
        </div>
        <div class="modal-foot">
          <button class="secondary-button" type="button" data-action="close-modal">关闭</button>
        </div>
      </div>
    </div>`;
}

function bindEvents() {
  document.addEventListener("click", event => {
    const actionElement = event.target.closest("[data-action]");
    if (!actionElement || actionElement.disabled) return;
    if (actionElement.classList.contains("modal-backdrop") && event.target.closest(".modal-card")) return;
    event.preventDefault();
    handleAction(actionElement, event);
  });

  document.addEventListener("input", event => {
    if (!event.target.classList.contains("field-textarea")) return;
    const card = event.target.closest("[data-field]");
    if (!card || event.target.readOnly || !app.state) return;
    const field = card.dataset.field;
    const serverField = app.state.work.fields[field];
    if (!app.dirty[field]) {
      app.dirty[field] = {
        value: event.target.value,
        baseVersionId: serverField.versionId,
        mutationId: newMutationId(),
        actorId: app.actorId,
        savedAt: new Date().toISOString()
      };
    } else {
      app.dirty[field].value = event.target.value;
    }
    app.dirty[field].savedAt = new Date().toISOString();
    saveLocalDraft(field);
    card.classList.add("dirty");
    const saveButton = card.querySelector('[data-action="save-field"]');
    if (saveButton) saveButton.disabled = false;
    const chars = card.querySelector(".chars");
    if (chars) chars.textContent = `${event.target.value.length} 字`;
    autoResize(event.target);
    setSync("idle", "有未保存修改");
  });

  document.addEventListener("change", event => {
    if (event.target.id === "actor-select") {
      app.actorId = event.target.value;
      sessionStorage.setItem("relay:actor", app.actorId);
      const url = new URL(location.href);
      url.searchParams.set("actor", app.actorId);
      history.replaceState(null, "", url);
      render();
      toast(`已切换为 ${currentActor().name}，后续保存会记录该身份`);
      return;
    }
    const conflictId = event.target.dataset.conflictChoice;
    if (conflictId) {
      app.conflictSelection[conflictId] = event.target.value;
    }
  });

  document.addEventListener("keydown", event => {
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "s") {
      event.preventDefault();
      saveAllDirty();
    }
    if (event.key === "Escape" && app.modalSnapshot) {
      app.modalSnapshot = null;
      renderModal();
    }
  });

  window.addEventListener("beforeunload", event => {
    if (Object.keys(app.dirty).length > 0) {
      event.preventDefault();
      event.returnValue = "";
    }
  });
}

async function handleAction(element) {
  const action = element.dataset.action;
  const card = element.closest("[data-field]");
  switch (action) {
    case "reload":
      location.reload();
      break;
    case "toggle-history": {
      if (!card) break;
      const field = card.dataset.field;
      if (app.expandedHistory.has(field)) app.expandedHistory.delete(field);
      else app.expandedHistory.add(field);
      render();
      break;
    }
    case "save-field":
      if (card) await saveField(card.dataset.field);
      break;
    case "discard-draft":
      if (card) discardDraft(card.dataset.field);
      break;
    case "generate-field":
      if (card) await generateField(card.dataset.field);
      break;
    case "resolve-conflict":
      await resolveConflict(element.dataset.conflict);
      break;
    case "activate-version":
      await activateVersion(element.dataset.version);
      break;
    case "accept-snapshot":
      await acceptSnapshot();
      break;
    case "send-snapshot":
      await sendSnapshot(element.dataset.snapshot, false);
      break;
    case "simulate-loss":
      await sendSnapshot(element.dataset.snapshot, true);
      break;
    case "view-snapshot":
      app.modalSnapshot = element.dataset.snapshot;
      renderModal();
      break;
    case "close-modal":
      app.modalSnapshot = null;
      renderModal();
      break;
    case "open-second-agent":
      openSecondAgent();
      break;
    case "refresh-now":
      await refreshState({ force: true });
      toast("协作状态已同步");
      break;
    default:
      break;
  }
}

async function saveField(field) {
  const draft = app.dirty[field];
  if (!draft || app.busy.has(`save:${field}`) || !app.state) return;
  app.busy.add(`save:${field}`);
  const card = document.querySelector(`[data-field="${field}"]`);
  const button = card?.querySelector('[data-action="save-field"]');
  const draftActor = draft.actorId || app.actorId;
  if (button) {
    button.disabled = true;
    button.querySelector("span").textContent = "保存中";
  }
  try {
    const payload = {
      actor: draftActor,
      mutationId: draft.mutationId,
      baseVersions: { [field]: draft.baseVersionId },
      values: { [field]: draft.value }
    };
    const body = await postJSON(`/api/tickets/${encodeURIComponent(currentTicketId())}/fields`, payload);
    app.state = body.state;
    delete app.dirty[field];
    clearLocalDraft(field, draftActor);
    const updated = app.state.work.fields[field];
    if (updated.openConflict) {
      toast("检测到并发修改：双方版本已保留，请选择要采用的版本", "warn");
    } else {
      toast(`${fieldLabel(field)}已保存为 v${updated.version}`);
    }
    render();
  } catch (error) {
    if (error.network) {
      toast("保存响应中断。编辑已留在本机，重试会复用同一操作 ID", "error");
    } else {
      toast(error.message, "error");
    }
    if (button) {
      button.disabled = false;
      button.querySelector("span").textContent = "保存";
    }
  } finally {
    app.busy.delete(`save:${field}`);
  }
}

async function saveAllDirty() {
  const fields = Object.keys(app.dirty);
  for (const field of fields) {
    await saveField(field);
  }
  if (fields.length === 0) toast("当前没有未保存的修改");
}

async function generateField(field) {
  if (app.busy.has(`generate:${field}`)) return;
  const draftActor = app.dirty[field]?.actorId || app.actorId;
  app.busy.add(`generate:${field}`);
  try {
    const body = await postJSON(`/api/tickets/${encodeURIComponent(currentTicketId())}/generate`, {
      actor: app.actorId,
      fields: [field]
    });
    app.state = body.state;
    delete app.dirty[field];
    clearLocalDraft(field, draftActor);
    render();
    toast(`${fieldLabel(field)}已由本地 Mock 模型重新生成`);
  } catch (error) {
    toast(error.message, "error");
  } finally {
    app.busy.delete(`generate:${field}`);
  }
}

async function resolveConflict(conflictId) {
  if (app.busy.has(`resolve:${conflictId}`)) return;
  const conflict = app.state.work.conflicts.find(item => item.id === conflictId);
  if (!conflict) return;
  const choice = app.conflictSelection[conflictId] || "current";
  const versionId = choice === "incoming" ? conflict.incoming.id : conflict.current.id;
  app.busy.add(`resolve:${conflictId}`);
  try {
    const body = await postJSON(
      `/api/tickets/${encodeURIComponent(currentTicketId())}/conflicts/${encodeURIComponent(conflictId)}/resolve`,
      { actor: app.actorId, versionId, mutationId: newMutationId() }
    );
    app.state = body.state;
    delete app.conflictSelection[conflictId];
    render();
    toast("冲突已裁决；两个版本仍保留在字段历史中");
  } catch (error) {
    toast(error.message, "error");
  } finally {
    app.busy.delete(`resolve:${conflictId}`);
  }
}

async function activateVersion(versionId) {
  if (app.busy.has(`activate:${versionId}`)) return;
  app.busy.add(`activate:${versionId}`);
  try {
    const body = await postJSON(
      `/api/tickets/${encodeURIComponent(currentTicketId())}/versions/${encodeURIComponent(versionId)}/activate`,
      { actor: app.actorId, mutationId: newMutationId() }
    );
    app.state = body.state;
    render();
    toast("已回切旧版，并生成一个新的恢复版本");
  } catch (error) {
    toast(error.message, "error");
  } finally {
    app.busy.delete(`activate:${versionId}`);
  }
}

async function acceptSnapshot() {
  if (app.busy.has("accept") || app.state.work.openConflicts > 0) return;
  if (!app.acceptMutationId) app.acceptMutationId = newMutationId();
  app.busy.add("accept");
  const button = document.querySelector('[data-action="accept-snapshot"]');
  if (button) {
    button.disabled = true;
    button.querySelector("span").textContent = "正在冻结快照…";
  }
  try {
    const body = await postJSON(`/api/tickets/${encodeURIComponent(currentTicketId())}/snapshots`, {
      actor: app.actorId,
      mutationId: app.acceptMutationId
    });
    app.state = body.state;
    app.acceptMutationId = null;
    render();
    toast(`快照 ${shortId(body.snapshot.id)} 已进入发送队列`);
  } catch (error) {
    toast(error.network ? "接受请求响应中断；重试会复用操作 ID，不会重复生成快照" : error.message, "error");
    if (button) {
      button.disabled = false;
      button.querySelector("span").textContent = "重试接受";
    }
  } finally {
    app.busy.delete("accept");
  }
}

async function sendSnapshot(snapshotId, simulated) {
  if (!snapshotId || app.sendBusy) return;
  app.sendBusy = snapshotId;
  render();
  const suffix = simulated ? "?simulate=lost-response" : "";
  try {
    const body = await postJSON(
      `/api/tickets/${encodeURIComponent(currentTicketId())}/snapshots/${encodeURIComponent(snapshotId)}/send${suffix}`,
      { idempotencyKey: snapshotId }
    );
    app.state = body.state;
    app.lostSnapshots.delete(snapshotId);
    toast(body.result.alreadySent
      ? "已核对：此前发送成功，工单未重复写入"
      : `回复已写入工单 · ${body.result.ticketReplyId}`);
  } catch (error) {
    app.lostSnapshots.add(snapshotId);
    if (error.code === "simulated_response_lost") {
      toast("已模拟响应丢失。发送可能已提交，请点击重试验证幂等", "warn");
    } else if (error.network) {
      toast("网络中断，发送可能已提交；重试会核对同一快照", "error");
    } else {
      toast(error.message, "error");
    }
  } finally {
    app.sendBusy = null;
    render();
  }
}

function discardDraft(field) {
  const draftActor = app.dirty[field]?.actorId || app.actorId;
  delete app.dirty[field];
  clearLocalDraft(field, draftActor);
  render();
  toast(`${fieldLabel(field)}的本地未确认修改已放弃`);
}

function openSecondAgent() {
  const second = app.state.agents.find(agent => agent.id !== app.actorId) || app.state.agents[0];
  const params = new URLSearchParams({ ticket: currentTicketId(), actor: second.id });
  window.open(`${location.pathname}?${params.toString()}`, "_blank", "noopener");
}

function fieldLabel(field) {
  return FIELD_DEFS.find(def => def.key === field)?.label || field;
}

function autoResize(textarea) {
  textarea.style.height = "auto";
  textarea.style.height = `${Math.min(Math.max(textarea.scrollHeight, 76), 290)}px`;
}

function localDraftKey(field, actorId = app.actorId) {
  return `relay:draft:${currentTicketId()}:${actorId}:${field}`;
}

function saveLocalDraft(field) {
  try {
    localStorage.setItem(localDraftKey(field), JSON.stringify(app.dirty[field]));
  } catch {}
}

function clearLocalDraft(field, actorId = app.actorId) {
  try {
    localStorage.removeItem(localDraftKey(field, actorId));
  } catch {}
}

function restoreLocalDrafts() {
  if (!app.state) return;
  for (const def of FIELD_DEFS) {
    try {
      const raw = localStorage.getItem(localDraftKey(def.key));
      if (!raw) continue;
      const draft = JSON.parse(raw);
      const current = app.state.work.fields[def.key];
      if (!draft?.value || !current || draft.value === current.value) {
        localStorage.removeItem(localDraftKey(def.key));
        continue;
      }
      app.dirty[def.key] = {
        value: draft.value,
        baseVersionId: draft.baseVersionId || current.versionId,
        mutationId: draft.mutationId || newMutationId(),
        actorId: draft.actorId || app.actorId,
        savedAt: draft.savedAt
      };
    } catch {
      localStorage.removeItem(localDraftKey(def.key));
    }
  }
}

function toast(message, kind = "success") {
  const node = document.createElement("div");
  node.className = `toast${kind === "success" ? "" : ` ${kind}`}`;
  node.innerHTML = `<span class="toast-mark">${kind === "success" ? "✓" : "!"}</span><span>${escapeHTML(message)}</span>`;
  dom.toastRegion.appendChild(node);
  setTimeout(() => node.remove(), kind === "error" ? 6500 : 4600);
}

function renderFatal(error) {
  dom.workspace.innerHTML = `
    <div class="loading-state" style="grid-column:1/-1">
      <div class="collab-notice" style="max-width:520px;margin:0 0 12px">
        <span class="notice-icon">${ICONS.alert}</span>
        <div><strong>无法载入工单</strong><span>${escapeHTML(error.message || "服务暂时不可用")}</span></div>
      </div>
      <button class="primary-button" type="button" data-action="reload">重新载入</button>
    </div>`;
}
