const $ = (sel) => document.querySelector(sel);
const esc = (s) => String(s ?? "").replace(/[&<>"']/g,
  (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

function toast(msg, ok = true) {
  const t = $("#toast");
  t.textContent = msg;
  t.className = ok ? "ok" : "bad";
  t.style.display = "block";
  setTimeout(() => (t.style.display = "none"), 3500);
}

async function api(path, method = "GET") {
  const res = await fetch(path, { method });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(data.error || `请求失败 ${res.status}`);
    err.data = data;
    throw err;
  }
  return data;
}

const fmtTime = (s) => (s ? new Date(s).toLocaleString("zh-CN", { hour12: false }) : "-");

function remain(validUntil) {
  const ms = new Date(validUntil) - Date.now();
  if (ms <= 0) return "已过期";
  const h = Math.floor(ms / 36e5), d = Math.floor(h / 24);
  return d > 0 ? `${d} 天 ${h % 24} 小时` : `${h} 小时`;
}

async function load() {
  const status = $("#statusFilter").value;
  const data = await api("/api/state" + (status ? `?status=${status}` : ""));
  const custName = {};
  (data.customers || []).forEach((c) => (custName[c.id] = c));

  $("#quoteTable tbody").innerHTML = (data.quotes || []).map((q) => `
    <tr>
      <td>${esc(q.title)}</td>
      <td>${esc(custName[q.customer_id]?.name || q.customer_id)}</td>
      <td>${q.amount.toLocaleString()} ${esc(q.currency)}</td>
      <td>${fmtTime(q.valid_until)}</td>
      <td>${remain(q.valid_until)}</td>
    </tr>`).join("");

  $("#fuTable tbody").innerHTML = (data.followups || []).map((f) => {
    const c = custName[f.customer_id];
    const canSend = f.status === "draft";
    const canRetry = f.status === "failed";
    return `
    <tr>
      <td>第 ${f.round} 轮</td>
      <td>${esc(c?.name || f.customer_id)}<br>
        <span class="muted">${esc(f.to_email || "无联系人")} · ${esc(c?.timezone || "")}</span></td>
      <td>
        <details>
          <summary>${esc(f.subject)}</summary>
          <div class="preview">${esc(f.body)}</div>
        </details>
        ${f.last_error ? `<div class="err">⚠ ${esc(f.last_error)}（原文已保留）</div>` : ""}
      </td>
      <td><span class="badge ${f.status}">${f.status}</span></td>
      <td class="src">${f.status === "sent" ? (f.source === "manual" ? "人工" : "自动") : "-"}</td>
      <td>${f.attempts}</td>
      <td class="muted">提醒 ${fmtTime(f.remind_at)}<br>发送 ${fmtTime(f.sent_at)}</td>
      <td>
        ${canSend ? `<button data-act="send" data-id="${f.id}">发送</button>` : ""}
        ${canRetry ? `<button data-act="retry" data-id="${f.id}">人工重试</button>` : ""}
      </td>
    </tr>`;
  }).join("") || `<tr><td colspan="8" class="muted">暂无记录</td></tr>`;

  $("#mailTable tbody").innerHTML = (data.sentMail || []).map((m) => `
    <tr><td>${esc(m.to)}</td><td>${esc(m.subject)}</td></tr>`).join("")
    || `<tr><td colspan="2" class="muted">尚未发出邮件</td></tr>`;
}

$("#btnGen").onclick = async () => {
  try {
    const r = await api("/api/reminders/run", "POST");
    toast(`已生成 ${r.created} 条提醒/草稿`);
  } catch (e) { toast(e.message, false); }
  load();
};

$("#btnAuto").onclick = async () => {
  try {
    const r = await api("/api/followups/auto-send", "POST");
    toast(`自动发送处理 ${r.processed} 条`);
  } catch (e) { toast(e.message, false); }
  load();
};

$("#btnRefresh").onclick = load;
$("#statusFilter").onchange = load;

$("#fuTable").addEventListener("click", async (e) => {
  const btn = e.target.closest("button[data-act]");
  if (!btn) return;
  btn.disabled = true; // 前端防重复点击；后端状态机兜底
  const { act, id } = btn.dataset;
  try {
    await api(`/api/followups/${id}/${act}`, "POST");
    toast(act === "retry" ? "重试成功，来源已记为人工" : "发送成功");
  } catch (e) {
    toast(e.message, false);
  }
  load();
});

load();
