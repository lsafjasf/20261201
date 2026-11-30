"use strict";

const state = {
  view: null,
  statusFilter: "all",
  auditEntryFilter: "",
};

const STATUS_LABEL = { fresh: "最新", review: "待复核", stale: "可能过期" };
const TRIGGER_LABEL = {
  auto: "自动规则",
  manual: "人工确认",
  source_drift: "来源更新",
};
const ACTION_LABEL = {
  create: "新建",
  recompute: "重算",
  manual_review: "人工复核",
  clear_manual: "撤销人工",
  source_update: "来源更新",
  source_reopen: "结论重开",
};

const $ = (sel) => document.querySelector(sel);
const esc = (s) =>
  String(s ?? "").replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
const day = (iso) => (iso ? iso.slice(0, 10) : "—");

function clockParam() {
  const v = $("#clockInput").value;
  if (!v) return "";
  const t = new Date(v);
  if (Number.isNaN(t.getTime())) return "";
  return `?at=${t.toISOString()}`;
}

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const body = await res.json();
  if (!res.ok) throw new Error(body.error || `请求失败 (${res.status})`);
  return body;
}

function toast(msg, isError) {
  const el = $("#toast");
  el.textContent = msg;
  el.style.background = isError ? "#c0392b" : "#0f172a";
  el.hidden = false;
  clearTimeout(toast._t);
  toast._t = setTimeout(() => { el.hidden = true; }, 2600);
}

async function load() {
  state.view = await api(`/api/snapshot${clockParam()}`);
  renderAll();
}

function renderAll() {
  renderSummary();
  renderFilters();
  renderEntries();
  renderSources();
  renderAudit();
  renderRules();
}

function renderSummary() {
  const counts = { fresh: 0, review: 0, stale: 0 };
  state.view.entries.forEach((e) => { counts[e.evaluation.status]++; });
  const reopened = state.view.entries.filter((e) => e.reopened).length;
  $("#summary").innerHTML = `
    <div class="stat"><div class="num" style="color:var(--fresh)">${counts.fresh}</div><div class="label">最新</div></div>
    <div class="stat"><div class="num" style="color:var(--review)">${counts.review}</div><div class="label">待复核</div></div>
    <div class="stat"><div class="num" style="color:var(--stale)">${counts.stale}</div><div class="label">可能过期</div></div>
    <div class="stat"><div class="num" style="color:#7c3aed">${reopened}</div><div class="label">结论被重开</div></div>
    <div class="stat"><div class="num">${state.view.audit.length}</div><div class="label">审计事件</div></div>
    <div class="stat"><div class="num">${day(state.view.now)}</div><div class="label">判定基准时间</div></div>
  `;
}

function renderFilters() {
  const opts = [
    ["all", "全部"],
    ["fresh", "最新"],
    ["review", "待复核"],
    ["stale", "可能过期"],
  ];
  $("#filters").innerHTML = opts.map(([v, label]) =>
    `<button class="chip ${state.statusFilter === v ? "active" : ""}" data-status="${v}">${label}</button>`
  ).join("");
  $("#filters").querySelectorAll(".chip").forEach((chip) => {
    chip.onclick = () => {
      state.statusFilter = chip.dataset.status;
      renderFilters();
      renderEntries();
    };
  });
}

