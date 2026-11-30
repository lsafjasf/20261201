"use strict";

const $ = (id) => document.getElementById(id);
const state = { lastResults: [], lastQuery: "", lastKeywords: [], pollTimer: null };

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `请求失败 (${res.status})`);
  return data;
}

function toast(message, kind = "info", ms = 3200) {
  const el = document.createElement("div");
  el.className = `toast toast-${kind}`;
  el.textContent = message;
  $("toast-host").appendChild(el);
  setTimeout(() => el.remove(), ms);
}

function esc(s) {
  return String(s).replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[c]));
}

function setBadge(text, kind) {
  const b = $("index-badge");
  b.textContent = text;
  b.className = `badge badge-${kind}`;
}

async function loadConfig() {
  try {
    const data = await api("/api/config");
    $("doc-dir").value = data.config.doc_dir || "";
    $("model-url").value = data.config.model_url || "";
    $("model-name").value = data.config.model || "";
    renderIndexInfo(data.index_info, data.building);
  } catch (err) {
    toast(err.message, "err");
  }
}

function renderIndexInfo(info, building) {
  if (!info || !info.exists) {
    setBadge("未建立索引", "muted");
    $("index-info").textContent = "配置资料目录后点击「建立索引」。";
    return;
  }
  setBadgeOk(building);
  $("index-info").textContent =
    `索引目录：${info.root} ｜ 构建于 ${info.built_at} ｜ 文件 ${info.file_count} 个 ｜ 段落 ${info.para_count} 个`;
}

function setBadgeOk(building) {
  if (building) {
    setBadge("索引构建中…", "warn");
  } else {
    setBadge("索引可用", "ok");
  }
}

$("config-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  try {
    const data = await api("/api/config", {
      method: "PUT",
      body: JSON.stringify({
        doc_dir: $("doc-dir").value.trim(),
        model_url: $("model-url").value.trim(),
        model: $("model-name").value.trim(),
      }),
    });
    toast(data.message, "ok");
    $("model-url").value = data.config.model_url || "";
    $("model-name").value = data.config.model || "";
  } catch (err) {
    toast(err.message, "err");
  }
});

$("build-btn").addEventListener("click", async () => {
  try {
    const data = await api("/api/index/build", { method: "POST" });
    toast(data.message, "ok");
    $("stale-banner").classList.add("hidden");
    startProgressPolling();
  } catch (err) {
    toast(err.message, "err");
  }
});

function startProgressPolling() {
  clearInterval(state.pollTimer);
  $("build-progress").classList.remove("hidden");
  setBadge("索引构建中…", "warn");
  $("build-btn").disabled = true;
  state.pollTimer = setInterval(pollProgress, 600);
  pollProgress();
}

async function pollProgress() {
  try {
    const p = await api("/api/index/progress");
    const pct = p.total ? Math.round((p.scanned / p.total) * 100) : 0;
    $("progress-fill").style.width = `${pct}%`;
    $("progress-text").textContent =
      `${p.phase === "scan" ? "扫描文件" : "建立索引"}：已扫描 ${p.scanned}/${p.total}，已索引 ${p.indexed} 个文件`;
    if (!p.running && p.phase !== "scan" && p.phase !== "index") {
      clearInterval(state.pollTimer);
      $("build-btn").disabled = false;
      $("progress-text").textContent = p.message || "完成";
      if (p.phase === "done") {
        toast("索引构建完成", "ok");
        setBadge("索引可用", "ok");
        loadConfig();
      } else {
        toast(p.message || "索引构建失败", "err");
        setBadge("索引异常", "warn");
      }
      setTimeout(() => $("build-progress").classList.add("hidden"), 2500);
    }
  } catch (err) {
    clearInterval(state.pollTimer);
    $("build-btn").disabled = false;
    toast(err.message, "err");
  }
}

$("stale-btn").addEventListener("click", async () => {
  const banner = $("stale-banner");
  try {
    const data = await api("/api/index/stale");
    renderIndexInfo(data.index_info, false);
    const r = data.report;
    if (!r.stale) {
      banner.className = "banner banner-ok";
      banner.textContent = "索引是最新的，未检测到资料变化。";
      toast("索引状态正常", "ok");
    } else {
      const detail = []
        .concat((r.added || []).map((f) => `新增 ${f}`))
        .concat((r.changed || []).map((f) => `修改 ${f}`))
        .concat((r.removed || []).map((f) => `删除 ${f}`))
        .join("；");
      banner.className = "banner banner-warn";
      banner.innerHTML = `${esc(r.reason)} <button class="btn btn-primary" id="rebuild-link" style="margin-left:8px">立即重建</button><div class="muted" style="margin-top:6px">${esc(detail)}</div>`;
      toast("检测到资料变化，索引已过期", "warn", 5000);
      $("rebuild-link").addEventListener("click", () => $("build-btn").click());
    }
    banner.classList.remove("hidden");
  } catch (err) {
    toast(err.message, "err");
  }
});

$("search-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const query = $("query").value.trim();
  if (!query) {
    toast("请输入检索内容", "err");
    return;
  }
  try {
    const data = await api(`/api/search?q=${encodeURIComponent(query)}`);
    state.lastResults = data.results || [];
    state.lastQuery = data.query;
    state.lastKeywords = data.keywords || [];
    renderResults(data);
    if (data.warning) {
      const w = $("warning-line");
      w.textContent = data.warning;
      w.className = "banner banner-info";
      w.classList.remove("hidden");
    } else {
      $("warning-line").classList.add("hidden");
    }
    toast(`检索完成，命中 ${data.count} 个段落`, data.count ? "ok" : "info");
  } catch (err) {
    toast(err.message, "err");
  }
});

