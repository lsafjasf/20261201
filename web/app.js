const state = {
  reports: [],
  current: null,
  dirty: false,
  saving: false,
  selectedSources: new Set(),
  savedSignature: "",
};

const $ = (selector) => document.querySelector(selector);
const elements = {
  reportList: $("#reportList"),
  reportCount: $("#reportCount"),
  emptyState: $("#emptyState"),
  reportView: $("#reportView"),
  breadcrumbTitle: $("#breadcrumbTitle"),
  titleInput: $("#titleInput"),
  paragraphList: $("#paragraphList"),
  sourceList: $("#sourceList"),
  previewDocument: $("#previewDocument"),
  previewBadge: $("#previewBadge"),
  paragraphStat: $("#paragraphStat"),
  sourceStat: $("#sourceStat"),
  missingStat: $("#missingStat"),
  missingBanner: $("#missingBanner"),
  saveState: $("#saveState"),
  saveBtn: $("#saveBtn"),
  deleteBtn: $("#deleteBtn"),
  exportBtn: $("#exportBtn"),
  mergeBtn: $("#mergeBtn"),
  mergeHint: $("#mergeHint"),
  toast: $("#toast"),
  sidebar: $("#sidebar"),
  createDialog: $("#createDialog"),
  importDialog: $("#importDialog"),
  createForm: $("#createForm"),
  importForm: $("#importForm"),
  newReportTitle: $("#newReportTitle"),
  importText: $("#importText"),
  importFile: $("#importFile"),
  importFileName: $("#importFileName"),
  importError: $("#importError"),
};

