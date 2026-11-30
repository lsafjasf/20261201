"use strict";

const state = { clusters: [], feedback: [] };
const selected = new Set();

const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(payload.error || `请求失败 (${response.status})`);
  }
  return payload;
}

function toast(message, isError = false) {
  const node = $("toast");
  node.textContent = message;
  node.className = isError ? "toast error" : "toast";
  node.hidden = false;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => { node.hidden = true; }, 2600);
}

function setImportMessage(message, kind) {
  const node = $("importMessage");
  if (!message) {
    node.hidden = true;
    node.textContent = "";
    node.className = "message";
    return;
  }
  node.hidden = false;
  node.textContent = message;
  node.className = `message ${kind}`;
}

async function loadState() {
  try {
    const data = await api("/api/state");
    state.clusters = data.clusters || [];
    state.feedback = data.feedback || [];
    render(data);
  } catch (err) {
    toast(err.message, true);
  }
}

async function importFeedback(items) {
  setImportMessage("");
  const button = $("importBtn");
  button.disabled = true;
  try {
    const result = await api("/api/feedback/import", {
      method: "POST",
      body: JSON.stringify({ feedback: items }),
    });
    setImportMessage(`成功导入 ${result.imported} 条反馈，已按主题完成聚类。`, "success");
    $("feedbackInput").value = "";
    await loadState();
  } catch (err) {
    setImportMessage(err.message, "error");
  } finally {
    button.disabled = false;
  }
}

function parseTextarea() {
  return $("feedbackInput").value
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean)
    .map((content) => ({ content, source: "手动粘贴" }));
}

const SAMPLE = [
  { content: "登录时一直收不到验证码，试了十几次都登不上，很急！", source: "App 评论" },
  { content: "账号密码明明是对的，提示认证失败，能不能修一下。", source: "客服工单" },
  { content: "自动续费扣费了都没提醒，申请退款流程还特别麻烦。", source: "App 评论" },
  { content: "会员账单里有一笔莫名其妙的扣款，发票也开不出来。", source: "客服工单" },
  { content: "新版本启动明显卡顿，列表滑动也不流畅，偶尔闪退。", source: "App 评论" },
  { content: "打开页面加载太慢了，有时候直接黑屏，体验很差。", source: "问卷" },
  { content: "深色模式做得很好看，界面排版舒服，用起来很喜欢。", source: "App 评论" },
  { content: "按钮字体偏小，点的时候容易误触，建议放大一点。", source: "问卷" },
  { content: "推送通知太多了，半夜还弹消息提醒，严重打扰休息。", source: "App 评论" },
  { content: "消息红点消不掉，明明已经看过了还一直显示。", source: "客服工单" },
  { content: "换手机后数据同步不过来，部分记录直接丢失了。", source: "客服工单" },
  { content: "导出备份一直失败，云端保存的文件下载不了。", source: "问卷" },
  { content: "人工客服回复很快，问题当天就解决了，非常满意，点赞！", source: "App 评论" },
  { content: "投诉工单提交三天没人理，根本找不到人工入口，失望。", source: "客服工单" },
  { content: "希望能加一个离线模式，地铁里也能查看历史记录。", source: "问卷" },
];

$("importBtn").addEventListener("click", () => {
  const items = parseTextarea();
  if (items.length === 0) {
    setImportMessage("请先输入反馈内容，每行一条。", "error");
    return;
  }
  importFeedback(items);
});

$("sampleBtn").addEventListener("click", () => {
  $("feedbackInput").value = SAMPLE.map((item) => item.content).join("\n");
  setImportMessage("");
});

$("fileInput").addEventListener("change", async (event) => {
  const file = event.target.files[0];
  if (!file) return;
  try {
    const text = await file.text();
    const parsed = JSON.parse(text);
    if (!Array.isArray(parsed)) throw new Error("JSON 顶层必须是反馈数组");
    const items = parsed
      .filter((item) => item && typeof item.content === "string")
      .map((item) => ({ content: item.content, source: item.source || file.name }));
    if (items.length === 0) throw new Error("文件中没有包含 content 字段的反馈");
    await importFeedback(items);
  } catch (err) {
    setImportMessage(`文件解析失败：${err.message}`, "error");
  } finally {
    event.target.value = "";
  }
});

function escapeHTML(value) {
  return String(value)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

function sentimentLabel(key) {
  return { positive: "正面", negative: "负面", neutral: "中性" }[key] || key;
}

function formatTime(value) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString("zh-CN", { hour12: false });
}

function render(data) {
  $("totalCount").textContent = data.total;
  $("clusterCount").textContent = data.clusters.length;
  $("ignoredCount").textContent = data.ignoredCount;
  $("updatedAt").textContent = data.updatedAt ? `更新于 ${formatTime(data.updatedAt)}` : "";

  for (const id of [...selected]) {
    if (!data.clusters.some((cluster) => cluster.id === id)) selected.delete(id);
  }

  renderMergeTarget();
  renderClusters();
}

function renderMergeTarget() {
  const select = $("mergeTarget");
  select.innerHTML = "";
  if (state.clusters.length === 0) {
    const option = document.createElement("option");
    option.textContent = "暂无主题";
    select.append(option);
  } else {
    for (const cluster of state.clusters) {
      const option = document.createElement("option");
      option.value = cluster.id;
      option.textContent = cluster.name;
      select.append(option);
    }
  }
  $("mergeBtn").disabled = selected.size < 1;
}

