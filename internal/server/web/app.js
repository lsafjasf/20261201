"use strict";

const state = {
  sessionId: "session-" + Date.now(),
  rows: [],
  summaries: [],
  selectedRowId: null,
  oldName: "",
  newName: "",
};

const $ = (id) => document.getElementById(id);

function setStatus(message, isError = false) {
  const el = $("status");
  el.textContent = message;
  el.classList.toggle("error", isError);
}

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

async function readJSON(response) {
  const data = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(data.error || `请求失败（HTTP ${response.status}）`);
  }
  return data;
}

function bindFileName(inputId, labelId) {
  $(inputId).addEventListener("change", (event) => {
    const file = event.target.files[0];
    $(labelId).textContent = file ? file.name : "未选择文件";
  });
}

$("upload-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const oldFile = $("old-file").files[0];
  const newFile = $("new-file").files[0];
  if (!oldFile || !newFile) {
    setStatus("请先选择两份 Markdown 文件", true);
    return;
  }
  setStatus("正在对比文档…");
  $("compare-btn").disabled = true;
  try {
    const form = new FormData();
    form.append("old", oldFile);
    form.append("new", newFile);
    const data = await fetch("/api/compare", { method: "POST", body: form }).then(readJSON);
    state.rows = data.rows;
    state.oldName = data.oldName;
    state.newName = data.newName;
    state.summaries = [];
    state.selectedRowId = null;
    renderDiff();
    await generateSummaries();
    $("summarize-btn").disabled = false;
    $("notes-section").classList.remove("hidden");
    loadNotes();
    setStatus(`对比完成：共 ${data.rows.length} 个段落`);
  } catch (err) {
    setStatus(err.message, true);
  } finally {
    $("compare-btn").disabled = false;
  }
});

$("summarize-btn").addEventListener("click", async () => {
  try {
    await generateSummaries();
    setStatus("AI 摘要已重新生成");
  } catch (err) {
    setStatus(err.message, true);
  }
});

async function generateSummaries() {
  if (state.rows.length === 0) return;
  setStatus("正在请求本地 mock 模型生成摘要…");
  const changes = state.rows
    .filter((row) => row.type !== "unchanged")
    .map((row) => ({
      rowId: row.id,
      type: row.type,
      oldPreview: row.old ? row.old.preview : "",
      newPreview: row.new ? row.new.preview : "",
      similarity: row.similarity || 0,
    }));
  const data = await fetch("/api/summarize", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      oldName: state.oldName,
      newName: state.newName,
      changes,
    }),
  }).then(readJSON);
  state.summaries = data.summaries;
  $("model-badge").textContent = `模型：${data.model}`;
  renderSummaries();
}

const typeLabels = { added: "新增", removed: "删除", modified: "语义修改", unchanged: "未变化" };

function renderDiff() {
  $("old-doc-name").textContent = `旧版本：${state.oldName}`;
  $("new-doc-name").textContent = `新版本：${state.newName}`;
  const grid = $("diff-grid");
  grid.innerHTML = state.rows.map((row) => {
    const oldCell = row.old
      ? `<span class="cell-meta">${escapeHTML(typeLabels[row.type])} · 段落 #${row.old.id}</span>${escapeHTML(row.old.text)}`
      : `<span class="cell-meta">无对应段落</span>—`;
    const newCell = row.new
      ? `<span class="cell-meta">${escapeHTML(typeLabels[row.type])} · 段落 #${row.new.id}</span>${escapeHTML(row.new.text)}`
      : `<span class="cell-meta">无对应段落</span>—`;
    return `
      <div class="diff-row ${row.type}" id="row-${row.id}" data-row-id="${row.id}">
        <div class="diff-cell old-cell ${row.old ? "" : "empty"}">${oldCell}</div>
        <div class="diff-cell new-cell ${row.new ? "" : "empty"}">${newCell}</div>
      </div>`;
  }).join("");
  $("diff-section").classList.remove("hidden");
}

