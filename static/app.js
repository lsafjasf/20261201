"use strict";

const state = {
  tables: [],
  table: null,
  planResult: null,
  busy: false,
  toastTimer: null,
};

const dom = {};

document.addEventListener("DOMContentLoaded", init);

function init() {
  [
    "initialLoading", "emptyState", "workspace", "tableList", "tableCount",
    "uploadButton", "emptyUploadButton", "fileInput", "tableName", "tableMeta",
    "undoButton", "exportLink", "promptInput", "planButton", "planArea",
    "currentTableWrap", "rowCount", "tableFootnote", "historyList",
    "applyDialog", "dialogSummary", "dialogPreview", "confirmApplyButton", "toast",
  ].forEach((id) => {
    dom[id] = document.getElementById(id);
  });

  dom.uploadButton.addEventListener("click", () => dom.fileInput.click());
  dom.emptyUploadButton.addEventListener("click", () => dom.fileInput.click());
  dom.fileInput.addEventListener("change", () => {
    const file = dom.fileInput.files && dom.fileInput.files[0];
    if (file) importCSV(file);
  });
  dom.planButton.addEventListener("click", () => generatePlan({}));
  dom.undoButton.addEventListener("click", undoLast);
  dom.confirmApplyButton.addEventListener("click", applyPlan);
  dom.promptInput.addEventListener("keydown", (event) => {
    if ((event.metaKey || event.ctrlKey) && event.key === "Enter") {
      event.preventDefault();
      generatePlan({});
    }
  });
  dom.promptInput.addEventListener("input", () => {
    if (state.planResult && !state.busy) {
      state.planResult = null;
      dom.planArea.replaceChildren();
    }
  });
  document.querySelectorAll(".suggestion-chip").forEach((button) => {
    button.addEventListener("click", () => {
      dom.promptInput.value = button.textContent.trim();
      dom.promptInput.focus();
      generatePlan({});
    });
  });
  dom.applyDialog.addEventListener("close", () => {
    dom.confirmApplyButton.disabled = false;
    dom.confirmApplyButton.textContent = "确认并应用";
  });

  bootstrap();
}

async function bootstrap() {
  try {
    await refreshTableSummaries();
    const saved = readSavedTableID();
    const preferred = state.tables.find((table) => table.id === saved) || state.tables[0];
    if (preferred) {
      await selectTable(preferred.id);
    } else {
      showEmptyState();
    }
  } catch (error) {
    showEmptyState();
    showToast(error.message || "读取工作区失败", "error");
  } finally {
    dom.initialLoading.hidden = true;
  }
}

async function api(path, options = {}) {
  const request = {
    method: options.method || "GET",
    headers: {},
  };
  if (options.body !== undefined) {
    request.headers["Content-Type"] = "application/json";
    request.body = JSON.stringify(options.body);
  }
  const response = await fetch(path, request);
  const contentType = response.headers.get("Content-Type") || "";
  let payload = {};
  if (contentType.includes("application/json")) {
    payload = await response.json().catch(() => ({}));
  } else {
    payload = { text: await response.text() };
  }
  if (!response.ok) {
    throw new Error(payload.error?.message || `请求失败（${response.status}）`);
  }
  return payload;
}

async function refreshTableSummaries() {
  const payload = await api("/api/tables");
  state.tables = Array.isArray(payload.tables) ? payload.tables : [];
  renderTableList();
}

function renderTableList() {
  dom.tableList.replaceChildren();
  dom.tableCount.textContent = String(state.tables.length);
  state.tables.forEach((table) => {
    const active = state.table?.id === table.id;
    const button = element("button", `table-list-button${active ? " active" : ""}`);
    button.type = "button";
    button.setAttribute("aria-current", active ? "page" : "false");
    const icon = element("span", "table-file-icon", "CSV");
    icon.setAttribute("aria-hidden", "true");
    const copy = element("span");
    copy.append(
      element("div", "table-list-name", table.name),
      element("div", "table-list-meta",
        `v${table.version} · ${table.rowCount} 行 · ${table.columnCount} 列`),
    );
    button.append(icon, copy);
    button.addEventListener("click", () => selectTable(table.id));
    dom.tableList.append(button);
  });
}

async function selectTable(id) {
  if (!id || state.busy) return;
  setBusy(true);
  try {
    const payload = await api(`/api/tables/${encodeURIComponent(id)}`);
    state.table = payload.table;
    state.planResult = null;
    saveActiveTableID(id);
    dom.planArea.replaceChildren();
    dom.promptInput.value = "";
    renderTableList();
    renderWorkspace();
  } catch (error) {
    showToast(error.message || "加载表格失败", "error");
  } finally {
    setBusy(false);
    dom.initialLoading.hidden = true;
  }
}

