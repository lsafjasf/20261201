const recList = document.getElementById("recommendations");
const readHistory = document.getElementById("read-history");
const readSummary = document.getElementById("read-summary");
const tpl = document.getElementById("rec-card");

async function api(path, body) {
  const opts = body
    ? { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }
    : {};
  const res = await fetch(path, opts);
  if (!res.ok) throw new Error((await res.json()).error || res.statusText);
  return res.json();
}

function fmtDate(iso) {
  const d = new Date(iso);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

function renderReads(docs) {
  readSummary.textContent = `已读 ${docs.length} 篇`;
  readHistory.innerHTML = docs.length
    ? "已读：" + docs.map((d) => `<span class="read-tag">${escapeHtml(d.title)}</span>`).join("")
    : "尚无已读记录，推荐将基于全体资料的相关性与新鲜度排序。";
}

function render(recs) {
  recList.innerHTML = "";
  if (!recs.length) {
    recList.innerHTML = '<div class="empty">暂无更多推荐，试试重置部分反馈。</div>';
    return;
  }
  for (const rec of recs) {
    const node = tpl.content.cloneNode(true);
    const card = node.querySelector(".card");
    if (rec.pinned) card.classList.add("pinned");
    node.querySelector(".pinned-badge").hidden = !rec.pinned;
    node.querySelector(".title").textContent = rec.doc.title;
    node.querySelector(".meta").textContent =
      `${rec.doc.topic} · ${rec.doc.source} · 发布于 ${fmtDate(rec.doc.publishedAt)}`;
    node.querySelector(".scores").innerHTML =
      `<span>综合 <b>${rec.score}</b></span>` +
      `<span>相关 ${rec.relevance}</span>` +
      `<span>新鲜 ${rec.freshness}</span>` +
      `<span>与已读重复 ${rec.duplication}</span>`;
    node.querySelector(".hit-text").textContent = rec.hitPassage || "（无）";
    node.querySelector(".diff-text").textContent = rec.diff;
    const pinBtn = node.querySelector('[data-act="pin"]');
    if (rec.pinned) {
      pinBtn.textContent = "取消固定";
      pinBtn.classList.add("active");
    }
    node.querySelector(".actions").addEventListener("click", async (e) => {
      const act = e.target.dataset.act;
      if (!act) return;
      await handleAction(rec.doc.id, act);
    });
    recList.appendChild(node);
  }
}

async function handleAction(id, act) {
  if (act === "read") {
    await api("/api/read", { id });
  } else {
    await api("/api/feedback", { id, action: act });
  }
  await load(); // 任何操作后立即重新拉取，排除或置顶即时生效
}

async function load() {
  const [recs, reads] = await Promise.all([
    api("/api/recommendations?limit=8"),
    api("/api/reads"),
  ]);
  renderReads(reads);
  render(recs);
}

function escapeHtml(s) {
  return s.replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

document.getElementById("refresh").addEventListener("click", load);
load().catch((err) => {
  recList.innerHTML = `<div class="empty">加载失败：${escapeHtml(err.message)}</div>`;
});