function renderSummaries() {
  const groups = { added: [], removed: [], modified: [] };
  for (const summary of state.summaries) {
    (groups[summary.type] || []).push(summary);
  }
  for (const type of ["added", "removed", "modified"]) {
    $("count-" + type).textContent = groups[type].length;
    $("list-" + type).innerHTML = groups[type].map((summary) => `
      <li class="summary-item" data-row-id="${summary.rowId}" tabindex="0"
          role="button" aria-label="跳转到段落 ${summary.rowId}">
        <strong>${escapeHTML(summary.title)}（行 #${summary.rowId}）</strong>
        <small>${escapeHTML(summary.detail)}</small>
      </li>`).join("");
  }
  $("summary-section").classList.remove("hidden");

  document.querySelectorAll(".summary-item").forEach((item) => {
    const activate = () => selectSummary(Number(item.dataset.rowId));
    item.addEventListener("click", activate);
    item.addEventListener("keydown", (event) => {
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        activate();
      }
    });
  });
}

function selectSummary(rowId) {
  state.selectedRowId = rowId;
  document.querySelectorAll(".diff-row.targeted").forEach((el) => el.classList.remove("targeted"));
  const target = $("row-" + rowId);
  if (target) {
    target.scrollIntoView({ behavior: "smooth", block: "center" });
    target.classList.add("targeted");
  }
  const summary = state.summaries.find((item) => item.rowId === rowId);
  $("note-target").innerHTML = summary
    ? `将保存到 <strong>行 #${rowId} · ${escapeHTML(summary.title)}</strong>：${escapeHTML(summary.detail)}`
    : `将保存到行 #${rowId}`;
  $("save-note-btn").disabled = false;
}

$("note-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  if (state.selectedRowId === null) {
    setStatus("请先点击一条 AI 摘要", true);
    return;
  }
  const content = $("note-content").value.trim();
  if (!content) {
    setStatus("备注内容不能为空", true);
    return;
  }
  const summary = state.summaries.find((item) => item.rowId === state.selectedRowId);
  $("save-note-btn").disabled = true;
  try {
    await fetch("/api/notes", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        sessionId: state.sessionId,
        rowId: state.selectedRowId,
        type: summary ? summary.type : "",
        title: summary ? summary.title : "人工备注",
        content,
        oldName: state.oldName,
        newName: state.newName,
      }),
    }).then(readJSON);
    $("note-content").value = "";
    setStatus("审核备注已保存到 data/notes.json");
    loadNotes();
  } catch (err) {
    setStatus(err.message, true);
  } finally {
    $("save-note-btn").disabled = false;
  }
});

async function loadNotes() {
  const data = await fetch(`/api/notes?sessionId=${encodeURIComponent(state.sessionId)}`).then(readJSON);
  $("note-list").innerHTML = (data.notes || []).map((note) => `
    <li class="note-entry" data-note-id="${escapeHTML(note.id)}">
      <div class="note-meta">
        <span>
          <span class="jump-link" data-row-id="${note.rowId}">行 #${note.rowId} · ${escapeHTML(note.title)}</span>
          · ${new Date(note.createdAt).toLocaleString()}
        </span>
        <button type="button" class="danger" data-delete-id="${escapeHTML(note.id)}">删除</button>
      </div>
      <div class="note-body">${escapeHTML(note.content)}</div>
    </li>`).join("");

  document.querySelectorAll("[data-delete-id]").forEach((button) => {
    button.addEventListener("click", async () => {
      await fetch("/api/notes/" + encodeURIComponent(button.dataset.deleteId), { method: "DELETE" });
      loadNotes();
    });
  });
  document.querySelectorAll(".jump-link").forEach((link) => {
    link.addEventListener("click", () => selectSummary(Number(link.dataset.rowId)));
  });
}

bindFileName("old-file", "old-name");
bindFileName("new-file", "new-name");
