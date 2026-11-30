// 商机风险雷达前端（原生 JS）
const state = { list: [], meta: null, currentId: null };

const LEVEL_TEXT = { low: "低风险", medium: "中风险", high: "高风险", conflict: "信号冲突", none: "暂无风险" };
const STATUS_TEXT = { active: "待确认", confirmed: "已确认", disposed: "已处置", dismissed: "已忽略" };
const ACTION_TEXT = { confirm: "确认风险", dispose: "标记已处置", dismiss: "忽略(误报)" };

async function api(path, options) {
  const res = await fetch(path, options);
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error || `请求失败 ${res.status}`);
  return body;
}

function toast(msg, isError) {
  const el = document.createElement("div");
  el.className = "toast" + (isError ? " error" : "");
  el.textContent = msg;
  document.body.appendChild(el);
  setTimeout(() => el.remove(), 2600);
}

function fmtTime(iso) {
  const d = new Date(iso);
  const p = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}

function badge(level) {
  return `<span class="badge ${level}">${LEVEL_TEXT[level] || level}</span>`;
}

async function loadList() {
  state.list = await api("/api/opportunities");
  const box = document.getElementById("opp-list");
  box.innerHTML = "";
  for (const item of state.list) {
    const o = item.opportunity;
    const card = document.createElement("div");
    card.className = "opp-card" + (o.id === state.currentId ? " selected" : "");
    card.innerHTML = `
      <div class="name">${esc(o.name)}</div>
      <div class="meta">${esc(o.customer)} · ${esc(o.owner)} · ¥${o.amount.toLocaleString()}</div>
      <div class="badges">
        <span class="badge stage">${esc(o.stage)}</span>
        ${badge(item.overall)}
        ${item.hasConflict ? '<span class="badge conflict">需人工研判</span>' : ""}
        <span class="badge none">${item.activeCount} 条待确认</span>
      </div>`;
    card.onclick = () => loadDetail(o.id);
    box.appendChild(card);
  }
}

function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

async function loadDetail(id) {
  state.currentId = id;
  const d = await api(`/api/opportunities/${id}`);
  document.getElementById("empty-panel").classList.add("hidden");
  document.getElementById("detail-panel").classList.remove("hidden");
  renderDetail(d);
  loadList();
}

function renderDetail(d) {
  const o = d.opportunity;
  const a = d.assessment;
  const el = document.getElementById("detail");
  el.innerHTML = `
    <div class="panel">
      <div class="detail-head">
        <div>
          <div class="title">${esc(o.name)}</div>
          <div class="sub">${esc(o.customer)} · 负责人 ${esc(o.owner)} · 金额 ¥${o.amount.toLocaleString()}</div>
          <div class="sub">评估时间：${fmtTime(a.computedAt)}（阶段变化后自动重算）</div>
        </div>
        <div class="stage-ctrl">
          <span>当前阶段</span>
          <select id="stage-select">${state.meta.stages.map((s) =>
            `<option ${s === o.stage ? "selected" : ""}>${s}</option>`).join("")}</select>
          <button id="stage-btn">变更阶段</button>
        </div>
      </div>
      <div class="badges" style="margin-top:10px">综合评估：${badge(a.overall)}
        ${a.hasConflict ? '<span class="badge conflict">存在新旧信号冲突，并列展示待研判</span>' : ""}
      </div>
    </div>
    <div class="panel">
      <h3>维度评估（冲突信号并列，不取最高风险）</h3>
      <div class="dim-grid" id="dim-grid"></div>
    </div>
    <div class="panel">
      <h3>信号时间线（按发生时间排序）</h3>
      <div class="timeline" id="timeline"></div>
    </div>
    <div class="panel">
      <h3>录入新信号（mock 模型自动评分并重算）</h3>
      ${signalForm()}
    </div>
    <div class="panel">
      <h3>处置记录</h3>
      <div id="dis-list"></div>
    </div>`;
  renderDimensions(a);
  renderTimeline(d);
  renderDispositions(d);
  bindDetailEvents(o);
}

function sigCard(sig, isOld) {
  const actionable = sig.status === "active" || sig.status === "confirmed";
  return `
    <div class="sig ${sig.status} ${isOld ? "old" : ""}" data-sid="${sig.id}">
      <div class="sig-top">
        <span>${esc(sig.summary)}</span>
        <span class="time">${fmtTime(sig.occurredAt)}</span>
      </div>
      <div class="sig-top" style="margin-top:4px">
        ${badge(sig.level)}
        <span class="time">置信度 ${(sig.confidence * 100).toFixed(0)}%</span>
      </div>
      <div class="reason">mock 模型：${esc(sig.reason)}</div>
      <div class="status-line">
        <span class="badge none">${STATUS_TEXT[sig.status]}</span>
        ${actionable ? `
          <button class="ghost act" data-act="confirm">确认风险</button>
          <button class="warn act" data-act="dispose">已处置</button>
          <button class="danger-ghost act" data-act="dismiss">误报</button>` : ""}
      </div>
    </div>`;
}

