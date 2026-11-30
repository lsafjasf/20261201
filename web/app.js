"use strict";

const state = {
  bootstrap: null,
  activeDocumentId: null,
  activeTableId: null,
  selected: null,
  lookup: null,
  view: null,
  busy: false,
};

const dom = {};

document.addEventListener("DOMContentLoaded", init);

async function init() {
  [
    "documentList", "queueList", "queueCount", "breadcrumb", "tableTitle",
    "tableMeta", "parserBadge", "statPending", "statConfirmed", "statMerges",
    "statCells", "tableScroll", "parseRunLabel", "reparseButton", "selectedCoord",
    "inspectorEmpty", "inspectorContent", "selectedStatus", "selectedConfidence",
    "sourceCount", "sourceChips", "pageTabs", "pageCanvas", "pageCaption",
    "mergeBlock", "mergeLabel", "mergeGrid", "mergeDescription", "headerLocations",
    "issueBlock", "issueText", "alternatives", "correctionForm", "correctionValue",
    "correctionNote", "confirmButton", "toast",
  ].forEach((id) => {
    dom[id] = document.getElementById(id);
  });

  dom.correctionForm.addEventListener("submit", saveCorrection);
  dom.reparseButton.addEventListener("click", reparseTable);
  dom.tableScroll.addEventListener("click", handleCellClick);
  dom.queueList.addEventListener("click", handleQueueClick);
  dom.documentList.addEventListener("click", handleDocumentClick);
  dom.sourceChips.addEventListener("click", handleSourceChipClick);
  dom.pageTabs.addEventListener("click", handlePageTabClick);
  dom.headerLocations.addEventListener("click", handleHeaderLocatorClick);
  dom.alternatives.addEventListener("click", handleAlternativeClick);

  try {
    await loadBootstrap();
  } catch (error) {
    showToast(error.message || "载入失败", true);
    dom.tableTitle.textContent = "载入失败";
    dom.tableMeta.textContent = "请确认 Go 服务和 JSON 数据文件可用。";
  }
}

async function api(path, options = {}) {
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

async function loadBootstrap() {
  const data = await api("/api/bootstrap");
  state.bootstrap = data;
  const firstTable = data.tables[0] || null;
  state.activeDocumentId = firstTable ? firstTable.documentId : (data.documents[0]?.id || null);
  state.activeTableId = firstTable ? firstTable.id : null;
  render();
}

function render() {
  renderDocuments();
  renderStats();
  renderQueue();
  renderSheetHeader();
  renderTable();
}

function activeTable() {
  return state.bootstrap?.tables.find((table) => table.id === state.activeTableId) || null;
}

function activeDocument() {
  const table = activeTable();
  const documentId = table?.documentId || state.activeDocumentId;
  return state.bootstrap?.documents.find((doc) => doc.id === documentId) || null;
}

function renderDocuments() {
  dom.documentList.replaceChildren();
  const documents = state.bootstrap.documents;
  for (const doc of documents) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "document-card";
    button.dataset.documentId = doc.id;
    if (doc.id === state.activeDocumentId) button.classList.add("is-active");

    const title = document.createElement("strong");
    title.textContent = doc.title;
    const meta = document.createElement("span");
    const table = state.bootstrap.tables.find((item) => item.documentId === doc.id);
    meta.textContent = `${doc.docNo} · ${doc.pages.length} 页${table ? " · 1 张表" : ""}`;
    button.append(title, meta);
    dom.documentList.append(button);
  }
}

function renderStats() {
  const stats = state.bootstrap.stats;
  dom.statPending.textContent = stats.pending;
  dom.statConfirmed.textContent = stats.confirmed;
  dom.statMerges.textContent = stats.merges;
  dom.statCells.textContent = stats.cells;
}

