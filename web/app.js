"use strict";

const STORAGE_KEY = "morrow.active_run";
const state = {
  run: null,
  busy: false,
  toastTimer: null,
};

const STATUS_META = {
  planning: { label: "规划中", short: "规划中" },
  running: { label: "执行中", short: "执行中" },
  awaiting_confirmation: { label: "待确认", short: "待确认" },
  action_required: { label: "需要处理", short: "需处理" },
  completed: { label: "已完成", short: "已完成" },
};

const STEP_META = {
  succeeded: { label: "成功", item: "is-succeeded", marker: "✓" },
  failed: { label: "失败 · 可重试", item: "is-failed", marker: "!" },
  running: { label: "执行中", item: "is-running", marker: "·" },
  pending: { label: "待执行", item: "", marker: "·" },
  awaiting_confirmation: { label: "待确认", item: "is-awaiting_confirmation", marker: "?" },
};

const els = {
  landing: document.getElementById("landing"),
  workspace: document.getElementById("workspace"),
  planForm: document.getElementById("planForm"),
  theme: document.getElementById("theme"),
  date: document.getElementById("date"),
  budget: document.getElementById("budget"),
  simulateFailure: document.getElementById("simulateFailure"),
  formError: document.getElementById("formError"),
  generateButton: document.getElementById("generateButton"),
  newPlanButton: document.getElementById("newPlanButton"),
  homeLink: document.getElementById("homeLink"),
  historyButton: document.getElementById("historyButton"),
  historyCount: document.getElementById("historyCount"),
  historyDialog: document.getElementById("historyDialog"),
  historyList: document.getElementById("historyList"),
  closeHistoryButton: document.getElementById("closeHistoryButton"),
  refreshButton: document.getElementById("refreshButton"),
  runDateShort: document.getElementById("runDateShort"),
  runTitle: document.getElementById("runTitle"),
  statusPill: document.getElementById("statusPill"),
  runMeta: document.getElementById("runMeta"),
  updatedAt: document.getElementById("updatedAt"),
  progressStrip: document.getElementById("progressStrip"),
  styleTag: document.getElementById("styleTag"),
  planSummary: document.getElementById("planSummary"),
  metricAttendees: document.getElementById("metricAttendees"),
  metricTime: document.getElementById("metricTime"),
  metricDuration: document.getElementById("metricDuration"),
  metricBudget: document.getElementById("metricBudget"),
  objectiveList: document.getElementById("objectiveList"),
  planNote: document.getElementById("planNote"),
  agendaList: document.getElementById("agendaList"),
  budgetList: document.getElementById("budgetList"),
  roomStatusTag: document.getElementById("roomStatusTag"),
  roomContent: document.getElementById("roomContent"),
  materialsTotal: document.getElementById("materialsTotal"),
  materialsBody: document.getElementById("materialsBody"),
  materialsNotes: document.getElementById("materialsNotes"),
  attemptTotal: document.getElementById("attemptTotal"),
  stepsList: document.getElementById("stepsList"),
  confirmBox: document.getElementById("confirmBox"),
  schedulePanel: document.getElementById("schedulePanel"),
  scheduleCard: document.getElementById("scheduleCard"),
  auditCount: document.getElementById("auditCount"),
  auditList: document.getElementById("auditList"),
  toast: document.getElementById("toast"),
};

document.addEventListener("DOMContentLoaded", init);

function init() {
  setFormDefaults();
  bindEvents();

  const params = new URLSearchParams(window.location.search);
  const runID = params.get("run") || localStorage.getItem(STORAGE_KEY);
  if (runID) {
    loadRun(runID, { initial: true });
  }
  refreshHistoryCount();
}