function renderClusters() {
  const list = $("clusterList");
  list.innerHTML = "";
  if (state.clusters.length === 0) {
    const empty = document.createElement("div");
    empty.className = "empty-state";
    empty.textContent = "还没有数据，先在左侧导入反馈吧。";
    list.append(empty);
    return;
  }

  for (const cluster of state.clusters) {
    list.append(buildClusterCard(cluster));
  }
}

function buildClusterCard(cluster) {
  const card = document.createElement("article");
  card.className = "cluster-card";
  if (cluster.ignored) card.classList.add("ignored");
  if (selected.has(cluster.id)) card.classList.add("selected");

  card.innerHTML = `
    <div class="card-top">
      <input type="checkbox" title="选择用于合并" ${selected.has(cluster.id) ? "checked" : ""} />
      <div class="cluster-name">${escapeHTML(cluster.name)}</div>
      <span class="topic-tag">${escapeHTML(cluster.topicKey)}</span>
    </div>
    <div class="metrics">
      <span><strong>${cluster.count}</strong> 条</span>
      <span>占比 <strong>${cluster.percent}%</strong></span>
      ${cluster.ignored ? '<span class="ignored-flag">已忽略</span>' : ""}
    </div>
    <div class="percent-bar"><div class="percent-fill" style="width:${Math.min(cluster.percent, 100)}%"></div></div>
    <div class="sentiment">
      <span class="chip positive">正面 ${cluster.sentiment.positive}</span>
      <span class="chip negative">负面 ${cluster.sentiment.negative}</span>
      <span class="chip neutral">中性 ${cluster.sentiment.neutral}</span>
      <span class="chip ${cluster.sentiment.label}">主导：${sentimentLabel(cluster.sentiment.label)}</span>
    </div>
    <div class="quote" title="代表原话">${escapeHTML(cluster.representative || "暂无原话")}</div>
    <div class="card-actions">
      <button class="btn btn-small" data-action="detail">查看原话</button>
      <button class="btn btn-small" data-action="rename">修改组名</button>
      <button class="btn btn-small" data-action="ignore">
        ${cluster.ignored ? "取消忽略" : "标记忽略"}
      </button>
    </div>`;

  card.querySelector('input[type="checkbox"]').addEventListener("change", (event) => {
    if (event.target.checked) selected.add(cluster.id);
    else selected.delete(cluster.id);
    renderClusters();
    renderMergeTarget();
  });
  card.querySelector('[data-action="detail"]').addEventListener("click", () => openDetail(cluster));
  card.querySelector('[data-action="rename"]').addEventListener("click", () => renameCluster(cluster));
  card.querySelector('[data-action="ignore"]').addEventListener("click", () =>
    toggleIgnore(cluster));
  return card;
}

async function renameCluster(cluster) {
  const name = window.prompt("输入新的主题名称：", cluster.name);
  if (name === null) return;
  const trimmed = name.trim();
  if (!trimmed) {
    toast("组名不能为空", true);
    return;
  }
  try {
    await api(`/api/clusters/${encodeURIComponent(cluster.id)}/rename`, {
      method: "POST",
      body: JSON.stringify({ name: trimmed }),
    });
    toast("组名已更新");
    await loadState();
  } catch (err) {
    toast(err.message, true);
  }
}

async function toggleIgnore(cluster) {
  try {
    await api(`/api/clusters/${encodeURIComponent(cluster.id)}/ignore`, {
      method: "POST",
      body: JSON.stringify({ ignored: !cluster.ignored }),
    });
    toast(cluster.ignored ? "已取消忽略" : "主题已标记忽略");
    await loadState();
  } catch (err) {
    toast(err.message, true);
  }
}

$("mergeBtn").addEventListener("click", async () => {
  const targetId = $("mergeTarget").value;
  const sources = [...selected].filter((id) => id !== targetId);
  if (sources.length === 0) {
    toast("请勾选需要合并的主题，且目标不能与选中主题相同", true);
    return;
  }
  const target = state.clusters.find((cluster) => cluster.id === targetId);
  const confirmed = window.confirm(
    `确认把 ${sources.length} 个主题合并到「${target ? target.name : "目标主题"}」吗？`);
  if (!confirmed) return;
  try {
    for (const sourceId of sources) {
      await api("/api/clusters/merge", {
        method: "POST",
        body: JSON.stringify({ targetId, sourceId }),
      });
    }
    selected.clear();
    toast("主题已合并");
    await loadState();
  } catch (err) {
    toast(err.message, true);
  }
});

function openDetail(cluster) {
  const feedbackById = new Map(state.feedback.map((item) => [item.id, item]));
  const list = $("detailList");
  list.innerHTML = "";
  $("detailTitle").textContent = `${cluster.name}（${cluster.count} 条）`;

  for (const id of cluster.feedbackIds) {
    const feedback = feedbackById.get(id);
    if (!feedback) continue;
    const item = document.createElement("li");
    item.innerHTML = `
      <div class="detail-meta">
        <span class="chip ${feedback.sentiment}">${sentimentLabel(feedback.sentiment)}</span>
        <span>${escapeHTML(feedback.source || "未知来源")}</span>
        <span>${formatTime(feedback.createdAt)}</span>
      </div>
      <div>${escapeHTML(feedback.content)}</div>`;
    list.append(item);
  }
  $("detailDialog").showModal();
}

$("detailClose").addEventListener("click", () => $("detailDialog").close());

$("resetBtn").addEventListener("click", async () => {
  const confirmed = window.confirm("确认清空全部反馈与主题？此操作会重置 JSON 存储文件。");
  if (!confirmed) return;
  try {
    await api("/api/reset", { method: "POST" });
    selected.clear();
    toast("工作台已清空");
    await loadState();
  } catch (err) {
    toast(err.message, true);
  }
});

loadState();
