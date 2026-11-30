"use strict";

const API_TASKS = "/api/tasks";
const STATUS_LABELS = {
  queued: "排队中",
  processing: "处理中",
  completed: "已完成",
  failed: "失败",
};
const SEVERITY_LABELS = { high: "高", medium: "中", low: "低" };
const DECISION_LABELS = { accepted: "已接受", ignored: "已忽略" };
const STORAGE_KEY = "reviewloop.selectedTask";

const state = {
  tasks: [],
  selectedId: null,
  selectedTask: null,
  loading: false,
  updatingFindingId: null,
  pollTimer: null,
  toastTimer: null,
  lastPollErrorAt: 0,
};

const dom = {};

document.addEventListener("DOMContentLoaded", () => {
  cacheElements();
  bindEvents();
  initialize().catch((error) => {
    showToast(errorMessage(error), true);
    renderListMessage("无法加载审查任务，请确认服务是否运行。");
  });
});

function cacheElements() {
  [
    "create-form",
    "repository",
    "branch",
    "baseline",
    "create-button",
    "form-error",
    "task-count",
    "task-list",
    "detail-empty",
    "detail-content",
    "detail-title",
    "detail-context",
    "detail-status",
    "detail-branch",
    "detail-baseline",
    "detail-created",
    "status-track",
    "stage-message",
    "findings-section",
    "finding-summary",
    "findings-list",
    "toast",
  ].forEach((id) => {
    dom[id] = document.getElementById(id);
  });
}

function bindEvents() {
  dom["create-form"].addEventListener("submit", handleCreate);
  dom["task-list"].addEventListener("click", (event) => {
    const button = event.target.closest("[data-task-id]");
    if (button) {
      selectTask(button.dataset.taskId);
    }
  });
  dom["findings-list"].addEventListener("click", (event) => {
    const button = event.target.closest("[data-decision]");
    if (button) {
      handleDecision(button);
    }
  });
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden) {
      refreshTasks({ quiet: true }).catch(() => {});
    }
  });
}

async function initialize() {
  const requestedId = new URLSearchParams(window.location.search).get("task");
  const storedId = safeStorageGet(STORAGE_KEY);
  await refreshTasks({ chooseDefault: false });

  if (requestedId) {
    state.selectedId = requestedId;
  } else if (storedId) {
    state.selectedId = storedId;
  }

  if (!state.selectedId && state.tasks.length > 0) {
    state.selectedId = state.tasks[0].id;
  }
  if (state.selectedId && !state.tasks.some((task) => task.id === state.selectedId)) {
    state.selectedId = state.tasks.length > 0 ? state.tasks[0].id : null;
  }

  syncSelectedTask();
  renderAll();
  startPolling();
}

function startPolling() {
  if (state.pollTimer) {
    window.clearInterval(state.pollTimer);
  }
  state.pollTimer = window.setInterval(() => {
    if (!document.hidden) {
      refreshTasks({ quiet: true }).catch(() => {});
    }
  }, 1400);
}

async function refreshTasks({ chooseDefault = false, quiet = false } = {}) {
  if (state.loading) {
    return;
  }
  state.loading = true;
  try {
    const previousListSignature = taskListSignature();
    const previousDetail = state.selectedTask;
    const payload = await requestJSON(API_TASKS);
    state.tasks = Array.isArray(payload.tasks) ? payload.tasks : [];

    if (!state.selectedId && chooseDefault && state.tasks.length > 0) {
      state.selectedId = state.tasks[0].id;
    }

    const inFlightTask = state.updatingFindingId ? state.selectedTask : null;
    const selectedStillExists = state.tasks.some((task) => task.id === state.selectedId);
    if (state.selectedId && !selectedStillExists) {
      state.selectedId = state.tasks.length > 0 ? state.tasks[0].id : null;
    }
    syncSelectedTask();
    if (inFlightTask && state.selectedTask?.id === inFlightTask.id) {
      state.selectedTask = inFlightTask;
    } else if (
      previousDetail &&
      state.selectedTask?.id === previousDetail.id &&
      taskTimestamp(state.selectedTask) < taskTimestamp(previousDetail)
    ) {
      state.selectedTask = previousDetail;
    }
    if (taskListSignature() !== previousListSignature) {
      renderTaskList();
    }
    if (!sameTaskSnapshot(previousDetail, state.selectedTask)) {
      renderDetail();
    }
  } catch (error) {
    if (!quiet) {
      renderListMessage("任务列表加载失败，请稍后刷新。");
      throw error;
    }
    const now = Date.now();
    if (now - state.lastPollErrorAt > 12000) {
      state.lastPollErrorAt = now;
      showToast("进度刷新暂时失败，页面会自动重试。", true);
    }
  } finally {
    state.loading = false;
  }
}