function renderDimensions(a) {
  const grid = document.getElementById("dim-grid");
  if (!a.dimensions || a.dimensions.length === 0) {
    grid.innerHTML = '<p class="placeholder">当前无活跃风险信号</p>';
    return;
  }
  grid.innerHTML = a.dimensions.map((dim) => {
    if (dim.conflict) {
      // 新旧信号矛盾：并列展示，不取最高风险
      const cards = dim.signals.map((s, i) =>
        sigCard(s, i < dim.signals.length - 1)).join("");
      return `
        <div class="dim conflict">
          <div class="dim-head">
            <span class="dim-name">${esc(dim.name)}</span>
            <span class="badge conflict">信号冲突</span>
          </div>
          <div class="conflict-note">新旧信号结论矛盾，按发生时间并列展示，请人工研判后确认：</div>
          <div class="sig-side-by-side">${cards}</div>
        </div>`;
    }
    return `
      <div class="dim">
        <div class="dim-head">
          <span class="dim-name">${esc(dim.name)}</span>
          ${badge(dim.level)}
        </div>
        ${dim.signals.map((s) => sigCard(s, false)).join("")}
      </div>`;
  }).join("");
}

function renderTimeline(d) {
  const box = document.getElementById("timeline");
  if (!d.signals.length) {
    box.innerHTML = '<p class="placeholder">暂无信号</p>';
    return;
  }
  box.innerHTML = d.signals.map((s) => `
    <div class="sig ${s.status}">
      <div class="sig-top">
        <span><b>${esc(state.meta.dimensions[s.type] || s.type)}</b> · ${esc(s.summary)}</span>
        <span class="time">${fmtTime(s.occurredAt)}</span>
      </div>
      <div class="sig-top" style="margin-top:4px">
        ${badge(s.level)}
        <span class="badge none">${STATUS_TEXT[s.status]}</span>
      </div>
    </div>`).join("");
}

function renderDispositions(d) {
  const box = document.getElementById("dis-list");
  if (!d.dispositions.length) {
    box.innerHTML = '<p class="placeholder">暂无处置记录</p>';
    return;
  }
  box.innerHTML = d.dispositions.map((dis) => `
    <div class="dis-item">
      <b>${esc(dis.by || "未署名")}</b> 于 ${fmtTime(dis.at)}
      对信号 ${esc(dis.signalId)} 执行「${ACTION_TEXT[dis.action] || dis.action}」
      ${dis.note ? "： " + esc(dis.note) : ""}
    </div>`).join("");
}

function signalForm() {
  return `
    <div class="form-row">
      <select id="ns-type">
        <option value="feedback">客户反馈</option>
        <option value="comm_gap">沟通间隔</option>
        <option value="todo_overdue">待办逾期</option>
      </select>
      <input id="ns-summary" placeholder="信号摘要，如：客户反馈预算收紧">
    </div>
    <div class="form-row">
      <input id="ns-days" type="number" min="0" placeholder="天数（沟通间隔/逾期天数）">
      <input id="ns-count" type="number" min="0" placeholder="数量（逾期待办数）">
      <input id="ns-text" placeholder="客户原话（反馈类）">
    </div>
    <div class="form-row">
      <button id="ns-btn">提交并重算风险</button>
    </div>`;
}

function bindDetailEvents(o) {
  document.getElementById("stage-btn").onclick = async () => {
    const stage = document.getElementById("stage-select").value;
    try {
      const r = await api(`/api/opportunities/${o.id}/stage`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ stage }),
      });
      toast(r.regressedSignal
        ? `阶段已变更，检测到回退并生成信号，风险已重算`
        : "阶段已变更，风险已重算");
      loadDetail(o.id);
    } catch (e) { toast(e.message, true); }
  };

  document.getElementById("ns-btn").onclick = async () => {
    const body = {
      type: document.getElementById("ns-type").value,
      summary: document.getElementById("ns-summary").value.trim(),
      days: Number(document.getElementById("ns-days").value) || 0,
      count: Number(document.getElementById("ns-count").value) || 0,
      text: document.getElementById("ns-text").value.trim(),
    };
    if (!body.summary) { toast("请填写信号摘要", true); return; }
    try {
      await api(`/api/opportunities/${o.id}/signals`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
      });
      toast("信号已录入，mock 模型已评分并重算");
      loadDetail(o.id);
    } catch (e) { toast(e.message, true); }
  };

  document.querySelectorAll("#dim-grid .act").forEach((btn) => {
    btn.onclick = async () => {
      const sid = btn.closest(".sig").dataset.sid;
      const action = btn.dataset.act;
      const note = action === "confirm" || action === "dispose"
        ? prompt("处置说明（可留空）") ?? ""
        : "";
      const by = o.owner;
      try {
        await api(`/api/signals/${sid}/disposition`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ action, note, by }),
        });
        toast(`已${ACTION_TEXT[action]}，风险已重算`);
        loadDetail(o.id);
      } catch (e) { toast(e.message, true); }
    };
  });
}

(async function init() {
  try {
    state.meta = await api("/api/meta");
    await loadList();
  } catch (e) {
    document.getElementById("opp-list").textContent = "加载失败: " + e.message;
  }
})();