function renderQueue() {
  dom.queueList.replaceChildren();
  const table = activeTable();
  const pending = table ? table.cells.filter((cell) => cell.status === "pending") : [];
  dom.queueCount.textContent = pending.length;

  if (!pending.length) {
    const empty = document.createElement("div");
    empty.className = "queue-empty";
    empty.textContent = table ? "当前表格没有待确认单元格。" : "暂无可审核表格。";
    dom.queueList.append(empty);
    return;
  }

  for (const cell of pending) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "queue-card";
    button.dataset.row = String(cell.row);
    button.dataset.col = String(cell.col);
    if (state.selected?.row === cell.row && state.selected?.col === cell.col) {
      button.classList.add("is-active");
    }

    const top = document.createElement("span");
    top.className = "queue-card-top";
    const coord = document.createElement("span");
    coord.className = "queue-card-coord";
    coord.textContent = `R${cell.row + 1} C${cell.col + 1}`;
    const confidence = document.createElement("span");
    confidence.className = "confidence";
    confidence.textContent = `${Math.round(cell.confidence * 100)}%`;
    top.append(coord, confidence);

    const value = document.createElement("span");
    value.className = "queue-card-value";
    value.textContent = cell.value || "（空单元格）";
    const reason = document.createElement("span");
    reason.className = "queue-card-reason";
    reason.textContent = cell.issue || "解析置信度较低";
    button.append(top, value, reason);
    dom.queueList.append(button);
  }
}

function renderSheetHeader() {
  const table = activeTable();
  const doc = activeDocument();
  if (!table || !doc) {
    dom.breadcrumb.textContent = "资料 / 无表格";
    dom.tableTitle.textContent = "未找到提取结果";
    dom.tableMeta.textContent = "请检查本地 mock JSON。";
    return;
  }
  dom.breadcrumb.textContent = `${doc.title} / ${doc.docNo}`;
  dom.tableTitle.textContent = table.name;
  const parsed = new Date(table.parsedAt);
  dom.tableMeta.textContent = `${table.rowCount} 行 × ${table.colCount} 列 · ${table.headerRows} 行表头 · 解析于 ${parsed.toLocaleString("zh-CN")}`;
  dom.parserBadge.textContent = table.parserVersion;
  dom.parseRunLabel.textContent = `解析批次 #${table.parseRun}`;
}

function renderTable() {
  dom.tableScroll.replaceChildren();
  const table = activeTable();
  if (!table) {
    const empty = document.createElement("div");
    empty.className = "queue-empty";
    empty.textContent = "没有可显示的提取表格。";
    dom.tableScroll.append(empty);
    return;
  }

  const cellMap = new Map();
  for (const cell of table.cells) {
    cellMap.set(`${cell.row}:${cell.col}`, cell);
  }
  const occupied = Array.from(
    { length: table.rowCount },
    () => Array(table.colCount).fill(false),
  );
  const grid = document.createElement("table");
  grid.className = "grid-table";
  const thead = document.createElement("thead");
  const tbody = document.createElement("tbody");

  for (let row = 0; row < table.rowCount; row += 1) {
    const tr = document.createElement("tr");
    for (let col = 0; col < table.colCount; col += 1) {
      if (occupied[row][col]) continue;
      const cell = cellMap.get(`${row}:${col}`);
      if (!cell) continue;
      const element = document.createElement(row < table.headerRows ? "th" : "td");
      element.dataset.row = String(cell.row);
      element.dataset.col = String(cell.col);
      element.className = `status-${cell.status}`;
      if (state.selected?.row === cell.row && state.selected?.col === cell.col) {
        element.classList.add("is-selected");
      }
      if (cell.rowSpan > 1) element.rowSpan = Math.min(cell.rowSpan, table.rowCount - row);
      if (cell.colSpan > 1) element.colSpan = Math.min(cell.colSpan, table.colCount - col);
      markOccupied(occupied, cell, table);

      const button = document.createElement("button");
      button.type = "button";
      button.className = "cell-button";
      button.dataset.row = String(cell.row);
      button.dataset.col = String(cell.col);
      button.setAttribute(
        "aria-label",
        `第 ${cell.row + 1} 行第 ${cell.col + 1} 列，${statusLabel(cell.status)}，${cell.value || "空单元格"}`,
      );

      const dot = document.createElement("span");
      dot.className = "cell-status-dot";
      const text = document.createElement("span");
      text.className = "cell-text";
      if (!cell.value) text.classList.add("is-empty");
      text.textContent = cell.value || "（空）";
      button.append(dot, text);

      if (cell.rowSpan > 1 || cell.colSpan > 1) {
        const ribbon = document.createElement("span");
        ribbon.className = "merge-ribbon";
        ribbon.textContent = `${cell.rowSpan}×${cell.colSpan}`;
        button.append(ribbon);
      }
      if (cell.confidence < 0.9) {
        const confidence = document.createElement("span");
        confidence.className = "cell-confidence";
        confidence.textContent = `${Math.round(cell.confidence * 100)}%`;
        button.append(confidence);
      }
      element.append(button);
      tr.append(element);
    }
    if (row < table.headerRows) {
      thead.append(tr);
    } else {
      tbody.append(tr);
    }
  }
  if (thead.children.length) grid.append(thead);
  if (tbody.children.length) grid.append(tbody);
  dom.tableScroll.append(grid);
}