function syncSelectedTask() {
  state.selectedTask = state.tasks.find((task) => task.id === state.selectedId) || null;
  if (!state.selectedTask) {
    state.selectedId = null;
    safeStorageRemove(STORAGE_KEY);
    updateTaskURL(null);
    return;
  }
  safeStorageSet(STORAGE_KEY, state.selectedTask.id);
  updateTaskURL(state.selectedTask.id);
}

function selectTask(taskId) {
  if (!taskId || taskId === state.selectedId) {
    return;
  }
  state.selectedId = taskId;
  syncSelectedTask();
  renderAll();
  const selected = document.querySelector(".task-row.is-active");
  if (selected && window.innerWidth < 820) {
    document.querySelector(".detail-panel").scrollIntoView({ behavior: "smooth", block: "start" });
  }
}

async function handleCreate(event) {
  event.preventDefault();
  clearFormError();

  const input = {
    repository: dom.repository.value.trim(),
    branch: dom.branch.value.trim(),
    baseline: dom.baseline.value.trim(),
  };
  const fields = [
    ["repository", input.repository, "请填写仓库。"],
    ["branch", input.branch, "请填写分支。"],
    ["baseline", input.baseline, "请填写基线。"],
  ];
  for (const [field, value, message] of fields) {
    dom[field].setAttribute("aria-invalid", String(!value));
    if (!value) {
      showFormError(message);
      dom[field].focus();
      return;
    }
  }

  setCreateBusy(true);
  try {
    const payload = await requestJSON(API_TASKS, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input),
    });
    const task = payload.task;
    state.tasks = [task, ...state.tasks.filter((item) => item.id !== task.id)];
    state.selectedId = task.id;
    syncSelectedTask();
    renderAll();
    dom["create-form"].reset();
    showToast("审查任务已创建，等待 worker 处理。");
    window.setTimeout(() => {
      refreshTasks({ quiet: true }).catch(() => {});
    }, 350);
  } catch (error) {
    showFormError(errorMessage(error));
  } finally {
    setCreateBusy(false);
  }
}

function setCreateBusy(busy) {
  const button = dom["create-button"];
  button.disabled = busy;
  button.setAttribute("aria-busy", String(busy));
  button.querySelector("span").textContent = busy ? "正在创建任务…" : "开始异步审查";
  button.querySelector(".button-arrow").textContent = busy ? "·" : "↗";
}

async function handleDecision(button) {
  const task = state.selectedTask;
  const findingId = button.dataset.findingId;
  const decision = button.dataset.decision;
  if (!task || !findingId || state.updatingFindingId) {
    return;
  }

  const finding = task.findings.find((item) => item.id === findingId);
  if (!finding || finding.decision === decision) {
    return;
  }

  state.updatingFindingId = findingId;
  renderDetail();
  try {
    const payload = await requestJSON(
      `${API_TASKS}/${encodeURIComponent(task.id)}/findings/${encodeURIComponent(findingId)}`,
      {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ decision }),
      },
    );
    state.selectedTask = payload.task;
    state.tasks = state.tasks.map((item) => (item.id === payload.task.id ? payload.task : item));
    if (state.selectedId === payload.task.id) {
      state.selectedTask = payload.task;
    }
    renderTaskList();
    renderDetail();
    const label = decision === "accepted" ? "接受" : "忽略";
    showToast(`已${label}「${finding.title}」`);
  } catch (error) {
    showToast(errorMessage(error), true);
  } finally {
    state.updatingFindingId = null;
    renderDetail();
  }
}

