const $ = (id) => document.getElementById(id);
const state = { tree: null, clarifications: {}, blocked: false, unknown: [] };

const FIELD_LABEL = { date: "日期", tag: "标签", author: "作者" };
const OPS = {
  date: { after: "之后", before: "之前", on: "当天", between: "区间" },
  tag: { contains: "包含" },
  author: { equals: "是" },
};

async function api(path, method, body) {
  const res = await fetch(path, {
    method,
    headers: { "Content-Type": "application/json" },
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || ("HTTP " + res.status));
  return data;
}

function toast(msg) {
  const el = $("toast");
  el.textContent = msg;
  el.classList.remove("hidden");
  setTimeout(() => el.classList.add("hidden"), 2400);
}

async function doParse() {
  const query = $("query").value.trim();
  if (!query) return;
  try {
    const data = await api("/api/parse", "POST", {
      query, clarifications: state.clarifications,
    });
    state.tree = data.tree;
    state.blocked = data.blocked;
    state.unknown = data.unknown_fields || [];
    renderAmbiguities(data.ambiguities || []);
    renderTree();
    showEstimate(data);
  } catch (e) { toast(e.message); }
}

function renderAmbiguities(ambs) {
  const card = $("amb-card"), box = $("ambiguities");
  box.innerHTML = "";
  card.classList.toggle("hidden", ambs.length === 0);
  for (const amb of ambs) {
    const div = document.createElement("div");
    div.className = "amb-item";
    const q = document.createElement("div");
    q.className = "q";
    q.textContent = amb.question;
    div.appendChild(q);
    for (const opt of amb.options) {
      const label = document.createElement("label");
      const radio = document.createElement("input");
      radio.type = "radio";
      radio.name = amb.id;
      radio.checked = state.clarifications[amb.id] === opt.value;
      radio.onchange = () => {
        state.clarifications[amb.id] = opt.value;
        doParse();
      };
      label.appendChild(radio);
      label.appendChild(document.createTextNode(" " + opt.label));
      div.appendChild(label);
    }
    box.appendChild(div);
  }
}

function showEstimate(data) {
  $("tree-card").classList.remove("hidden");
  const warn = $("unknown-warning");
  if (data.blocked || state.blocked) {
    const fields = (data.unknown_fields || state.unknown).join("、");
    warn.textContent = "存在未识别字段：" + fields + "。已停止应用，请先在条件树中修正。";
    warn.classList.remove("hidden");
    $("estimate").textContent = "预计范围：不可用（已阻止）";
    $("btn-apply").disabled = true;
    $("btn-save").disabled = true;
  } else {
    warn.classList.add("hidden");
    $("estimate").textContent = "预计范围：" + data.estimate + " / " + data.total + " 条";
    $("btn-apply").disabled = false;
    $("btn-save").disabled = false;
  }
}

async function refreshEstimate() {
  if (!state.tree) return;
  try {
    const data = await api("/api/estimate", "POST", { tree: state.tree });
    state.blocked = data.blocked;
    if (data.unknown_fields) state.unknown = data.unknown_fields;
    showEstimate(data);
  } catch (e) { toast(e.message); }
}

function renderTree() {
  const box = $("tree");
  box.innerHTML = "";
  box.appendChild(renderNode(state.tree, null));
}

function renderNode(node, parent) {
  if (node.type === "group") return renderGroup(node, parent);
  return renderCondition(node, parent);
}

function removeChild(parent, node) {
  if (!parent) { state.tree = null; renderTree(); return; }
  parent.children = parent.children.filter((c) => c !== node);
  renderTree();
  refreshEstimate();
}

function renderGroup(node, parent) {
  const div = document.createElement("div");
  div.className = "node group";
  const head = document.createElement("div");
  head.className = "group-head";

  const opSel = document.createElement("select");
  for (const op of ["and", "or"]) {
    const o = document.createElement("option");
    o.value = op; o.textContent = op === "and" ? "并且" : "或者";
    opSel.appendChild(o);
  }
  opSel.value = node.op;
  opSel.onchange = () => { node.op = opSel.value; refreshEstimate(); };
  head.appendChild(opSel);
  head.appendChild(negateToggle(node));

  const addCond = smallBtn("+ 条件", () => {
    node.children.push({ type: "condition", field: "tag", op: "contains", value: "" });
    renderTree(); refreshEstimate();
  });
  const addGroup = smallBtn("+ 子组", () => {
    node.children.push({ type: "group", op: "and", children: [] });
    renderTree(); refreshEstimate();
  });
  head.appendChild(addCond);
  head.appendChild(addGroup);
  if (parent) head.appendChild(smallBtn("删除该组", () => removeChild(parent, node), "danger"));
  div.appendChild(head);

  for (const child of node.children) div.appendChild(renderNode(child, node));
  return div;
}

function renderCondition(node, parent) {
  const div = document.createElement("div");
  const known = FIELD_LABEL[node.field] !== undefined;
  div.className = "node cond" + (known ? "" : " unknown");

  const fieldSel = document.createElement("select");
  for (const f of ["date", "tag", "author"]) {
    const o = document.createElement("option");
    o.value = f; o.textContent = FIELD_LABEL[f];
    fieldSel.appendChild(o);
  }
  if (!known) {
    const o = document.createElement("option");
    o.value = node.field; o.textContent = "未识别: " + node.field;
    fieldSel.appendChild(o);
  }
  fieldSel.value = node.field;
  fieldSel.onchange = () => {
    node.field = fieldSel.value;
    node.op = Object.keys(OPS[node.field])[0];
    renderTree(); refreshEstimate();
  };
  div.appendChild(fieldSel);

  if (known) {
    const opSel = document.createElement("select");
    for (const [op, label] of Object.entries(OPS[node.field])) {
      const o = document.createElement("option");
      o.value = op; o.textContent = label;
      opSel.appendChild(o);
    }
    opSel.value = node.op;
    opSel.onchange = () => { node.op = opSel.value; renderTree(); refreshEstimate(); };
    div.appendChild(opSel);
  }

  const val = document.createElement("input");
  val.value = node.value || "";
  val.placeholder = "值";
  val.onchange = () => { node.value = val.value; refreshEstimate(); };
  div.appendChild(val);

  if (node.field === "date" && node.op === "between") {
    const to = document.createElement("input");
    to.value = node.value_to || "";
    to.placeholder = "至";
    to.onchange = () => { node.value_to = to.value; refreshEstimate(); };
    div.appendChild(to);
  }

  div.appendChild(negateToggle(node));
  if (parent) div.appendChild(smallBtn("删除", () => removeChild(parent, node), "danger"));
  return div;
}

function negateToggle(node) {
  const btn = smallBtn(node.negated ? "已否定" : "否定", () => {
    node.negated = !node.negated;
    renderTree(); refreshEstimate();
  }, "ghost");
  if (node.negated) btn.classList.add("neg-badge");
  btn.title = "否定仅作用于本条件/本组";
  return btn;
}

function smallBtn(text, onclick, cls) {
  const b = document.createElement("button");
  b.textContent = text;
  b.className = "small" + (cls ? " " + cls : "");
  b.onclick = onclick;
  return b;
}

async function applyFilter() {
  if (!state.tree) return;
  try {
    const data = await api("/api/apply", "POST", { tree: state.tree });
    renderResults(data.documents || [], data.count);
  } catch (e) { toast(e.message); }
}

function renderResults(docs, count) {
  $("result-card").classList.remove("hidden");
  $("result-count").textContent = "（" + count + " 条）";
  const tbody = $("results").querySelector("tbody");
  tbody.innerHTML = "";
  for (const d of docs) tbody.appendChild(docRow(d));
}

function docRow(d) {
  const tr = document.createElement("tr");
  for (const cell of [d.title, d.author, (d.tags || []).join(", "), d.date]) {
    const td = document.createElement("td");
    td.textContent = cell;
    tr.appendChild(td);
  }
  return tr;
}

async function saveFilter() {
  const name = prompt("筛选名称：");
  if (!name) return;
  try {
    const f = await api("/api/filters", "POST", {
      name, query: $("query").value.trim(), tree: state.tree,
    });
    toast("已保存，共享链接: " + location.origin + "/?share=" + f.share_token);
    loadSaved();
  } catch (e) { toast(e.message); }
}

async function loadSaved() {
  const data = await api("/api/filters", "GET");
  const ul = $("saved-list");
  ul.innerHTML = "";
  for (const f of data.filters || []) {
    const li = document.createElement("li");
    const name = document.createElement("span");
    name.textContent = f.name;
    const meta = document.createElement("span");
    meta.className = "meta";
    meta.textContent = "命中 " + f.last_count + " 条 · 重算于 " +
      new Date(f.computed_at).toLocaleString();
    const spacer = document.createElement("span");
    spacer.className = "spacer";
    const share = smallBtn("复制共享链接", () => {
      navigator.clipboard.writeText(location.origin + "/?share=" + f.share_token);
      toast("共享链接已复制");
    }, "ghost");
    const del = smallBtn("删除", async () => {
      await api("/api/filters/" + f.id, "DELETE");
      loadSaved();
    }, "danger");
    li.append(name, meta, spacer, share, del);
    ul.appendChild(li);
  }
}

async function loadDocs() {
  const data = await api("/api/documents", "GET");
  const docs = data.documents || [];
  $("doc-total").textContent = "（" + docs.length + " 条）";
  const tbody = $("docs").querySelector("tbody");
  tbody.innerHTML = "";
  for (const d of docs) tbody.appendChild(docRow(d));
}

async function addDoc() {
  const tags = $("doc-tags").value.split(/[,，]/).map((s) => s.trim()).filter(Boolean);
  try {
    await api("/api/documents", "POST", {
      title: $("doc-title").value.trim(),
      author: $("doc-author").value.trim(),
      tags,
      date: $("doc-date").value,
    });
    toast("已添加，保存的筛选已重算");
    loadDocs();
    loadSaved();
    refreshEstimate();
  } catch (e) { toast(e.message); }
}

async function loadShared(token) {
  try {
    const data = await api("/api/shared/" + token, "GET");
    $("query").value = data.filter.query || "";
    state.tree = data.filter.tree;
    renderTree();
    showEstimate({ blocked: false, estimate: data.count, total: data.count });
    renderResults(data.documents || [], data.count);
    toast("已加载共享筛选：" + data.filter.name);
  } catch (e) { toast(e.message); }
}

$("btn-parse").onclick = () => { state.clarifications = {}; doParse(); };
$("query").addEventListener("keydown", (e) => {
  if (e.key === "Enter") { state.clarifications = {}; doParse(); }
});
$("btn-apply").onclick = applyFilter;
$("btn-save").onclick = saveFilter;
$("btn-add-doc").onclick = addDoc;

const shareToken = new URLSearchParams(location.search).get("share");
if (shareToken) loadShared(shareToken);
loadSaved();
loadDocs();
