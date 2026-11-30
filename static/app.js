const state = {
  docs: [],
  doc: null,
  paragraphId: null,
  terms: [],
  explanations: {},
  currentTerm: null,
};

const $ = (sel) => document.querySelector(sel);

function setStatus(msg) {
  $("#status").textContent = msg;
  if (msg) setTimeout(() => { $("#status").textContent = ""; }, 4000);
}

async function api(path, options) {
  const res = await fetch(path, options);
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}

async function loadDocs() {
  state.docs = await api("/api/documents");
  const ul = $("#docs");
  ul.innerHTML = "";
  for (const d of state.docs) {
    const li = document.createElement("li");
    li.dataset.id = d.id;
    li.innerHTML = `<div>${d.project} · ${d.title}<span class="ver">v${d.version}</span></div>`;
    li.onclick = () => selectDoc(d.id);
    ul.appendChild(li);
  }
}

async function selectDoc(docId) {
  state.doc = await api(`/api/documents/${docId}`);
  state.paragraphId = null;
  state.terms = [];
  state.explanations = {};
  state.currentTerm = null;
  document.querySelectorAll("#docs li").forEach((li) =>
    li.classList.toggle("active", li.dataset.id === docId));
  renderReader();
  renderPanel();
}

function renderReader() {
  const doc = state.doc;
  $("#doc-title").textContent = doc
    ? `${doc.project} / ${doc.title}（版本 v${doc.version}）`
    : "请选择左侧资料";
  const box = $("#chapters");
  box.innerHTML = "";
  if (!doc) return;
  for (const ch of doc.chapters) {
    const h = document.createElement("div");
    h.className = "chapter-title";
    h.textContent = ch.title;
    box.appendChild(h);
    for (const p of ch.paragraphs) {
      box.appendChild(renderParagraph(doc, ch, p));
    }
  }
}

function renderParagraph(doc, ch, p) {
  const div = document.createElement("div");
  div.className = "paragraph" + (state.paragraphId === p.id ? " active" : "");
  const meta = document.createElement("div");
  meta.className = "pmeta";
  meta.textContent = `${ch.title} · ${p.id}`;
  const editBtn = document.createElement("button");
  editBtn.className = "edit-btn";
  editBtn.textContent = "编辑（版本+1）";
  editBtn.onclick = (ev) => { ev.stopPropagation(); editParagraph(doc, p, div); };
  meta.appendChild(editBtn);
  div.appendChild(meta);
  const body = document.createElement("div");
  body.innerHTML = highlightTerms(p.text);
  body.querySelectorAll(".term").forEach((el) => {
    el.onclick = (ev) => {
      ev.stopPropagation();
      selectParagraph(p.id).then(() => explainTerm(el.dataset.term));
    };
  });
  div.appendChild(body);
  div.onclick = () => selectParagraph(p.id);
  return div;
}

// 切换段落：重新向服务端请求该段落的上下文（术语 + 已有解释）。
async function selectParagraph(paragraphId) {
  if (state.paragraphId === paragraphId && state.currentTerm) return;
  state.paragraphId = paragraphId;
  state.currentTerm = null;
  const ctx = await api(`/api/context?docId=${state.doc.id}&paragraphId=${paragraphId}`);
  state.terms = ctx.terms || [];
  state.explanations = ctx.explanations || {};
  renderReader();
  renderPanel();
}

async function explainTerm(term, regenerate = false) {
  state.currentTerm = term;
  const res = await api("/api/explain", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      docId: state.doc.id,
      paragraphId: state.paragraphId,
      term,
      regenerate,
    }),
  });
  state.explanations[term] = res.allForTerm || [];
  if (res.skipped) setStatus(res.reason);
  else if (res.cached) setStatus("已命中缓存解释");
  else setStatus(`已生成「${term}」的解释`);
  renderPanel();
}

async function togglePin(exp) {
  await api(`/api/explanations/${exp.id}/pin`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ pinned: !exp.pinned }),
  });
  setStatus(exp.pinned ? "已取消固定" : "已固定，重新生成不会覆盖");
  await refreshTermExplanations();
}

async function refreshTermExplanations() {
  if (!state.paragraphId) return;
  const ctx = await api(`/api/context?docId=${state.doc.id}&paragraphId=${state.paragraphId}`);
  state.terms = ctx.terms || [];
  state.explanations = ctx.explanations || {};
  renderPanel();
}