function renderWorkspace() {
  if (!state.table) {
    showEmptyState();
    return;
  }
  dom.initialLoading.hidden = true;
  dom.emptyState.hidden = true;
  dom.workspace.hidden = false;
  const table = state.table;
  dom.tableName.textContent = table.name;
  dom.tableMeta.textContent =
    `版本 v${table.version} · ${table.rowCount} 行 × ${table.columns.length} 列 · 更新于 ${formatDate(table.updatedAt)}`;
  dom.undoButton.disabled = state.busy || !table.canUndo;
  dom.exportLink.href = `/api/tables/${encodeURIComponent(table.id)}/export`;
  dom.rowCount.textContent = `${table.rowCount} 行`;

  renderCurrentTable();
  renderHistory();
  refreshControls();
}

function renderCurrentTable() {
  const table = state.table;
  dom.currentTableWrap.replaceChildren();
  if (!table || !table.columns.length) {
    dom.currentTableWrap.append(element("p", "empty-cell", "暂无数据"));
    dom.tableFootnote.textContent = "";
    return;
  }
  dom.currentTableWrap.append(buildTable(table.columns, table.rows.slice(0, 100)));
  if (table.rows.length > 100) {
    dom.tableFootnote.textContent = `表格较大，此处显示前 100 行，共 ${table.rows.length} 行。`;
  } else {
    dom.tableFootnote.textContent = `共 ${table.rows.length} 行数据。`;
  }
}

function renderHistory() {
  dom.historyList.replaceChildren();
  const history = state.table?.history || [];
  if (!history.length) {
    dom.historyList.append(element("li", "history-time", "暂无版本记录"));
    return;
  }
  history.slice().reverse().forEach((version) => {
    const item = element("li", `history-item${version.current ? " current" : ""}`);
    const badge = element("span", "history-version", String(version.version));
    const copy = element("div");
    copy.append(
      element("div", "history-label", version.label),
      element("div", "history-time",
        `v${version.version} · ${formatDate(version.createdAt)}`),
    );
    item.append(badge, copy);
    dom.historyList.append(item);
  });
}

function buildTable(columns, rows) {
  const table = element("table", "data-table");
  const thead = document.createElement("thead");
  const headRow = document.createElement("tr");
  columns.forEach((column) => headRow.append(element("th", "", column)));
  thead.append(headRow);

  const tbody = document.createElement("tbody");
  if (!rows.length) {
    const row = document.createElement("tr");
    const cell = element("td", "empty-cell", "没有匹配的数据");
    cell.colSpan = Math.max(columns.length, 1);
    row.append(cell);
    tbody.append(row);
  } else {
    rows.forEach((values) => {
      const row = document.createElement("tr");
      columns.forEach((_, index) => {
        const value = values[index] ?? "";
        const className = isNumeric(value) ? "numeric-cell" : "";
        row.append(element("td", className, value));
      });
      tbody.append(row);
    });
  }
  table.append(thead, tbody);
  return table;
}

function isNumeric(value) {
  return /^-?[\d,]+(?:\.\d+)?%?$/.test(value);
}

function showEmptyState() {
  dom.initialLoading.hidden = true;
  dom.workspace.hidden = true;
  dom.emptyState.hidden = false;
}

function refreshControls() {
  dom.planButton.disabled = state.busy || !state.table;
  dom.undoButton.disabled = state.busy || !state.table?.canUndo;
  dom.uploadButton.disabled = state.busy;
  dom.emptyUploadButton.disabled = state.busy;
}

function setBusy(value) {
  state.busy = value;
  refreshControls();
  dom.uploadButton.textContent = value ? "正在处理…" : "＋ 选择 CSV 表格";
}

function element(tag, className = "", text = "") {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== "") node.textContent = text;
  return node;
}

function formatDate(value) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  }).format(date);
}

function saveActiveTableID(id) {
  try {
    localStorage.setItem("tabletalk.activeTable", id);
  } catch (_) {
    // Storage is optional.
  }
}

function readSavedTableID() {
  try {
    return localStorage.getItem("tabletalk.activeTable");
  } catch (_) {
    return null;
  }
}

function showToast(message, type = "success") {
  clearTimeout(state.toastTimer);
  dom.toast.textContent = message;
  dom.toast.className = `toast visible${type === "error" ? " error" : ""}`;
  state.toastTimer = setTimeout(() => {
    dom.toast.className = "toast";
  }, 3600);
}