function escapeHTML(value = "") {
  return String(value)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

function escapeAttr(value = "") {
  return escapeHTML(value).replaceAll("\n", "&#10;");
}

function makeID(prefix) {
  const token = globalThis.crypto?.randomUUID?.() || `${Date.now()}-${Math.random().toString(16).slice(2)}`;
  return `${prefix}-${token}`;
}

function clone(value) {
  return JSON.parse(JSON.stringify(value));
}

function sourceMissing(source) {
  if (!source) return true;
  if (source.missing) return true;
  return !String(source.title || "").trim() && !String(source.url || "").trim();
}

function missingSources(report = state.current) {
  return (report?.sources || []).filter(sourceMissing);
}

function displayDate(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "刚刚";
  return new Intl.DateTimeFormat("zh-CN", {
    month: "numeric",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(date);
}

async function request(path, options = {}) {
  const response = await fetch(path, options);
  if (!response.ok) {
    let message = `请求失败（${response.status}）`;
    try {
      const payload = await response.json();
      if (payload.error) message = payload.error;
    } catch {
      // Keep the status-based message for non-JSON errors.
    }
    throw new Error(message);
  }
  if (response.status === 204) return null;
  return response.json();
}

function showToast(message, isError = false) {
  elements.toast.textContent = message;
  elements.toast.classList.toggle("error", isError);
  elements.toast.classList.add("show");
  clearTimeout(showToast.timer);
  showToast.timer = setTimeout(() => elements.toast.classList.remove("show"), 3200);
}

function snapshot(report) {
  if (!report) return "";
  return JSON.stringify({
    title: report.title,
    paragraphs: report.paragraphs.map(({ id, text }) => ({ id, text })),
    sources: report.sources.map(({ id, number, title, url, author, publisher, publishedAt, accessedAt, note, missing }) => ({
      id, number, title, url, author, publisher, publishedAt, accessedAt, note, missing,
    })),
  });
}

function markDirty() {
  state.dirty = snapshot(state.current) !== state.savedSignature;
  updateSaveState();
}

function setCurrent(report) {
  state.current = report;
  state.savedSignature = snapshot(report);
  state.dirty = false;
  state.selectedSources.clear();
  if (report) localStorage.setItem("sourced-report:active", report.id);
  renderWorkspace();
}

function updateSaveState() {
  if (!state.current) return;
  if (state.saving) {
    elements.saveState.textContent = "正在保存…";
    elements.saveState.className = "save-state saving";
    return;
  }
  if (state.dirty) {
    elements.saveState.textContent = "有未保存修改";
    elements.saveState.className = "save-state dirty";
  } else {
    elements.saveState.textContent = "已保存";
    elements.saveState.className = "save-state";
  }
}

function renderReportList() {
  elements.reportCount.textContent = String(state.reports.length);
  elements.reportList.innerHTML = state.reports.map((report) => {
    const missing = missingSources(report).length;
    const active = state.current?.id === report.id ? " active" : "";
    const warning = missing
      ? `<span class="missing-dot"> · ${missing} 条缺失</span>`
      : "";
    return `
      <button class="report-card${active}" type="button" data-report-id="${escapeAttr(report.id)}">
        <strong>${escapeHTML(report.title || "未命名来源报告")}</strong>
        <span>${displayDate(report.updatedAt)} · ${report.sources.length} 条来源${warning}</span>
      </button>`;
  }).join("");
}

function renderWorkspace() {
  const report = state.current;
  const hasReport = Boolean(report);
  elements.emptyState.hidden = hasReport;
  elements.reportView.hidden = !hasReport;
  elements.saveBtn.hidden = !hasReport;
  elements.deleteBtn.hidden = !hasReport;
  elements.exportBtn.hidden = !hasReport;
  elements.breadcrumbTitle.textContent = report?.title || "选择报告";
  renderReportList();
  if (!report) return;

  elements.titleInput.value = report.title || "";
  elements.exportBtn.href = `/api/reports/${encodeURIComponent(report.id)}/export`;
  renderParagraphs();
  renderSources();
  updateStats();
  renderPreview();
  updateSaveState();
}

function renderParagraphs() {
  const paragraphs = state.current?.paragraphs || [];
  elements.paragraphList.innerHTML = paragraphs.map((paragraph, index) => `
    <article class="paragraph-card" data-index="${index}">
      <div class="paragraph-toolbar">
        <span class="paragraph-number">段落 ${String(index + 1).padStart(2, "0")}</span>
        <div class="paragraph-actions">
          <button class="mini-button" type="button" data-paragraph-action="mock" data-index="${index}" title="使用本地 mock 整理文本">mock 润色</button>
          <button class="mini-button" type="button" data-paragraph-action="up" data-index="${index}" ${index === 0 ? "disabled" : ""} title="上移">↑</button>
          <button class="mini-button" type="button" data-paragraph-action="down" data-index="${index}" ${index === paragraphs.length - 1 ? "disabled" : ""} title="下移">↓</button>
          <button class="mini-button danger" type="button" data-paragraph-action="delete" data-index="${index}">删除</button>
        </div>
      </div>
      <textarea class="paragraph-input" data-paragraph-index="${index}" rows="3"
        placeholder="输入正文，并用 [1] 标记引用来源…">${escapeHTML(paragraph.text)}</textarea>
    </article>`).join("");
}

function renderSources() {
  const sources = state.current?.sources || [];
  if (sources.length === 0) {
    elements.sourceList.innerHTML = `
      <div class="empty-source-list">
        正文写到 [1] 并保存后，系统会自动创建缺失来源占位。
      </div>`;
    updateMergeBar();
    return;
  }

  elements.sourceList.innerHTML = sources.map((source) => {
    const missing = sourceMissing(source);
    const selected = state.selectedSources.has(source.id);
    const extraOpen = missing || Boolean(source.author || source.publisher || source.publishedAt || source.accessedAt || source.note);
    return `
      <article class="source-card${missing ? " missing" : ""}" data-source-id="${escapeAttr(source.id)}">
        <input class="source-check" type="checkbox" data-source-select="${escapeAttr(source.id)}"
          title="选择以合并来源" ${selected ? "checked" : ""}>
        <div class="source-topline">
          <span class="source-number">[${source.number}]</span>
          ${missing ? '<span class="missing-tag">⚠ 缺失来源</span>' : ""}
        </div>
        <input class="source-title-input" data-source-field="title" value="${escapeAttr(source.title)}"
          placeholder="来源标题" aria-label="来源 ${source.number} 标题">
        <input class="source-url-input" data-source-field="url" value="${escapeAttr(source.url)}"
          placeholder="https://来源地址" aria-label="来源 ${source.number} URL">
        <details class="source-extra" ${extraOpen ? "open" : ""}>
          <summary>更多来源信息</summary>
          <div class="source-fields">
            <label>作者<input data-source-field="author" value="${escapeAttr(source.author)}" placeholder="作者"></label>
            <label>发布者<input data-source-field="publisher" value="${escapeAttr(source.publisher)}" placeholder="发布者"></label>
            <label>发布日期<input data-source-field="publishedAt" value="${escapeAttr(source.publishedAt)}" placeholder="2026-01-01"></label>
            <label>访问日期<input data-source-field="accessedAt" value="${escapeAttr(source.accessedAt)}" placeholder="2026-01-01"></label>
            <label style="grid-column: 1 / -1">备注<input data-source-field="note" value="${escapeAttr(source.note)}" placeholder="补充说明"></label>
          </div>
        </details>
      </article>`;
  }).join("");
  updateMergeBar();
}

function updateMergeBar() {
  const count = state.selectedSources.size;
  elements.mergeBtn.disabled = count < 2;
  elements.mergeHint.textContent = count < 2
    ? "勾选两条以上来源可合并引用"
    : `已选择 ${count} 条来源，合并后引用将收敛为一条`;
}

function updateStats() {
  const report = state.current;
  const sources = report?.sources || [];
  const missing = sources.filter(sourceMissing).length;
  elements.paragraphStat.textContent = String((report?.paragraphs || []).length);
  elements.sourceStat.textContent = String(sources.length - missing);
  elements.missingStat.textContent = String(missing);
  elements.missingBanner.hidden = missing === 0;

  if (!state.dirty) {
    elements.previewBadge.textContent = missing ? "缺失来源待补全" : "正文与来源一致";
    elements.previewBadge.classList.toggle("clean", missing === 0);
  } else {
    elements.previewBadge.textContent = "编号将在保存时整理";
    elements.previewBadge.classList.remove("clean");
  }
}

function renderCitations(escapedText, sourceByNumber) {
  const pattern = /\[(\d+(?:\s*[,，]\s*\d+)*)\]/g;
  return escapedText.replace(pattern, (whole, inner) => {
    const numbers = inner.split(/[,，\s]+/).map(Number).filter((number) => number > 0);
    if (numbers.length === 0) return whole;
    return numbers.map((number) => {
      const source = sourceByNumber.get(number);
      const missing = sourceMissing(source);
      const label = source && !missing ? source.title : "缺失来源";
      return `<span class="cite${missing ? " missing" : ""}" title="${escapeAttr(`[${number}] ${label}`)}">${number}</span>`;
    }).join("");
  });
}

function safeURL(value) {
  try {
    const parsed = new URL(value);
    return ["http:", "https:"].includes(parsed.protocol) ? parsed.href : "";
  } catch {
    return "";
  }
}

function renderPreview() {
  const report = state.current;
  if (!report) {
    elements.previewDocument.innerHTML = "";
    return;
  }
  const sourceByNumber = new Map(report.sources.map((source) => [source.number, source]));
  const paragraphs = report.paragraphs.filter((paragraph) => paragraph.text.trim());
  const body = paragraphs.length
    ? paragraphs.map((paragraph) => {
      const text = escapeHTML(paragraph.text).replaceAll("\n", "<br>");
      return `<p>${renderCitations(text, sourceByNumber)}</p>`;
    }).join("")
    : '<p class="empty-preview">还没有正文。添加一个段落，并写入 [1] 开始引用。</p>';

  const sources = [...report.sources].sort((a, b) => a.number - b.number);
  const sourceHTML = sources.length ? `
    <div class="preview-sources">
      <h4>来源列表</h4>
      ${sources.map((source) => {
        const missing = sourceMissing(source);
        const url = safeURL(source.url);
        const title = source.title || "（未命名来源）";
        const byline = [source.author, source.publisher].filter(Boolean).join(" · ");
        const link = url
          ? `<a href="${escapeAttr(url)}" target="_blank" rel="noreferrer">${escapeHTML(title)}</a>`
          : escapeHTML(title);
        return `
          <div class="preview-source${missing ? " missing" : ""}">
            <b>[${source.number}]</b>
            <div>${missing ? "⚠ " : ""}${link}${byline ? `<br>${escapeHTML(byline)}` : ""}</div>
          </div>`;
      }).join("")}
    </div>` : "";

  elements.previewDocument.innerHTML = `
    <h3>${escapeHTML(report.title || "未命名来源报告")}</h3>
    ${body}
    ${sourceHTML}`;
  updateStats();
}

function updateLocalReport(report) {
  state.reports = [report, ...state.reports.filter((item) => item.id !== report.id)]
    .sort((a, b) => new Date(b.updatedAt) - new Date(a.updatedAt));
}

async function saveReport(options = {}) {
  if (!state.current || state.saving) return false;
  state.saving = true;
  updateSaveState();
  elements.saveBtn.disabled = true;
  try {
    const report = await request(`/api/reports/${encodeURIComponent(state.current.id)}`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(state.current),
    });
    state.current = report;
    state.savedSignature = snapshot(report);
    state.dirty = false;
    state.selectedSources.clear();
    updateLocalReport(report);
    state.saving = false;
    renderWorkspace();
    if (!options.silent) showToast("已保存，引用编号与来源列表已同步。");
    return true;
  } catch (error) {
    showToast(error.message, true);
    return false;
  } finally {
    state.saving = false;
    elements.saveBtn.disabled = false;
    updateSaveState();
  }
}

async function loadReport(reportID) {
  try {
    const report = await request(`/api/reports/${encodeURIComponent(reportID)}`);
    setCurrent(report);
    return true;
  } catch (error) {
    showToast(error.message, true);
    return false;
  }
}

async function loadReports(initial = false) {
  try {
    const payload = await request("/api/reports");
    state.reports = payload.reports || [];
    renderReportList();
    if (state.reports.length === 0) {
      state.current = null;
      renderWorkspace();
      return;
    }
    if (!initial || !state.current) {
      const remembered = localStorage.getItem("sourced-report:active");
      const selected = state.reports.find((report) => report.id === remembered) || state.reports[0];
      await loadReport(selected.id);
    }
  } catch (error) {
    showToast(`无法读取报告：${error.message}`, true);
  }
}

async function switchReport(reportID) {
  if (reportID === state.current?.id) {
    elements.sidebar.classList.remove("open");
    return;
  }
  if (state.dirty && !window.confirm("当前报告有未保存修改，仍要切换吗？")) return;
  const loaded = await loadReport(reportID);
  if (loaded) elements.sidebar.classList.remove("open");
}

elements.titleInput.addEventListener("input", (event) => {
  if (!state.current) return;
  state.current.title = event.target.value;
  elements.breadcrumbTitle.textContent = event.target.value || "未命名来源报告";
  markDirty();
  renderPreview();
});

elements.paragraphList.addEventListener("input", (event) => {
  const textarea = event.target.closest("[data-paragraph-index]");
  if (!textarea || !state.current) return;
  const index = Number(textarea.dataset.paragraphIndex);
  if (!state.current.paragraphs[index]) return;
  state.current.paragraphs[index].text = textarea.value;
  markDirty();
  renderPreview();
});

elements.paragraphList.addEventListener("click", async (event) => {
  const button = event.target.closest("[data-paragraph-action]");
  if (!button || !state.current) return;
  const index = Number(button.dataset.index);
  const action = button.dataset.paragraphAction;
  const paragraphs = state.current.paragraphs;

  if (action === "delete") {
    const hasText = Boolean(paragraphs[index]?.text.trim());
    if (hasText && !window.confirm("删除这个段落？保存后不再被引用的来源会被移除。")) return;
    paragraphs.splice(index, 1);
    markDirty();
    renderParagraphs();
    renderPreview();
    return;
  }

  if (action === "up" && index > 0) {
    [paragraphs[index - 1], paragraphs[index]] = [paragraphs[index], paragraphs[index - 1]];
  } else if (action === "down" && index < paragraphs.length - 1) {
    [paragraphs[index + 1], paragraphs[index]] = [paragraphs[index], paragraphs[index + 1]];
  } else if (action === "mock") {
    button.disabled = true;
    button.textContent = "整理中…";
    try {
      const result = await request("/api/mock/rewrite", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          text: paragraphs[index].text,
          instruction: "整理空白与标点，保留全部引用编号和事实",
        }),
      });
      paragraphs[index].text = result.text;
      markDirty();
      renderParagraphs();
      renderPreview();
      showToast(result.note);
    } catch (error) {
      showToast(error.message, true);
      button.disabled = false;
      button.textContent = "mock 润色";
    }
    return;
  } else {
    return;
  }
  markDirty();
  renderParagraphs();
  renderPreview();
});

