"use strict";

const state = {
  documents: [],
  sessions: [],
  activeSession: null,
  selectedFile: null,
  previewDoc: null,
};

const el = {
  uploadForm: document.getElementById("upload-form"),
  fileInput: document.getElementById("file-input"),
  fileLabel: document.getElementById("file-label"),
  uploadBtn: document.getElementById("upload-btn"),
  documentList: document.getElementById("document-list"),
  sessionList: document.getElementById("session-list"),
  messages: document.getElementById("messages"),
  chatForm: document.getElementById("chat-form"),
  questionInput: document.getElementById("question-input"),
  previewTitle: document.getElementById("preview-title"),
  previewMeta: document.getElementById("preview-meta"),
  previewBody: document.getElementById("preview-body"),
  toast: document.getElementById("toast"),
};

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const payload = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(payload.error || `请求失败 (${res.status})`);
  }
  return payload;
}

let toastTimer = null;
function toast(message, isError = false) {
  el.toast.textContent = message;
  el.toast.className = isError ? "toast error" : "toast";
  el.toast.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { el.toast.hidden = true; }, 3200);
}

function escapeHTML(value) {
  return String(value)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

function formatTime(iso) {
  if (!iso) return "";
  return new Date(iso).toLocaleString("zh-CN", { hour12: false });
}

// Citation offsets are Unicode code-point positions, while JS string
// indexing is UTF-16. Array.from splits by code point so CJK documents
// slice at the correct location.
function sliceByCodePoints(text, start, end) {
  const points = Array.from(text);
  return points.slice(start, end).join("");
}

async function loadDocuments() {
  const data = await api("/api/documents");
  state.documents = data.documents || [];
  renderDocuments();
}

function renderDocuments() {
  if (state.documents.length === 0) {
    el.documentList.innerHTML = '<li class="hint">暂无文档，请先上传。</li>';
    return;
  }
  el.documentList.innerHTML = state.documents.map((doc) => `
    <li class="doc-item" data-id="${escapeHTML(doc.id)}">
      <div class="doc-name">${escapeHTML(doc.filename)}</div>
      <div class="doc-meta">v${doc.version} · ${doc.paragraphs} 段 ·
        ${formatTime(doc.updatedAt)}</div>
    </li>`).join("");
  el.documentList.querySelectorAll(".doc-item").forEach((item) => {
    item.addEventListener("click", () => openDocument(item.dataset.id));
  });
}

el.fileInput.addEventListener("change", () => {
  state.selectedFile = el.fileInput.files[0] || null;
  el.fileLabel.textContent = state.selectedFile
    ? state.selectedFile.name
    : "选择 Markdown / 文本文件";
});

el.uploadForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (!state.selectedFile) {
    toast("请先选择 .md 或 .txt 文件", true);
    return;
  }
  el.uploadBtn.disabled = true;
  try {
    const content = await state.selectedFile.text();
    const data = await api("/api/documents", {
      method: "POST",
      body: JSON.stringify({
        filename: state.selectedFile.name,
        contentType: state.selectedFile.type || "text/plain",
        content,
      }),
    });
    const existed = state.documents.some((d) => d.id === data.document.id);
    toast(existed
      ? `文档已更新至 v${data.document.version}，旧引用已标记过期`
      : "文档上传成功");
    state.selectedFile = null;
    el.fileInput.value = "";
    el.fileLabel.textContent = "选择 Markdown / 文本文件";
    await loadDocuments();
    if (state.activeSession) {
      await refreshActiveSession();
    }
    await openDocument(data.document.id);
  } catch (err) {
    toast(err.message, true);
  } finally {
    el.uploadBtn.disabled = false;
  }
});

async function openDocument(docId, paragraphIndex = null) {
  try {
    const data = await api(`/api/documents/${encodeURIComponent(docId)}`);
    state.previewDoc = data.document;
    renderPreview(paragraphIndex);
  } catch (err) {
    toast(err.message, true);
  }
}

function renderPreview(highlightIndex = null) {
  const doc = state.previewDoc;
  if (!doc) return;
  el.previewTitle.textContent = doc.filename;
  el.previewMeta.textContent = `v${doc.version} · ${doc.paragraphs.length} 段 · ${formatTime(doc.updatedAt)}`;
  el.previewBody.innerHTML = doc.paragraphs.map((para, index) => `
    <div class="para ${index === highlightIndex ? "highlight" : ""}"
         id="para-${doc.id}-${index}" data-index="${index}">
      <div class="para-head">#${index + 1}${para.heading ? ` · ${escapeHTML(para.heading)}` : ""}</div>
      <div>${escapeHTML(para.text)}</div>
    </div>`).join("");
  if (highlightIndex !== null) {
    requestAnimationFrame(() => {
      document
        .getElementById(`para-${doc.id}-${highlightIndex}`)
        ?.scrollIntoView({ behavior: "smooth", block: "center" });
    });
  }
}