function bindEvents() {
  els.planForm.addEventListener("submit", handleSubmit);
  els.planForm.addEventListener("input", () => {
    els.formError.textContent = "";
  });
  els.planForm.addEventListener("click", (event) => {
    const suggestion = event.target.closest("[data-theme]");
    if (!suggestion) return;
    els.theme.value = suggestion.dataset.theme;
    els.theme.focus();
  });

  els.newPlanButton.addEventListener("click", showLanding);
  els.homeLink.addEventListener("click", (event) => {
    event.preventDefault();
    showLanding();
  });
  els.historyButton.addEventListener("click", openHistory);
  els.closeHistoryButton.addEventListener("click", () => els.historyDialog.close());
  els.historyDialog.addEventListener("click", closeDialogFromBackdrop);
  els.refreshButton.addEventListener("click", refreshCurrentRun);

  document.addEventListener("click", handleActionClick);
  window.addEventListener("popstate", handlePopState);
}

function setFormDefaults() {
  const today = new Date();
  const future = new Date(today.getFullYear(), today.getMonth(), today.getDate() + 14);
  els.date.min = toISODate(today);
  els.date.value = toISODate(future);
  els.budget.value = "20000";
}

async function handleSubmit(event) {
  event.preventDefault();
  const theme = els.theme.value.trim();
  const date = els.date.value;
  const budget = Number(els.budget.value);
  const valid = validateForm(theme, date, budget);
  if (!valid) return;

  setFormBusy(true);
  try {
    const run = await api("/api/runs", {
      method: "POST",
      body: JSON.stringify({
        theme,
        date,
        budget,
        simulate_failure: els.simulateFailure.checked,
      }),
    });
    state.run = run;
    rememberRun(run.id);
    renderRun(run);
    showWorkspace(true);
    toast(run.status === "action_required" ? "计划已生成，有一个步骤需要处理。" : "计划已生成，确认后即可创建日程。");
    refreshHistoryCount();
  } catch (error) {
    els.formError.textContent = error.message;
  } finally {
    setFormBusy(false);
  }
}

function validateForm(theme, date, budget) {
  const length = Array.from(theme).length;
  if (length < 2 || length > 80) {
    showFormError("活动主题需为 2–80 个字符。", els.theme);
    return false;
  }
  if (!date) {
    showFormError("请选择活动日期。", els.date);
    return false;
  }
  if (!Number.isInteger(budget) || budget < 1000 || budget > 10000000) {
    showFormError("预算需为 ¥1,000 至 ¥10,000,000 之间的整数。", els.budget);
    return false;
  }
  return true;
}

function showFormError(message, focusTarget) {
  els.formError.textContent = message;
  if (focusTarget) focusTarget.focus();
}

function setFormBusy(busy) {
  els.generateButton.disabled = busy;
  els.generateButton.classList.toggle("is-busy", busy);
  els.generateButton.querySelector(".button-label").textContent = busy ? "正在规划并调用工具…" : "生成活动计划";
}

async function api(path, options = {}) {
  const headers = { Accept: "application/json" };
  if (options.body) headers["Content-Type"] = "application/json";
  const response = await fetch(path, { ...options, headers });
  const text = await response.text();
  let payload = null;
  if (text) {
    try {
      payload = JSON.parse(text);
    } catch {
      payload = null;
    }
  }
  if (!response.ok) {
    const error = new Error(payload?.error || `请求失败（HTTP ${response.status}）`);
    error.status = response.status;
    throw error;
  }
  return payload;
}

async function loadRun(id, options = {}) {
  try {
    const run = await api(`/api/runs/${encodeURIComponent(id)}`);
    state.run = run;
    rememberRun(run.id);
    renderRun(run);
    showWorkspace(!options.initial);
  } catch (error) {
    localStorage.removeItem(STORAGE_KEY);
    showLanding();
    toast(error.status === 404 ? "没有找到该计划，请新建一个。" : error.message, true);
  }
}

function showWorkspace(scrollToTop) {
  els.landing.hidden = true;
  els.workspace.hidden = false;
  if (scrollToTop) {
    window.scrollTo({ top: 0, behavior: "smooth" });
  }
}

