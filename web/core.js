/* 公共工具、状态与应用初始化。 */
(function () {
  const $ = (id) => document.getElementById(id);

  const state = {
    checkpoints: [],
    pendingPhotos: [],
    submitting: false,
  };

  function uuid() {
    if (window.crypto && crypto.randomUUID) return crypto.randomUUID();
    return "id-" + Date.now().toString(36) + "-" + Math.random().toString(36).slice(2, 10);
  }

  function nowISO() {
    return new Date().toISOString();
  }

  function formatTime(iso) {
    if (!iso) return "";
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    return d.toLocaleString("zh-CN", { hour12: false });
  }

  function escapeHTML(value) {
    return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
      "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
    })[ch]);
  }

  function currentCheckpoint() {
    const id = $("checkpoint").value;
    return state.checkpoints.find((cp) => cp.id === id);
  }

  function switchTab(name) {
    document.querySelectorAll(".tab").forEach((tab) => {
      const active = tab.dataset.tab === name;
      tab.classList.toggle("active", active);
      tab.setAttribute("aria-selected", active ? "true" : "false");
    });
    document.querySelectorAll(".view").forEach((view) => {
      view.classList.toggle("active", view.id === "view-" + name);
    });
  }

  function updateNetBadge() {
    const badge = $("net-status");
    const online = InspectionAPI.isOnline();
    badge.textContent = online ? "在线" : "离线（数据保存在本机）";
    badge.classList.toggle("online", online);
    badge.classList.toggle("offline", !online);
  }

  window.App = { $, state, uuid, nowISO, formatTime, escapeHTML, currentCheckpoint, switchTab, updateNetBadge };
})();
