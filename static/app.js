const $ = (sel) => document.querySelector(sel);

async function api(path, method, body) {
  const opts = { method: method || "GET" };
  if (body !== undefined) {
    opts.headers = { "Content-Type": "application/json" };
    opts.body = JSON.stringify(body);
  }
  const res = await fetch(path, opts);
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || ("HTTP " + res.status));
  return data;
}

async function refresh() {
  const [state, history] = await Promise.all([
    api("/api/state"),
    api("/api/history"),
  ]);
  renderMeta(state);
  renderGroups(state.groups);
  renderHistory(history);
}

function renderMeta(state) {
  $("#meta").textContent =
    `版本 v${state.version} · 已导入批次 ${state.batch} · 问题总数 ${state.questions}` +
    (state.updatedAt ? ` · 更新于 ${state.updatedAt}` : "");
}

function kindLabel(kind) {
  return kind === "topic" ? "主题" : "候选组";
}

function renderGroups(groups) {
  const box = $("#groups");
  box.innerHTML = "";
  if (!groups.length) {
    box.innerHTML = '<p class="hint">还没有分组，先导入一批问题。</p>';
    return;
  }
  groups.sort((a, b) => a.id.localeCompare(b.id, undefined, { numeric: true }));
  for (const g of groups) {
    const el = document.createElement("div");
    el.className = "group";

    const head = document.createElement("div");
    head.className = "group-head";

    const check = document.createElement("input");
    check.type = "checkbox";
    check.dataset.gid = g.id;
    check.addEventListener("change", updateMergeBtn);
    head.appendChild(check);

    const name = document.createElement("span");
    name.className = "group-name";
    name.textContent = g.name;
    head.appendChild(name);

    const badge = document.createElement("span");
    badge.className = "badge " + g.kind;
    badge.textContent = kindLabel(g.kind);
    head.appendChild(badge);

    if (g.nameManual) {
      const manual = document.createElement("span");
      manual.className = "badge manual";
      manual.textContent = "人工命名";
      head.appendChild(manual);
    }

    const count = document.createElement("span");
    count.className = "count";
    count.textContent = `${g.id} · ${g.count} 条`;
    head.appendChild(count);

    const actions = document.createElement("div");
    actions.className = "group-actions";

    const renameBtn = document.createElement("button");
    renameBtn.className = "secondary";
    renameBtn.textContent = "改名";
    renameBtn.onclick = () => renameGroup(g);
    actions.appendChild(renameBtn);

    if (g.kind === "candidate") {
      const promoteBtn = document.createElement("button");
      promoteBtn.className = "secondary";
      promoteBtn.textContent = "转正";
      promoteBtn.onclick = () => promoteGroup(g);
      actions.appendChild(promoteBtn);
    }
    head.appendChild(actions);
    el.appendChild(head);

    const list = document.createElement("ul");
    list.className = "questions";
    for (const q of g.questions) {
      const li = document.createElement("li");
      const cb = document.createElement("input");
      cb.type = "checkbox";
      cb.dataset.qid = q.id;
      li.appendChild(cb);
      li.appendChild(document.createTextNode(" " + q.text));
      const qid = document.createElement("span");
      qid.className = "qid";
      qid.textContent = `${q.id} · 批次${q.batch}`;
      li.appendChild(qid);
      list.appendChild(li);
    }
    el.appendChild(list);

    const splitBtn = document.createElement("button");
    splitBtn.className = "secondary";
    splitBtn.textContent = "将勾选问题拆分为新组";
    splitBtn.onclick = () => splitGroup(g);
    el.appendChild(splitBtn);

    box.appendChild(el);
  }
  updateMergeBtn();
}

function updateMergeBtn() {
  const n = document.querySelectorAll('#groups input[type=checkbox][data-gid]:checked').length;
  $("#merge-btn").disabled = n < 2;
}

function checkedGroups() {
  return [...document.querySelectorAll('#groups .group-head input[type=checkbox]:checked')]
    .map((el) => el.dataset.gid);
}

async function run(action) {
  try {
    await action();
    await refresh();
  } catch (err) {
    alert("操作失败：" + err.message);
  }
}

function renameGroup(g) {
  const name = prompt("新的分组名称（导入后保持不变）：", g.name);
  if (!name) return;
  run(() => api("/api/groups/rename", "POST", { groupId: g.id, name }));
}

function promoteGroup(g) {
  run(() => api("/api/groups/promote", "POST", { groupId: g.id }));
}