function showLanding() {
  els.workspace.hidden = true;
  els.landing.hidden = false;
  state.run = null;
  localStorage.removeItem(STORAGE_KEY);
  els.formError.textContent = "";
  const url = new URL(window.location.href);
  url.searchParams.delete("run");
  window.history.replaceState({}, "", `${url.pathname}${url.search}`);
  window.scrollTo({ top: 0, behavior: "smooth" });
}

function rememberRun(id) {
  localStorage.setItem(STORAGE_KEY, id);
  const url = new URL(window.location.href);
  url.searchParams.set("run", id);
  window.history.replaceState({}, "", `${url.pathname}${url.search}`);
}

function handlePopState() {
  const id = new URLSearchParams(window.location.search).get("run");
  if (id) {
    loadRun(id);
  } else {
    els.workspace.hidden = true;
    els.landing.hidden = false;
    state.run = null;
    localStorage.removeItem(STORAGE_KEY);
  }
}

function renderRun(run) {
  const plan = run.plan || {};
  const status = STATUS_META[run.status] || STATUS_META.planning;
  const roomStep = getStep(run, "room_search");
  const materialStep = getStep(run, "materials");
  const scheduleStep = getStep(run, "schedule");

  document.title = `${plan.title || "活动方案"} · Morrow`;
  els.runDateShort.textContent = formatDateShort(run.input.date);
  els.runTitle.textContent = plan.title || run.input.theme;
  els.statusPill.textContent = status.label;
  els.statusPill.className = `status-pill status-${run.status}`;
  els.runMeta.textContent = `${formatDateFull(run.input.date)} · ${money(run.input.budget)} · 预计 ${plan.attendees || "--"} 人`;
  els.updatedAt.textContent = `更新于 ${formatTime(run.updated_at)}`;
  els.attemptTotal.textContent = `${(run.tool_calls || []).length} CALLS`;

  renderProgress(run, roomStep, materialStep, scheduleStep);
  renderOverview(run, plan);
  renderAgenda(plan);
  renderBudget(plan, run.input.budget);
  renderRoom(run, roomStep);
  renderMaterials(run, materialStep);
  renderSteps(run);
  renderConfirmation(run);
  renderSchedule(run);
  renderAudit(run);
}

function renderProgress(run, roomStep, materialStep, scheduleStep) {
  const scheduleReady = run.ready_to_confirm || run.status === "completed";
  const stages = {
    plan: { state: "done", note: "方案已生成" },
    room: stageFromStep(roomStep, "已锁定", "查询失败"),
    materials: stageFromStep(materialStep, "已生成", "生成失败"),
    schedule: {
      state:
        scheduleStep?.status === "succeeded"
          ? "done"
          : scheduleStep?.status === "failed"
            ? "failed"
            : scheduleReady
              ? "active"
              : "pending",
      note:
        scheduleStep?.status === "succeeded"
          ? "已写入日历"
          : scheduleStep?.status === "failed"
            ? "创建失败"
            : scheduleReady
              ? "等待确认"
              : "等待前置步骤",
    },
  };

  els.progressStrip.querySelectorAll("li").forEach((item) => {
    const stage = stages[item.dataset.stage];
    item.classList.remove("is-done", "is-active", "is-failed");
    if (stage.state !== "pending") item.classList.add(`is-${stage.state}`);
    const note = item.querySelector("small");
    if (note) note.textContent = stage.note;
  });
}

function stageFromStep(step, doneNote, failedNote) {
  switch (step?.status) {
    case "succeeded":
      return { state: "done", note: doneNote };
    case "failed":
      return { state: "failed", note: failedNote };
    case "running":
      return { state: "active", note: "执行中" };
    default:
      return { state: "pending", note: "等待执行" };
  }
}