elements.addParagraphBtn.addEventListener("click", () => {
  if (!state.current) return;
  state.current.paragraphs.push({ id: makeID("p"), text: "" });
  markDirty();
  renderParagraphs();
  renderPreview();
  const inputs = elements.paragraphList.querySelectorAll(".paragraph-input");
  inputs[inputs.length - 1]?.focus();
});

elements.sourceList.addEventListener("input", (event) => {
  const input = event.target.closest("[data-source-field]");
  const card = event.target.closest("[data-source-id]");
  if (!input || !card || !state.current) return;
  const source = state.current.sources.find((item) => item.id === card.dataset.sourceId);
  if (!source) return;
  const field = input.dataset.sourceField;
  source[field] = input.value;
  if (field === "title" || field === "url") {
    const title = String(source.title || "").trim();
    const url = String(source.url || "").trim();
    source.missing = !title && !url;
  }
  markDirty();
  renderPreview();
});

elements.sourceList.addEventListener("change", (event) => {
  const checkbox = event.target.closest("[data-source-select]");
  if (!checkbox) return;
  if (checkbox.checked) {
    state.selectedSources.add(checkbox.dataset.sourceSelect);
  } else {
    state.selectedSources.delete(checkbox.dataset.sourceSelect);
  }
  updateMergeBar();
});