function markOccupied(occupied, cell, table) {
  for (let row = cell.row; row < cell.row + cell.rowSpan && row < table.rowCount; row += 1) {
    for (let col = cell.col; col < cell.col + cell.colSpan && col < table.colCount; col += 1) {
      occupied[row][col] = true;
    }
  }
}

function statusLabel(status) {
  if (status === "pending") return "待确认";
  if (status === "confirmed") return "人工确认";
  return "已提取";
}

async function selectCell(row, col, options = {}) {
  const table = activeTable();
  if (!table) return;
  try {
    const lookup = await api(`/api/tables/${encodeURIComponent(table.id)}/source?row=${row}&col=${col}`);
    state.selected = { row: lookup.cell.row, col: lookup.cell.col };
    state.lookup = lookup;
    const firstLocation = lookup.locations[0];
    if (firstLocation) {
      state.view = {
        page: firstLocation.page,
        segmentIds: [firstLocation.segmentId],
        label: firstLocation.label,
      };
    } else {
      state.view = null;
    }
    dom.correctionNote.value = "";
    renderTable();
    renderQueue();
    renderInspector();
    if (options.scroll) scrollSelectedIntoView();
  } catch (error) {
    showToast(error.message, true);
  }
}

function scrollSelectedIntoView() {
  requestAnimationFrame(() => {
    const selected = dom.tableScroll.querySelector("td.is-selected, th.is-selected");
    selected?.scrollIntoView({ behavior: "smooth", block: "center", inline: "center" });
  });
}

function renderInspector() {
  const lookup = state.lookup;
  if (!lookup) {
    dom.inspectorEmpty.hidden = false;
    dom.inspectorContent.hidden = true;
    dom.selectedCoord.textContent = "未选择";
    return;
  }
  const cell = lookup.cell;
  dom.inspectorEmpty.hidden = true;
  dom.inspectorContent.hidden = false;
  dom.selectedCoord.textContent = `R${cell.row + 1} · C${cell.col + 1}`;
  dom.selectedStatus.className = `status-badge ${cell.status}`;
  dom.selectedStatus.textContent = statusLabel(cell.status);
  dom.selectedConfidence.textContent = cell.status === "confirmed"
    ? `修正 ${cell.correctionId || ""}`
    : `解析置信度 ${Math.round(cell.confidence * 100)}%`;

  dom.correctionValue.value = cell.value;
  dom.confirmButton.textContent = cell.value ? "确认并固化" : "确认空白";
  renderIssue(cell);
  renderMerge(lookup);
  renderPageNavigation();
  renderPagePreview();
}

function renderIssue(cell) {
  const show = cell.status !== "confirmed" && Boolean(cell.issue);
  dom.issueBlock.hidden = !show;
  dom.alternatives.replaceChildren();
  if (!show) return;
  dom.issueText.textContent = cell.issue;
  for (const alternative of cell.alternatives || []) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "alternative";
    button.textContent = alternative;
    button.dataset.value = alternative;
    dom.alternatives.append(button);
  }
}