function renderAll() {
  renderTaskList();
  renderDetail();
}

function renderListMessage(message) {
  dom["task-count"].textContent = "0";
  dom["task-list"].replaceChildren(
    element("div", "list-empty", message),
  );
}

function renderTaskList() {
  dom["task-count"].textContent = String(state.tasks.length);
  if (state.tasks.length === 0) {
    dom["task-list"].replaceChildren(
      element("div", "list-empty", "还没有审查任务。提交仓库、分支和基线后，任务会出现在这里。"),
    );
    return;
  }

  const fragment = document.createDocumentFragment();
  for (const task of state.tasks) {
    const row = element("button", "task-row");
    row.type = "button";
    row.dataset.taskId = task.id;
    row.classList.toggle("is-active", task.id === state.selectedId);
    row.setAttribute("aria-current", task.id === state.selectedId ? "true" : "false");

    const top = element("div", "task-row-top");
    const repository = element("span", "task-repository", task.repository);
    repository.title = task.repository;
    top.append(repository, statusPill(task.status));

    const meta = element("div", "task-row-meta");
    const branch = element("span", "task-branch", task.branch);
    branch.title = `分支 ${task.branch}`;
    const detail = task.status === "completed"
      ? `${task.findings.length} 个问题`
      : formatTime(task.createdAt);
    meta.append(branch, element("span", "", detail));

    row.append(top, meta);
    fragment.append(row);
  }
  dom["task-list"].replaceChildren(fragment);
}

function renderDetail() {
  const task = state.selectedTask;
  if (!task) {
    dom["detail-empty"].hidden = false;
    dom["detail-content"].hidden = true;
    return;
  }

  dom["detail-empty"].hidden = true;
  dom["detail-content"].hidden = false;
  dom["detail-title"].textContent = task.repository;
  dom["detail-context"].textContent = `任务 ${task.id}`;
  dom["detail-branch"].textContent = task.branch;
  dom["detail-branch"].title = task.branch;
  dom["detail-baseline"].textContent = task.baseline;
  dom["detail-baseline"].title = task.baseline;
  dom["detail-created"].textContent = formatTime(task.createdAt);

  const status = statusPill(task.status);
  status.id = "detail-status";
  dom["detail-status"].replaceWith(status);
  dom["detail-status"] = status;

  renderStatusTrack(task);
  renderStageMessage(task);

  const showFindings = task.status === "completed";
  dom["findings-section"].hidden = !showFindings;
  if (showFindings) {
    renderFindings(task);
  }
}

function renderStatusTrack(task) {
  const stages = [
    ["queued", "排队中"],
    ["processing", "处理中"],
    ["completed", "已完成"],
  ];
  const fragment = document.createDocumentFragment();
  const failed = task.status === "failed";
  const currentIndex = stages.findIndex(([status]) => status === task.status);

  stages.forEach(([status, label], index) => {
    const step = element("div", "track-step");
    step.append(element("span", "track-dot"));
    step.append(element("span", "", label));

    if (failed) {
      if (index === 0) {
        step.classList.add("is-done");
      } else if (index === 1) {
        step.classList.add("is-failed");
      }
    } else if (task.status === "completed") {
      step.classList.add("is-done");
    } else if (index < currentIndex) {
      step.classList.add("is-done");
    } else if (index === currentIndex) {
      step.classList.add("is-active");
    }

    if (index === currentIndex && !failed && task.status !== "completed") {
      step.setAttribute("aria-current", "step");
    }
    fragment.append(step);
  });
  dom["status-track"].replaceChildren(fragment);
}

