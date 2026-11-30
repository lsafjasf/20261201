"use strict";

const state = {
  datasets: [],
  dataset: null,
  sessionId: null,
  turns: [],
};

const $ = (sel) => document.querySelector(sel);

async function api(path, opts = {}) {
  const res = await fetch(path, opts);
  const text = await res.text();
  let body = null;
  try {
    body = text ? JSON.parse(text) : null;
  } catch {
    body = { error: text };
  }
  if (!res.ok) {
    const err = new Error((body && body.error) || `HTTP ${res.status}`);
    err.status = res.status;
    throw err;
  }
  return body;
}

function jsonOpts(payload) {
  return {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  };
}

function escapeHtml(s) {
  return String(s).replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;",
  }[ch]));
}

// ---------- datasets ----------

async function loadDatasets() {
  state.datasets = (await api("/api/datasets")) || [];
  const ul = $("#dataset-list");
  ul.innerHTML = "";
  for (const ds of state.datasets) {
    const li = document.createElement("li");
    li.dataset.id = ds.id;
    const cols = ds.columns.map((c) => escapeHtml(c.name)).join(" / ");
    li.innerHTML = `${escapeHtml(ds.name)}<span class="meta">${ds.rowCount} 行 · ${cols}</span>`;
    if (state.dataset && state.dataset.id === ds.id) li.classList.add("active");
    li.onclick = () => selectDataset(ds.id);
    ul.appendChild(li);
  }
}

async function uploadDataset() {
  const input = $("#csv-file");
  if (!input.files.length) return alert("请先选择 CSV 文件");
  const file = input.files[0];
  const res = await fetch(`/api/datasets?name=${encodeURIComponent(file.name)}`, {
    method: "POST",
    headers: { "Content-Type": "text/csv" },
    body: file,
  });
  const body = await res.json();
  if (!res.ok) return alert("上传失败: " + (body.error || res.status));
  input.value = "";
  await loadDatasets();
  await selectDataset(body.id);
}

async function selectDataset(id) {
  state.dataset = await api(`/api/datasets/${id}`);
  const sess = await api("/api/sessions", jsonOpts({ datasetId: id }));
  state.sessionId = sess.id;
  state.turns = [];
  renderDatasetInfo();
  $("#turns").innerHTML = "";
  $("#ask-row").classList.remove("hidden");
  $("#empty-state").classList.add("hidden");
  $("#question-input").focus();
  loadDatasets();
}

function renderDatasetInfo() {
  const ds = state.dataset;
  const el = $("#dataset-info");
  el.classList.remove("hidden");
  const cols = ds.columns
    .map((c) => `<code>${escapeHtml(c.name)}:${c.type}</code>`)
    .join("");
  el.innerHTML = `<h2>${escapeHtml(ds.name)}（${ds.rowCount} 行）</h2><div class="cols">${cols}</div>`;
}

// ---------- asking ----------

async function ask() {
  const input = $("#question-input");
  const question = input.value.trim();
  if (!question || !state.sessionId) return;
  input.value = "";
  $("#ask-btn").disabled = true;
  try {
    const turn = await api(`/api/sessions/${state.sessionId}/plan`, jsonOpts({ question }));
    state.turns.push(turn);
    renderTurn(turn);
  } catch (e) {
    alert("生成查询计划失败: " + e.message);
  } finally {
    $("#ask-btn").disabled = false;
    $("#question-input").focus();
  }
}

// ---------- turn rendering ----------

function renderTurn(turn) {
  const node = $("#tpl-turn").content.firstElementChild.cloneNode(true);
  node.dataset.turnId = turn.id;
  node.querySelector(".turn-question").textContent = turn.question;
  renderMapping(node, turn.plan);
  renderPlanForm(node, turn);
  $("#turns").appendChild(node);
  node.scrollIntoView({ behavior: "smooth", block: "start" });
}

function renderMapping(node, planResp) {
  const box = node.querySelector(".turn-mapping");
  const rows = (planResp.mappings || [])
    .map((m) => {
      const badge = m.found
        ? `<span class="badge ok">${escapeHtml(m.column)}</span>`
        : `<span class="badge miss">无匹配列</span>`;
      return `<tr><td>${escapeHtml(m.term)}</td><td>${badge}</td></tr>`;
    })
    .join("");
  const warnings = (planResp.warnings || [])
    .map((w) => `<div class="turn-error show">${escapeHtml(w)}</div>`)
    .join("");
  box.innerHTML = `<div class="mapping-block"><h3>字段映射</h3>
    <table><thead><tr><th>问题中的词</th><th>映射到的列</th></tr></thead>
    <tbody>${rows}</tbody></table>${warnings}</div>`;
}