function renderOverview(run, plan) {
  els.styleTag.textContent = plan.style || "--";
  els.planSummary.textContent = plan.summary || "";
  els.metricAttendees.textContent = plan.attendees ? `${plan.attendees} 人` : "--";
  els.metricTime.textContent = `${plan.start_time || "--"}–${addMinutes(plan.start_time, plan.duration_minutes)}`;
  els.metricDuration.textContent = `${plan.duration_minutes || "--"} 分钟`;
  els.metricBudget.textContent = money(run.input.budget);

  const objectives = Array.isArray(plan.objectives) ? plan.objectives : [];
  els.objectiveList.innerHTML = objectives
    .map((objective) => `<li>${escapeHTML(objective)}</li>`)
    .join("");

  const notes = Array.isArray(plan.notes) ? plan.notes : [];
  els.planNote.textContent = notes[0] || `整体基调：${plan.tone || "--"}`;
}

function renderAgenda(plan) {
  const agenda = Array.isArray(plan.agenda) ? plan.agenda : [];
  els.agendaList.innerHTML = agenda
    .map(
      (item) => `
        <li class="agenda-item">
          <span class="agenda-time">${escapeHTML(item.time)}</span>
          <span class="agenda-body">
            <strong>${escapeHTML(item.title)}</strong>
            <small>${escapeHTML(item.detail)}</small>
          </span>
        </li>`,
    )
    .join("");
}

function renderBudget(plan, totalBudget) {
  const lines = Array.isArray(plan.budget_breakdown) ? plan.budget_breakdown : [];
  els.budgetList.innerHTML = lines
    .map(
      (line) => `
        <div class="budget-row">
          <div class="budget-head">
            <span>${escapeHTML(line.category)} · ${escapeHTML(line.percent)}%</span>
            <strong>${money(line.amount)}</strong>
          </div>
          <meter min="0" max="${Number(totalBudget) || 1}" value="${Number(line.amount) || 0}" aria-label="${escapeHTML(line.category)}预算"></meter>
          <small>${escapeHTML(line.note)}</small>
        </div>`,
    )
    .join("");
}

function renderRoom(run, step) {
  const room = run.plan?.room;
  if (room) {
    els.roomStatusTag.textContent = "已选定";
    els.roomStatusTag.className = "soft-tag is-success";
    const output = step?.output || {};
    const alternatives = Array.isArray(output.alternatives) ? output.alternatives : [];
    const equipment = Array.isArray(room.equipment) ? room.equipment : [];
    const alternativesHTML = alternatives.length
      ? `
        <details class="room-alternatives">
          <summary>查看 ${alternatives.length} 个备选会议室</summary>
          ${alternatives
            .map(
              (alt) => `
                <div class="alternative-row">
                  <span>${escapeHTML(alt.name)}</span>
                  <small>${escapeHTML(alt.capacity)} 人 · ${money(alt.price)}</small>
                </div>`,
            )
            .join("")}
        </details>`
      : "";

    els.roomContent.innerHTML = `
      <div class="room-feature">
        <div class="room-visual"><span>SELECTED</span><strong>${escapeHTML(room.capacity)}</strong></div>
        <div class="room-copy">
          <p class="room-index">MATCHED VENUE</p>
          <h3>${escapeHTML(room.name)}</h3>
          <p class="room-location">${escapeHTML(room.location)}</p>
          <div class="equipment-list">${equipment.map((item) => `<span>${escapeHTML(item)}</span>`).join("")}</div>
        </div>
        <div class="room-price"><span>场地报价</span><strong>${money(room.price)}</strong><small>单日 Mock 报价</small></div>
      </div>
      <div class="room-facts">
        <div class="room-fact"><span>容纳人数</span><strong>${escapeHTML(room.capacity)} 人</strong></div>
        <div class="room-fact"><span>推荐布局</span><strong>${escapeHTML(run.plan.room_requirements?.layout || room.layout)}</strong></div>
        <div class="room-fact"><span>设备点数</span><strong>${equipment.length} 项</strong></div>
      </div>
      <p class="room-reason">${escapeHTML(output.reason || "已根据人数与布局要求匹配会议室。")}</p>
      ${alternativesHTML}`;
    return;
  }

  if (step?.status === "failed") {
    els.roomStatusTag.textContent = "待重试";
    els.roomStatusTag.className = "soft-tag is-error";
    els.roomContent.innerHTML = `
      <div class="room-empty">
        <strong>会议室查询未完成</strong>
        <p>${escapeHTML(step.error || "工具调用失败")}。请在右侧执行动作中重试。</p>
      </div>`;
    return;
  }

  els.roomStatusTag.textContent = "查询中";
  els.roomStatusTag.className = "soft-tag is-pending";
  els.roomContent.innerHTML = `
    <div class="room-empty">
      <strong>正在匹配会议室</strong>
      <p>按预计人数、布局与日期检索本地会议室目录。</p>
    </div>`;
}

