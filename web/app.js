(() => {
  "use strict";

  const TOPIC_W = 202;
  const TOPIC_H = 116;
  const ARTICLE_W = 184;
  const ARTICLE_H = 76;
  const STAGE_W = 900;
  const STAGE_H = 650;
  const SVG_NS = "http://www.w3.org/2000/svg";

  const $ = (selector, root = document) => root.querySelector(selector);
  const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];

  const dom = {
    articlePicker: $("#articlePicker"),
    articleSearch: $("#articleSearch"),
    selectedCount: $("#selectedCount"),
    selectedTotal: $(".heading-total"),
    selectActions: $("#selectActions"),
    selectMenuBtn: $("#selectMenuBtn"),
    mapTitleInput: $("#mapTitleInput"),
    generateBtn: $("#generateBtn"),
    generateLabel: $("#generateLabel"),
    generatingOverlay: $("#generatingOverlay"),
    mapTitle: $("#mapTitle"),
    mapMeta: $("#mapMeta"),
    mapModel: $("#mapModel"),
    topicCount: $("#topicCount"),
    linkCount: $("#linkCount"),
    lastSaved: $("#lastSaved"),
    syncStatus: $("#syncStatus"),
    syncText: $("#syncText"),
    canvasStage: $("#canvasStage"),
    canvasViewport: $("#canvasViewport"),
    edgeLayer: $("#edgeLayer"),
    nodeLayer: $("#nodeLayer"),
    emptyMap: $("#emptyMap"),
    inspectorBody: $("#inspectorBody"),
    resetInspectorBtn: $("#resetInspectorBtn"),
    autoLayoutBtn: $("#autoLayoutBtn"),
    exportBtn: $("#exportBtn"),
    legendBtn: $("#legendBtn"),
    legendPopover: $("#legendPopover"),
    mergeDialog: $("#mergeDialog"),
    mergeForm: $("#mergeForm"),
    mergeDescription: $("#mergeDescription"),
    mergeSource: $("#mergeSource"),
    mergeTargets: $("#mergeTargets"),
    confirmMergeBtn: $("#confirmMergeBtn"),
    cancelMergeBtn: $("#cancelMergeBtn"),
    toast: $("#toast"),
    toastText: $("#toastText")
  };

  const state = {
    articles: [],
    articleIndex: new Map(),
    maps: [],
    currentMap: null,
    selectedIds: new Set(),
    query: "",
    activeTopicId: null,
    activeArticleId: null,
    scale: 1,
    drag: null,
    saveTimer: null,
    toastTimer: null,
    mergeSourceId: null,
    generating: false
  };

  const esc = (value) => String(value ?? "").replace(/[&<>"']/g, (character) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;"
  })[character]);

  const delay = (milliseconds) => new Promise((resolve) => setTimeout(resolve, milliseconds));

  async function api(path, options = {}) {
    const response = await fetch(path, {
      ...options,
      headers: { "Content-Type": "application/json", ...(options.headers || {}) }
    });
    const payload = await response.json().catch(() => ({}));
    if (!response.ok) {
      throw new Error(payload.error || `请求失败（${response.status}）`);
    }
    return payload;
  }

  async function init() {
    setSync("saving", "正在载入工作区");
    try {
      const [articlePayload, mapPayload] = await Promise.all([
        api("/api/articles"),
        api("/api/maps")
      ]);
      state.articles = articlePayload.articles || [];
      state.articleIndex = new Map(state.articles.map((article) => [article.id, article]));
      state.maps = mapPayload.maps || [];
      state.currentMap = state.maps[0] || null;
      if (state.currentMap) {
        state.selectedIds = new Set(state.currentMap.selectedArticleIds || []);
        state.activeTopicId = state.currentMap.topics?.[0]?.id || null;
      }
      dom.selectedTotal.textContent = `/ ${state.articles.length}`;
      renderPicker();
      renderMap();
      renderInspector();
      setSync("saved", "已保存到本地");
      requestAnimationFrame(fitCanvas);
    } catch (error) {
      setSync("error", "载入失败");
      showToast(error.message);
      dom.inspectorBody.innerHTML = `<div class="empty-evidence">工作区载入失败。<br>${esc(error.message)}</div>`;
    }
  }

  function filteredArticles() {
    const query = state.query.trim().toLowerCase();
    if (!query) return state.articles;
    return state.articles.filter((article) => {
      const haystack = [
        article.title,
        article.authors,
        article.venue,
        ...(article.keywords || []),
        ...(article.themes || [])
      ].join(" ").toLowerCase();
      return haystack.includes(query);
    });
  }

  function renderPicker() {
    const articles = filteredArticles();
    dom.selectedCount.textContent = state.selectedIds.size;
    dom.generateBtn.disabled = state.generating || state.selectedIds.size === 0;
    if (articles.length === 0) {
      dom.articlePicker.innerHTML = `<div class="picker-empty">没有找到匹配的资料。<br>试试标题、主题或关键词。</div>`;
      return;
    }
    dom.articlePicker.innerHTML = articles.map((article) => {
      const selected = state.selectedIds.has(article.id);
      const statusClass = article.status === "精读" ? "focus" : article.status === "已读" ? "read" : "";
      return `
        <label class="picker-item${selected ? " is-selected" : ""}">
          <input type="checkbox" value="${esc(article.id)}"${selected ? " checked" : ""}>
          <span class="checkmark" aria-hidden="true"></span>
          <span class="picker-copy">
            <span class="picker-title">${esc(article.title)}</span>
            <span class="picker-meta">
              <span class="picker-status ${statusClass}"></span>
              ${article.year} · <em>${esc(article.venue)}</em> · ${esc(article.status)}
            </span>
          </span>
        </label>`;
    }).join("");
  }

  function updateSelectionSummary() {
    dom.selectedCount.textContent = state.selectedIds.size;
    dom.generateBtn.disabled = state.generating || state.selectedIds.size === 0;
  }

  function setGenerating(active) {
    state.generating = active;
    dom.generatingOverlay.hidden = !active;
    dom.generateBtn.disabled = active || state.selectedIds.size === 0;
    if (active) {
      dom.generateLabel.textContent = "正在整理资料";
    } else {
      dom.generateLabel.textContent = "生成主题地图";
    }
  }

  function selectedArticles() {
    return state.articles.filter((article) => state.selectedIds.has(article.id));
  }

  async function generateMap() {
    if (state.generating || state.selectedIds.size === 0) return;
    const title = dom.mapTitleInput.value.trim();
    setGenerating(true);
    setSync("saving", "正在生成主题结构");
    try {
      const [payload] = await Promise.all([
        api("/api/maps/generate", {
          method: "POST",
          body: JSON.stringify({
            articleIds: selectedArticles().map((article) => article.id),
            title
          })
        }),
        delay(850)
      ]);
      state.currentMap = payload.map;
      state.maps = [payload.map, ...state.maps.filter((item) => item.id !== payload.map.id)];
      state.selectedIds = new Set(payload.map.selectedArticleIds || []);
      state.activeTopicId = payload.map.topics?.[0]?.id || null;
      state.activeArticleId = null;
      dom.mapTitleInput.value = "";
      renderPicker();
      renderMap();
      renderInspector();
      requestAnimationFrame(fitCanvas);
      setSync("saved", "已保存到本地");
      const linkTotal = payload.map.topics.reduce((total, topic) => total + topic.links.length, 0);
      showToast(`已生成 ${payload.map.topics.length} 个主题、${linkTotal} 条资料关联`);
    } catch (error) {
      setSync("error", "生成失败");
      showToast(error.message);
    } finally {
      setGenerating(false);
    }
  }

  function setSync(mode, text) {
    dom.syncStatus.classList.remove("saving", "error");
    if (mode === "saving") dom.syncStatus.classList.add("saving");
    if (mode === "error") dom.syncStatus.classList.add("error");
    dom.syncText.textContent = text;
  }

  function showToast(message) {
    clearTimeout(state.toastTimer);
    dom.toastText.textContent = message;
    dom.toast.classList.add("visible");
    state.toastTimer = setTimeout(() => dom.toast.classList.remove("visible"), 3200);
  }

  function renderMap() {
    const map = state.currentMap;
    if (!map) {
      dom.mapTitle.textContent = "尚未生成主题地图";
      dom.mapMeta.textContent = "从左侧选择资料开始";
      dom.emptyMap.hidden = false;
      dom.nodeLayer.innerHTML = "";
      dom.edgeLayer.innerHTML = "";
      dom.topicCount.textContent = "0";
      dom.linkCount.textContent = "0";
      dom.lastSaved.textContent = "等待生成";
      return;
    }

    ensurePositions(map);
    const totalLinks = map.topics.reduce((sum, topic) => sum + topic.links.length, 0);
    dom.mapTitle.textContent = map.title;
    dom.mapMeta.textContent = `${map.selectedArticleIds.length} 篇资料 · 编辑于 ${formatTime(map.updatedAt)}`;
    dom.mapModel.textContent = (map.model || "local-mock-v1").toUpperCase();
    dom.topicCount.textContent = map.topics.length;
    dom.linkCount.textContent = totalLinks;
    dom.lastSaved.textContent = "已自动保存";
    dom.emptyMap.hidden = map.topics.length > 0;

    renderEdges();
    dom.nodeLayer.innerHTML = "";
    map.topics.forEach((topic, index) => {
      const node = createTopicNode(topic, index);
      dom.nodeLayer.appendChild(node);
    });
    articleOrder().forEach((article) => {
      const node = createArticleNode(article);
      dom.nodeLayer.appendChild(node);
    });
    drawActiveEdges();
  }

  function ensurePositions(map) {
    if (!map.articlePositions) map.articlePositions = {};
    const auto = autoPositions(map);
    map.topics.forEach((topic, index) => {
      if (!Number.isFinite(topic.position?.x) || !Number.isFinite(topic.position?.y)) {
        topic.position = auto.topics[index] || { x: 18, y: 44 };
      }
    });
    articleOrder(map).forEach((article, index) => {
      const current = map.articlePositions[article.id];
      if (!Number.isFinite(current?.x) || !Number.isFinite(current?.y)) {
        map.articlePositions[article.id] = auto.articles[index] || { x: 18, y: 330 };
      }
    });
  }

  function articleOrder(map = state.currentMap) {
    if (!map) return [];
    return map.selectedArticleIds
      .map((id) => state.articleIndex.get(id))
      .filter(Boolean);
  }

  function autoPositions(map = state.currentMap) {
    const topics = map?.topics || [];
    const articles = articleOrder(map);
    const topicGap = topics.length <= 2 ? 70 : topics.length === 3 ? 50 : 20;
    const topicRowWidth = topics.length * TOPIC_W + Math.max(0, topics.length - 1) * topicGap;
    const topicStart = Math.max(12, (STAGE_W - topicRowWidth) / 2);
    const columns = 4;
    const articleGap = 20;
    const articleRowWidth = Math.min(columns, articles.length) * ARTICLE_W +
      Math.max(0, Math.min(columns, articles.length) - 1) * articleGap;
    const articleStart = Math.max(18, (STAGE_W - articleRowWidth) / 2);

    return {
      topics: topics.map((_, index) => ({
        x: topicStart + index * (TOPIC_W + topicGap),
        y: 44
      })),
      articles: articles.map((_, index) => ({
        x: articleStart + (index % columns) * (ARTICLE_W + articleGap),
        y: 330 + Math.floor(index / columns) * 108
      }))
    };
  }

  function formatTime(value) {
    if (!value) return "刚刚";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "刚刚";
    return new Intl.DateTimeFormat("zh-CN", { hour: "2-digit", minute: "2-digit" }).format(date);
  }

  function createTopicNode(topic, index) {
    const node = document.createElement("article");
    node.className = "topic-node";
    node.tabIndex = 0;
    node.setAttribute("role", "button");
    node.setAttribute("aria-label", `主题：${topic.title}，${topic.links.length} 篇资料`);
    node.dataset.kind = "topic";
    node.dataset.id = topic.id;
    node.style.left = `${topic.position.x}px`;
    node.style.top = `${topic.position.y}px`;
    node.style.setProperty("--node-color", topic.color || "#e56e4f");
    if (state.activeTopicId === topic.id) node.classList.add("is-active");
    node.innerHTML = `
      <div class="topic-top">
        <span class="topic-kicker">${String(index + 1).padStart(2, "0")} · TOPIC</span>
        <button class="node-action" type="button" data-action="merge" title="合并这个主题" aria-label="合并主题 ${esc(topic.title)}">
          <svg viewBox="0 0 20 20" aria-hidden="true"><path d="M5 5h4v4H5V5Zm6 6h4v4h-4v-4Zm-2-2h4M9 9l3-3M9 9l3 3"/></svg>
        </button>
      </div>
      <h3 title="${esc(topic.title)}">${esc(topic.title)}</h3>
      <p class="topic-summary">${esc(topic.summary)}</p>
      <div class="topic-footer">
        <span><strong>${topic.links.length}</strong> 篇资料</span>
        <span class="node-open">查看依据 →</span>
      </div>`;
    attachNodeEvents(node, "topic", topic.id);
    return node;
  }

  function createArticleNode(article) {
    const map = state.currentMap;
    const linkedTopics = map.topics.filter((topic) => topic.links.some((link) => link.articleId === article.id));
    const node = document.createElement("article");
    node.className = "article-node";
    node.tabIndex = 0;
    node.setAttribute("role", "button");
    node.setAttribute("aria-label", `资料：${article.title}`);
    node.dataset.kind = "article";
    node.dataset.id = article.id;
    const position = map.articlePositions[article.id];
    node.style.left = `${position.x}px`;
    node.style.top = `${position.y}px`;
    if (linkedTopics.length === 0) node.classList.add("is-orphan");
    if (state.activeArticleId === article.id) node.classList.add("is-active");
    const statusClass = article.status === "精读" ? "focus" : article.status === "已读" ? "read" : "";
    node.innerHTML = `
      <div class="article-meta">${article.year} <i class="article-dot"></i> <em>${esc(article.venue)}</em></div>
      <h4 title="${esc(article.title)}">${esc(article.title)}</h4>
      <div class="article-footer">
        <span class="article-state ${statusClass}">${esc(article.status)}</span>
        <span class="article-links">${linkedTopics.length} 个主题</span>
      </div>`;
    attachNodeEvents(node, "article", article.id);
    return node;
  }

  function renderEdges() {
    const map = state.currentMap;
    dom.edgeLayer.innerHTML = "";
    if (!map) return;
    map.topics.forEach((topic) => {
      topic.links.forEach((link) => {
        const article = state.articleIndex.get(link.articleId);
        if (!article) return;
        const path = document.createElementNS(SVG_NS, "path");
        path.classList.add("edge");
        path.dataset.topicId = topic.id;
        path.dataset.articleId = article.id;
        path.style.setProperty("--edge-color", topic.color || "#aaa08c");
        path.setAttribute("d", connectionPath(topic, map.articlePositions[article.id]));
        dom.edgeLayer.appendChild(path);
      });
    });
  }

  function connectionPath(topic, articlePosition) {
    if (!articlePosition) return "";
    const startX = topic.position.x + TOPIC_W / 2;
    const startY = topic.position.y + TOPIC_H;
    const endX = articlePosition.x + ARTICLE_W / 2;
    const endY = articlePosition.y;
    const bend = Math.max(35, Math.abs(endY - startY) * 0.48);
    return `M ${startX} ${startY} C ${startX} ${startY + bend}, ${endX} ${endY - bend}, ${endX} ${endY}`;
  }

  function drawEdges() {
    const map = state.currentMap;
    if (!map) return;
    $$(".edge", dom.edgeLayer).forEach((path) => {
      const topic = map.topics.find((item) => item.id === path.dataset.topicId);
      if (!topic) return;
      path.setAttribute("d", connectionPath(topic, map.articlePositions[path.dataset.articleId]));
    });
    drawActiveEdges();
  }

  function drawActiveEdges() {
    const focusedArticle = state.activeArticleId;
    const focusedTopic = focusedArticle ? null : state.activeTopicId;
    $$(".edge", dom.edgeLayer).forEach((path) => {
      const matchesArticle = focusedArticle && path.dataset.articleId === focusedArticle;
      const matchesTopic = focusedTopic && path.dataset.topicId === focusedTopic;
      const active = Boolean(matchesArticle || matchesTopic);
      path.classList.toggle("is-highlighted", active);
      path.classList.toggle("is-muted", Boolean((focusedArticle || focusedTopic) && !active));
    });
    $$(".article-node", dom.nodeLayer).forEach((node) => {
      const linkedToActive = focusedTopic && state.currentMap?.topics
        .find((topic) => topic.id === focusedTopic)?.links
        .some((link) => link.articleId === node.dataset.id);
      node.classList.toggle("is-active", node.dataset.id === focusedArticle);
      node.classList.toggle("is-faded", Boolean(focusedTopic && !linkedToActive));
    });
  }

  function fitCanvas() {
    const width = dom.canvasViewport.clientWidth;
    const height = dom.canvasViewport.clientHeight;
    if (!width || !height) return;
    state.scale = Math.min((width - 10) / STAGE_W, (height - 10) / STAGE_H, 1);
    dom.canvasStage.style.transform = `scale(${state.scale})`;
    dom.canvasStage.style.left = `${Math.max(0, (width - STAGE_W * state.scale) / 2)}px`;
  }

  function attachNodeEvents(node, kind, id) {
    const mergeButton = $("[data-action='merge']", node);
    if (mergeButton) {
      mergeButton.addEventListener("click", (event) => {
        event.stopPropagation();
        openMergeDialog(id);
      });
    }

    node.addEventListener("pointerdown", (event) => {
      if (event.button !== 0 || event.target.closest("button") || state.generating) return;
      event.preventDefault();
      const position = kind === "topic"
        ? state.currentMap.topics.find((topic) => topic.id === id)?.position
        : state.currentMap.articlePositions[id];
      if (!position) return;
      state.drag = {
        kind,
        id,
        node,
        pointerId: event.pointerId,
        startClientX: event.clientX,
        startClientY: event.clientY,
        startX: position.x,
        startY: position.y,
        moved: false
      };
      node.setPointerCapture(event.pointerId);
      node.classList.add("is-dragging");
    });

    node.addEventListener("pointermove", (event) => {
      const drag = state.drag;
      if (!drag || drag.node !== node || drag.pointerId !== event.pointerId) return;
      const dx = (event.clientX - drag.startClientX) / state.scale;
      const dy = (event.clientY - drag.startClientY) / state.scale;
      if (Math.abs(dx) + Math.abs(dy) > 3) drag.moved = true;
      const width = kind === "topic" ? TOPIC_W : ARTICLE_W;
      const height = kind === "topic" ? TOPIC_H : ARTICLE_H;
      const x = clamp(drag.startX + dx, 4, STAGE_W - width - 4);
      const y = clamp(drag.startY + dy, 4, STAGE_H - height - 4);
      savePositionLocally(kind, id, x, y);
      node.style.left = `${x}px`;
      node.style.top = `${y}px`;
      drawEdges();
    });

    const finishDrag = (event) => {
      const drag = state.drag;
      if (!drag || drag.node !== node || drag.pointerId !== event.pointerId) return;
      node.classList.remove("is-dragging");
      if (node.hasPointerCapture(event.pointerId)) node.releasePointerCapture(event.pointerId);
      state.drag = null;
      if (drag.moved) {
        scheduleLayoutSave();
      } else if (kind === "topic") {
        selectTopic(id);
      } else {
        selectArticle(id);
      }
    };
    node.addEventListener("pointerup", finishDrag);
    node.addEventListener("pointercancel", finishDrag);

    node.addEventListener("keydown", (event) => {
      if (event.key !== "Enter" && event.key !== " ") return;
      event.preventDefault();
      if (kind === "topic") selectTopic(id);
      else selectArticle(id);
    });
  }

  function clamp(value, min, max) {
    return Math.min(Math.max(value, min), Math.max(min, max));
  }

  function savePositionLocally(kind, id, x, y) {
    if (!state.currentMap) return;
    if (kind === "topic") {
      const topic = state.currentMap.topics.find((item) => item.id === id);
      if (topic) topic.position = { x, y };
    } else {
      state.currentMap.articlePositions[id] = { x, y };
    }
  }

  function scheduleLayoutSave() {
    state.layoutRevision = (state.layoutRevision || 0) + 1;
    clearTimeout(state.saveTimer);
    setSync("saving", "正在保存布局");
    dom.lastSaved.textContent = "调整待保存";
    state.saveTimer = setTimeout(saveLayoutNow, 280);
  }

  async function saveLayoutNow() {
    const map = state.currentMap;
    if (!map) return;
    const revision = state.layoutRevision || 0;
    const payload = {
      topics: map.topics.map((topic) => ({
        id: topic.id,
        x: topic.position.x,
        y: topic.position.y
      })),
      articles: articleOrder(map).map((article) => ({
        id: article.id,
        x: map.articlePositions[article.id].x,
        y: map.articlePositions[article.id].y
      }))
    };
    try {
      const response = await api(`/api/maps/${encodeURIComponent(map.id)}/layout`, {
        method: "PUT",
        body: JSON.stringify(payload)
      });
      if ((state.layoutRevision || 0) === revision) {
        state.currentMap = response.map;
        updateMapInList(response.map);
        dom.lastSaved.textContent = `已保存 ${formatTime(response.map.updatedAt)}`;
        setSync("saved", "已保存到本地");
      }
    } catch (error) {
      setSync("error", "布局保存失败");
      dom.lastSaved.textContent = "保存失败";
      showToast(error.message);
    }
  }

  function updateMapInList(map) {
    state.maps = [map, ...state.maps.filter((item) => item.id !== map.id)];
  }

  function selectTopic(id) {
    state.activeTopicId = id;
    state.activeArticleId = null;
    renderMap();
    renderInspector();
  }

  function selectArticle(id) {
    state.activeTopicId = null;
    state.activeArticleId = id;
    renderMap();
    renderInspector();
  }

  function showOverview() {
    state.activeTopicId = null;
    state.activeArticleId = null;
    renderMap();
    renderInspector();
  }

  function autoLayout() {
    if (!state.currentMap) {
      showToast("请先生成一张主题地图");
      return;
    }
    const positions = autoPositions(state.currentMap);
    state.currentMap.topics.forEach((topic, index) => {
      topic.position = positions.topics[index];
    });
    articleOrder().forEach((article, index) => {
      state.currentMap.articlePositions[article.id] = positions.articles[index];
    });
    renderMap();
    scheduleLayoutSave();
    showToast("已按主题重新排列节点");
  }

  function renderInspector() {
    if (!state.currentMap) {
      dom.inspectorBody.innerHTML = `
        <div class="detail-kicker">INSPECTOR</div>
        <h2 class="detail-title">尚无主题</h2>
        <p class="detail-summary">先在左侧勾选一组资料，再让本地 Mock 模型提取主题。生成后，这里会显示每条关联的简短依据。</p>`;
      return;
    }
    if (state.activeArticleId) {
      renderArticleInspector(state.activeArticleId);
      return;
    }
    const topic = state.currentMap.topics.find((item) => item.id === state.activeTopicId);
    if (topic) {
      renderTopicInspector(topic);
      return;
    }
    renderOverviewInspector();
  }

  function renderTopicInspector(topic) {
    const topicIndex = state.currentMap.topics.findIndex((item) => item.id === topic.id);
    const confidence = topic.links.length
      ? topic.links.reduce((sum, link) => sum + (link.confidence || 0), 0) / topic.links.length
      : 0;
    const links = topic.links.map((link) => {
      const article = state.articleIndex.get(link.articleId);
      if (!article) return "";
      const percent = Math.round((link.confidence || 0) * 100);
      return `
        <li class="evidence-item">
          <div class="evidence-top">
            <span class="evidence-source">${article.year} · <em>${esc(article.venue)}</em> · ${esc(article.authors)}</span>
            <button class="delete-link" type="button" data-action="delete-link"
              data-topic-id="${esc(topic.id)}" data-article-id="${esc(article.id)}"
              title="删除这条错误关联" aria-label="删除 ${esc(article.title)} 与本主题的关联">
              <svg viewBox="0 0 20 20" aria-hidden="true"><path d="m5 5 10 10M15 5 5 15"/></svg>
            </button>
          </div>
          <div class="evidence-title">${esc(article.title)}</div>
          <p class="evidence-rationale">${esc(link.rationale)}</p>
          <div class="evidence-foot">
            <span>关联度 ${percent}%</span>
            <span class="confidence-track"><span class="confidence-fill" style="width:${percent}%"></span></span>
            <span>· 点击节点可继续编辑</span>
          </div>
        </li>`;
    }).join("");
    dom.inspectorBody.innerHTML = `
      <div style="--detail-color:${esc(topic.color || "#e56e4f")}">
        <div class="detail-kicker">
          <span class="detail-color"></span>
          TOPIC ${String(topicIndex + 1).padStart(2, "0")} / ${state.currentMap.topics.length}
        </div>
        <h2 class="detail-title">${esc(topic.title)}</h2>
        <p class="detail-summary">${esc(topic.summary)}</p>
        <div class="detail-stats">
          <div class="detail-stat"><strong>${topic.links.length}</strong><span>支撑资料</span></div>
          <div class="detail-stat"><strong>${Math.round(confidence * 100)}%</strong><span>平均关联度</span></div>
        </div>
        <div class="detail-actions">
          <button class="button button-quiet" type="button" data-action="merge-topic" ${state.currentMap.topics.length < 2 ? "disabled" : ""}>
            <svg viewBox="0 0 20 20" aria-hidden="true"><path d="M5 5h4v4H5V5Zm6 6h4v4h-4v-4Zm-2-2h4M9 9l3-3M9 9l3 3"/></svg>
            合并到其他主题
          </button>
          <button class="button button-quiet" type="button" data-action="overview">全部主题</button>
        </div>
        <div class="section-label">
          <span>支撑资料与依据</span>
          <small>${topic.links.length} 条 · 可删除错误关联</small>
        </div>
        ${links ? `<ul class="evidence-list">${links}</ul>` : `<div class="empty-evidence">这个主题暂时没有支撑资料。<br>可以把它合并到更合适的主题。</div>`}
      </div>`;
    dom.inspectorBody.scrollTop = 0;
  }

  function renderOverviewInspector() {
    const topics = state.currentMap.topics;
    const linkTotal = topics.reduce((sum, topic) => sum + topic.links.length, 0);
    dom.inspectorBody.innerHTML = `
      <div class="detail-kicker">MAP OVERVIEW</div>
      <h2 class="detail-title">主题总览</h2>
      <p class="overview-intro">一张地图由 ${topics.length} 个主题与 ${linkTotal} 条资料关联组成。点击主题或画布节点，查看支撑文章与生成依据。</p>
      <div class="detail-stats">
        <div class="detail-stat"><strong>${topics.length}</strong><span>可编辑主题</span></div>
        <div class="detail-stat"><strong>${linkTotal}</strong><span>资料关联</span></div>
      </div>
      <div class="section-label"><span>全部主题</span><small>按节点顺序</small></div>
      <ul class="overview-list">
        ${topics.map((topic) => `
          <li>
            <button class="overview-item" type="button" data-action="inspect-topic" data-topic-id="${esc(topic.id)}" style="--overview-color:${esc(topic.color || "#e56e4f")}">
              <i class="overview-swatch"></i>
              <span class="overview-copy">
                <strong>${esc(topic.title)}</strong>
                <span>${esc(topic.summary)}</span>
              </span>
              <span class="overview-count">${topic.links.length} 篇</span>
            </button>
          </li>`).join("")}
      </ul>`;
    dom.inspectorBody.scrollTop = 0;
  }

  function renderArticleInspector(articleId) {
    const article = state.articleIndex.get(articleId);
    if (!article) {
      renderOverviewInspector();
      return;
    }
    const topicLinks = state.currentMap.topics
      .map((topic) => ({ topic, link: topic.links.find((link) => link.articleId === articleId) }))
      .filter((item) => item.link);
    dom.inspectorBody.innerHTML = `
      <div class="detail-kicker"><span class="detail-color" style="background:#777f76"></span>MATERIAL / ${article.year}</div>
      <h2 class="detail-title">${esc(article.title)}</h2>
      <p class="article-detail-meta">${esc(article.authors)}<br>${esc(article.venue)} · 被引 ${article.citations} 次 · ${esc(article.readTime)}</p>
      <p class="article-abstract">${esc(article.abstract)}</p>
      <div class="keyword-row">${(article.keywords || []).map((keyword) => `<span class="keyword-chip">${esc(keyword)}</span>`).join("")}</div>
      <div class="section-label"><span>所属主题</span><small>${topicLinks.length} 条关联</small></div>
      ${topicLinks.map(({ topic, link }) => `
        <button class="article-topic-link" type="button" data-action="inspect-topic" data-topic-id="${esc(topic.id)}">
          <i style="--link-color:${esc(topic.color || "#e56e4f")}"></i>
          <strong>${esc(topic.title)}</strong>
          <span>${Math.round((link.confidence || 0) * 100)}%</span>
        </button>
        <p class="evidence-rationale">${esc(link.rationale)}</p>`).join("")}
      ${topicLinks.length === 0 ? `<div class="empty-evidence">这篇资料暂未归入任何主题。<br>可从主题检查器中合并或重新生成。</div>` : ""}
      <div class="detail-actions" style="margin-top:18px">
        <button class="button button-quiet" type="button" data-action="overview">返回主题总览</button>
      </div>`;
    dom.inspectorBody.scrollTop = 0;
  }

  async function deleteAssociation(topicId, articleId) {
    const article = state.articleIndex.get(articleId);
    setSync("saving", "正在删除关联");
    try {
      const response = await api(
        `/api/maps/${encodeURIComponent(state.currentMap.id)}/topics/${encodeURIComponent(topicId)}/links/${encodeURIComponent(articleId)}`,
        { method: "DELETE" }
      );
      state.currentMap = response.map;
      updateMapInList(response.map);
      state.activeArticleId = null;
      state.activeTopicId = response.map.topics.some((topic) => topic.id === topicId) ? topicId : null;
      renderMap();
      renderInspector();
      dom.lastSaved.textContent = `已保存 ${formatTime(response.map.updatedAt)}`;
      setSync("saved", "已保存到本地");
      showToast(`已删除「${article?.title || "该资料"}」的错误关联`);
    } catch (error) {
      setSync("error", "删除失败");
      showToast(error.message);
    }
  }

  function openMergeDialog(sourceId) {
    const map = state.currentMap;
    if (!map) return;
    const source = map.topics.find((topic) => topic.id === sourceId);
    const targets = map.topics.filter((topic) => topic.id !== sourceId);
    if (!source || targets.length === 0) {
      showToast("至少需要两个主题才能合并");
      return;
    }
    state.mergeSourceId = sourceId;
    dom.mergeDescription.textContent = "把当前主题的资料与依据并入另一个主题，保留更完整的结构。";
    dom.mergeSource.innerHTML = `
      <i style="--source-color:${esc(source.color || "#e56e4f")}"></i>
      <strong>${esc(source.title)}</strong>
      <span>${source.links.length} 篇资料</span>`;
    dom.mergeTargets.innerHTML = targets.map((topic, index) => `
      <label class="merge-target">
        <input type="radio" name="mergeTarget" value="${esc(topic.id)}"${index === 0 ? " checked" : ""}>
        <i style="--target-color:${esc(topic.color || "#e56e4f")}"></i>
        <strong>${esc(topic.title)}</strong>
        <span>${topic.links.length} 篇</span>
      </label>`).join("");
    dom.confirmMergeBtn.disabled = false;
    dom.mergeDialog.showModal();
  }

  async function handleMergeSubmit(event) {
    event.preventDefault();
    if (event.submitter && event.submitter !== dom.confirmMergeBtn) {
      dom.mergeDialog.close();
      return;
    }
    const target = $("input[name='mergeTarget']:checked", dom.mergeTargets);
    if (!target || !state.mergeSourceId || !state.currentMap) {
      showToast("请选择要合并到的目标主题");
      return;
    }
    const source = state.currentMap.topics.find((topic) => topic.id === state.mergeSourceId);
    const targetTopic = state.currentMap.topics.find((topic) => topic.id === target.value);
    dom.confirmMergeBtn.disabled = true;
    setSync("saving", "正在合并主题");
    try {
      const response = await api(`/api/maps/${encodeURIComponent(state.currentMap.id)}/merge`, {
        method: "POST",
        body: JSON.stringify({ sourceId: state.mergeSourceId, targetId: target.value })
      });
      state.currentMap = response.map;
      updateMapInList(response.map);
      state.activeTopicId = target.value;
      state.activeArticleId = null;
      dom.mergeDialog.close();
      renderMap();
      renderInspector();
      dom.lastSaved.textContent = `已保存 ${formatTime(response.map.updatedAt)}`;
      setSync("saved", "已保存到本地");
      const linkTotal = response.map.topics
        .find((topic) => topic.id === target.value)?.links.length || 0;
      showToast(`已将「${source?.title || "主题"}」并入「${targetTopic?.title || "目标主题"}」，保留 ${linkTotal} 条关联`);
    } catch (error) {
      dom.confirmMergeBtn.disabled = false;
      setSync("error", "合并失败");
      showToast(error.message);
    }
  }

  function exportMap() {
    if (!state.currentMap) {
      showToast("当前没有可导出的主题地图");
      return;
    }
    const articles = articleOrder().map((article) => article);
    const payload = {
      exportedAt: new Date().toISOString(),
      model: state.currentMap.model,
      map: state.currentMap,
      articles
    };
    const blob = new Blob([JSON.stringify(payload, null, 2)], { type: "application/json" });
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = `sift-${state.currentMap.id}.json`;
    document.body.appendChild(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
    showToast("主题地图已导出为 JSON");
  }

  function toggleSelectActions() {
    dom.selectActions.hidden = !dom.selectActions.hidden;
  }

  function bindEvents() {
    dom.articleSearch.addEventListener("input", (event) => {
      state.query = event.target.value;
      renderPicker();
    });

    dom.articlePicker.addEventListener("change", (event) => {
      const input = event.target.closest("input[type='checkbox']");
      if (!input) return;
      if (input.checked) state.selectedIds.add(input.value);
      else state.selectedIds.delete(input.value);
      input.closest(".picker-item")?.classList.toggle("is-selected", input.checked);
      updateSelectionSummary();
    });

    dom.selectActions.addEventListener("click", (event) => {
      const action = event.target.closest("[data-select]")?.dataset.select;
      if (!action) return;
      const visible = filteredArticles();
      if (action === "all") visible.forEach((article) => state.selectedIds.add(article.id));
      else visible.forEach((article) => state.selectedIds.delete(article.id));
      renderPicker();
    });

    dom.selectMenuBtn.addEventListener("click", toggleSelectActions);
    dom.generateBtn.addEventListener("click", generateMap);
    dom.mapTitleInput.addEventListener("keydown", (event) => {
      if (event.key === "Enter") generateMap();
    });
    dom.autoLayoutBtn.addEventListener("click", autoLayout);
    dom.resetInspectorBtn.addEventListener("click", showOverview);
    dom.exportBtn.addEventListener("click", exportMap);

    dom.inspectorBody.addEventListener("click", (event) => {
      const trigger = event.target.closest("[data-action]");
      if (!trigger) return;
      const action = trigger.dataset.action;
      if (action === "delete-link") {
        deleteAssociation(trigger.dataset.topicId, trigger.dataset.articleId);
      } else if (action === "merge-topic" && state.activeTopicId) {
        openMergeDialog(state.activeTopicId);
      } else if (action === "inspect-topic") {
        selectTopic(trigger.dataset.topicId);
      } else if (action === "inspect-article") {
        selectArticle(trigger.dataset.articleId);
      } else if (action === "overview") {
        showOverview();
      }
    });

    dom.legendBtn.addEventListener("click", (event) => {
      event.stopPropagation();
      dom.legendPopover.hidden = !dom.legendPopover.hidden;
    });
    document.addEventListener("click", (event) => {
      if (!dom.legendPopover.hidden && !event.target.closest("#legendPopover")) {
        dom.legendPopover.hidden = true;
      }
    });

    dom.mergeForm.addEventListener("submit", handleMergeSubmit);
    dom.cancelMergeBtn.addEventListener("click", () => {
      state.mergeSourceId = null;
      dom.mergeDialog.close();
    });
    $("[data-close-merge]").addEventListener("click", () => dom.mergeDialog.close());
    dom.mergeDialog.addEventListener("close", () => {
      state.mergeSourceId = null;
      dom.confirmMergeBtn.disabled = false;
    });
    dom.mergeDialog.addEventListener("click", (event) => {
      if (event.target === dom.mergeDialog) dom.mergeDialog.close();
    });

    const resizeObserver = new ResizeObserver(() => fitCanvas());
    resizeObserver.observe(dom.canvasViewport);
    window.addEventListener("resize", fitCanvas);
  }

  bindEvents();
  init();
})();