function renderPlanForm(node, turn) {
  const box = node.querySelector(".turn-plan");
  const plan = structuredClone(turn.plan.plan);
  plan.filters = plan.filters || [];
  plan.aggregations = plan.aggregations || [];
  plan.groupBy = plan.groupBy || [];
  const colOptions = (selected) =>
    [`<option value="">（选择列）</option>`]
      .concat(
        state.dataset.columns.map(
          (c) =>
            `<option value="${escapeHtml(c.name)}" ${
              c.name === selected ? "selected" : ""
            }>${escapeHtml(c.name)}</option>`
        )
      )
      .join("");

  const filterRows = plan.filters
    .map(
      (f, i) => `<tr>
        <td><select data-kind="filter" data-i="${i}" data-k="column">${colOptions(f.column)}</select></td>
        <td><select data-kind="filter" data-i="${i}" data-k="op">
          ${["=", "!=", ">", ">=", "<", "<=", "contains"]
            .map((op) => `<option ${op === f.op ? "selected" : ""}>${op}</option>`)
            .join("")}</select></td>
        <td><input data-kind="filter" data-i="${i}" data-k="value" value="${escapeHtml(f.value)}"></td>
        <td><button class="secondary" data-del="filter" data-i="${i}">删</button></td>
      </tr>`
    )
    .join("");

  const aggRows = plan.aggregations
    .map(
      (a, i) => `<tr>
        <td><select data-kind="agg" data-i="${i}" data-k="func">
          ${["count", "sum", "avg", "min", "max"]
            .map((fn) => `<option ${fn === a.func ? "selected" : ""}>${fn}</option>`)
            .join("")}</select></td>
        <td><select data-kind="agg" data-i="${i}" data-k="column">${colOptions(a.column)}</select></td>
        <td><input data-kind="agg" data-i="${i}" data-k="alias" value="${escapeHtml(a.alias)}"></td>
        <td><button class="secondary" data-del="agg" data-i="${i}">删</button></td>
      </tr>`
    )
    .join("");

  box.innerHTML = `<div class="plan-grid">
    <div><h3>筛选条件（可修改）</h3>
      <table><thead><tr><th>列</th><th>比较</th><th>值</th><th></th></tr></thead>
      <tbody>${filterRows || `<tr><td colspan="4">无</td></tr>`}</tbody></table>
      <button class="secondary" data-add="filter">+ 添加条件</button></div>
    <div><h3>聚合方式</h3>
      <table><thead><tr><th>函数</th><th>列</th><th>别名</th><th></th></tr></thead>
      <tbody>${aggRows || `<tr><td colspan="4">无（输出原始行）</td></tr>`}</tbody></table>
      <button class="secondary" data-add="agg">+ 添加聚合</button></div>
    <div><h3>分组字段（逗号分隔）</h3>
      <input data-k="groupBy" value="${escapeHtml(plan.groupBy.join(", "))}"></div>
    <div><h3>排序 / 行数上限</h3>
      <input data-k="orderBy" placeholder="排序列或别名" value="${escapeHtml(plan.orderBy || "")}">
      <label><input type="checkbox" data-k="orderDesc" ${plan.orderDesc ? "checked" : ""}> 降序</label>
      <input data-k="limit" type="number" min="0" placeholder="上限" value="${plan.limit || ""}"></div>
  </div>
  <div class="plan-actions">
    <button data-act="execute">确认执行</button>
  </div>`;

  box.addEventListener("change", (ev) => {
    const t = ev.target;
    if (t.dataset.kind === "filter") {
      plan.filters[+t.dataset.i][t.dataset.k] = t.value;
    } else if (t.dataset.kind === "agg") {
      plan.aggregations[+t.dataset.i][t.dataset.k] = t.value;
    } else if (t.dataset.k === "groupBy") {
      plan.groupBy = t.value.split(/[,，]/).map((s) => s.trim()).filter(Boolean);
    } else if (t.dataset.k === "orderBy") {
      plan.orderBy = t.value.trim();
    } else if (t.dataset.k === "orderDesc") {
      plan.orderDesc = t.checked;
    } else if (t.dataset.k === "limit") {
      plan.limit = parseInt(t.value, 10) || 0;
    }
  });
  box.addEventListener("click", (ev) => {
    const t = ev.target;
    if (t.dataset.del === "filter") {
      plan.filters.splice(+t.dataset.i, 1);
      rerender();
    } else if (t.dataset.del === "agg") {
      plan.aggregations.splice(+t.dataset.i, 1);
      rerender();
    } else if (t.dataset.add === "filter") {
      plan.filters.push({ column: state.dataset.columns[0].name, op: "=", value: "" });
      rerender();
    } else if (t.dataset.add === "agg") {
      plan.aggregations.push({ func: "count", column: "", alias: "数量" });
      rerender();
    } else if (t.dataset.act === "execute") {
      executePlan(node, turn, plan);
    }
  });
  const rerender = () => {
    turn.plan.plan = plan;
    box.innerHTML = "";
    renderPlanForm(node, turn);
  };
}