async function generatePlan(answers = {}) {
  if (!state.table) {
    showToast("请先选择一张表格", "error");
    return;
  }
  const prompt = dom.promptInput.value.trim();
  if (!prompt) {
    showToast("请输入表格操作需求", "error");
    dom.promptInput.focus();
    return;
  }

  setBusy(true);
  renderPlanLoading();
  try {
    const result = await api(`/api/tables/${encodeURIComponent(state.table.id)}/plan`, {
      method: "POST",
      body: { prompt, answers },
    });
    state.planResult = result;
    renderPlanResult(result);
  } catch (error) {
    state.planResult = null;
    renderRequestError(error.message || "生成操作计划失败");
  } finally {
    setBusy(false);
  }
}

function renderPlanLoading() {
  dom.planArea.replaceChildren();
  const card = element("section", "plan-card");
  const body = element("div", "plan-body plan-loading");
  body.append(
    element("div", "plan-kicker", "正在分析需求"),
    element("p", "plan-summary", "本地 Mock 正在匹配字段并计算示例结果…"),
  );
  card.append(body);
  dom.planArea.append(card);
}

function renderPlanResult(result) {
  dom.planArea.replaceChildren();
  if (result.status === "ready" && result.plan) {
    renderReadyPlan(result);
    return;
  }
  if (result.status === "needs_input") {
    renderQuestions(result);
    return;
  }
  renderPlanErrors(result);
}

function renderReadyPlan(result) {
  const plan = result.plan;
  const card = element("section", "plan-card");
  const head = element("div", "plan-head");
  const headCopy = element("div");
  headCopy.append(
    element("div", "plan-kicker", "待确认计划"),
    element("h2", "plan-title", plan.title),
    element("p", "plan-summary", plan.summary),
  );
  head.append(headCopy, element("span", "version-chip", `基于 v${result.baseVersion}`));

  const body = element("div", "plan-body");
  body.append(element("div", "plan-section-label", "执行步骤"));
  const steps = element("ol", "plan-steps");
  (plan.steps || []).forEach((step, index) => {
    const item = element("li", "plan-step");
    item.append(
      element("span", "step-number", String(index + 1).padStart(2, "0")),
      element("span", "", step.label),
    );
    steps.append(item);
  });
  body.append(steps);

  if (result.preview) {
    const preview = element("div", "preview-block");
    const previewHead = element("div", "preview-head");
    previewHead.append(
      element("strong", "", "示例结果"),
      element("span", "",
        `预览 ${result.previewRows} 行 · 实际输出 ${result.totalRows} 行`),
    );
    const previewWrap = element("div", "preview-table-wrap");
    previewWrap.append(buildTable(result.preview.columns, result.preview.rows));
    preview.append(previewHead, previewWrap);
    body.append(preview);
  }

  const actions = element("div", "plan-actions");
  actions.append(
    element("p", "", "确认前不会修改表格；应用后可撤销。"),
  );
  const applyButton = element("button", "primary-button", "确认并应用");
  applyButton.type = "button";
  applyButton.addEventListener("click", () => openApplyDialog(result));
  actions.append(applyButton);
  body.append(actions);
  card.append(head, body);
  dom.planArea.append(card);
}

function renderQuestions(result) {
  const card = element("section", "question-card");
  card.append(
    element("div", "state-kicker", "需要补充字段"),
    element("h2", "state-title", "这份计划还缺少关键信息"),
    element("p", "state-copy", "请选择字段后重新生成计划，系统不会自行猜测。"),
  );
  (result.questions || []).forEach((question) => {
    const row = element("div", "question-row");
    const label = element("label", "", question.label);
    const select = element("select", "select-input");
    select.dataset.key = question.key;
    const placeholder = element("option", "", "请选择字段");
    placeholder.value = "";
    select.append(placeholder);
    (question.options || []).forEach((option) => {
      const optionNode = element("option", "", option);
      optionNode.value = option;
      select.append(optionNode);
    });
    const selectID = `answer-${question.key}`;
    select.id = selectID;
    label.htmlFor = selectID;
    row.append(label, select);
    card.append(row);
  });

  const actions = element("div", "state-actions");
  const submit = element("button", "primary-button", "补充并重新生成计划");
  submit.type = "button";
  submit.addEventListener("click", () => {
    const answers = {};
    const selects = card.querySelectorAll("select[data-key]");
    for (const select of selects) {
      if (!select.value) {
        showToast("请先补齐所有字段", "error");
        select.focus();
        return;
      }
      answers[select.dataset.key] = select.value;
    }
    generatePlan(answers);
  });
  actions.append(submit);
  card.append(actions);
  dom.planArea.append(card);
}