function renderEntries() {
  const list = state.view.entries.filter(
    (e) => state.statusFilter === "all" || e.evaluation.status === state.statusFilter
  );
  if (!list.length) {
    $("#entryGrid").innerHTML = `<div class="empty">没有匹配的条目</div>`;
    return;
  }
  $("#entryGrid").innerHTML = list.map((e) => {
    const st = e.evaluation.status;
    const tags = [
      `<span class="badge ${st}">${STATUS_LABEL[st]}</span>`,
      `<span class="badge trigger">${TRIGGER_LABEL[e.evaluation.trigger]}</span>`,
    ];
    if (e.reopened) tags.push(`<span class="badge reopen">结论重开</span>`);
    if (e.manual && e.manual.active && !e.manual.superseded) {
      tags.push(`<span class="badge manual">人工${e.manual.decision === "expire" ? "标过期" : "确认"}</span>`);
    }
    if (e.manual && e.manual.superseded) {
      tags.push(`<span class="badge manual">人工确认已作废</span>`);
    }
    return `
      <article class="card ${st}">
        <h3>${esc(e.title)}</h3>
        <div>${tags.join(" ")}</div>
        <p class="content">${esc(e.content)}</p>
        <div class="meta">
          <span><b>引用次数</b><br>${e.citationCount} 次</span>
          <span><b>自动评分</b><br>${e.evaluation.score} 分</span>
          <span><b>下次复核</b><br>${day(e.nextReviewAt)}</span>
          <span><b>创建日期</b><br>${day(e.createdAt)}</span>
        </div>
        <div class="reason">${esc(e.evaluation.reason)}</div>
        <div class="card-actions">
          <button class="btn small ghost" data-detail="${e.id}">判定详情</button>
          <button class="btn small" data-confirm="${e.id}">人工确认有效</button>
          <button class="btn small warn" data-expire="${e.id}">人工标过期</button>
        </div>
      </article>`;
  }).join("");

  $("#entryGrid").querySelectorAll("button").forEach((btn) => {
    btn.onclick = () => {
      if (btn.dataset.detail) openDetail(btn.dataset.detail);
      if (btn.dataset.confirm) openReview(btn.dataset.confirm, "confirm");
      if (btn.dataset.expire) openReview(btn.dataset.expire, "expire");
    };
  });
}

function openDetail(id) {
  const e = state.view.entries.find((x) => x.id === id);
  const factors = e.evaluation.factors.map((f) => {
    const cls = f.score > 0 ? "score-pos" : f.score < 0 ? "score-neg" : "";
    const sign = f.score > 0 ? "+" : "";
    return `<li><span>${esc(f.detail)}</span><span class="${cls}">${sign}${f.score}</span></li>`;
  }).join("");
  const drift = (e.evaluation.driftNote || []).map((d) => `<li>⚠️ ${esc(d)}</li>`).join("");
  const manual = e.manual
    ? `<p>人工确认：${e.manual.decision === "expire" ? "标记过期" : "确认有效"}，有效期至 ${day(e.manual.validUntil)}
       ${e.manual.superseded ? "（已被来源更新作废）" : ""}<br><small>${esc(e.manual.note || "")} · ${esc(e.manual.by)}</small></p>`
    : `<p class="empty">暂无人工确认，当前由自动规则/来源信号判定。</p>`;
  showModal(`
    <h2>${esc(e.title)}</h2>
    <p><span class="badge ${e.evaluation.status}">${STATUS_LABEL[e.evaluation.status]}</span>
       <span class="badge trigger">${TRIGGER_LABEL[e.evaluation.trigger]}</span></p>
    <p>${esc(e.modelSummary)}</p>
    <h4>评分因子（创建日期仅为弱信号）</h4>
    <ul class="factor-list">${factors}</ul>
    ${drift ? `<h4>来源版本漂移</h4><ul class="factor-list">${drift}</ul>` : ""}
    <h4>人工确认</h4>${manual}
    <div class="modal-actions">
      ${e.manual ? `<button class="btn ghost" id="clearManualBtn">撤销人工确认</button>` : ""}
      <button class="btn ghost" id="closeModal">关闭</button>
    </div>
  `);
  $("#closeModal").onclick = closeModal;
  const clearBtn = $("#clearManualBtn");
  if (clearBtn) {
    clearBtn.onclick = async () => {
      await safeCall(() => api(`/api/entries/${id}/clear-manual`, { method: "POST" }), "已撤销人工确认");
      closeModal();
    };
  }
}

