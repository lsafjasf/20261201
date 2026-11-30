const KIND_LABELS = { summary: "摘要", social: "社媒帖", email: "邮件导语" };
const state = { docs: [], doc: null, variants: [] };

const $ = (id) => document.getElementById(id);

async function api(path, opts = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...opts,
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error || res.statusText);
  }
  return res.json();
}

let toastTimer;
function toast(msg) {
  const el = $("toast");
  el.textContent = msg;
  el.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => (el.hidden = true), 3000);
}

async function loadDocs() {
  state.docs = await api("/api/documents");
  renderDocList();
}

function renderDocList() {
  const ul = $("docList");
  ul.innerHTML = "";
  for (const d of state.docs) {
    const li = document.createElement("li");
    li.textContent = d.title || "(无标题)";
    if (state.doc && d.id === state.doc.id) li.className = "active";
    li.onclick = () => selectDoc(d.id);
    ul.appendChild(li);
  }
}

async function selectDoc(id) {
  state.doc = await api(`/api/documents/${id}`);
  state.variants = await api(`/api/documents/${id}/variants`);
  renderDocList();
  renderDoc();
}

function renderDoc() {
  const d = state.doc;
  $("emptyState").hidden = true;
  $("docView").hidden = false;
  $("srcVer").textContent = `v${d.version}`;
  $("docTitle").value = d.title;
  $("docContent").value = d.content;
  $("srcFacts").innerHTML = d.facts.length
    ? `<b>共用事实:</b> ${d.facts.map(escapeHtml).join(" · ")}`
    : "未抽取到共用事实";
  renderVariants();
}

function renderVariants() {
  const box = $("variants");
  box.innerHTML = "";
  if (!state.variants.length) {
    box.innerHTML = '<div class="panel hint">尚未生成变体,点击「生成/再生成全部变体」。</div>';
    return;
  }
  for (const v of state.variants) {
    const panel = document.createElement("div");
    panel.className = "panel";
    const badge = v.stale
      ? '<span class="tag stale">已过期</span>'
      : '<span class="tag fresh">与来源一致</span>';
    panel.innerHTML = `
      <div class="variant-head">
        <h3>${KIND_LABELS[v.kind] || v.kind}</h3>
        ${badge}
        <span class="tag">基于来源 v${v.sourceVer}</span>
      </div>
      ${v.stale ? `<div class="stale-reason">⚠ ${escapeHtml(v.staleReason || "")}</div>` : ""}
      <textarea rows="5" id="ta-${v.id}">${escapeHtml(v.content)}</textarea>
      <div class="variant-actions">
        <button class="primary" data-act="save">保存编辑(生成新版本)</button>
        <button data-act="history">版本历史 / 对比</button>
        <button class="danger" data-act="del">删除此变体</button>
      </div>`;
    panel.querySelector('[data-act="save"]').onclick = () => saveVariant(v.id);
    panel.querySelector('[data-act="history"]').onclick = () => openVersions(v);
    panel.querySelector('[data-act="del"]').onclick = () => deleteVariant(v);
    box.appendChild(panel);
  }
}