function renderMaterials(run, step) {
  const output = step?.output || {};
  const items = Array.isArray(output.items) ? output.items : [];
  if (step?.status === "succeeded" && items.length) {
    els.materialsTotal.textContent = money(output.total);
    els.materialsBody.innerHTML = items
      .map(
        (item) => `
          <tr>
            <td><span class="material-name"><strong>${escapeHTML(item.name)}</strong><span>${escapeHTML(item.category)}</span></span></td>
            <td class="material-spec">${escapeHTML(item.spec)}</td>
            <td>${escapeHTML(item.quantity)} ${escapeHTML(item.unit)}</td>
            <td class="material-subtotal">${money(item.subtotal)}</td>
          </tr>`,
      )
      .join("");
    const notes = Array.isArray(output.notes) ? output.notes : [];
    els.materialsNotes.innerHTML = notes.map((note) => `<p>${escapeHTML(note)}</p>`).join("");
    return;
  }

  els.materialsTotal.textContent = step?.status === "failed" ? "生成失败" : "--";
  const message =
    step?.status === "failed"
      ? escapeHTML(step.error || "物料工具调用失败")
      : "正在按主题、人数与物料预算生成清单。";
  els.materialsBody.innerHTML = `<tr><td colspan="4" class="materials-empty">${message}</td></tr>`;
  els.materialsNotes.innerHTML = "";
}

function renderSteps(run) {
  const steps = Array.isArray(run.steps) ? run.steps : [];
  els.stepsList.innerHTML = steps
    .map((step, index) => {
      const meta = STEP_META[step.status] || STEP_META.pending;
      const calls = (run.tool_calls || []).filter((call) => call.step_key === step.key);
      const totalDuration = calls.reduce((sum, call) => sum + (Number(call.duration_ms) || 0), 0);
      const attemptText = step.attempts ? `第 ${step.attempts} 次尝试` : "尚未调用";
      const durationText = calls.length ? ` · ${totalDuration} ms` : "";
      const result =
        step.status === "succeeded" && step.result_summary
          ? `<div class="step-result">${escapeHTML(step.result_summary)}</div>`
          : "";
      const awaiting =
        step.status === "awaiting_confirmation"
          ? `<div class="step-result">动作已准备好，等待你的明确确认。</div>`
          : "";
      const error =
        step.status === "failed"
          ? `<div class="step-error">${escapeHTML(step.error || "工具调用失败")}</div>`
          : "";
      const retry =
        step.status === "failed"
          ? `<button class="retry-button" type="button" data-retry="${escapeHTML(step.key)}" ${state.busy ? "disabled" : ""}>重试此步骤</button>`
          : "<span></span>";

      return `
        <article class="step-item ${meta.item}">
          <span class="step-marker" aria-hidden="true">${meta.marker}</span>
          <div class="step-content">
            <div class="step-top">
              <div class="step-title">
                <strong>${escapeHTML(step.label)}</strong>
                <span class="step-tool">${escapeHTML(step.tool)}</span>
              </div>
              <span class="step-status">${meta.label}</span>
            </div>
            <p class="step-description">${escapeHTML(step.description)}</p>
            ${result}${awaiting}${error}
            <div class="step-footer">
              <span>${attemptText}${durationText}</span>
              ${retry}
            </div>
          </div>
        </article>`;
    })
    .join("");
}

