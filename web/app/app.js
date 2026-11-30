const DEFAULT_IDENTITIES = [
  "客服-王敏", "客服-陈晨", "客服-赵琳", "客服-孙倩",
  "技术专家-李工", "账单专员-吴迪", "政企专家-周岚", "安全专家-郑工",
];

function switchTab(name) {
  document.querySelectorAll(".tab").forEach((el) =>
    el.classList.toggle("active", el.dataset.tab === name));
  document.querySelectorAll(".tab-panel").forEach((el) =>
    el.classList.toggle("active", el.id === `tab-${name}`));
}

async function initIdentitySelect() {
  const select = document.getElementById("identitySelect");
  let names = DEFAULT_IDENTITIES.slice();
  try {
    const meta = await API.meta();
    (meta.agents || []).forEach((name) => {
      if (!names.includes(name)) names.push(name);
    });
    cachedAgents = meta.agents || [];
    populateAgentFilter(meta.agents || []);
  } catch {
    populateAgentFilter([]);
  }
  const current = getIdentity();
  if (!names.includes(current)) names.unshift(current);
  select.innerHTML = names.map((n) =>
    `<option value="${escapeHtml(n)}">${escapeHtml(n)}</option>`).join("");
  select.value = current;
  select.addEventListener("change", () => {
    setIdentity(select.value);
    toast(`已切换身份：${select.value}`);
  });
}

function bindUI() {
  document.querySelectorAll(".tab").forEach((el) => {
    el.addEventListener("click", () => switchTab(el.dataset.tab));
  });
  document.getElementById("refreshTickets").addEventListener("click", loadTickets);
  document.getElementById("btnSearch").addEventListener("click", loadHandovers);
  document.getElementById("btnReset").addEventListener("click", () => {
    document.getElementById("fStatus").value = "";
    document.getElementById("fToAgent").value = "";
    document.getElementById("fTicketId").value = "";
    document.getElementById("fKeyword").value = "";
    loadHandovers();
  });
  document.getElementById("fKeyword").addEventListener("keydown", (e) => {
    if (e.key === "Enter") loadHandovers();
  });
}

document.addEventListener("DOMContentLoaded", async () => {
  bindUI();
  await initIdentitySelect();
  await Promise.all([loadTickets(), loadHandovers()]);
});