function escapeHtml(s) {
  return String(s).replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

async function saveVariant(id) {
  const content = $(`ta-${id}`).value;
  await api(`/api/variants/${id}`, { method: "PUT", body: JSON.stringify({ content }) });
  toast("已保存为新版本");
  await selectDoc(state.doc.id);
}

async function deleteVariant(v) {
  if (!confirm(`删除「${KIND_LABELS[v.kind]}」?来源与其他变体不受影响。`)) return;
  await api(`/api/variants/${v.id}`, { method: "DELETE" });
  toast("变体已删除,来源与其他产物未受影响");
  await selectDoc(state.doc.id);
}

// --- Version history, rollback & compare ---

let vmVariant = null;
let vmVersions = [];

async function openVersions(v) {
  vmVariant = v;
  vmVersions = await api(`/api/variants/${v.id}/versions`);
  $("vmTitle").textContent = `${KIND_LABELS[v.kind]} · 版本历史`;
  $("diffOut").innerHTML = "";
  renderVersionList();
  $("versionModal").hidden = false;
}

function renderVersionList() {
  const ul = $("versionList");
  ul.innerHTML = "";
  for (const ver of [...vmVersions].reverse()) {
    const li = document.createElement("li");
    const isCurrent = ver.id === vmVariant.currentVerId;
    li.innerHTML = `
      <label><input type="checkbox" data-vid="${ver.id}"> v${ver.number}</label>
      ${isCurrent ? '<span class="tag fresh">当前</span>' : ""}
      <div class="meta">${escapeHtml(ver.note)} · ${new Date(ver.createdAt).toLocaleString()}</div>
      <button data-act="rollback">回滚到此版本</button>`;
    li.querySelector('[data-act="rollback"]').onclick = () => rollback(ver);
    li.querySelector("input").onchange = renderDiff;
    ul.appendChild(li);
  }
}

async function rollback(ver) {
  if (!confirm(`回滚「${KIND_LABELS[vmVariant.kind]}」到 v${ver.number}?将生成一个关联的新版本。`)) return;
  await api(`/api/variants/${vmVariant.id}/rollback`, {
    method: "POST",
    body: JSON.stringify({ versionId: ver.id }),
  });
  toast(`已回滚到 v${ver.number}(生成新版本)`);
  $("versionModal").hidden = true;
  await selectDoc(state.doc.id);
}

function renderDiff() {
  const checked = [...document.querySelectorAll('#versionList input:checked')]
    .map((c) => c.dataset.vid);
  const out = $("diffOut");
  if (checked.length !== 2) {
    out.innerHTML = '<span class="hint">勾选两个版本进行对比。</span>';
    return;
  }
  const [a, b] = checked.map((id) => vmVersions.find((v) => v.id === id));
  out.innerHTML = lineDiff(a.content, b.content)
    .map(([op, line]) => {
      const cls = op === "+" ? "diff-add" : op === "-" ? "diff-del" : "";
      const txt = document.createElement("span");
      txt.className = cls;
      txt.textContent = `${op} ${line}\n`;
      return txt.outerHTML;
    })
    .join("");
}

// lineDiff is a simple LCS-based line diff returning [op, line] pairs.
function lineDiff(a, b) {
  const al = a.split("\n"), bl = b.split("\n");
  const m = al.length, n = bl.length;
  const dp = Array.from({ length: m + 1 }, () => new Array(n + 1).fill(0));
  for (let i = m - 1; i >= 0; i--)
    for (let j = n - 1; j >= 0; j--)
      dp[i][j] = al[i] === bl[j] ? dp[i + 1][j + 1] + 1 : Math.max(dp[i + 1][j], dp[i][j + 1]);
  const out = [];
  let i = 0, j = 0;
  while (i < m && j < n) {
    if (al[i] === bl[j]) { out.push([" ", al[i]]); i++; j++; }
    else if (dp[i + 1][j] >= dp[i][j + 1]) { out.push(["-", al[i]]); i++; }
    else { out.push(["+", bl[j]]); j++; }
  }
  while (i < m) out.push(["-", al[i++]]);
  while (j < n) out.push(["+", bl[j++]]);
  return out;
}

// --- Source document actions ---

$("newDocBtn").onclick = async () => {
  const title = prompt("文档标题:", "未命名文档");
  if (title === null) return;
  const d = await api("/api/documents", {
    method: "POST",
    body: JSON.stringify({ title, content: "" }),
  });
  await loadDocs();
  await selectDoc(d.id);
};

$("saveDocBtn").onclick = async () => {
  const res = await api(`/api/documents/${state.doc.id}`, {
    method: "PUT",
    body: JSON.stringify({ title: $("docTitle").value, content: $("docContent").value }),
  });
  state.doc = res.document;
  state.variants = await api(`/api/documents/${state.doc.id}/variants`);
  const staleCount = state.variants.filter((v) => v.stale).length;
  toast(staleCount > 0 ? `来源已更新为 v${state.doc.version},${staleCount} 个变体已标记过期` : "来源已保存");
  renderDocList();
  renderDoc();
};

$("genBtn").onclick = async () => {
  await api(`/api/documents/${state.doc.id}/generate`, { method: "POST" });
  toast("已用本地 mock 模型生成/更新全部变体");
  await selectDoc(state.doc.id);
};

$("delDocBtn").onclick = async () => {
  if (!confirm("删除整个文档及其所有变体?")) return;
  await api(`/api/documents/${state.doc.id}`, { method: "DELETE" });
  state.doc = null;
  state.variants = [];
  $("docView").hidden = true;
  $("emptyState").hidden = false;
  await loadDocs();
};

$("vmClose").onclick = () => ($("versionModal").hidden = true);

loadDocs();