function renderConfirmation(run) {
  const scheduleStep = getStep(run, "schedule");
  if (run.schedule || run.status === "completed") {
    els.confirmBox.innerHTML = "";
    return;
  }

  if (run.ready_to_confirm && scheduleStep) {
    const payload = scheduleStep.input || {};
    const end = addMinutes(payload.start_time, payload.duration_minutes);
    els.confirmBox.innerHTML = `
      <div class="confirm-card">
        <div class="confirm-icon" aria-hidden="true">!</div>
        <p class="confirm-kicker">APPROVAL REQUIRED</p>
        <h3>准备创建日程？</h3>
        <p class="confirm-caption">这是需要你授权的待执行动作。确认后才会调用日历工具。</p>
        <div class="action-payload">
          <div class="payload-row"><span>标题</span><strong>${escapeHTML(payload.title)}</strong></div>
          <div class="payload-row"><span>日期</span><strong>${escapeHTML(formatDateFull(payload.date))}</strong></div>
          <div class="payload-row"><span>时间</span><strong>${escapeHTML(payload.start_time)}–${escapeHTML(end)}</strong></div>
          <div class="payload-row"><span>地点</span><strong>${escapeHTML(payload.location || "待定")}</strong></div>
          <div class="payload-row"><span>日历</span><strong>${escapeHTML(payload.calendar)}</strong></div>
        </div>
        <div class="confirm-guard"><span>i</span>确认前不会写入日历。点击后立即调用本地 Mock 日历工具。</div>
        <button class="confirm-button" type="button" data-confirm="true" ${state.busy ? "disabled" : ""}>
          <span>确认并创建日程</span><span aria-hidden="true">→</span>
        </button>
      </div>`;
    return;
  }

  if (scheduleStep?.status === "failed") {
    els.confirmBox.innerHTML = `
      <div class="confirm-blocked">
        <strong>日程创建失败</strong>
        ${escapeHTML(scheduleStep.error || "日历工具调用失败")}。请在执行动作中重试；本次确认仍保留。
      </div>`;
    return;
  }

  const failedSteps = (run.steps || []).filter((step) => step.status === "failed");
  if (failedSteps.length) {
    els.confirmBox.innerHTML = `
      <div class="confirm-blocked">
        <strong>先完成失败步骤</strong>
        ${failedSteps.map((step) => escapeHTML(step.label)).join("、")} 尚未成功。重试恢复后，这里会显示待确认的日程动作。
      </div>`;
    return;
  }

  els.confirmBox.innerHTML = `
    <div class="confirm-blocked">
      <strong>等待前置步骤</strong>
      会议室与物料准备完成后，才会出现待确认的日程动作。
    </div>`;
}

function renderSchedule(run) {
  if (!run.schedule) {
    els.schedulePanel.hidden = true;
    els.scheduleCard.innerHTML = "";
    return;
  }
  const schedule = run.schedule;
  els.schedulePanel.hidden = false;
  els.scheduleCard.innerHTML = `
    <div class="schedule-title">${escapeHTML(schedule.title)}</div>
    <div class="schedule-row"><span>日期</span><strong>${escapeHTML(formatDateFull(schedule.date))}</strong></div>
    <div class="schedule-row"><span>时间</span><strong>${escapeHTML(schedule.start_time)}–${escapeHTML(schedule.end_time)}</strong></div>
    <div class="schedule-row"><span>地点</span><strong>${escapeHTML(schedule.location)}</strong></div>
    <div class="schedule-row"><span>日历</span><strong>${escapeHTML(schedule.calendar)}</strong></div>
    <div class="schedule-id">${escapeHTML(schedule.id)}</div>`;
}