elements.mergeBtn.addEventListener("click", async () => {
  if (!state.current) return;
  const selectedIDs = [...state.selectedSources];
  if (state.dirty) {
    const saved = await saveReport({ silent: true });
    if (!saved) return;
  }
  const chosen = selectedIDs
    .map((id) => state.current.sources.find((source) => source.id === id))
    .filter(Boolean)
    .sort((a, b) => a.number - b.number);
  if (chosen.length < 2) {
    showToast("所选来源已不存在，请重新选择。", true);
    state.selectedSources.clear();
    renderSources();
    return;
  }
  const keep = chosen[0];
  const numbers = chosen.map((source) => source.number);
  elements.mergeBtn.disabled = true;
  try {
    const report = await request(`/api/reports/${encodeURIComponent(state.current.id)}/merge`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ keep: keep.number, numbers }),
    });
    state.current = report;
    state.savedSignature = snapshot(report);
    state.dirty = false;
    state.selectedSources.clear();
    updateLocalReport(report);
    renderWorkspace();
    showToast("来源已合并，正文编号和孤立来源已同步整理。");
  } catch (error) {
    showToast(error.message, true);
    updateMergeBar();
  }
});

elements.saveBtn.addEventListener("click", () => saveReport());

elements.exportBtn.addEventListener("click", async (event) => {
  event.preventDefault();
  if (!state.current) return;
  if (state.dirty) {
    const saved = await saveReport({ silent: true });
    if (!saved) return;
  }
  window.location.href = `/api/reports/${encodeURIComponent(state.current.id)}/export`;
});

