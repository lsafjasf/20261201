const $ = (sel) => document.querySelector(sel);
let tagIndex = {}; // tagId -> tag

async function api(path, method, body) {
  const res = await fetch(path, {
    method: method || "GET",
    headers: { "Content-Type": "application/json" },
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}

function toast(msg) {
  const el = $("#toast");
  el.textContent = msg;
  el.style.display = "block";
  setTimeout(() => (el.style.display = "none"), 2500);
}

const DIM_NAMES = { theme: "主题", object: "对象", source: "来源" };

// ---- 页签 ----
document.querySelectorAll("nav button").forEach((btn) => {
  btn.onclick = () => {
    document.querySelectorAll("nav button").forEach((b) => b.classList.remove("active"));
    document.querySelectorAll(".tab").forEach((t) => t.classList.remove("active"));
    btn.classList.add("active");
    $("#tab-" + btn.dataset.tab).classList.add("active");
    if (btn.dataset.tab === "runs") loadRuns();
    if (btn.dataset.tab === "migration") loadMigrations();
  };
});

// ---- 文章 ----
async function loadArticles() {
  const data = await api("/api/articles");
  tagIndex = {};
  (data.tags || []).forEach((t) => (tagIndex[t.id] = t));
  const box = $("#article-list");
  box.innerHTML = "";
  (data.articles || []).forEach((a) => {
    const div = document.createElement("div");
    div.className = "article";
    const chips = (a.tags || [])
      .map((t) => {
        const tag = tagIndex[t.tagId] || { name: t.tagId, dimension: "" };
        const cls = `chip ${t.origin} ${t.confirmed ? "confirmed" : "unconfirmed"}`;
        const label = `${tag.name}（${DIM_NAMES[tag.dimension] || "?"}·${t.origin === "manual" ? "人工" : "自动"}${t.confirmed ? "·已确认" : ""}）`;
        return `<span class="${cls}">${label}
          <button title="${t.confirmed ? "取消确认" : "确认"}" onclick="confirmTag('${a.id}','${t.tagId}',${!t.confirmed})">${t.confirmed ? "✓" : "○"}</button>
          <button title="移除" onclick="removeTag('${a.id}','${t.tagId}')">×</button>
        </span>`;
      })
      .join("");
    div.innerHTML = `
      <h4>${a.title} <span class="meta">${a.id}</span></h4>
      <div class="meta">来源：${a.source || "-"}</div>
      <div>${chips || '<span class="hint">暂无标签</span>'}</div>
      <div class="row">
        <input placeholder="人工加标签（名称或同义词）" id="manual-${a.id}">
        <button class="small" onclick="addManual('${a.id}')">添加</button>
      </div>`;
    box.appendChild(div);
  });
}

async function addManual(artId) {
  const input = $("#manual-" + artId);
  try {
    await api(`/api/articles/${artId}/tags`, "POST", { tag: input.value });
    toast("已添加人工标签");
    loadArticles();
  } catch (e) { toast(e.message); }
}

async function confirmTag(artId, tagId, confirmed) {
  await api(`/api/articles/${artId}/confirm`, "POST", { tagId, confirmed });
  loadArticles();
}

async function removeTag(artId, tagId) {
  await api(`/api/articles/${artId}/tags/${tagId}`, "DELETE");
  loadArticles();
}

$("#btn-sample").onclick = () => {
  $("#import-input").value = JSON.stringify([
    { title: "机器学习入门", content: "面向工程师的 ML 基础教程", source: "内部Wiki" },
    { title: "季度财报解读", content: "面向管理层的营收分析", source: "邮件" },
  ], null, 2);
};

$("#btn-import").onclick = async () => {
  try {
    const items = JSON.parse($("#import-input").value);
    const run = await api("/api/articles/import", "POST", items);
    toast(`导入完成，运行 ${run.id}，共 ${run.diffs.length} 篇`);
    loadArticles();
  } catch (e) { toast("导入失败: " + e.message); }
};

$("#btn-rerun").onclick = async () => {
  const run = await api("/api/rerun", "POST");
  const changed = run.diffs.filter((d) => d.added.length || d.removed.length).length;
  toast(`重跑完成：${changed} 篇有变化，${run.diffs.filter((d) => d.skipped).length} 篇跳过`);
  loadArticles();
};

// ---- 标签体系 ----
async function loadTags() {
  const tags = await api("/api/tags");
  tagIndex = {};
  (tags || []).forEach((t) => (tagIndex[t.id] = t));
  const box = $("#tag-list");
  box.innerHTML = "";
  for (const dim of ["theme", "object", "source"]) {
    const group = document.createElement("div");
    group.className = "dim-group";
    const rows = (tags || [])
      .filter((t) => t.dimension === dim)
      .map((t) => `<div class="tag-row">
        <strong>${t.name}</strong>
        <span class="syn">同义词：${(t.synonyms || []).join("、") || "无"}</span>
        <button class="small" onclick="deleteTag('${t.id}')">删除</button>
      </div>`)
      .join("");
    group.innerHTML = `<h4>${DIM_NAMES[dim]}</h4>${rows || '<div class="hint">暂无</div>'}`;
    box.appendChild(group);
  }
}

$("#btn-add-tag").onclick = async () => {
  try {
    await api("/api/tags", "POST", {
      name: $("#tag-name").value,
      dimension: $("#tag-dim").value,
      synonyms: $("#tag-synonyms").value.split(/[,，]/).map((s) => s.trim()).filter(Boolean),
    });
    toast("标签已创建");
    $("#tag-name").value = "";
    $("#tag-synonyms").value = "";
    loadTags();
  } catch (e) { toast(e.message); }
};

async function deleteTag(id) {
  await api("/api/tags/" + id, "DELETE");
  loadTags();
}

// ---- 运行历史 ----
async function loadRuns() {
  const runs = await api("/api/runs");
  const box = $("#run-list");
  box.innerHTML = "";
  (runs || []).slice().reverse().forEach((r) => {
    const div = document.createElement("div");
    div.className = "run";
    const diffs = (r.diffs || [])
      .map((d) => {
        if (d.skipped) return `<div class="diff skipped">${d.title}：全部已确认，跳过</div>`;
        const parts = [];
        if (d.added.length) parts.push(`<span class="added">+${d.added.map(tagLabel).join(" +")}</span>`);
        if (d.removed.length) parts.push(`<span class="removed">-${d.removed.map(tagLabel).join(" -")}</span>`);
        return `<div class="diff">${d.title}：${parts.join(" ") || "无变化"}</div>`;
      })
      .join("");
    div.innerHTML = `<strong>${r.id}</strong>（${r.kind === "import" ? "批量导入" : "重跑"}，${r.startedAt}）${diffs}`;
    box.appendChild(div);
  });
}

function tagLabel(id) {
  const t = tagIndex[id];
  return t ? t.name : id;
}

// ---- 迁移 ----
async function loadMigrations() {
  const tags = await api("/api/tags");
  (tags || []).forEach((t) => (tagIndex[t.id] = t));
  const opts = (tags || []).map((t) => `<option value="${t.id}">${t.name}（${DIM_NAMES[t.dimension]}）</option>`).join("");
  $("#mig-old").innerHTML = opts;
  $("#mig-new").innerHTML = opts;
  const migs = await api("/api/migrations");
  $("#mig-list").innerHTML = (migs || []).map((m) => {
    const mapping = Object.entries(m.mapping).map(([o, n]) => `${tagLabel(o)} → ${tagLabel(n)}`).join("，");
    return `<div class="run">${m.id}：${mapping}；受影响 ${m.affected.length} 篇；${m.applied ? "已应用" : "未应用"}</div>`;
  }).join("") || '<div class="hint">暂无迁移</div>';
}

$("#btn-preview").onclick = async () => {
  try {
    const mapping = {};
    mapping[$("#mig-old").value] = $("#mig-new").value;
    const m = await api("/api/migrations/preview", "POST", { mapping });
    $("#mig-result").innerHTML = `
      <p>迁移 ${m.id} 已生成，受影响文章（${m.affected.length} 篇）：${m.affected.join("、") || "无"}</p>
      ${m.affected.length ? `<button class="primary" onclick="applyMig('${m.id}')">应用迁移</button>` : ""}`;
    loadMigrations();
  } catch (e) { toast(e.message); }
};

async function applyMig(id) {
  try {
    await api(`/api/migrations/${id}/apply`, "POST");
    toast("迁移已应用");
    loadMigrations();
    loadArticles();
  } catch (e) { toast(e.message); }
}

// ---- 初始化 ----
(async function init() {
  await loadTags();
  await loadArticles();
})();
