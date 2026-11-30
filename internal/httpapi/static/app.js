// 主逻辑：标签切换、线索列表、筛选、漂移阈值配置。
let state = { leads: [], threshold: 15 };

document.querySelectorAll(".tab").forEach((tab) => {
  tab.addEventListener("click", () => {
    document.querySelectorAll(".tab").forEach((t) => t.classList.remove("active"));
    document.querySelectorAll(".tab-panel").forEach((p) => p.classList.remove("active"));
    tab.classList.add("active");
    document.getElementById(`tab-${tab.dataset.tab}`).classList.add("active");
    if (tab.dataset.tab === "duplicates") loadDuplicates();
    if (tab.dataset.tab === "merges") loadMerges();
  });
});

async function loadLeads() {
  state.leads = await api.leads();
  renderLeadRows();
}

function renderLeadRows() {
  const q = document.getElementById("search").value.trim().toLowerCase();
  const filter = document.getElementById("filterStatus").value;
  const rows = state.leads.filter((l) => {
    const hay = `${l.company} ${l.contactName} ${l.email}`.toLowerCase();
    if (q && !hay.includes(q)) return false;
    if (filter === "active" && l.status !== "active") return false;
    if (filter === "merged" && l.status !== "merged") return false;
    if (filter === "frozen" && !l.frozen) return false;
    if (filter === "drift" && !hasDrift(l)) return false;
    return true;
  });
  document.getElementById("leadRows").innerHTML = rows.map((l) => `
    <tr class="${l.status === "merged" ? "merged" : ""}">
      <td>${esc(l.id)}</td>
      <td>${esc(l.company)}</td>
      <td>${esc(l.contactName)}<br><span class="hint">${esc(l.email)}</span></td>
      <td>${sourceTags(l)}</td>
      <td><span class="score ${scoreClass(l.score)}">${l.score}</span></td>
      <td>${leadBadges(l)}</td>
      <td>${fmtTime(l.updatedAt)}</td>
      <td><button class="btn small ghost" onclick="openLeadModal('${l.id}')">详情</button></td>
    </tr>`).join("") || "<tr><td colspan='8' class='hint'>没有匹配的线索</td></tr>";
}

async function loadConfig() {
  const cfg = await api.config();
  state.threshold = cfg.driftThreshold;
  document.getElementById("threshold").value = cfg.driftThreshold;
}

document.getElementById("saveThreshold").addEventListener("click", async () => {
  const value = Number(document.getElementById("threshold").value);
  const msg = document.getElementById("thresholdMsg");
  try {
    const cfg = await api.setConfig({ driftThreshold: value });
    state.threshold = cfg.driftThreshold;
    msg.textContent = "已保存";
    toast("漂移阈值已更新");
    setTimeout(() => (msg.textContent = ""), 2000);
  } catch (e) {
    toast(e.message, true);
  }
});

document.getElementById("search").addEventListener("input", renderLeadRows);
document.getElementById("filterStatus").addEventListener("change", renderLeadRows);
document.getElementById("refreshLeads").addEventListener("click", () =>
  loadLeads().then(() => toast("列表已刷新")).catch((e) => toast(e.message, true)));
document.getElementById("refreshDup").addEventListener("click", () =>
  loadDuplicates().catch((e) => toast(e.message, true)));
document.getElementById("refreshMerges").addEventListener("click", () =>
  loadMerges().catch((e) => toast(e.message, true)));
document.getElementById("modalClose").addEventListener("click", closeModal);
document.getElementById("modal").addEventListener("click", (e) => {
  if (e.target.id === "modal") closeModal();
});

function openModal(html) {
  document.getElementById("modalBody").innerHTML = html;
  document.getElementById("modal").classList.remove("hidden");
}

function closeModal() {
  document.getElementById("modal").classList.add("hidden");
}

(async function init() {
  try {
    await loadConfig();
    await loadLeads();
  } catch (e) {
    toast(e.message, true);
  }
})();