elements.deleteBtn.addEventListener("click", async () => {
  if (!state.current) return;
  if (!window.confirm(`删除“${state.current.title}”？此操作不可撤销。`)) return;
  try {
    await request(`/api/reports/${encodeURIComponent(state.current.id)}`, { method: "DELETE" });
    state.current = null;
    state.savedSignature = "";
    state.dirty = false;
    localStorage.removeItem("sourced-report:active");
    showToast("报告已删除。");
    await loadReports(true);
  } catch (error) {
    showToast(error.message, true);
  }
});

elements.reportList.addEventListener("click", (event) => {
  const card = event.target.closest("[data-report-id]");
  if (card) switchReport(card.dataset.reportId);
});

function openCreateDialog() {
  if (state.dirty && !window.confirm("当前报告有未保存修改，仍要新建报告吗？")) return;
  elements.newReportTitle.value = "";
  elements.createDialog.showModal();
  requestAnimationFrame(() => elements.newReportTitle.focus());
}

$("#newReportBtn").addEventListener("click", openCreateDialog);
$("#emptyCreateBtn").addEventListener("click", openCreateDialog);

elements.createForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  const title = elements.newReportTitle.value.trim();
  if (!title) {
    elements.newReportTitle.focus();
    return;
  }
  const button = $("#createSubmit");
  button.disabled = true;
  button.textContent = "创建中…";
  try {
    const report = await request("/api/reports", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ title, paragraphs: [], sources: [] }),
    });
    elements.createDialog.close();
    updateLocalReport(report);
    setCurrent(report);
    showToast("报告已创建，添加正文后写入 [1] 开始引用。");
  } catch (error) {
    showToast(error.message, true);
  } finally {
    button.disabled = false;
    button.textContent = "创建报告";
  }
});