function renderMerge(lookup) {
  const merge = lookup.merge;
  dom.mergeBlock.hidden = false;
  dom.headerLocations.replaceChildren();
  if (merge) {
    dom.mergeLabel.textContent = merge.label;
    const columns = Math.min(4, Math.max(2, merge.colSpan + 1));
    const rows = Math.min(3, Math.max(2, merge.rowSpan + 1));
    dom.mergeGrid.style.gridTemplateColumns = `repeat(${columns}, 1fr)`;
    dom.mergeGrid.replaceChildren();
    for (let row = 0; row < rows; row += 1) {
      for (let col = 0; col < columns; col += 1) {
        const item = document.createElement("span");
        if (row < merge.rowSpan && col < merge.colSpan) item.classList.add("is-merged");
        dom.mergeGrid.append(item);
      }
    }
    dom.mergeDescription.textContent =
      `锚点 R${merge.row + 1} C${merge.col + 1}，覆盖 ${merge.rowSpan} 行 × ${merge.colSpan} 列；选择任意合并区域仍回落到锚点坐标。`;
  } else {
    dom.mergeLabel.textContent = "普通单元格";
    dom.mergeGrid.style.gridTemplateColumns = "repeat(2, 1fr)";
    dom.mergeGrid.replaceChildren();
    for (let index = 0; index < 4; index += 1) {
      const item = document.createElement("span");
      if (index === 0) item.classList.add("is-merged");
      dom.mergeGrid.append(item);
    }
    dom.mergeDescription.textContent = "当前坐标没有跨行或跨列结构。";
  }

  const headerOccurrences = lookup.headerOccurrences || [];
  if (headerOccurrences.length > 1) {
    const label = document.createElement("div");
    label.className = "block-heading";
    label.style.width = "100%";
    label.style.margin = "2px 0 0";
    const title = document.createElement("h3");
    title.style.fontSize = "9px";
    title.textContent = "跨页表头分别定位";
    label.append(title);
    dom.headerLocations.append(label);
  }
  for (const occurrence of headerOccurrences) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "header-locator";
    button.dataset.headerId = occurrence.id;
    button.textContent = `页 ${occurrence.page} · ${occurrence.label}`;
    dom.headerLocations.append(button);
  }
}

function renderPageNavigation() {
  const doc = activeDocument();
  dom.sourceChips.replaceChildren();
  const locations = state.lookup.locations || [];
  dom.sourceCount.textContent = `${locations.length} 处`;
  locations.forEach((location, index) => {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "source-chip";
    button.dataset.index = String(index);
    button.textContent = location.label;
    if (state.view && state.view.segmentIds.includes(location.segmentId)) {
      button.classList.add("is-active");
    }
    dom.sourceChips.append(button);
  });
  if (!locations.length) {
    const empty = document.createElement("span");
    empty.className = "page-caption";
    empty.textContent = "未定位到可用的原始页段";
    dom.sourceChips.append(empty);
  }

  dom.pageTabs.replaceChildren();
  for (const page of doc?.pages || []) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "page-tab";
    button.dataset.page = String(page.number);
    button.textContent = `P${page.number}`;
    if (state.view?.page === page.number) button.classList.add("is-active");
    dom.pageTabs.append(button);
  }
}

function setSourceView(page, segmentIds, label) {
  state.view = { page, segmentIds, label };
  renderPageNavigation();
  renderPagePreview();
}

function renderPagePreview() {
  dom.pageCanvas.replaceChildren();
  const doc = activeDocument();
  if (!doc) {
    dom.pageCaption.textContent = "没有来源页";
    return;
  }
  if (!state.view) {
    state.view = {
      page: doc.pages[0]?.number || 1,
      segmentIds: [],
      label: "原页概览",
    };
  }
  const page = doc.pages.find((item) => item.number === state.view.page) || doc.pages[0];
  if (!page) {
    dom.pageCaption.textContent = "没有来源页";
    return;
  }
  const previewHeight = 278;
  dom.pageCanvas.style.height = `${previewHeight}px`;
  dom.pageCanvas.style.width = `${Math.min(330, previewHeight * page.width / page.height)}px`;
  dom.pageCanvas.style.aspectRatio = `${page.width} / ${page.height}`;
  const activeIds = new Set(state.view.segmentIds || []);

  for (const segment of page.segments) {
    const element = document.createElement("div");
    element.className = "source-segment";
    element.dataset.kind = segment.kind;
    element.style.left = `${segment.box.x / page.width * 100}%`;
    element.style.top = `${segment.box.y / page.height * 100}%`;
    element.style.width = `${segment.box.width / page.width * 100}%`;
    element.style.height = `${segment.box.height / page.height * 100}%`;
    element.textContent = segment.text;
    element.title = `${segment.id}｜${segment.text || "空白页段"}`;
    if (activeIds.size && !activeIds.has(segment.id)) {
      element.classList.add("is-dimmed");
    }
    if (activeIds.has(segment.id)) {
      element.classList.add("is-active");
    }
    dom.pageCanvas.append(element);
  }
  const detail = state.view.label ? ` · ${state.view.label}` : "";
  dom.pageCaption.textContent = `${page.label} · 第 ${page.number} 页${detail}`;
}

function handleCellClick(event) {
  const button = event.target.closest(".cell-button");
  if (!button) return;
  selectCell(Number(button.dataset.row), Number(button.dataset.col));
}

function handleQueueClick(event) {
  const card = event.target.closest(".queue-card");
  if (!card) return;
  selectCell(Number(card.dataset.row), Number(card.dataset.col), { scroll: true });
}

