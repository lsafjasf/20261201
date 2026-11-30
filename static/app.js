const state = {
  conversations: [],
  currentId: null,
  conversation: null,
  summary: null,
};

const COLUMNS = [
  { key: "requests", title: "客户诉求" },
  { key: "confirmed", title: "已确认信息" },
  { key: "pending", title: "待解决问题" },
];

const $ = (sel) => document.querySelector(sel);

function setStatus(text) {
  $("#status").textContent = text;
  if (text) setTimeout(() => { $("#status").textContent = ""; }, 3000);
}

async function api(path, options) {
  const res = await fetch(path, options);
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error || `请求失败：${res.status}`);
  }
  return res.json();
}

async function loadConversations() {
  state.conversations = await api("/api/conversations");
  const ul = $("#conv-list");
  ul.innerHTML = "";
  for (const c of state.conversations) {
    const li = document.createElement("li");
    li.dataset.id = c.id;
    li.innerHTML =
      `<div>${c.title}${c.hasSummary ? '<span class="badge">已摘要</span>' : ""}</div>` +
      `<div class="meta">${c.customer} · ${c.messageCount} 条消息</div>`;
    li.addEventListener("click", () => selectConversation(c.id));
    ul.appendChild(li);
  }
}

async function selectConversation(id) {
  state.currentId = id;
  document.querySelectorAll("#conv-list li").forEach((li) =>
    li.classList.toggle("active", li.dataset.id === id));
  state.conversation = await api(`/api/conversations/${id}`);
  try {
    state.summary = await api(`/api/conversations/${id}/summary`);
  } catch {
    state.summary = null;
  }
  renderChat();
  renderSummary();
}

function renderChat() {
  const c = state.conversation;
  $("#chat-title").textContent = `${c.title}（${c.customer}）`;
  const box = $("#messages");
  box.innerHTML = "";
  for (const m of c.messages) {
    const div = document.createElement("div");
    div.className = `msg ${m.sender}`;
    div.id = `msg-${m.id}`;
    const who = m.sender === "customer" ? c.customer : "客服";
    div.innerHTML = `<div class="who">${who} · ${m.time}</div><div></div>`;
    div.lastElementChild.textContent = m.text;
    box.appendChild(div);
  }
}

function renderSummary() {
  $("#btn-generate").disabled = !state.currentId;
  $("#btn-save").disabled = !state.summary;
  const meta = $("#summary-meta");
  meta.textContent = state.summary ? `更新于 ${state.summary.updatedAt}` : "尚未生成摘要";
  const wrap = $("#columns");
  wrap.innerHTML = "";
  for (const col of COLUMNS) {
    wrap.appendChild(renderColumn(col));
  }
}

function renderColumn(col) {
  const div = document.createElement("div");
  div.className = "column";
  const items = state.summary ? state.summary[col.key] || [] : [];

  const header = document.createElement("div");
  header.className = "column-header";
  header.innerHTML = `<span>${col.title}（${items.length}）</span><span class="toggle">▾</span>`;
  header.addEventListener("click", () => {
    div.classList.toggle("collapsed");
    header.querySelector(".toggle").textContent =
      div.classList.contains("collapsed") ? "▸" : "▾";
  });
  div.appendChild(header);

  const body = document.createElement("div");
  body.className = "column-body";
  if (!state.summary) {
    body.innerHTML = '<div class="empty-tip">点击「生成摘要」</div>';
  } else if (items.length === 0) {
    body.innerHTML = '<div class="empty-tip">（空）</div>';
  } else {
    for (const item of items) {
      body.appendChild(renderItem(col.key, item));
    }
  }
  div.appendChild(body);
  return div;
}

function renderItem(colKey, item) {
  const div = document.createElement("div");
  div.className = "item";

  const textarea = document.createElement("textarea");
  textarea.className = "item-text";
  textarea.rows = 2;
  textarea.value = item.text;
  textarea.addEventListener("input", () => { item.text = textarea.value; });
  div.appendChild(textarea);

  const sources = document.createElement("div");
  sources.className = "sources";
  for (const msgId of item.sources || []) {
    const link = document.createElement("span");
    link.className = "src";
    link.textContent = `来源 ${msgId}`;
    link.addEventListener("click", () => scrollToMessage(msgId));
    sources.appendChild(link);
  }
  div.appendChild(sources);
  return div;
}

function scrollToMessage(msgId) {
  const el = document.getElementById(`msg-${msgId}`);
  if (!el) return;
  el.scrollIntoView({ behavior: "smooth", block: "center" });
  el.classList.add("highlight");
  setTimeout(() => el.classList.remove("highlight"), 2000);
}

async function generateSummary() {
  if (!state.currentId) return;
  $("#btn-generate").disabled = true;
  try {
    state.summary = await api(`/api/conversations/${state.currentId}/summary`, { method: "POST" });
    renderSummary();
    setStatus("摘要已生成");
    loadConversations();
  } catch (e) {
    setStatus(e.message);
  } finally {
    $("#btn-generate").disabled = false;
  }
}

async function saveSummary() {
  if (!state.summary) return;
  $("#btn-save").disabled = true;
  try {
    state.summary = await api(`/api/conversations/${state.currentId}/summary`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(state.summary),
    });
    renderSummary();
    setStatus("已保存");
  } catch (e) {
    setStatus(e.message);
    $("#btn-save").disabled = false;
  }
}

$("#btn-generate").addEventListener("click", generateSummary);
$("#btn-save").addEventListener("click", saveSummary);
loadConversations().catch((e) => setStatus(e.message));