function renderResults(data) {
  $("keywords-line").textContent = data.keywords && data.keywords.length
    ? `模型提取关键词：${data.keywords.join(" / ")}`
    : "";
  const host = $("results");
  if (!data.results.length) {
    host.innerHTML = `<p class="muted">没有命中的段落，可换个说法再试。</p>`;
    return;
  }
  const cards = data.results.map((r) => `
    <article class="result">
      <div class="result-head">
        <button class="result-file" data-path="${esc(r.rel_path)}" data-line="${r.start_line}">${esc(r.rel_path)}</button>
        <span class="result-meta">修改时间 ${esc(r.mod_time)} ｜ 原文第 ${r.start_line}–${r.end_line} 行 ｜ 相关度 ${r.score}</span>
      </div>
      <p class="snippet">${r.snippet}</p>
    </article>`).join("");
  host.innerHTML = `
    <div class="row" style="margin-top:12px">
      <button class="btn btn-primary" id="save-btn">保存本次检索结果</button>
      <span class="muted">共 ${data.results.length} 条结果，点击文件名可打开原文</span>
    </div>
    ${cards}`;
  host.querySelectorAll(".result-file").forEach((btn) =>
    btn.addEventListener("click", () => openFile(btn.dataset.path, Number(btn.dataset.line))));
  $("save-btn").addEventListener("click", saveCurrent);
}

async function saveCurrent() {
  if (!state.lastResults.length) {
    toast("没有可保存的结果", "err");
    return;
  }
  try {
    const data = await api("/api/searches", {
      method: "POST",
      body: JSON.stringify({
        query: state.lastQuery,
        keywords: state.lastKeywords,
        results: state.lastResults.map(({ rel_path, mod_time, start_line, end_line, score, snippet }) =>
          ({ rel_path, mod_time, start_line, end_line, score, snippet })),
      }),
    });
    toast(`${data.message}（记录 #${data.item.id}）`, "ok");
    loadSaved();
  } catch (err) {
    toast(err.message, "err");
  }
}

async function loadSaved() {
  const host = $("saved-list");
  try {
    const doc = await api("/api/searches");
    if (!doc.items || !doc.items.length) {
      host.innerHTML = `<p class="muted">暂无保存记录。</p>`;
      return;
    }
    host.innerHTML = doc.items.slice().reverse().map((it) => `
      <div class="saved-item">
        <div>
          <div class="q">#${it.id} ${esc(it.query)}</div>
          <div class="sub">${esc(it.saved_at.replace("T", " ").slice(0, 19))} ｜ 命中 ${it.result_count} 条
            ${it.keywords && it.keywords.length ? "｜关键词 " + esc(it.keywords.join(" / ")) : ""}</div>
        </div>
        <div class="row">
          <button class="btn btn-ghost" data-reload="${it.id}">载入</button>
          <button class="btn btn-ghost" data-del="${it.id}">删除</button>
        </div>
      </div>`).join("");
    host.querySelectorAll("[data-del]").forEach((b) =>
      b.addEventListener("click", () => deleteSaved(b.dataset.del)));
    host.querySelectorAll("[data-reload]").forEach((b) =>
      b.addEventListener("click", () => reloadSaved(Number(b.dataset.reload), doc.items)));
  } catch (err) {
    toast(err.message, "err");
  }
}

function reloadSaved(id, items) {
  const it = items.find((x) => x.id === id);
  if (!it) return;
  $("query").value = it.query;
  state.lastResults = it.results.map((r) => ({ ...r, abs_path: "" }));
  state.lastQuery = it.query;
  state.lastKeywords = it.keywords || [];
  renderResults({ results: it.results, keywords: it.keywords });
  toast(`已载入保存记录 #${id}`, "info");
}

async function deleteSaved(id) {
  try {
    const data = await api(`/api/searches/${id}`, { method: "DELETE" });
    toast(data.message, "ok");
    loadSaved();
  } catch (err) {
    toast(err.message, "err");
  }
}

async function openFile(rel, line) {
  try {
    const data = await api(`/api/file?path=${encodeURIComponent(rel)}`);
    $("viewer-title").textContent = rel;
    $("viewer-path").textContent = `${data.abs_path}（${data.size} 字节）`;
    renderViewerContent(data.content, line || 1);
    $("viewer").classList.remove("hidden");
  } catch (err) {
    toast(err.message, "err");
  }
}

function renderViewerContent(content, focusLine) {
  const lines = content.split("\n");
  const pre = $("viewer-content");
  pre.innerHTML = lines.map((text, i) => {
    const n = i + 1;
    const cls = n >= focusLine && n <= focusLine + 2 ? " class=\"hl-line\"" : "";
    return `<span${cls}><span class="ln">${n}</span>${esc(text) || " "}</span>`;
  }).join("\n");
  requestAnimationFrame(() => {
    const target = pre.querySelector(".hl-line");
    if (target) target.scrollIntoView({ block: "center" });
  });
}

$("viewer-close").addEventListener("click", () => $("viewer").classList.add("hidden"));
$("viewer").addEventListener("click", (e) => {
  if (e.target === $("viewer")) $("viewer").classList.add("hidden");
});
$("copy-path-btn").addEventListener("click", async () => {
  const text = $("viewer-path").textContent.split("（")[0];
  try {
    await navigator.clipboard.writeText(text);
    toast("文件路径已复制", "ok");
  } catch {
    toast("复制失败，请手动选择路径", "err");
  }
});

loadConfig();
loadSaved();
pollProgressOnce();

async function pollProgressOnce() {
  try {
    const p = await api("/api/index/progress");
    if (p.running) startProgressPolling();
  } catch { /* ignore */ }
}
