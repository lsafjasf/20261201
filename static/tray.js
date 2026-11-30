// 临时对比表（sessionStorage 持久化）与上下文弹窗。
const trayKey = "compare-tray";

function trayItems() {
  try { return JSON.parse(sessionStorage.getItem(trayKey)) || []; } catch { return []; }
}

function saveTray(items) {
  sessionStorage.setItem(trayKey, JSON.stringify(items));
  renderTray();
}

async function addToTray(segmentId, clusterId) {
  const items = trayItems();
  if (items.some((it) => it.segmentId === segmentId)) return;
  const cluster = await api("/api/cluster?id=" + encodeURIComponent(clusterId));
  const member = cluster.members.find((m) => m.segmentId === segmentId);
  if (!member) return;
  items.push({
    segmentId,
    person: member.personName,
    time: member.time,
    topics: cluster.topics,
    stance: cluster.stance,
    text: member.text,
  });
  saveTray(items);
  $("#tray").classList.remove("collapsed");
  $("#tray-toggle").textContent = "收起";
}

function renderTray() {
  const items = trayItems();
  $("#tray-count").textContent = items.length;
  $("#tray-table tbody").innerHTML = items.map((it, i) => `
    <tr>
      <td>${esc(it.person)}<br><span class="hint">${esc(it.time)}</span></td>
      <td>${it.topics.map(esc).join("、") || "未分类"}</td>
      <td><span class="badge stance-${it.stance}">${stanceLabel[it.stance] || it.stance}</span></td>
      <td>${esc(it.text)}</td>
      <td><button class="mini-btn" data-remove="${i}">移除</button>
          <button class="mini-btn" data-ctx="${it.segmentId}">上下文</button></td>
    </tr>`).join("");
}

$("#tray-toggle").addEventListener("click", () => {
  const tray = $("#tray");
  tray.classList.toggle("collapsed");
  $("#tray-toggle").textContent = tray.classList.contains("collapsed") ? "展开" : "收起";
});
$("#tray-clear").addEventListener("click", () => saveTray([]));
$("#tray-table").addEventListener("click", (e) => {
  const idx = e.target.dataset?.remove;
  if (idx !== undefined) {
    const items = trayItems();
    items.splice(Number(idx), 1);
    saveTray(items);
  }
});

async function showContext(segmentId) {
  const data = await api("/api/context?segment=" + encodeURIComponent(segmentId) + "&window=3");
  const segs = data.segments || [];
  $("#modal-title").textContent = segs.length
    ? `完整上下文：${segs[0].title}（${segs[0].personName}）` : "完整上下文";
  $("#modal-body").innerHTML = segs.map((s) => `
    <div class="ctx-seg ${s.highlight ? "highlight" : ""}">
      <div class="meta">${esc(s.time)} · ${s.speaker === "interviewee" ? esc(s.personName) : "访谈者"}</div>
      ${esc(s.text)}
    </div>`).join("");
  $("#modal").classList.remove("hidden");
}

$("#modal-close").addEventListener("click", () => $("#modal").classList.add("hidden"));
$("#modal").addEventListener("click", (e) => { if (e.target.id === "modal") e.target.classList.add("hidden"); });

document.addEventListener("click", (e) => {
  const ctx = e.target.dataset?.ctx;
  if (ctx) showContext(ctx);
  const add = e.target.dataset?.add;
  if (add) addToTray(add, e.target.dataset.cluster);
});

renderTray();
