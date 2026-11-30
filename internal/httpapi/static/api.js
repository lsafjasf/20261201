// 轻量 fetch 封装，全部接口走同站 JSON API。
const api = {
  async req(method, url, body) {
    const opt = { method, headers: { "Content-Type": "application/json" } };
    if (body !== undefined) opt.body = JSON.stringify(body);
    const res = await fetch(url, opt);
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || `请求失败 (${res.status})`);
    return data;
  },
  leads() { return this.req("GET", "/api/leads"); },
  lead(id) { return this.req("GET", `/api/leads/${id}`); },
  createLead(body) { return this.req("POST", "/api/leads", body); },
  updateLead(id, body) { return this.req("PATCH", `/api/leads/${id}`, body); },
  rescore(id, operator) {
    return this.req("POST", `/api/leads/${id}/rescore`, { operator });
  },
  manualScore(id, body) {
    return this.req("POST", `/api/leads/${id}/manual-score`, body);
  },
  unfreeze(id, operator) {
    return this.req("POST", `/api/leads/${id}/unfreeze`, { operator });
  },
  duplicates() { return this.req("GET", "/api/duplicates"); },
  merge(body) { return this.req("POST", "/api/merges", body); },
  merges() { return this.req("GET", "/api/merges"); },
  undoMerge(id, operator) {
    return this.req("POST", `/api/merges/${id}/undo`, { operator });
  },
  config() { return this.req("GET", "/api/config"); },
  setConfig(cfg) { return this.req("PUT", "/api/config", cfg); },
};

function toast(msg, isErr) {
  const el = document.getElementById("toast");
  el.textContent = msg;
  el.className = "toast" + (isErr ? " err" : "");
  clearTimeout(toast._t);
  toast._t = setTimeout(() => el.classList.add("hidden"), 2600);
}

function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[c]));
}

function fmtTime(t) {
  if (!t) return "-";
  const d = new Date(t);
  const p = (n) => String(n).padStart(2, "0");
  return `${d.getMonth() + 1}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}