function renderStageMessage(task) {
  const message = dom["stage-message"];
  if (task.status === "queued") {
    message.replaceChildren(stageCopy("…", "等待 worker 领取", "任务已持久化，刷新页面不会丢失。", ""));
    return;
  }
  if (task.status === "processing") {
    message.replaceChildren(stageCopy(
      "",
      "正在审查变更",
      "本地 mock 模型正在比对基线与分支，结果稍后返回。",
      "is-working",
    ));
    return;
  }
  if (task.status === "failed") {
    message.replaceChildren(stageCopy(
      "!",
      "审查未完成",
      task.error || "本地审查器执行失败，请重新创建任务。",
      "is-failed",
    ));
    return;
  }

  const summary = summarize(task);
  const copy = stageCopy(
    "✓",
    "审查完成",
    task.findings.length > 0 ? "问题已按文件和行号归类，请逐条处理。" : "本次审查没有发现需要处理的问题。",
    "is-complete",
  );
  const stats = element("div", "stage-stats");
  [
    ["问题", task.findings.length],
    ["待处理", summary.pending],
    ["已接受", summary.accepted],
    ["已忽略", summary.ignored],
  ].forEach(([label, value]) => {
    const stat = element("div", "stage-stat");
    stat.append(element("strong", "", String(value)), element("span", "", label));
    stats.append(stat);
  });
  message.replaceChildren(copy, stats);
}

function stageCopy(icon, title, description, iconClass) {
  const wrapper = element("div", "stage-copy");
  const iconNode = element("span", "stage-icon", icon);
  if (iconClass) {
    iconNode.classList.add(iconClass);
  }
  const text = element("div");
  text.append(
    element("h3", "", title),
    element("p", "", description),
  );
  wrapper.append(iconNode, text);
  return wrapper;
}

function renderFindings(task) {
  const summary = summarize(task);
  dom["finding-summary"].replaceChildren(
    summaryChip("待处理", summary.pending),
    summaryChip("已接受", summary.accepted),
    summaryChip("已忽略", summary.ignored),
  );

  const sorted = [...task.findings].sort((left, right) => {
    const byFile = left.file.localeCompare(right.file, "en");
    return byFile !== 0 ? byFile : left.line - right.line;
  });
  if (sorted.length === 0) {
    dom["findings-list"].replaceChildren(
      element("div", "findings-placeholder", "审查完成，没有发现需要处理的问题。"),
    );
    return;
  }

  const groups = new Map();
  for (const finding of sorted) {
    if (!groups.has(finding.file)) {
      groups.set(finding.file, []);
    }
    groups.get(finding.file).push(finding);
  }

  const fragment = document.createDocumentFragment();
  for (const [file, findings] of groups) {
    const group = element("section", "file-group");
    const heading = element("div", "file-heading");
    const path = element("code", "", file);
    path.title = file;
    heading.append(path, element("span", "file-count", `${findings.length} 处`));
    group.append(heading);

    for (const finding of findings) {
      group.append(findingCard(finding));
    }
    fragment.append(group);
  }
  dom["findings-list"].replaceChildren(fragment);
}

function findingCard(finding) {
  const decided = finding.decision === "accepted" || finding.decision === "ignored";
  const card = element("article", "finding-card");
  card.classList.toggle("is-decided", decided);

  const top = element("div", "finding-topline");
  const severity = element(
    "span",
    `severity-badge severity-${SEVERITY_LABELS[finding.severity] ? finding.severity : "low"}`,
    `${SEVERITY_LABELS[finding.severity] || finding.severity || "低"}风险`,
  );
  top.append(severity, element("span", "line-ref", `L${finding.line}`));
  if (decided) {
    top.append(element(
      "span",
      `decision-badge decision-${finding.decision}`,
      DECISION_LABELS[finding.decision],
    ));
  }

  const suggestion = element("div", "suggestion");
  suggestion.append(
    element("strong", "", "修复建议"),
    document.createTextNode(finding.suggestion),
  );

  const actions = element("div", "finding-actions");
  const updating = state.updatingFindingId === finding.id;
  actions.append(
    decisionButton(finding, "accepted", "接受", updating),
    decisionButton(finding, "ignored", "忽略", updating),
  );

  card.append(
    top,
    element("h3", "", finding.title),
    element("p", "finding-description", finding.description),
    suggestion,
    actions,
  );
  return card;
}