function openImportDialog() {
  elements.importText.value = "";
  elements.importFile.value = "";
  elements.importFileName.textContent = "或把文件拖到这里";
  elements.importError.textContent = "";
  elements.importDialog.showModal();
}

$("#openImportBtn").addEventListener("click", openImportDialog);

document.querySelectorAll("[data-close-dialog]").forEach((button) => {
  button.addEventListener("click", () => button.closest("dialog").close());
});

async function readImportFile(file) {
  if (!file) return;
  elements.importFileName.textContent = file.name;
  elements.importError.textContent = "";
  try {
    elements.importText.value = await file.text();
  } catch {
    elements.importError.textContent = "无法读取该文件，请重试。";
  }
}

elements.importFile.addEventListener("change", () => readImportFile(elements.importFile.files[0]));

const dropZone = document.querySelector(".drop-zone");
["dragenter", "dragover"].forEach((name) => {
  dropZone.addEventListener(name, (event) => {
    event.preventDefault();
    dropZone.classList.add("dragover");
  });
});
["dragleave", "drop"].forEach((name) => {
  dropZone.addEventListener(name, (event) => {
    event.preventDefault();
    dropZone.classList.remove("dragover");
  });
});
dropZone.addEventListener("drop", (event) => {
  readImportFile(event.dataTransfer.files[0]);
});

elements.importForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  const markdown = elements.importText.value.trim();
  if (!markdown) {
    elements.importError.textContent = "请选择 Markdown 文件或粘贴内容。";
    return;
  }
  if (state.dirty && !window.confirm("导入会打开一份新报告，当前未保存修改不会带走。继续吗？")) {
    return;
  }
  const button = $("#importSubmit");
  button.disabled = true;
  button.textContent = "导入中…";
  elements.importError.textContent = "";
  try {
    const report = await request("/api/import", {
      method: "POST",
      headers: { "Content-Type": "text/markdown; charset=utf-8" },
      body: markdown,
    });
    elements.importDialog.close();
    updateLocalReport(report);
    setCurrent(report);
    showToast("Markdown 已导入，引用编号与来源列表已恢复。");
  } catch (error) {
    elements.importError.textContent = error.message;
  } finally {
    button.disabled = false;
    button.textContent = "导入并整理";
  }
});

$("#sidebarToggle").addEventListener("click", () => {
  elements.sidebar.classList.toggle("open");
});

document.addEventListener("keydown", (event) => {
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "s") {
    event.preventDefault();
    saveReport();
  }
});

window.addEventListener("beforeunload", (event) => {
  if (!state.dirty) return;
  event.preventDefault();
  event.returnValue = "";
});

loadReports(true);
