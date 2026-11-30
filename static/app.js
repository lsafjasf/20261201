"use strict";

const state = { docs: [], current: null, editingSeg: null };

const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  if (res.status === 204) return null;
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}

function setStatus(msg) {
  $("saveStatus").textContent = msg;
}

function markSaved() {
  const t = new Date().toLocaleTimeString();
  setStatus("已保存 " + t);
}

function escapeText(s) {
  return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}

async function refreshDocList() {
  state.docs = await api("/api/documents");
  const ul = $("docList");
  ul.innerHTML = "";
  for (const d of state.docs) {
    const li = document.createElement("li");
    if (state.current && state.current.id === d.id) li.className = "active";
    const dirLabel = d.direction === "zh-en" ? "中 → 英" : "英 → 中";
    li.innerHTML =
      '<span class="title"></span><span class="sub"></span>';
    li.querySelector(".title").textContent = d.title;
    li.querySelector(".sub").textContent =
      dirLabel + " · " + d.segmentCount + " 段 · 待确认 " + d.pendingCount;
    li.onclick = () => loadDocument(d.id);
    ul.appendChild(li);
  }
}

async function loadDocument(id) {
  state.current = await api("/api/documents/" + id);
  state.editingSeg = null;
  renderDocument();
  refreshDocList();
}

async function uploadDocument() {
  const content = $("pasteArea").value.trim();
  if (!content) {
    alert("请粘贴 Markdown 内容或选择文件");
    return;
  }
  setStatus("翻译中…");
  try {
    const doc = await api("/api/documents", {
      method: "POST",
      body: JSON.stringify({ title: $("docTitle").value.trim(), content }),
    });
    $("pasteArea").value = "";
    $("docTitle").value = "";
    state.current = doc;
    state.editingSeg = null;
    renderDocument();
    await refreshDocList();
    markSaved();
  } catch (e) {
    setStatus("上传失败：" + e.message);
  }
}

function setupUpload() {
  $("fileInput").addEventListener("change", (ev) => {
    const file = ev.target.files[0];
    if (!file) return;
    const reader = new FileReader();
    reader.onload = () => {
      $("pasteArea").value = reader.result;
      if (!$("docTitle").value) {
        $("docTitle").value = file.name.replace(/\.(md|markdown|txt)$/i, "");
      }
    };
    reader.readAsText(file);
  });
  $("uploadBtn").addEventListener("click", uploadDocument);
  $("deleteBtn").addEventListener("click", async () => {
    if (!state.current || !confirm("确定删除该文档？")) return;
    await api("/api/documents/" + state.current.id, { method: "DELETE" });
    state.current = null;
    $("docView").classList.add("hidden");
    $("emptyState").classList.remove("hidden");
    refreshDocList();
  });
}

const STATUS_LABELS = {
  translated: "已翻译",
  pending: "待确认",
  confirmed: "已确认",
  edited: "已修改",
};

function renderDocument() {
  const doc = state.current;
  if (!doc) return;
  $("emptyState").classList.add("hidden");
  $("docView").classList.remove("hidden");
  $("docName").textContent = doc.title;
  const dirLabel = doc.direction === "zh-en" ? "中文 → 英文" : "英文 → 中文";
  $("docMeta").textContent =
    dirLabel + " · 更新于 " + new Date(doc.updatedAt).toLocaleString();
  renderGlossary();
  renderSegments();
}

function renderGlossary() {
  const tbody = $("glossaryBody");
  tbody.innerHTML = "";
  state.current.glossary.forEach((term, idx) => {
    const tr = document.createElement("tr");
    const tdSrc = document.createElement("td");
    const tdTgt = document.createElement("td");
    const tdOps = document.createElement("td");
    const srcInput = document.createElement("input");
    srcInput.value = term.source;
    srcInput.onchange = () => { term.source = srcInput.value; };
    const tgtInput = document.createElement("input");
    tgtInput.value = term.target;
    tgtInput.onchange = () => { term.target = tgtInput.value; };
    const delBtn = document.createElement("button");
    delBtn.textContent = "删除";
    delBtn.onclick = () => {
      state.current.glossary.splice(idx, 1);
      renderGlossary();
    };
    tdSrc.appendChild(srcInput);
    tdTgt.appendChild(tgtInput);
    tdOps.appendChild(delBtn);
    tr.append(tdSrc, tdTgt, tdOps);
    tbody.appendChild(tr);
  });
}

