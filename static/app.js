const KNOWN_CHANNELS = ["email", "ticket", "call"];
const CHANNEL_LABELS = { email: "邮件", ticket: "工单", call: "通话" };

const state = {
  customer: "",
  events: [],
  filtersDirty: false,
};

const $ = (sel) => document.querySelector(sel);

async function api(path, options) {
  const res = await fetch(path, options);
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error || `HTTP ${res.status}`);
  return body;
}

function toLocalInput(iso) {
  const d = new Date(iso);
  const pad = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function fmtTime(iso) {
  return new Date(iso).toLocaleString("zh-CN", { hour12: false });
}

function channelBadges(channels) {
  return KNOWN_CHANNELS.map((ch) => {
    const on = channels.includes(ch);
    const cls = on ? "badge on" : "badge off";
    const text = on ? CHANNEL_LABELS[ch] : "—";
    const title = on ? `渠道：${ch}` : `缺失渠道：${ch}`;
    return `<span class="${cls}" title="${title}">${text}</span>`;
  }).join(" ");
}

function renderTimeline() {
  const from = $("#fromInput").value ? new Date($("#fromInput").value) : null;
  const to = $("#toInput").value ? new Date($("#toInput").value) : null;
  const channel = $("#channelFilter").value;

  const list = $("#timelineList");
  list.innerHTML = "";
  const visible = state.events.filter((ev) => {
    const t = new Date(ev.eventTime);
    if (from && t < from) return false;
    if (to && t > to) return false;
    if (channel && !ev.channels.includes(channel)) return false;
    return true;
  });

  if (visible.length === 0) {
    list.innerHTML = `<li class="pending">当前筛选范围内没有事件</li>`;
    return;
  }

  for (const ev of visible) {
    const li = document.createElement("li");
    li.className = ev.status === "pending" ? "pending" : "";
    const confirmBtn = ev.status === "pending"
      ? `<div class="ev-actions"><button data-confirm="${ev.id}">标记已确认</button></div>`
      : "";
    li.innerHTML = `
      <div class="ev-head">
        <span class="ev-time">${fmtTime(ev.eventTime)}</span>
        <span class="badge type">${CHANNEL_LABELS[ev.type] || ev.type}</span>
        <span class="ev-title">${ev.title}</span>
        <span class="badge status-${ev.status}">${ev.status}</span>
      </div>
      <div class="ev-head">${channelBadges(ev.channels)}</div>
      <p class="ev-detail">${ev.detail || ""} <span class="hint">[${ev.stage} · ${ev.id} · 去重键 ${ev.dedupKey}]</span></p>
      ${confirmBtn}`;
    list.appendChild(li);
  }

  list.querySelectorAll("[data-confirm]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      await api(`/api/events/${btn.dataset.confirm}/confirm`, { method: "POST" });
      await refresh();
    });
  });
}

function renderSummary(stages) {
  const box = $("#summaryList");
  box.innerHTML = "";
  if (!stages || stages.length === 0) {
    box.innerHTML = `<p class="hint">暂无已确认事件，无法生成摘要。</p>`;
    return;
  }
  for (const st of stages) {
    const div = document.createElement("div");
    div.className = "stage";
    div.innerHTML = `
      <h3>${st.stage} <span class="hint">${st.count} 条已确认事件</span></h3>
      <div>${channelBadges(st.channels)}</div>
      <p class="text">${st.text}</p>
      <div class="sources">引用事件：${st.sources.join(", ")}</div>`;
    box.appendChild(div);
  }
}

async function refresh() {
  if (!state.customer) return;
  const tl = await api(`/api/timeline?customer=${encodeURIComponent(state.customer)}`);
  state.events = tl.events;

  // 筛选范围随事件更新：只要用户没有手动改过，就同步到最新范围。
  if (tl.range.min && tl.range.max) {
    $("#rangeInfo").textContent =
      `数据范围：${fmtTime(tl.range.min)} ~ ${fmtTime(tl.range.max)}`;
    if (!state.filtersDirty) {
      $("#fromInput").value = toLocalInput(tl.range.min);
      $("#toInput").value = toLocalInput(tl.range.max);
    }
  } else {
    $("#rangeInfo").textContent = "暂无事件";
  }
  renderTimeline();

  const summary = await api(`/api/summary?customer=${encodeURIComponent(state.customer)}`);
  renderSummary(summary.stages);
}

async function loadCustomers() {
  const { customers } = await api("/api/customers");
  const sel = $("#customerSelect");
  sel.innerHTML = "";
  for (const c of customers) {
    const opt = document.createElement("option");
    opt.value = c;
    opt.textContent = c;
    sel.appendChild(opt);
  }
  state.customer = customers[0] || "";
  sel.value = state.customer;
}

function wireEvents() {
  $("#customerSelect").addEventListener("change", (e) => {
    state.customer = e.target.value;
    state.filtersDirty = false;
    refresh();
  });
  ["#fromInput", "#toInput", "#channelFilter"].forEach((sel) => {
    $(sel).addEventListener("input", () => {
      state.filtersDirty = true;
      renderTimeline();
    });
  });
  $("#reseedBtn").addEventListener("click", async () => {
    await api("/api/seed", { method: "POST" });
    state.filtersDirty = false;
    await loadCustomers();
    await refresh();
  });
  $("#ingestForm").addEventListener("submit", async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    const payload = {
      dedupKey: fd.get("dedupKey"),
      customerId: state.customer,
      type: fd.get("type"),
      stage: fd.get("stage"),
      title: fd.get("title"),
      detail: fd.get("detail"),
      eventTime: new Date(fd.get("eventTime")).toISOString(),
      channel: fd.get("channel"),
      status: fd.get("status"),
    };
    const msg = $("#ingestMsg");
    try {
      const res = await api("/api/events", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      });
      msg.textContent = res.merged
        ? `已去重合并到 ${res.event.id}，渠道：${res.event.channels.join("/")}`
        : res.reordered
          ? `已按事件时间插入历史位置（乱序到达）`
          : `已新增 ${res.event.id}`;
      state.filtersDirty = false;
      e.target.reset();
      await refresh();
    } catch (err) {
      msg.textContent = `失败：${err.message}`;
    }
  });
}

(async function init() {
  wireEvents();
  await loadCustomers();
  await refresh();
})();
