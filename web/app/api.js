const API = {
  async request(path, options = {}) {
    const res = await fetch(path, {
      headers: { "Content-Type": "application/json" },
      ...options,
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      throw new Error(data.error || `请求失败 (${res.status})`);
    }
    return data;
  },
  listTickets() {
    return this.request("/api/tickets");
  },
  getTicket(id) {
    return this.request(`/api/tickets/${encodeURIComponent(id)}`);
  },
  escalate(ticketId, payload) {
    return this.request(`/api/tickets/${encodeURIComponent(ticketId)}/escalate`, {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },
  listHandovers(filter = {}) {
    const params = new URLSearchParams();
    Object.entries(filter).forEach(([k, v]) => {
      if (v) params.set(k, v);
    });
    return this.request(`/api/handovers?${params.toString()}`);
  },
  getHandover(id) {
    return this.request(`/api/handovers/${encodeURIComponent(id)}`);
  },
  updateHandover(id, payload) {
    return this.request(`/api/handovers/${encodeURIComponent(id)}`, {
      method: "PUT",
      body: JSON.stringify(payload),
    });
  },
  acceptHandover(id, payload) {
    return this.request(`/api/handovers/${encodeURIComponent(id)}/accept`, {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },
  meta() {
    return this.request("/api/meta");
  },
};

const IDENTITY_KEY = "handover.identity";

function getIdentity() {
  return localStorage.getItem(IDENTITY_KEY) || "客服-王敏";
}

function setIdentity(name) {
  localStorage.setItem(IDENTITY_KEY, name);
}

function escapeHtml(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

function fmtTime(value) {
  if (!value) return "—";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return value;
  const pad = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ` +
    `${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function priorityClass(p) {
  if (p === "紧急") return "urgent";
  if (p === "高") return "high";
  return "normal";
}

function statusLabel(s) {
  return s === "accepted" ? "已接手" : "待接手";
}