async function loadSessions() {
  const data = await api("/api/sessions");
  state.sessions = data.sessions || [];
  renderSessionList();
}

function renderSessionList() {
  if (state.sessions.length === 0) {
    el.sessionList.innerHTML = '<li class="hint">还没有会话。</li>';
    return;
  }
  const activeId = state.activeSession?.id;
  el.sessionList.innerHTML = state.sessions.map((sess) => `
    <li class="session-item ${sess.id === activeId ? "active" : ""}"
        data-id="${escapeHTML(sess.id)}">
      <div class="doc-name">${escapeHTML(sess.title || "未命名会话")}</div>
      <div class="doc-meta">${sess.turns} 条消息 · ${escapeHTML(sess.updatedAt)}</div>
    </li>`).join("");
  el.sessionList.querySelectorAll(".session-item").forEach((item) => {
    item.addEventListener("click", () => selectSession(item.dataset.id));
  });
}

async function selectSession(sessionId) {
  const data = await api(`/api/sessions/${encodeURIComponent(sessionId)}`);
  state.activeSession = data.session;
  renderMessages();
  renderSessionList();
}

async function refreshActiveSession() {
  if (!state.activeSession) return;
  await selectSession(state.activeSession.id);
}

function renderMessages() {
  const sess = state.activeSession;
  if (!sess || sess.messages.length === 0) {
    el.messages.innerHTML = `
      <div class="empty-state">
        <p>先上传文档，然后基于知识库连续提问。</p>
        <p class="hint">回答中的引用可点击，右侧会定位到原文段落。</p>
      </div>`;
    return;
  }
  el.messages.innerHTML = "";
  sess.messages.forEach((msg) => el.messages.appendChild(renderMessage(msg)));
  el.messages.scrollTop = el.messages.scrollHeight;
}

function renderMessage(msg) {
  const box = document.createElement("div");
  box.className = `msg ${msg.role}${msg.insufficient ? " insufficient" : ""}`;

  const text = document.createElement("div");
  text.textContent = msg.text;
  box.appendChild(text);

  if (msg.citations && msg.citations.length > 0) {
    const list = document.createElement("div");
    list.className = "citations";
    msg.citations.forEach((citation, index) => {
      list.appendChild(renderCitation(citation, index));
    });
    box.appendChild(list);
  }
  return box;
}

function renderCitation(citation, index) {
  const btn = document.createElement("button");
  btn.type = "button";
  btn.className = `citation${citation.expired ? " expired" : ""}`;
  const versionTag = citation.expired
    ? '<span class="tag-expired">引用已过期（文档已更新或删除）</span>'
    : `<span class="tag-version">v${citation.version}</span>`;
  btn.innerHTML = `
    <span class="src">[${index + 1}] ${escapeHTML(citation.filename)}
      ${citation.heading ? `· ${escapeHTML(citation.heading)}` : ""}
      · 段落 ${citation.index + 1} ${versionTag}</span>
    <span class="snippet">${escapeHTML(citation.snippet)}</span>`;
  if (!citation.expired) {
    btn.addEventListener("click", () => {
      openDocument(citation.documentId, citation.index);
    });
  }
  return btn;
}

el.chatForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  const question = el.questionInput.value.trim();
  if (!question) return;
  if (state.documents.length === 0) {
    toast("请先上传至少一份文档", true);
    return;
  }
  const button = el.chatForm.querySelector("button");
  button.disabled = true;
  try {
    let data;
    if (state.activeSession) {
      data = await api(`/api/sessions/${encodeURIComponent(state.activeSession.id)}/messages`, {
        method: "POST",
        body: JSON.stringify({ question }),
      });
    } else {
      data = await api("/api/sessions", {
        method: "POST",
        body: JSON.stringify({ question }),
      });
    }
    state.activeSession = data.session;
    el.questionInput.value = "";
    renderMessages();
    await loadSessions();
  } catch (err) {
    toast(err.message, true);
  } finally {
    button.disabled = false;
    el.questionInput.focus();
  }
});

el.questionInput.addEventListener("keydown", (event) => {
  if (event.key === "Enter" && !event.shiftKey) {
    event.preventDefault();
    el.chatForm.requestSubmit();
  }
});

async function init() {
  try {
    await Promise.all([loadDocuments(), loadSessions()]);
  } catch (err) {
    toast(err.message, true);
  }
}

init();