function openReview(id, decision) {
  const e = state.view.entries.find((x) => x.id === id);
  const title = decision === "expire" ? "人工标记为可能过期" : "人工确认仍然有效";
  showModal(`
    <h2>${title}：${esc(e.title)}</h2>
    <p class="empty">人工确认在有效期内优先于自动判断；若来源更新，确认会被自动作废并重开结论。</p>
    <div class="form-row">
      <label>有效天数</label>
      <input type="number" id="validDays" value="180" min="1" />
    </div>
    <div class="form-row">
      <label>复核说明</label>
      <textarea id="reviewNote" rows="3" placeholder="记录复核依据..."></textarea>
    </div>
    <div class="form-row">
      <label>操作人</label>
      <input type="text" id="reviewBy" value="reviewer@example.com" />
    </div>
    <div class="modal-actions">
      <button class="btn ghost" id="closeModal">取消</button>
      <button class="btn ${decision === "expire" ? "warn" : ""}" id="submitReview">提交复核</button>
    </div>
  `);
  $("#closeModal").onclick = closeModal;
  $("#submitReview").onclick = async () => {
    const body = {
      decision,
      validDays: Number($("#validDays").value),
      note: $("#reviewNote").value,
      by: $("#reviewBy").value,
    };
    await safeCall(
      () => api(`/api/entries/${id}/review`, { method: "POST", body: JSON.stringify(body) }),
      "人工复核已保存"
    );
    closeModal();
  };
}

function openCreate() {
  const sourceOpts = state.view.sources
    .map((s) => `<label><input type="checkbox" name="src" value="${s.id}" /> ${esc(s.title)}（当前 ${esc(s.version)}）</label>`)
    .join("<br>");
  const defaultReview = new Date(Date.now() + 180 * 864e5).toISOString().slice(0, 10);
  showModal(`
    <h2>新建知识条目</h2>
    <div class="form-row"><label>标题</label><input type="text" id="newTitle" /></div>
    <div class="form-row"><label>内容</label><textarea id="newContent" rows="3"></textarea></div>
    <div class="form-row"><label>引用次数</label><input type="number" id="newCitations" value="5" min="0" /></div>
    <div class="form-row"><label>下次复核日</label><input type="date" id="newReview" value="${defaultReview}" /></div>
    <div class="form-row"><label>引用来源</label><div>${sourceOpts}</div></div>
    <div class="modal-actions">
      <button class="btn ghost" id="closeModal">取消</button>
      <button class="btn" id="submitCreate">创建并判定</button>
    </div>
  `);
  $("#closeModal").onclick = closeModal;
  $("#submitCreate").onclick = async () => {
    const sourceIds = [...document.querySelectorAll('input[name="src"]:checked')].map((x) => x.value);
    const body = {
      title: $("#newTitle").value.trim(),
      content: $("#newContent").value.trim(),
      citationCount: Number($("#newCitations").value),
      nextReviewAt: new Date($("#newReview").value).toISOString(),
      sourceIds,
    };
    await safeCall(
      () => api(`/api/entries`, { method: "POST", body: JSON.stringify(body) }),
      "条目已创建并完成首次判定"
    );
    closeModal();
  };
}

async function safeCall(fn, okMsg) {
  try {
    await fn();
    toast(okMsg);
    await load();
  } catch (err) {
    toast(err.message, true);
  }
}

function renderSources() {
  $("#sourceGrid").innerHTML = state.view.sources.map((s) => {
    const usedBy = state.view.entries
      .filter((e) => e.sources.some((ref) => ref.sourceId === s.id))
      .map((e) => e.id);
    return `
      <article class="card">
        <h3>${esc(s.title)}</h3>
        <div class="meta">
          <span><b>当前版本</b><br><span class="source-version">${esc(s.version)}</span></span>
          <span><b>版本时间</b><br>${day(s.versionTime)}</span>
        </div>
        <p class="content">被条目引用：${usedBy.length ? usedBy.join(", ") : "无"}</p>
        <div class="card-actions">
          <button class="btn small" data-bump="${s.id}">模拟来源文件更新</button>
        </div>
      </article>`;
  }).join("");
  $("#sourceGrid").querySelectorAll("[data-bump]").forEach((btn) => {
    btn.onclick = () => bumpSource(btn.dataset.bump);
  });
}