function handleDocumentClick(event) {
  const card = event.target.closest(".document-card");
  if (!card) return;
  const documentId = card.dataset.documentId;
  const table = state.bootstrap.tables.find((item) => item.documentId === documentId) || null;
  state.activeDocumentId = documentId;
  state.activeTableId = table?.id || null;
  state.selected = null;
  state.lookup = null;
  state.view = null;
  render();
  renderInspector();
}

function handleSourceChipClick(event) {
  const chip = event.target.closest(".source-chip");
  if (!chip) return;
  const location = state.lookup.locations[Number(chip.dataset.index)];
  if (!location) return;
  setSourceView(location.page, [location.segmentId], location.label);
}

function handlePageTabClick(event) {
  const tab = event.target.closest(".page-tab");
  if (!tab || !state.lookup) return;
  const page = Number(tab.dataset.page);
  const location = state.lookup.locations.find((item) => item.page === page);
  if (location) {
    setSourceView(page, [location.segmentId], location.label);
    return;
  }
  const occurrence = (state.lookup.headerOccurrences || []).find((item) => item.page === page);
  if (occurrence) {
    setSourceView(page, occurrence.segmentIds, occurrence.label);
    return;
  }
  setSourceView(page, [], "页面浏览");
}

function handleHeaderLocatorClick(event) {
  const button = event.target.closest(".header-locator");
  if (!button || !state.lookup) return;
  const occurrence = state.lookup.headerOccurrences.find((item) => item.id === button.dataset.headerId);
  if (!occurrence) return;
  setSourceView(occurrence.page, occurrence.segmentIds, occurrence.label);
}

function handleAlternativeClick(event) {
  const button = event.target.closest(".alternative");
  if (!button) return;
  dom.correctionValue.value = button.dataset.value;
  dom.correctionValue.focus();
}

async function saveCorrection(event) {
  event.preventDefault();
  if (!state.lookup || state.busy) return;
  const cell = state.lookup.cell;
  const table = activeTable();
  setBusy(true);
  try {
    const result = await api(
      `/api/tables/${encodeURIComponent(table.id)}/cells/${cell.row}/${cell.col}`,
      {
        method: "PUT",
        body: JSON.stringify({
          value: dom.correctionValue.value,
          note: dom.correctionNote.value,
        }),
      },
    );
    replaceTable(result.table);
    state.bootstrap.stats = result.stats;
    renderStats();
    renderQueue();
    await selectCell(cell.row, cell.col);
    showToast(`R${cell.row + 1} C${cell.col + 1} 已固化，重新解析时不会再被覆盖。`);
  } catch (error) {
    showToast(error.message || "修正保存失败", true);
  } finally {
    setBusy(false);
  }
}

async function reparseTable() {
  const table = activeTable();
  if (!table || state.busy) return;
  setBusy(true);
  try {
    const result = await api(`/api/tables/${encodeURIComponent(table.id)}/reparse`, {
      method: "POST",
      body: "{}",
    });
    replaceTable(result.table);
    state.bootstrap.stats = result.stats;
    render();
    if (state.selected) {
      await selectCell(state.selected.row, state.selected.col);
    }
    showToast(`重新解析完成（批次 #${result.table.parseRun}），保留 ${result.preservedFixes} 条人工修正。`);
  } catch (error) {
    showToast(error.message || "重新解析失败", true);
  } finally {
    setBusy(false);
  }
}

function replaceTable(nextTable) {
  const index = state.bootstrap.tables.findIndex((table) => table.id === nextTable.id);
  if (index >= 0) {
    state.bootstrap.tables[index] = nextTable;
  } else {
    state.bootstrap.tables.push(nextTable);
  }
  state.activeTableId = nextTable.id;
  state.activeDocumentId = nextTable.documentId;
}

function setBusy(value) {
  state.busy = value;
  dom.reparseButton.disabled = value;
  dom.confirmButton.disabled = value;
  dom.reparseButton.classList.toggle("is-loading", value);
}

let toastTimer = null;
function showToast(message, isError = false) {
  window.clearTimeout(toastTimer);
  dom.toast.textContent = message;
  dom.toast.classList.toggle("is-error", isError);
  dom.toast.classList.add("is-visible");
  toastTimer = window.setTimeout(() => {
    dom.toast.classList.remove("is-visible");
  }, 3600);
}
