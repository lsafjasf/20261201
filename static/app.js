const $ = (id) => document.getElementById(id);

async function api(path, method, body) {
  const opts = { method: method || "GET" };
  if (body !== undefined) {
    opts.headers = { "Content-Type": "application/json" };
    opts.body = JSON.stringify(body);
  }
  const res = await fetch(path, opts);
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}

function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[c]));
}

function fmtTime(t) {
  return new Date(t).toLocaleString("zh-CN", { hour12: false });
}

async function loadAll() {
  const [state, trans] = await Promise.all([
    api("/api/state"),
    api("/api/transcript"),
  ]);
  $("transcript").value = trans.transcript;
  renderItems(state.items || []);
  renderPending(state.pending || []);
  renderVersions(state.versions || []);
}

function renderItems(items) {
  const tbody = $("itemsTable").querySelector("tbody");
  tbody.innerHTML = "";
  const active = items.filter((it) => !it.removed);
  $("noItems").hidden = active.length > 0;
  for (const it of items) {
    const tr = document.createElement("tr");
    if (it.removed) tr.className = "removed";
    const aConf = it.assigneeConfirmed ? '<span class="confirmed">已确认</span>' : "";
    const dConf = it.dueConfirmed ? '<span class="confirmed">已确认</span>' : "";
    tr.innerHTML =
      `<td>${esc(it.text)}</td>` +
      `<td>${esc(it.assignee) || "—"}${aConf}</td>` +
      `<td>${esc(it.dueDate) || "—"}${dConf}</td>` +
      `<td>${(it.sources || []).join(", ") || "—"}</td>` +
      `<td></td>`;
    const ops = tr.lastElementChild;
    if (!it.removed) {
      const ba = document.createElement("button");
      ba.className = "small";
      ba.textContent = "确认负责人";
      ba.onclick = () => confirmField(it, "assignee");
      const bd = document.createElement("button");
      bd.className = "small";
      bd.textContent = "确认截止日期";
      bd.onclick = () => confirmField(it, "dueDate");
      ops.append(ba, " ", bd);
    }
    tbody.appendChild(tr);
  }
}

async function confirmField(item, field) {
  const label = field === "assignee" ? "负责人" : "截止日期";
  const cur = field === "assignee" ? item.assignee : item.dueDate;
  const val = prompt(`确认${label}（修改后同样视为人工确认）：`, cur || "");
  if (val === null) return;
  await api(`/api/items/${item.id}/confirm`, "POST", { [field]: val });
  await loadAll();
}

function renderPending(list) {
  $("pendingCard").hidden = list.length === 0;
  const ul = $("pendingList");
  ul.innerHTML = "";
  for (const c of list) {
    const li = document.createElement("li");
    const fieldLabel = c.field === "assignee" ? "负责人" : "截止日期";
    li.innerHTML =
      `<span class="grow"><strong>${esc(c.itemText)}</strong> 的${fieldLabel}：` +
      `<span class="old">${esc(c.current) || "空"}</span> → ` +
      `<span class="new">${esc(c.incoming)}</span>（来自版本 v${c.versionId}）</span>`;
    const ok = document.createElement("button");
    ok.className = "small";
    ok.textContent = "接受提取值";
    ok.onclick = () => resolveConflict(c.id, true);
    const no = document.createElement("button");
    no.className = "small";
    no.textContent = "保留人工值";
    no.onclick = () => resolveConflict(c.id, false);
    li.append(ok, no);
    ul.appendChild(li);
  }
}

async function resolveConflict(id, accept) {
  await api(`/api/pending/${id}/resolve`, "POST", { accept });
  await loadAll();
}

function itemLine(it) {
  const parts = [esc(it.text)];
  if (it.assignee) parts.push("@" + esc(it.assignee));
  if (it.dueDate) parts.push(esc(it.dueDate));
  return parts.join(" ");
}

function renderDiff(diff, prefix) {
  const added = $(prefix + "Added");
  const deleted = $(prefix + "Deleted");
  const rewritten = $(prefix + "Rewritten");
  added.innerHTML = "";
  deleted.innerHTML = "";
  rewritten.innerHTML = "";
  for (const it of diff.added || []) {
    const li = document.createElement("li");
    li.innerHTML = itemLine(it);
    added.appendChild(li);
  }
  for (const it of diff.deleted || []) {
    const li = document.createElement("li");
    li.innerHTML = itemLine(it);
    deleted.appendChild(li);
  }
  for (const rw of diff.rewritten || []) {
    const li = document.createElement("li");
    li.innerHTML = (rw.changes || [])
      .map((c) => {
        const label = { text: "内容", assignee: "负责人", dueDate: "截止日期" }[c.field] || c.field;
        return `<div>${label}：<span class="old">${esc(c.old) || "空"}</span> → <span class="new">${esc(c.new)}</span></div>`;
      })
      .join("");
    rewritten.appendChild(li);
  }
  for (const [el, name] of [[added, "新增"], [deleted, "删除"], [rewritten, "改写"]]) {
    if (!el.children.length) {
      const li = document.createElement("li");
      li.className = "change";
      li.textContent = "无";
      el.appendChild(li);
    }
  }
}

function renderVersions(versions) {
  const ul = $("versionsList");
  ul.innerHTML = "";
  if (!versions.length) {
    ul.innerHTML = '<li class="change">暂无版本，点击"重新提取"生成首个版本。</li>';
    return;
  }
  for (const v of [...versions].reverse()) {
    const li = document.createElement("li");
    const d = v.diff || {};
    li.innerHTML =
      `<a data-v="${v.id}">v${v.id}</a> · ${fmtTime(v.createdAt)} · ` +
      `新增 ${(d.added || []).length} / 删除 ${(d.deleted || []).length} / ` +
      `改写 ${(d.rewritten || []).length} / 冲突 ${v.conflicts || 0}`;
    li.querySelector("a").onclick = () => showVersion(v.id);
    ul.appendChild(li);
  }
}

async function showVersion(id) {
  const v = await api(`/api/versions/${id}`);
  $("versionDetail").hidden = false;
  $("versionTitle").textContent = `版本 v${v.id} · ${fmtTime(v.createdAt)}`;
  renderDiff(v.diff || {}, "v");
  const tbody = $("versionItems").querySelector("tbody");
  tbody.innerHTML = "";
  for (const it of (v.items || []).filter((x) => !x.removed)) {
    const tr = document.createElement("tr");
    tr.innerHTML =
      `<td>${esc(it.text)}</td><td>${esc(it.assignee) || "—"}</td>` +
      `<td>${esc(it.dueDate) || "—"}</td><td>${(it.sources || []).join(", ") || "—"}</td>`;
    tbody.appendChild(tr);
  }
}

$("saveTranscript").onclick = async () => {
  await api("/api/transcript", "PUT", { transcript: $("transcript").value });
  $("extractMsg").textContent = "转写稿已保存";
};

$("runExtract").onclick = async () => {
  await api("/api/transcript", "PUT", { transcript: $("transcript").value });
  const res = await api("/api/extract", "POST");
  const v = res.version;
  $("diffCard").hidden = false;
  $("diffVer").textContent = "v" + v.id;
  renderDiff(v.diff || {}, "diff");
  const n = (res.conflicts || []).length;
  $("extractMsg").textContent = n > 0 ? `已保存版本 v${v.id}，产生 ${n} 条待确认冲突` : `已保存版本 v${v.id}`;
  await loadAll();
};

loadAll().catch((e) => alert("加载失败: " + e.message));