function renderAudit(run) {
  const audit = Array.isArray(run.audit) ? [...run.audit].reverse() : [];
  els.auditCount.textContent = `${audit.length} EVENTS`;
  if (!audit.length) {
    els.auditList.innerHTML = `<div class="history-empty">暂无执行记录。</div>`;
    return;
  }
  els.auditList.innerHTML = audit
    .map((event) => {
      const kind = auditKind(event.type);
      const hasData = event.data !== undefined && event.data !== null;
      const payload = hasData
        ? `<div class="audit-payload"><pre>${escapeHTML(JSON.stringify(event.data, null, 2))}</pre></div>`
        : "";
      return `
        <details class="audit-item kind-${kind}">
          <summary>
            <span class="audit-dot" aria-hidden="true"></span>
            <span class="audit-main">
              <strong>${escapeHTML(event.title)}</strong>
              <small>${escapeHTML(event.detail)}</small>
            </span>
            <span class="audit-meta">
              <span class="audit-type">${escapeHTML(event.type)}</span>
              <time>${escapeHTML(formatLogTime(event.at))}</time>
            </span>
          </summary>
          ${payload}
        </details>`;
    })
    .join("");
}

function auditKind(type) {
  if (type === "tool.failed") return "failed";
  if (type === "model.completed") return "model";
  if (type === "action.confirmed") return "confirm";
  return "success";
}

function getStep(run, key) {
  return (run.steps || []).find((step) => step.key === key) || null;
}

async function handleActionClick(event) {
  const retryButton = event.target.closest("[data-retry]");
  if (retryButton) {
    await retryStep(retryButton.dataset.retry);
    return;
  }

  const confirmButton = event.target.closest("[data-confirm]");
  if (confirmButton) {
    await confirmSchedule();
    return;
  }

  const historyItem = event.target.closest("[data-run]");
  if (historyItem) {
    els.historyDialog.close();
    await loadRun(historyItem.dataset.run);
  }
}

async function confirmSchedule() {
  if (!state.run || state.busy) return;
  state.busy = true;
  let message = "";
  let failed = false;
  try {
    const run = await api(`/api/runs/${encodeURIComponent(state.run.id)}/confirm`, {
      method: "POST",
      body: JSON.stringify({ confirmed: true }),
    });
    state.run = run;
    if (run.schedule) {
      message = "日程已创建，并写入本地 Mock 日历。";
    } else {
      message = "日程创建失败，可在执行动作中重试。";
      failed = true;
    }
    refreshHistoryCount();
  } catch (error) {
    message = error.message;
    failed = true;
  } finally {
    state.busy = false;
    if (state.run) renderRun(state.run);
  }
  if (message) toast(message, failed);
}

async function retryStep(key) {
  if (!state.run || state.busy) return;
  state.busy = true;
  let message = "";
  let failed = false;
  try {
    const run = await api(
      `/api/runs/${encodeURIComponent(state.run.id)}/steps/${encodeURIComponent(key)}/retry`,
      { method: "POST" },
    );
    state.run = run;
    const step = getStep(run, key);
    if (step?.status === "succeeded") {
      message =
        run.status === "completed"
          ? "重试成功，日程已创建。"
          : `${step.label}已恢复，可以继续后续确认。`;
    } else {
      message = `${step?.label || "步骤"}仍未成功：${step?.error || "请稍后再试"}`;
      failed = true;
    }
    refreshHistoryCount();
  } catch (error) {
    message = error.message;
    failed = true;
  } finally {
    state.busy = false;
    if (state.run) renderRun(state.run);
  }
  if (message) toast(message, failed);
}

async function refreshCurrentRun() {
  if (!state.run || state.busy) return;
  state.busy = true;
  els.refreshButton.disabled = true;
  try {
    const run = await api(`/api/runs/${encodeURIComponent(state.run.id)}`);
    state.run = run;
    renderRun(run);
    toast("已刷新最新进度。");
  } catch (error) {
    toast(error.message, true);
  } finally {
    state.busy = false;
    els.refreshButton.disabled = false;
    if (state.run) renderRun(state.run);
  }
}

