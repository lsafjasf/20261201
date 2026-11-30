const $ = (sel) => document.querySelector(sel);

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || "请求失败");
  return data;
}

function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

function sourceBadges(sources) {
  const wrap = el("div", "sources");
  (sources || []).forEach((s) => wrap.appendChild(el("span", "source", s)));
  return wrap;
}

function renderItem(item) {
  const card = el("div", "item");
  if (item.locked) card.classList.add("locked");
  if (item.variants && item.variants.length) card.classList.add("has-conflict");

  const head = el("div", "item-head");
  if (item.locked) head.appendChild(el("span", "badge lock", "已锁定"));
  if (item.variants && item.variants.length)
    head.appendChild(el("span", "badge conflict", "存在冲突"));
  head.appendChild(el("span", "spacer"));

  const actions = el("div", "item-actions");
  const editBtn = el("button", "", "编辑");
  editBtn.onclick = () => startEdit(card, item);
  const lockBtn = el("button", "", item.locked ? "解锁" : "锁定");
  lockBtn.onclick = () => toggleLock(item);
  const histBtn = el("button", "", "历史");
  histBtn.onclick = () => showHistory(item);
  actions.append(editBtn, lockBtn, histBtn);
  head.appendChild(actions);
  card.appendChild(head);

  card.appendChild(el("p", "item-text", item.text));
  card.appendChild(sourceBadges(item.sources));

  if (item.variants && item.variants.length) {
    const box = el("div", "variants");
    box.appendChild(el("div", "variants-title", "冲突表述（并列保留，含来源）"));
    item.variants.forEach((v) => {
      const row = el("div", "variant");
      row.appendChild(el("p", "item-text", v.text));
      row.appendChild(sourceBadges(v.sources));
      box.appendChild(row);
    });
    card.appendChild(box);
  }
  return card;
}

function render(project) {
  $("#project-name").textContent = project.name;
  const groupsEl = $("#groups");
  groupsEl.innerHTML = "";
  project.groups.forEach((g) => {
    const section = el("section", "group");
    const title = el("h3", "group-title", g.label);
    title.appendChild(el("span", "count", g.items.length + " 条"));
    section.appendChild(title);
    if (!g.items.length) {
      section.appendChild(el("p", "empty-tip", "暂无内容"));
    }
    g.items.forEach((it) => section.appendChild(renderItem(it)));
    groupsEl.appendChild(section);
  });

  const ul = $("#versions");
  ul.innerHTML = "";
  [...project.versions].reverse().forEach((v) => {
    const li = el("li");
    li.appendChild(el("span", "vid", "v" + v.id));
    li.appendChild(el("span", "", v.note || v.reason));
    li.appendChild(el("span", "vtime", v.createdAt));
    ul.appendChild(li);
  });
}

async function loadProject() {
  render(await api("/api/project"));
}

function startEdit(card, item) {
  const textEl = card.querySelector(".item-text");
  const area = el("textarea", "edit-area");
  area.value = item.text;
  area.rows = 3;
  const save = el("button", "", "保存");
  const cancel = el("button", "ghost", "取消");
  save.onclick = async () => {
    render(await api(`/api/items/${item.id}/edit`, {
      method: "POST",
      body: JSON.stringify({ text: area.value }),
    }));
  };
  cancel.onclick = () => loadProject();
  const bar = el("div", "item-actions");
  bar.append(save, cancel);
  textEl.replaceWith(area);
  card.appendChild(bar);
  area.focus();
}

async function toggleLock(item) {
  render(await api(`/api/items/${item.id}/lock`, {
    method: "POST",
    body: JSON.stringify({ locked: !item.locked }),
  }));
}

function openModal(title) {
  $("#modal-title").textContent = title;
  $("#modal-body").innerHTML = "";
  $("#modal").classList.remove("hidden");
}

$("#modal-cancel").onclick = () => $("#modal").classList.add("hidden");
$("#modal").onclick = (e) => {
  if (e.target.id === "modal") $("#modal").classList.add("hidden");
};

async function showHistory(item) {
  const entries = await api(`/api/items/${item.id}/history`);
  openModal(`历史版本：${item.id}`);
  const body = $("#modal-body");
  if (!entries.length) {
    body.appendChild(el("p", "empty-tip", "暂无历史记录"));
    return;
  }
  [...entries].reverse().forEach((h) => {
    const box = el("div", "history-entry");
    box.appendChild(el("div", "meta", `v${h.versionId} · ${h.createdAt} · ${h.reason}`));
    box.appendChild(el("p", "text", h.text));
    if (h.variants && h.variants.length) {
      h.variants.forEach((v) => {
        const row = el("div", "variant");
        row.appendChild(el("p", "item-text", v.text));
        row.appendChild(sourceBadges(v.sources));
        box.appendChild(row);
      });
    }
    const restore = el("button", "", "恢复到此版本");
    restore.onclick = async () => {
      $("#modal").classList.add("hidden");
      render(await api(`/api/items/${item.id}/restore`, {
        method: "POST",
        body: JSON.stringify({ versionId: h.versionId }),
      }));
    };
    box.appendChild(restore);
    body.appendChild(box);
  });
}

function renderReport(report) {
  const box = $("#merge-report");
  box.innerHTML = "";
  box.classList.remove("hidden");
  const sections = [
    ["added", "新增", report.added],
    ["deduped", "去重合并", report.deduped],
    ["conflicted", "冲突并列", report.conflicted],
    ["skipped", "锁定跳过", report.skipped],
  ];
  let any = false;
  sections.forEach(([cls, label, list]) => {
    if (!list || !list.length) return;
    any = true;
    const line = el("div");
    line.appendChild(el("span", `tag ${cls}`, `${label} ${list.length} 条：`));
    line.appendChild(document.createTextNode(list.join("；")));
    box.appendChild(line);
  });
  if (!any) box.appendChild(el("div", "", "资料中没有可识别的陈述。"));
}

$("#merge-btn").onclick = async () => {
  const name = $("#material-name").value.trim();
  const text = $("#material-text").value;
  try {
    const res = await api("/api/materials", {
      method: "POST",
      body: JSON.stringify({ name, text }),
    });
    renderReport(res.report);
    render(res.project);
    $("#material-text").value = "";
  } catch (err) {
    alert(err.message);
  }
};

loadProject().catch((err) => alert(err.message));