function splitGroup(g) {
  const ids = [...document.querySelectorAll(`input[data-gid="${g.id}"][data-qid]:checked`)]
    .map((el) => el.dataset.qid);
  if (!ids.length) {
    alert("先勾选要拆出的问题。");
    return;
  }
  if (ids.length >= g.count) {
    alert("不能拆出全部问题，原组至少保留一条。");
    return;
  }
  const name = prompt("新分组名称（留空则自动命名）：", "");
  if (name === null) return;
  run(() => api("/api/groups/split", "POST", { groupId: g.id, questionIds: ids, name }));
}

function mergeSelected() {
  const ids = checkedGroups();
  if (ids.length < 2) return;
  const target = prompt(`合并 ${ids.join("、")}。\n保留哪个分组作为目标？`, ids[0]);
  if (!target || !ids.includes(target)) return;
  const name = prompt("合并后的名称（留空则沿用目标组名称）：", "");
  if (name === null) return;
  const sourceIds = ids.filter((id) => id !== target);
  run(() => api("/api/groups/merge", "POST", { targetId: target, sourceIds, name }));
}

function renderHistory(history) {
  const box = $("#history");
  box.innerHTML = "";
  const entries = (history.entries || []).slice().reverse();
  if (!entries.length) {
    box.innerHTML = '<p class="hint">暂无历史记录。</p>';
    return;
  }
  for (const e of entries) {
    const row = document.createElement("div");
    row.className = "history-item";

    const action = document.createElement("span");
    action.className = "action";
    action.textContent = `v${e.version} ${e.action}`;
    row.appendChild(action);

    const detail = document.createElement("span");
    detail.className = "detail";
    detail.textContent = e.detail;
    row.appendChild(detail);

    const time = document.createElement("span");
    time.className = "time";
    time.textContent = e.at;
    row.appendChild(time);

    if (e.version === history.current) {
      const tag = document.createElement("span");
      tag.className = "current-tag";
      tag.textContent = "当前";
      row.appendChild(tag);
    } else {
      const btn = document.createElement("button");
      btn.className = "danger";
      btn.textContent = "回退到此";
      btn.onclick = () => {
        if (confirm(`回退到 v${e.version}？当前状态会保留在历史中。`)) {
          run(() => api("/api/rollback", "POST", { version: e.version }));
        }
      };
      row.appendChild(btn);
    }
    box.appendChild(row);
  }
}

const SAMPLE = [
  { id: "q1", text: "如何重置登录密码？" },
  { id: "q2", text: "忘记密码怎么办，怎么找回密码" },
  { id: "q3", text: "登录时提示账号被锁定" },
  { id: "q4", text: "发票如何开具和下载" },
  { id: "q5", text: "申请开发票需要多久" },
  { id: "q6", text: "会员自动续费怎么取消" }
];

function renderImportReport(report) {
  const box = $("#import-result");
  const lines = [
    `批次 ${report.batch} 完成：新导入 ${report.imported} 条，重复跳过 ${report.duplicates} 条（当前版本 v${report.version}）`,
  ];
  for (const o of report.outcomes) {
    if (o.status === "duplicate") {
      lines.push(`  [重复] ${o.id} ${o.text}`);
    } else if (o.status === "new_candidate") {
      lines.push(`  [新候选组] ${o.id} → ${o.groupId}「${o.group}」`);
    } else if (o.status === "joined_candidate") {
      lines.push(`  [并入候选组] ${o.id} → ${o.groupId}「${o.group}」(相似度 ${o.sim.toFixed(2)})`);
    } else {
      lines.push(`  [归入主题] ${o.id} → ${o.groupId}「${o.group}」(相似度 ${o.sim.toFixed(2)})`);
    }
  }
  box.innerHTML = '<span class="ok">' + lines.join("\n") + "</span>";
}

async function doImport() {
  const raw = $("#import-input").value.trim();
  if (!raw) return;
  const box = $("#import-result");
  let payload;
  try {
    const parsed = JSON.parse(raw);
    payload = Array.isArray(parsed) ? { questions: parsed } : parsed;
  } catch (err) {
    box.innerHTML = '<span class="err">JSON 解析失败：' + err.message + "</span>";
    return;
  }
  try {
    const report = await api("/api/import", "POST", payload);
    renderImportReport(report);
    await refresh();
  } catch (err) {
    box.innerHTML = '<span class="err">导入失败（已有分组未受影响）：' + err.message + "</span>";
  }
}

$("#import-btn").addEventListener("click", doImport);
$("#sample-btn").addEventListener("click", () => {
  $("#import-input").value = JSON.stringify(SAMPLE, null, 2);
});
$("#merge-btn").addEventListener("click", mergeSelected);

refresh().catch((err) => alert("加载失败：" + err.message));
