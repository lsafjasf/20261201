const $ = (id) => document.getElementById(id);

const SOURCE_LABEL = { opportunity: "商机", contact: "联系", task: "任务" };

let currentAccountId = null;
let currentBrief = null;

async function api(path, options) {
  const resp = await fetch(path, options);
  if (!resp.ok) {
    const body = await resp.json().catch(() => ({}));
    throw new Error(body.error || `请求失败 (${resp.status})`);
  }
  return resp.json();
}

function setStatus(msg) { $("status").textContent = msg || ""; }

async function loadAccounts() {
  const accounts = await api("/api/accounts");
  const select = $("accountSelect");
  select.innerHTML = "";
  for (const a of accounts) {
    const opt = document.createElement("option");
    opt.value = a.id;
    opt.textContent = `${a.name}（${a.tier} 级）`;
    select.appendChild(opt);
  }
  currentAccountId = accounts[0]?.id || null;
  if (currentAccountId) await selectAccount(currentAccountId);
}

async function selectAccount(id) {
  currentAccountId = id;
  currentBrief = null;
  setStatus("");
  const ctx = await api(`/api/accounts/${id}/context`);
  renderAccountMeta(ctx.account);
  renderContext(ctx);
  try {
    const brief = await api(`/api/accounts/${id}/brief`);
    renderBrief(brief);
  } catch {
    $("briefSection").classList.add("hidden");
    setStatus("该客户尚未生成简报，点击「生成简报」。");
  }
}

function renderAccountMeta(a) {
  const el = $("accountMeta");
  el.classList.remove("hidden");
  el.innerHTML = "";
  const fields = [["客户", a.name], ["行业", a.industry], ["等级", a.tier + " 级"], ["负责人", a.owner]];
  for (const [k, v] of fields) {
    const span = document.createElement("span");
    const strong = document.createElement("strong");
    strong.textContent = k + "：";
    span.appendChild(strong);
    span.appendChild(document.createTextNode(v));
    el.appendChild(span);
  }
}

function renderContext(ctx) {
  $("contextSection").classList.remove("hidden");
  const oppList = $("oppList");
  oppList.innerHTML = "";
  for (const o of ctx.opportunities || []) {
    oppList.appendChild(rawItem(o.id, `「${o.name}」 ${o.stage} · ¥${o.amount.toLocaleString()}`,
      `预计成交 ${o.closeDate}`));
  }
  const contactList = $("contactList");
  contactList.innerHTML = "";
  for (const c of ctx.contacts || []) {
    contactList.appendChild(rawItem(c.id, `${c.at} ${c.channel} · ${c.with}`, c.summary));
  }
  const taskList = $("taskList");
  taskList.innerHTML = "";
  const open = (ctx.tasks || []).filter((t) => !t.done);
  if (open.length === 0) taskList.appendChild(rawItem("", "无未完成任务", ""));
  for (const t of open) {
    taskList.appendChild(rawItem(t.id, t.title, `截止 ${t.due}`));
  }
}

function rawItem(id, main, sub) {
  const li = document.createElement("li");
  li.dataset.sourceId = id;
  const mainDiv = document.createElement("div");
  mainDiv.textContent = main;
  li.appendChild(mainDiv);
  if (sub) {
    const subDiv = document.createElement("div");
    subDiv.className = "sub";
    subDiv.textContent = sub;
    li.appendChild(subDiv);
  }
  return li;
}

function renderBrief(brief) {
  currentBrief = brief;
  $("briefSection").classList.remove("hidden");
  $("conclusionText").textContent = brief.conclusion;
  $("conclusionText").classList.remove("hidden");
  $("conclusionEditor").classList.add("hidden");
  $("editedBadge").classList.toggle("hidden", !brief.edited);
  $("generatedAt").textContent = "生成时间：" + new Date(brief.generatedAt).toLocaleString("zh-CN");
  renderItems();
}

function renderItems() {
  const list = $("itemList");
  list.innerHTML = "";
  for (const item of currentBrief.items) {
    list.appendChild(briefItem(item, true));
  }
  const pinned = currentBrief.items.filter((i) => i.pinned);
  const pinnedList = $("pinnedList");
  pinnedList.innerHTML = "";
  for (const item of pinned) {
    pinnedList.appendChild(briefItem(item, false));
  }
  $("pinnedEmpty").classList.toggle("hidden", pinned.length > 0);
}

function briefItem(item, withPinBtn) {
  const li = document.createElement("li");
  const tag = document.createElement("span");
  tag.className = "tag tag-" + item.sourceKind;
  tag.textContent = SOURCE_LABEL[item.sourceKind] || item.sourceKind;
  li.appendChild(tag);
  const text = document.createElement("span");
  text.className = "item-text";
  text.textContent = item.text;
  const src = document.createElement("span");
  src.className = "src";
  src.textContent = "来源: " + item.sourceId;
  src.title = "点击定位到原始记录";
  src.style.cursor = "pointer";
  src.addEventListener("click", () => scrollToSource(item.sourceId));
  text.appendChild(src);
  li.appendChild(text);
  if (withPinBtn) {
    const btn = document.createElement("button");
    btn.className = "pin-btn" + (item.pinned ? " pinned" : "");
    btn.textContent = item.pinned ? "★" : "☆";
    btn.title = item.pinned ? "取消收藏" : "收藏重点";
    btn.addEventListener("click", () => togglePin(item.id));
    li.appendChild(btn);
  }
  return li;
}

function scrollToSource(sourceId) {
  const el = document.querySelector(`[data-source-id="${sourceId}"]`);
  if (!el) return;
  el.scrollIntoView({ behavior: "smooth", block: "center" });
  el.style.background = "#fff8e1";
  setTimeout(() => { el.style.background = ""; }, 1500);
}

async function togglePin(itemId) {
  const brief = await api(`/api/accounts/${currentAccountId}/brief/pin`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ itemId }),
  });
  renderBrief(brief);
}

$("accountSelect").addEventListener("change", (e) => selectAccount(e.target.value));

$("generateBtn").addEventListener("click", async () => {
  if (!currentAccountId) return;
  setStatus("正在生成简报…");
  try {
    const brief = await api(`/api/accounts/${currentAccountId}/brief/generate`, { method: "POST" });
    renderBrief(brief);
    setStatus("简报已生成。");
  } catch (err) {
    setStatus(err.message);
  }
});

$("editConclusionBtn").addEventListener("click", () => {
  $("conclusionInput").value = currentBrief.conclusion;
  $("conclusionText").classList.add("hidden");
  $("conclusionEditor").classList.remove("hidden");
});

$("cancelConclusionBtn").addEventListener("click", () => {
  $("conclusionEditor").classList.add("hidden");
  $("conclusionText").classList.remove("hidden");
});

$("saveConclusionBtn").addEventListener("click", async () => {
  const conclusion = $("conclusionInput").value.trim();
  if (!conclusion) { setStatus("结论不能为空。"); return; }
  try {
    const brief = await api(`/api/accounts/${currentAccountId}/brief/conclusion`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ conclusion }),
    });
    renderBrief(brief);
    setStatus("结论已保存。");
  } catch (err) {
    setStatus(err.message);
  }
});

loadAccounts().catch((err) => setStatus(err.message));