async function bumpSource(id) {
  const note = prompt("可选：填写本次来源更新说明（留空使用自动版本号）", "");
  if (note === null) return;
  await safeCall(
    () => api(`/api/sources/${id}/update`, { method: "POST", body: JSON.stringify({ note }) }),
    "来源已更新，相关条目结论已重新打开"
  );
}

function renderAudit() {
  const select = $("#auditFilter");
  const entryIds = [...new Set(state.view.audit.map((a) => a.entryId))];
  select.innerHTML =
    `<option value="">全部条目</option>` +
    entryIds.map((id) => `<option value="${id}" ${state.auditEntryFilter === id ? "selected" : ""}>${id}</option>`).join("");
  select.onchange = () => { state.auditEntryFilter = select.value; renderAudit(); };

  const rows = state.view.audit
    .filter((a) => !state.auditEntryFilter || a.entryId === state.auditEntryFilter)
    .slice()
    .reverse();
  if (!rows.length) {
    $("#auditBody").innerHTML = `<tr><td colspan="7" class="empty">暂无状态变化日志</td></tr>`;
    return;
  }
  $("#auditBody").innerHTML = rows.map((a) => `
    <tr>
      <td>${day(a.at)} ${new Date(a.at).toTimeString().slice(0, 5)}</td>
      <td>${esc(a.entryId)}</td>
      <td>${ACTION_LABEL[a.action] || a.action}</td>
      <td><span class="badge ${a.fromStatus}">${STATUS_LABEL[a.fromStatus] || "—"}</span>
          → <span class="badge ${a.toStatus}">${STATUS_LABEL[a.toStatus] || "—"}</span></td>
      <td>${TRIGGER_LABEL[a.trigger] || a.trigger}</td>
      <td>${esc(a.detail)}</td>
      <td>${esc(a.by || "")}</td>
    </tr>
  `).join("");
}

function renderRules() {
  const r = state.view.rules;
  $("#rulesView").textContent = JSON.stringify(
    {
      说明: "本地 mock 规则：来源漂移 > 人工确认 > 自动评分；创建日期仅作弱信号",
      评分公式: "基础分 + 引用因子 + 复核日因子 + 年龄弱因子",
      阈值: { 最新: `>= ${r.freshAtLeast}`, 待复核: `>= ${r.reviewAtLeast}`, 可能过期: `< ${r.reviewAtLeast}` },
      规则明细: r,
    },
    null,
    2
  );
}

function showModal(html) {
  $("#modal").innerHTML = html;
  $("#modalBackdrop").hidden = false;
}
function closeModal() { $("#modalBackdrop").hidden = true; }

function bindStaticEvents() {
  document.querySelectorAll(".tab").forEach((tab) => {
    tab.onclick = () => {
      document.querySelectorAll(".tab").forEach((t) => t.classList.remove("active"));
      document.querySelectorAll(".tab-panel").forEach((p) => p.classList.remove("active"));
      tab.classList.add("active");
      $(`#tab-${tab.dataset.tab}`).classList.add("active");
    };
  });
  $("#newEntryBtn").onclick = openCreate;
  $("#resetClock").onclick = () => {
    $("#clockInput").value = "";
    load();
  };
  $("#clockInput").onchange = load;
  $("#modalBackdrop").onclick = (ev) => {
    if (ev.target.id === "modalBackdrop") closeModal();
  };
}

bindStaticEvents();
load().catch((err) => toast(err.message, true));
