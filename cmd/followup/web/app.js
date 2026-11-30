"use strict";

const state = {
  customers: [],
  selectedId: null,
  suggestions: [],
  tasks: [],
  communications: [],
  calendar: [],
};

const statusLabels = {
  active: "跟进中",
  paused: "暂停",
  churned: "已流失",
  converted: "已成交",
};

const taskStatusLabels = {
  not_started: "未开始",
  in_progress: "进行中",
  done: "已完成",
  canceled: "已撤销",
};

const suggestionStatusLabels = {
  pending: "待决策",
  accepted: "已采纳",
  dismissed: "已忽略",
};

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(body.error || `请求失败 (${res.status})`);
  }
  return body;
}

function toast(message, isError = false) {
  const el = document.getElementById("toast");
  el.textContent = message;
  el.className = "toast" + (isError ? " error" : "");
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => el.classList.add("hidden"), 3200);
}

function fmtDateTime(value) {
  if (!value) return "未安排";
  const d = new Date(value);
  return `${d.getMonth() + 1}月${d.getDate()}日 ${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
}

function escapeHtml(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

async function loadAll() {
  state.customers = await api("/api/customers");
  state.calendar = await api("/api/calendar");
  if (!state.selectedId && state.customers.length) {
    state.selectedId = state.customers[0].id;
  }
  await loadCustomerData();
  renderAll();
}

async function loadCustomerData() {
  const id = state.selectedId;
  if (!id) return;
  const [suggestions, tasks, comms] = await Promise.all([
    api(`/api/suggestions?customerId=${id}`),
    api(`/api/customers/${id}/tasks`),
    api(`/api/customers/${id}/communications`),
  ]);
  state.suggestions = suggestions;
  state.tasks = tasks;
  state.communications = comms;
}

function renderAll() {
  renderCustomers();
  renderHeader();
  renderSuggestions();
  renderTasks();
  renderCommunications();
  renderCalendar();
}

function renderCustomers() {
  const ul = document.getElementById("customer-list");
  ul.innerHTML = state.customers.map((c) => `
    <li class="${c.id === state.selectedId ? "active" : ""}" data-id="${c.id}">
      <div>${escapeHtml(c.name)} · ${escapeHtml(c.company)}</div>
      <div class="meta">${escapeHtml(c.stage)} · ${statusLabels[c.status] || c.status}</div>
    </li>`).join("");
  ul.querySelectorAll("li").forEach((li) => {
    li.addEventListener("click", () => selectCustomer(li.dataset.id));
  });
}

function renderHeader() {
  const customer = state.customers.find((c) => c.id === state.selectedId);
  if (!customer) return;
  const statuses = ["active", "paused", "churned", "converted"];
  document.getElementById("customer-header").innerHTML = `
    <div class="customer-head">
      <div>
        <h2>${escapeHtml(customer.name)} · ${escapeHtml(customer.company)}</h2>
        <div class="info">
          <span>阶段：${escapeHtml(customer.stage)}</span>
          <span>状态：${statusLabels[customer.status] || customer.status}</span>
          <span>负责人：${escapeHtml(customer.owner)}</span>
        </div>
      </div>
      <div class="status-actions">
        ${statuses.map((s) => `
          <button class="small ${s === customer.status ? "primary" : ""}"
                  data-status="${s}" ${s === customer.status ? "disabled" : ""}>
            转为${statusLabels[s]}
          </button>`).join("")}
      </div>
    </div>`;
  document.querySelectorAll(".status-actions button").forEach((btn) => {
    btn.addEventListener("click", () => changeStatus(btn.dataset.status));
  });
}

function renderBasis(basis) {
  if (!basis || !basis.length) return "";
  const labels = { communication: "沟通依据", calendar: "日历依据", rule: "规则依据" };
  return `<div class="basis">${basis.map((b) => `
    <div>· [${labels[b.type] || b.type}] ${escapeHtml(b.detail)}</div>`).join("")}
  </div>`;
}

function renderSuggestions() {
  const root = document.getElementById("suggestions");
  if (!state.suggestions.length) {
    root.innerHTML = `<div class="empty">暂无候选动作，点击右上角“刷新该客户候选”生成。</div>`;
    return;
  }
  root.innerHTML = state.suggestions.map((sug) => {
    const cls = sug.status === "accepted" ? "accepted"
      : sug.status === "dismissed" ? "dismissed"
      : sug.conflict ? "conflict" : "";
    const tagCls = sug.status === "pending"
      ? (sug.conflict ? "warn" : "ok")
      : "";
    return `
    <div class="card ${cls}">
      <div class="card-title">
        <span>${escapeHtml(sug.title)}</span>
        <span class="tag ${tagCls}">${suggestionStatusLabels[sug.status]}</span>
      </div>
      <div class="card-reason">${escapeHtml(sug.reason)}</div>
      ${sug.conflict && sug.status === "pending" ? `
        <ul class="conflict-list">
          ${sug.conflicts.map((c) => `<li>${escapeHtml(c)}</li>`).join("")}
        </ul>` : ""}
      ${sug.status === "dismissed" && sug.dismissReason ? `
        <div class="card-reason">忽略原因：${escapeHtml(sug.dismissReason)}</div>` : ""}
      ${renderBasis(sug.basis)}
      ${sug.status === "pending" ? `
      <div class="card-actions">
        <button class="small primary" data-action="accept" data-id="${sug.id}">采纳并创建任务</button>
        <button class="small danger" data-action="dismiss" data-id="${sug.id}">不适用，记录原因</button>
      </div>` : ""}
    </div>`;
  }).join("");
  root.querySelectorAll("button[data-action]").forEach((btn) => {
    btn.addEventListener("click", () => {
      if (btn.dataset.action === "accept") openAcceptModal(btn.dataset.id);
      if (btn.dataset.action === "dismiss") openReasonModal(btn.dataset.id);
    });
  });
}

function renderTasks() {
  const root = document.getElementById("tasks");
  if (!state.tasks.length) {
    root.innerHTML = `<div class="empty">该客户还没有任务。</div>`;
    return;
  }
  root.innerHTML = state.tasks.map((task) => `
    <div class="card ${task.status === "canceled" ? "canceled" : ""}">
      <div class="card-title">
        <span>${escapeHtml(task.title)}</span>
        <span class="tag ${task.status === "not_started" ? "ok" : ""}">${taskStatusLabels[task.status]}</span>
      </div>
      <div class="card-reason">计划时间：${fmtDateTime(task.scheduledAt)}${task.reason ? `　｜　${escapeHtml(task.reason)}` : ""}</div>
      ${task.warnings && task.warnings.length ? `
        <ul class="conflict-list">${task.warnings.map((w) => `<li>${escapeHtml(w)}</li>`).join("")}</ul>` : ""}
      ${renderBasis(task.basis)}
      <div class="card-actions">
        ${task.status === "not_started" ? `
          <button class="small" data-action="start" data-id="${task.id}">标记进行中</button>
          <button class="small danger" data-action="revoke" data-id="${task.id}">
            ${task.statusChanged ? "客户状态变化，撤销" : "撤销任务"}
          </button>` : ""}
        ${task.status === "in_progress" ? `
          <button class="small primary" data-action="done" data-id="${task.id}">标记完成</button>` : ""}
      </div>
    </div>`).join("");
  root.querySelectorAll("button[data-action]").forEach((btn) => {
    btn.addEventListener("click", () => handleTaskAction(btn.dataset.action, btn.dataset.id));
  });
}

function renderCommunications() {
  const root = document.getElementById("communications");
  if (!state.communications.length) {
    root.innerHTML = `<div class="empty">没有沟通记录。</div>`;
    return;
  }
  root.innerHTML = state.communications.map((comm) => `
    <div class="timeline-item">
      <div class="when">${fmtDateTime(comm.at)} · ${escapeHtml(comm.channel)}</div>
      <div>${escapeHtml(comm.summary)}</div>
    </div>`).join("");
}

function renderCalendar() {
  const root = document.getElementById("calendar");
  if (!state.calendar.length) {
    root.innerHTML = `<div class="empty">日历为空。</div>`;
    return;
  }
  root.innerHTML = state.calendar
    .slice()
    .sort((a, b) => new Date(a.start) - new Date(b.start))
    .map((evt) => `
    <div class="calendar-row">
      <span>${escapeHtml(evt.title)}</span>
      <span class="when">${fmtDateTime(evt.start)} – ${new Date(evt.end).toTimeString().slice(0, 5)}</span>
    </div>`).join("");
}

function openModal(html) {
  const root = document.getElementById("modal-root");
  root.innerHTML = `<div class="modal-mask"><div class="modal">${html}</div></div>`;
  root.querySelector(".modal-mask").addEventListener("click", (e) => {
    if (e.target === e.currentTarget) closeModal();
  });
  const input = root.querySelector("input, textarea");
  if (input) input.focus();
}

function closeModal() {
  document.getElementById("modal-root").innerHTML = "";
}

function openAcceptModal(suggestionId) {
  const sug = state.suggestions.find((s) => s.id === suggestionId);
  const slotBasis = (sug.basis || []).find((b) => b.type === "calendar");
  const defaultSlot = slotBasis ? slotBasis.at : "";
  openModal(`
    <h3>采纳候选：${escapeHtml(sug.title)}</h3>
    <label for="accept-time">计划时间（留空则自动选择最早日历空档）</label>
    <input id="accept-time" type="datetime-local"
           value="${defaultSlot ? toLocalInput(defaultSlot) : ""}" />
    <label for="accept-note">补充说明（可选，留空使用系统生成依据）</label>
    <textarea id="accept-note" placeholder="例如：客户要求下午联系"></textarea>
    <div class="modal-actions">
      <button id="modal-cancel">取消</button>
      <button id="modal-confirm" class="primary">确认创建任务</button>
    </div>`);
  document.getElementById("modal-cancel").addEventListener("click", closeModal);
  document.getElementById("modal-confirm").addEventListener("click", async () => {
    const value = document.getElementById("accept-time").value;
    const note = document.getElementById("accept-note").value;
    const payload = { note };
    if (value) payload.scheduledAt = new Date(value).toISOString();
    try {
      await api(`/api/suggestions/${suggestionId}/accept`, {
        method: "POST",
        body: JSON.stringify(payload),
      });
      closeModal();
      toast("任务已创建，依据已随任务保存");
      await refreshCustomer();
    } catch (err) {
      toast(err.message, true);
    }
  });
}

function openReasonModal(suggestionId) {
  openModal(`
    <h3>记录不适用原因</h3>
    <label for="dismiss-reason">原因（必填，后续再次推荐同类动作时会提示该历史）</label>
    <textarea id="dismiss-reason" placeholder="例如：客户已明确表示本季度无预算"></textarea>
    <div class="modal-actions">
      <button id="modal-cancel">取消</button>
      <button id="modal-confirm" class="primary">确认忽略</button>
    </div>`);
  document.getElementById("modal-cancel").addEventListener("click", closeModal);
  document.getElementById("modal-confirm").addEventListener("click", async () => {
    const reason = document.getElementById("dismiss-reason").value.trim();
    if (!reason) {
      toast("请填写不适用原因", true);
      return;
    }
    try {
      await api(`/api/suggestions/${suggestionId}/dismiss`, {
        method: "POST",
        body: JSON.stringify({ reason }),
      });
      closeModal();
      toast("已记录忽略原因");
      await refreshCustomer();
    } catch (err) {
      toast(err.message, true);
    }
  });
}

function openRevokeModal(taskId) {
  openModal(`
    <h3>撤销未开始任务</h3>
    <label for="revoke-reason">撤销原因（必填）</label>
    <textarea id="revoke-reason" placeholder="例如：客户已流失，该动作不再适用"></textarea>
    <div class="modal-actions">
      <button id="modal-cancel">取消</button>
      <button id="modal-confirm" class="danger">确认撤销</button>
    </div>`);
  document.getElementById("modal-cancel").addEventListener("click", closeModal);
  document.getElementById("modal-confirm").addEventListener("click", async () => {
    const reason = document.getElementById("revoke-reason").value.trim();
    if (!reason) {
      toast("请填写撤销原因", true);
      return;
    }
    try {
      await api(`/api/tasks/${taskId}/revoke`, {
        method: "POST",
        body: JSON.stringify({ reason }),
      });
      closeModal();
      toast("任务已撤销");
      await refreshCustomer();
    } catch (err) {
      toast(err.message, true);
    }
  });
}

async function handleTaskAction(action, taskId) {
  if (action === "revoke") {
    openRevokeModal(taskId);
    return;
  }
  const status = action === "start" ? "in_progress" : action === "done" ? "done" : null;
  if (!status) return;
  try {
    await api(`/api/tasks/${taskId}/status`, {
      method: "POST",
      body: JSON.stringify({ status }),
    });
    toast("任务状态已更新");
    await refreshCustomer();
  } catch (err) {
    toast(err.message, true);
  }
}

async function changeStatus(nextStatus) {
  try {
    await api(`/api/customers/${state.selectedId}/status`, {
      method: "POST",
      body: JSON.stringify({ status: nextStatus }),
    });
    toast("客户状态已更新，未开始任务的撤销提示已刷新");
    await loadAll();
  } catch (err) {
    toast(err.message, true);
  }
}

async function selectCustomer(id) {
  state.selectedId = id;
  await refreshCustomer();
}

async function refreshCustomer() {
  await loadCustomerData();
  state.customers = await api("/api/customers");
  renderAll();
}

function toLocalInput(iso) {
  const d = new Date(iso);
  const pad = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

document.getElementById("btn-generate").addEventListener("click", async () => {
  try {
    await api("/api/suggestions/generate", { method: "POST", body: "{}" });
    toast("候选动作已重新生成");
    await loadAll();
  } catch (err) {
    toast(err.message, true);
  }
});

document.getElementById("btn-generate-one").addEventListener("click", async () => {
  try {
    await api("/api/suggestions/generate", {
      method: "POST",
      body: JSON.stringify({ customerId: state.selectedId }),
    });
    toast("该客户的候选动作已刷新");
    await refreshCustomer();
  } catch (err) {
    toast(err.message, true);
  }
});

document.getElementById("btn-reset").addEventListener("click", async () => {
  if (!window.confirm("确认恢复到初始 mock 数据？当前修改将丢失。")) return;
  try {
    await api("/api/reset", { method: "POST" });
    toast("数据已重置");
    state.selectedId = null;
    await loadAll();
  } catch (err) {
    toast(err.message, true);
  }
});

loadAll().catch((err) => toast(err.message, true));