function renderSegments() {
  const doc = state.current;
  const box = $("segments");
  box.innerHTML = "";
  let pending = 0;
  for (const seg of doc.segments) {
    if (seg.status === "pending") pending++;
    const row = document.createElement("div");
    row.className = "seg-row seg-" + seg.type + (seg.status === "pending" ? " pending" : "");

    const src = document.createElement("div");
    src.className = "seg-source";
    src.innerHTML =
      (seg.prefix ? '<span class="seg-prefix">' + escapeText(seg.prefix) + "</span>" : "") +
      escapeText(seg.source);

    const tgt = document.createElement("div");
    tgt.className = "seg-target";
    if (state.editingSeg === seg.id) {
      renderEditor(tgt, seg);
    } else {
      const tag = '<span class="status-tag status-' + seg.status + '">' +
        STATUS_LABELS[seg.status] + "</span>";
      tgt.innerHTML =
        (seg.prefix ? '<span class="seg-prefix">' + escapeText(seg.prefix) + "</span>" : "") +
        escapeText(seg.translation) + tag;
      if (seg.note) {
        const note = document.createElement("span");
        note.className = "seg-note";
        note.textContent = "⚠ " + seg.note;
        tgt.appendChild(note);
      }
      const actions = document.createElement("div");
      actions.className = "seg-actions";
      if (seg.status === "pending") {
        const confirmBtn = document.createElement("button");
        confirmBtn.textContent = "确认译文";
        confirmBtn.onclick = (ev) => { ev.stopPropagation(); confirmSegment(seg); };
        actions.appendChild(confirmBtn);
      }
      const editBtn = document.createElement("button");
      editBtn.textContent = "编辑";
      editBtn.onclick = (ev) => {
        ev.stopPropagation();
        state.editingSeg = seg.id;
        renderSegments();
      };
      actions.appendChild(editBtn);
      tgt.appendChild(actions);
      tgt.ondblclick = () => { state.editingSeg = seg.id; renderSegments(); };
    }
    row.append(src, tgt);
    box.appendChild(row);
  }
  $("pendingBadge").textContent = pending > 0 ? "待确认 " + pending : "";
}

function renderEditor(container, seg) {
  const wrap = document.createElement("div");
  wrap.className = "seg-edit";
  const ta = document.createElement("textarea");
  ta.value = seg.translation;
  const saveBtn = document.createElement("button");
  saveBtn.textContent = "保存";
  saveBtn.className = "primary";
  saveBtn.onclick = () => saveSegment(seg, ta.value);
  const cancelBtn = document.createElement("button");
  cancelBtn.textContent = "取消";
  cancelBtn.onclick = () => { state.editingSeg = null; renderSegments(); };
  const bar = document.createElement("div");
  bar.className = "seg-actions";
  bar.append(saveBtn, cancelBtn);
  wrap.append(ta, bar);
  container.appendChild(wrap);
  ta.focus();
}

async function saveSegment(seg, translation) {
  try {
    await api("/api/documents/" + state.current.id + "/segments/" + seg.id, {
      method: "PUT",
      body: JSON.stringify({ translation }),
    });
    seg.translation = translation;
    seg.status = "edited";
    seg.edited = true;
    seg.note = "";
    state.editingSeg = null;
    renderSegments();
    refreshDocList();
    markSaved();
  } catch (e) {
    alert("保存失败：" + e.message);
  }
}

async function confirmSegment(seg) {
  try {
    await api("/api/documents/" + state.current.id + "/segments/" + seg.id, {
      method: "PUT",
      body: JSON.stringify({ confirm: true }),
    });
    seg.status = "confirmed";
    seg.note = "";
    renderSegments();
    refreshDocList();
    markSaved();
  } catch (e) {
    alert("操作失败：" + e.message);
  }
}

function setupGlossary() {
  $("addTermBtn").addEventListener("click", () => {
    state.current.glossary.push({ source: "", target: "" });
    renderGlossary();
  });
  $("saveGlossaryBtn").addEventListener("click", async () => {
    try {
      const doc = await api("/api/documents/" + state.current.id + "/glossary", {
        method: "PUT",
        body: JSON.stringify({ terms: state.current.glossary }),
      });
      state.current = doc;
      renderGlossary();
      markSaved();
    } catch (e) {
      alert("保存术语失败：" + e.message);
    }
  });
  $("reapplyBtn").addEventListener("click", async () => {
    setStatus("重新应用中…");
    try {
      await api("/api/documents/" + state.current.id + "/glossary", {
        method: "PUT",
        body: JSON.stringify({ terms: state.current.glossary }),
      });
      const doc = await api("/api/documents/" + state.current.id + "/reapply", {
        method: "POST",
      });
      state.current = doc;
      state.editingSeg = null;
      renderDocument();
      refreshDocList();
      markSaved();
    } catch (e) {
      setStatus("重新应用失败：" + e.message);
    }
  });
}

setupUpload();
setupGlossary();
refreshDocList();