function renderPlanErrors(result) {
  const errors = result.errors || [{ message: "无法生成操作计划" }];
  const card = element("section", "error-card");
  card.append(
    element("div", "state-kicker", "预览已停止"),
    element("h2", "state-title", "无法生成操作计划"),
    element("p", "state-copy", "校验未通过，因此不会展示或应用任何示例结果。"),
  );
  const list = element("ul", "error-list");
  errors.forEach((error) => list.append(element("li", "", error.message)));
  card.append(list);
  const actions = element("div", "state-actions");
  const revise = element("button", "ghost-button", "修改需求");
  revise.type = "button";
  revise.addEventListener("click", () => dom.promptInput.focus());
  actions.append(revise);
  card.append(actions);
  dom.planArea.append(card);
}

function renderRequestError(message) {
  renderPlanErrors({
    errors: [{ code: "request_failed", message }],
  });
}

function openApplyDialog(result) {
  dom.dialogSummary.textContent = result.plan.summary;
  dom.dialogPreview.replaceChildren(
    element("span", "", "预计输出"),
    element("span", "", `${result.totalRows} 行`),
    element("span", "", `${result.plan.outputColumns.length} 列`),
  );
  dom.confirmApplyButton.disabled = false;
  dom.confirmApplyButton.textContent = "确认并应用";
  dom.applyDialog.showModal();
}

async function applyPlan() {
  if (!state.planResult?.planId || state.busy) return;
  setBusy(true);
  dom.confirmApplyButton.disabled = true;
  dom.confirmApplyButton.textContent = "正在应用…";
  try {
    const payload = await api(
      `/api/tables/${encodeURIComponent(state.table.id)}/apply`,
      {
        method: "POST",
        body: { planId: state.planResult.planId },
      },
    );
    state.table = payload.table;
    state.planResult = null;
    dom.planArea.replaceChildren();
    dom.applyDialog.close();
    renderWorkspace();
    try {
      await refreshTableSummaries();
    } catch (_) {
      // The table is already applied; a stale sidebar is non-fatal.
    }
    showToast("操作已应用，可点击“撤销上一步”恢复");
  } catch (error) {
    showToast(error.message || "应用计划失败", "error");
    if (error.message && error.message.includes("版本")) {
      dom.applyDialog.close();
      state.planResult = null;
      dom.planArea.replaceChildren();
      await reloadActiveTable();
    }
  } finally {
    setBusy(false);
    if (dom.applyDialog.open) {
      dom.confirmApplyButton.disabled = false;
      dom.confirmApplyButton.textContent = "确认并应用";
    }
  }
}

async function undoLast() {
  if (!state.table?.canUndo || state.busy) return;
  const confirmed = window.confirm("撤销最近一次操作并回到上一版本？");
  if (!confirmed) return;
  setBusy(true);
  try {
    const payload = await api(
      `/api/tables/${encodeURIComponent(state.table.id)}/undo`,
      { method: "POST", body: {} },
    );
    state.table = payload.table;
    state.planResult = null;
    dom.planArea.replaceChildren();
    renderWorkspace();
    try {
      await refreshTableSummaries();
    } catch (_) {
      // Undo already succeeded.
    }
    showToast("已撤销上一步操作");
  } catch (error) {
    showToast(error.message || "撤销失败", "error");
  } finally {
    setBusy(false);
  }
}

async function reloadActiveTable() {
  if (!state.table?.id) return;
  try {
    const payload = await api(`/api/tables/${encodeURIComponent(state.table.id)}`);
    state.table = payload.table;
    renderWorkspace();
  } catch (_) {
    // The preceding toast already explains the failure.
  }
}

async function importCSV(file) {
  if (state.busy) return;
  dom.fileInput.value = "";
  if (file.size > 5 * 1024 * 1024) {
    showToast("CSV 文件不能超过 5 MB", "error");
    return;
  }
  setBusy(true);
  try {
    const content = await file.text();
    const name = file.name.replace(/\.csv$/i, "").trim() || "未命名表格";
    const payload = await api("/api/tables", {
      method: "POST",
      body: { name, csv: content },
    });
    state.table = payload.table;
    state.planResult = null;
    dom.planArea.replaceChildren();
    dom.promptInput.value = "";
    saveActiveTableID(state.table.id);
    renderWorkspace();
    await refreshTableSummaries();
    renderTableList();
    showToast("CSV 已导入，可以开始生成操作计划");
  } catch (error) {
    showToast(error.message || "导入 CSV 失败", "error");
  } finally {
    setBusy(false);
  }
}