// ---------- execute / result / save ----------

async function executePlan(node, turn, plan) {
  const errBox = node.querySelector(".turn-error");
  errBox.classList.remove("show");
  errBox.textContent = "";
  const btn = node.querySelector('[data-act="execute"]');
  btn.disabled = true;
  try {
    const done = await api(
      `/api/sessions/${state.sessionId}/execute`,
      jsonOpts({ turnId: turn.id, plan })
    );
    Object.assign(turn, done);
    renderResult(node, turn);
  } catch (e) {
    errBox.textContent = "执行已停止：" + e.message;
    errBox.classList.add("show");
  } finally {
    btn.disabled = false;
  }
}

function renderResult(node, turn) {
  const box = node.querySelector(".turn-result");
  const t = turn.result;
  t.rows = t.rows || [];
  const head = t.columns.map((c) => `<th>${escapeHtml(c)}</th>`).join("");
  const body = t.rows
    .map((r) => `<tr>${r.map((c) => `<td>${escapeHtml(c)}</td>`).join("")}</tr>`)
    .join("");
  box.innerHTML = `<h3>结果（共 ${t.total} 组/行，显示 ${t.rows.length} 行）</h3>
    <table><thead><tr>${head}</tr></thead><tbody>${body}</tbody></table>
    <div class="plan-actions">
      <button data-act="save">保存结果</button>
      <span class="saved-flag" data-saved></span>
    </div>`;
  box.querySelector('[data-act="save"]').onclick = () => saveResult(node, turn);
}

async function saveResult(node, turn) {
  const name = prompt("结果名称：", turn.question);
  if (name === null) return;
  try {
    const saved = await api(
      `/api/sessions/${state.sessionId}/save`,
      jsonOpts({ turnId: turn.id, name })
    );
    turn.savedAs = saved.id;
    node.querySelector("[data-saved]").textContent = `已保存：${saved.name}`;
    loadResults();
  } catch (e) {
    alert("保存失败: " + e.message);
  }
}

// ---------- saved results ----------

async function loadResults() {
  const items = (await api("/api/results")) || [];
  const ul = $("#result-list");
  ul.innerHTML = "";
  for (const r of items) {
    const li = document.createElement("li");
    li.innerHTML = `${escapeHtml(r.name)}<span class="meta">${escapeHtml(r.question)}</span>`;
    li.onclick = () => viewSaved(r.id);
    ul.appendChild(li);
  }
}

async function viewSaved(id) {
  const r = await api(`/api/results/${id}`);
  const node = document.createElement("div");
  node.className = "panel";
  const head = r.table.columns.map((c) => `<th>${escapeHtml(c)}</th>`).join("");
  const body = (r.table.rows || [])
    .map((row) => `<tr>${row.map((c) => `<td>${escapeHtml(c)}</td>`).join("")}</tr>`)
    .join("");
  node.innerHTML = `<h2>已保存：${escapeHtml(r.name)}</h2>
    <div class="result-meta">问题：${escapeHtml(r.question)} · 保存于 ${escapeHtml(r.savedAt)}</div>
    <table><thead><tr>${head}</tr></thead><tbody>${body}</tbody></table>`;
  $("#turns").appendChild(node);
  node.scrollIntoView({ behavior: "smooth" });
}

// ---------- init ----------

$("#upload-btn").onclick = uploadDataset;
$("#ask-btn").onclick = ask;
$("#question-input").addEventListener("keydown", (e) => {
  if (e.key === "Enter") ask();
});
loadDatasets();
loadResults();