async function editParagraph(doc, p, div) {
  const textarea = document.createElement("textarea");
  textarea.className = "edit-area";
  textarea.value = p.text;
  const save = document.createElement("button");
  save.textContent = "保存（版本+1，旧解释标记过期）";
  const cancel = document.createElement("button");
  cancel.textContent = "取消";
  save.onclick = async (ev) => {
    ev.stopPropagation();
    const res = await api("/api/paragraphs", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ docId: doc.id, paragraphId: p.id, text: textarea.value }),
    });
    setStatus(`资料已更新到 v${res.newVersion}，${res.staleCount} 条旧解释标记为过期`);
    await loadDocs();
    const keepP = state.paragraphId;
    state.doc = await api(`/api/documents/${doc.id}`);
    state.paragraphId = null;
    renderReader();
    if (keepP) await selectParagraph(keepP);
    else renderPanel();
  };
  cancel.onclick = (ev) => { ev.stopPropagation(); renderReader(); };
  div.innerHTML = "";
  div.appendChild(textarea);
  div.appendChild(save);
  div.appendChild(cancel);
}

function renderPanel() {
  const body = $("#panel-body");
  const ctx = $("#panel-context");
  body.innerHTML = "";
  if (!state.paragraphId) {
    $("#panel-title").textContent = "术语解释";
    ctx.textContent = "";
    body.innerHTML = '<p class="hint">点击段落选中上下文，再点击段落中的术语查看解释。</p>';
    return;
  }
  ctx.textContent = `当前上下文：${state.doc.title} / 段落 ${state.paragraphId}（v${state.doc.version}）`;
  if (!state.currentTerm) {
    $("#panel-title").textContent = "术语解释";
    if (state.terms.length === 0) {
      body.innerHTML = '<p class="hint">当前段落未识别到术语。</p>';
      return;
    }
    const tip = document.createElement("p");
    tip.className = "hint";
    tip.textContent = "当前段落术语：" + state.terms.join("、") + "（点击段落中高亮术语查看解释）";
    body.appendChild(tip);
    return;
  }
  const term = state.currentTerm;
  $("#panel-title").textContent = `术语：${term}`;
  const list = state.explanations[term] || [];
  if (list.length === 0) {
    body.innerHTML = '<p class="hint">暂无解释。</p>';
    return;
  }
  const title = document.createElement("div");
  title.className = "term-group-title";
  title.textContent = `「${term}」在不同项目/章节下的解释（分别展示定义与来源）：`;
  body.appendChild(title);
  for (const exp of list) {
    body.appendChild(renderExpCard(exp));
  }
}

function renderExpCard(exp) {
  const card = document.createElement("div");
  card.className = "exp-card" + (exp.stale ? " stale" : "");
  const badges = document.createElement("div");
  if (exp.paragraphId === state.paragraphId) {
    badges.innerHTML += '<span class="badge current">当前段落</span>';
  }
  if (exp.stale) badges.innerHTML += '<span class="badge stale">已过期</span>';
  if (exp.pinned) badges.innerHTML += '<span class="badge pinned">已固定</span>';
  card.appendChild(badges);
  const def = document.createElement("div");
  def.className = "def";
  def.textContent = exp.definition;
  card.appendChild(def);
  const src = document.createElement("div");
  src.className = "src";
  src.textContent = `来源：${exp.source} · 资料版本 v${exp.docVersion}`;
  card.appendChild(src);
  const actions = document.createElement("div");
  actions.className = "exp-actions";
  const pinBtn = document.createElement("button");
  pinBtn.textContent = exp.pinned ? "取消固定" : "固定";
  pinBtn.onclick = () => togglePin(exp);
  actions.appendChild(pinBtn);
  if (exp.paragraphId === state.paragraphId && !exp.pinned) {
    const regen = document.createElement("button");
    regen.textContent = exp.stale ? "重新生成（替换过期解释）" : "重新生成";
    regen.onclick = () => explainTerm(exp.term, true);
    actions.appendChild(regen);
  }
  card.appendChild(actions);
  return card;
}

loadDocs();

function highlightTerms(text) {
  let html = text;
  const known = ["向量", "召回", "快照", "索引", "缓存"];
  for (const t of known) {
    html = html.split(t).join(`<span class="term" data-term="${t}">${t}</span>`);
  }
  return html;
}