async function refreshHistoryCount() {
  try {
    const data = await api("/api/runs");
    const count = Array.isArray(data.runs) ? data.runs.length : 0;
    els.historyCount.textContent = String(count);
  } catch {
    // The primary workflow remains usable if the history index is temporarily unavailable.
  }
}

async function openHistory() {
  if (!els.historyDialog.open) {
    els.historyDialog.showModal();
  }
  els.historyList.innerHTML = `<div class="history-empty">正在读取本地进度…</div>`;
  try {
    const data = await api("/api/runs");
    const runs = Array.isArray(data.runs) ? data.runs : [];
    els.historyCount.textContent = String(runs.length);
    els.historyList.innerHTML = runs.length
      ? runs
          .map(
            (run) => `
              <button class="history-item" type="button" data-run="${escapeHTML(run.id)}">
                <span class="history-title">${escapeHTML(run.title)}</span>
                <span class="history-status">${escapeHTML(historyStatusLabel(run.status))}</span>
                <span class="history-meta">${escapeHTML(formatDateShort(run.date))} · ${money(run.budget)} · 更新 ${escapeHTML(formatTime(run.updated_at))}</span>
              </button>`,
          )
          .join("")
      : `<div class="history-empty">还没有保存的筹备计划。</div>`;
  } catch (error) {
    els.historyList.innerHTML = `<div class="history-empty">${escapeHTML(error.message)}</div>`;
  }
}

function closeDialogFromBackdrop(event) {
  if (event.target === els.historyDialog) {
    els.historyDialog.close();
  }
}

function historyStatusLabel(status) {
  return (STATUS_META[status] || STATUS_META.planning).short;
}

function toast(message, isError = false) {
  window.clearTimeout(state.toastTimer);
  els.toast.textContent = message;
  els.toast.classList.toggle("is-error", isError);
  els.toast.classList.add("is-visible");
  state.toastTimer = window.setTimeout(() => {
    els.toast.classList.remove("is-visible");
  }, 3800);
}

function money(value) {
  const amount = Number(value);
  if (!Number.isFinite(amount)) return "¥--";
  return `¥${Math.round(amount).toLocaleString("zh-CN")}`;
}

function formatDateFull(value) {
  const parts = dateParts(value);
  if (!parts) return value || "--";
  const date = new Date(parts.year, parts.month - 1, parts.day);
  return new Intl.DateTimeFormat("zh-CN", {
    year: "numeric",
    month: "long",
    day: "numeric",
    weekday: "short",
  }).format(date);
}

function formatDateShort(value) {
  const parts = dateParts(value);
  if (!parts) return value || "--";
  return `${parts.year} / ${pad(parts.month)} / ${pad(parts.day)}`;
}

function dateParts(value) {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(String(value || ""));
  if (!match) return null;
  return { year: Number(match[1]), month: Number(match[2]), day: Number(match[3]) };
}

function formatTime(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "--";
  return new Intl.DateTimeFormat("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(date);
}

function formatLogTime(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "--";
  return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;
}

function addMinutes(time, duration) {
  const match = /^(\d{2}):(\d{2})$/.exec(String(time || ""));
  const minutes = Number(duration);
  if (!match || !Number.isFinite(minutes)) return "--";
  const total = Number(match[1]) * 60 + Number(match[2]) + minutes;
  return `${pad(Math.floor((total % 1440) / 60))}:${pad(total % 60)}`;
}

function toISODate(date) {
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

function pad(value) {
  return String(value).padStart(2, "0");
}

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, (character) => {
    switch (character) {
      case "&":
        return "&amp;";
      case "<":
        return "&lt;";
      case ">":
        return "&gt;";
      case '"':
        return "&quot;";
      case "'":
        return "&#039;";
      default:
        return character;
    }
  });
}