function decisionButton(finding, decision, label, updating) {
  const selected = finding.decision === decision;
  const button = element(
    "button",
    `decision-button ${decision === "accepted" ? "accept" : "ignore"}`,
    updating && selected ? "保存中…" : label,
  );
  button.type = "button";
  button.dataset.findingId = finding.id;
  button.dataset.decision = decision;
  button.disabled = updating;
  button.classList.toggle("is-selected", selected);
  button.setAttribute("aria-pressed", String(selected));
  return button;
}

function summaryChip(label, count) {
  const chip = element("span", "summary-chip", label);
  chip.append(element("strong", "", String(count)));
  return chip;
}

function statusPill(status) {
  const pill = element("span", `status-pill status-${status}`, STATUS_LABELS[status] || status);
  return pill;
}

function summarize(task) {
  if (task.summary) {
    return task.summary;
  }
  return task.findings.reduce((summary, finding) => {
    if (finding.decision === "accepted") {
      summary.accepted += 1;
    } else if (finding.decision === "ignored") {
      summary.ignored += 1;
    } else {
      summary.pending += 1;
    }
    return summary;
  }, { pending: 0, accepted: 0, ignored: 0 });
}

function taskListSignature() {
  const tasks = state.tasks
    .map((task) => `${task.id}:${task.status}:${task.updatedAt}`)
    .join("|");
  return `${state.selectedId || ""}|${tasks}`;
}

function sameTaskSnapshot(left, right) {
  if (!left || !right) {
    return left === right;
  }
  return left.id === right.id && left.updatedAt === right.updatedAt;
}

function taskTimestamp(task) {
  const timestamp = new Date(task.updatedAt).getTime();
  return Number.isNaN(timestamp) ? 0 : timestamp;
}

function element(tagName, className, text) {
  const node = document.createElement(tagName);
  if (className) {
    node.className = className;
  }
  if (text !== undefined) {
    node.textContent = text;
  }
  return node;
}

function formatTime(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return "未知时间";
  }
  return new Intl.DateTimeFormat("zh-CN", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(date);
}

async function requestJSON(url, options = {}) {
  let response;
  try {
    response = await fetch(url, {
      ...options,
      headers: {
        Accept: "application/json",
        ...(options.headers || {}),
      },
      credentials: "same-origin",
    });
  } catch (error) {
    throw new Error(`无法连接审查服务：${error.message}`);
  }

  const raw = await response.text();
  let payload = null;
  if (raw) {
    try {
      payload = JSON.parse(raw);
    } catch {
      if (response.ok) {
        throw new Error("服务返回了无法解析的响应。");
      }
    }
  }

  if (!response.ok) {
    const message = payload?.error?.message || `请求失败（HTTP ${response.status}）。`;
    throw new Error(message);
  }
  return payload;
}

function errorMessage(error) {
  if (error instanceof Error && error.message) {
    return error.message;
  }
  return "操作失败，请稍后重试。";
}

function showFormError(message) {
  dom["form-error"].textContent = message;
  dom["form-error"].hidden = false;
}

function clearFormError() {
  dom["form-error"].textContent = "";
  dom["form-error"].hidden = true;
  for (const field of ["repository", "branch", "baseline"]) {
    dom[field].removeAttribute("aria-invalid");
  }
}

function showToast(message, isError = false) {
  const toast = dom.toast;
  window.clearTimeout(state.toastTimer);
  toast.textContent = message;
  toast.classList.toggle("is-error", isError);
  toast.hidden = false;
  state.toastTimer = window.setTimeout(() => {
    toast.hidden = true;
  }, 3400);
}

function updateTaskURL(taskId) {
  const url = new URL(window.location.href);
  if (taskId) {
    url.searchParams.set("task", taskId);
  } else {
    url.searchParams.delete("task");
  }
  window.history.replaceState(null, "", `${url.pathname}${url.search}${url.hash}`);
}

function safeStorageGet(key) {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function safeStorageSet(key, value) {
  try {
    window.localStorage.setItem(key, value);
  } catch {
    // The task id is also kept in the URL, so storage failure is non-fatal.
  }
}

function safeStorageRemove(key) {
  try {
    window.localStorage.removeItem(key);
  } catch {
    // Ignore private-mode storage restrictions.
  }
}
