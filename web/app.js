(() => {
  "use strict";

  const state = {
    articles: [],
    article: null,
    sample: null,
    generating: false,
    saving: false,
    dirty: false,
    revision: 0,
    syncedRevision: 0,
    syncPromise: Promise.resolve(true),
    drag: null,
  };

  const els = {
    articleTitle: document.querySelector("#articleTitle"),
    sourceInput: document.querySelector("#sourceInput"),
    charCount: document.querySelector("#charCount"),
    sampleButton: document.querySelector("#sampleButton"),
    emptySampleButton: document.querySelector("#emptySampleButton"),
    generateButton: document.querySelector("#generateButton"),
    generateLabel: document.querySelector("#generateLabel"),
    generateHint: document.querySelector("#generateHint"),
    newArticleButton: document.querySelector("#newArticleButton"),
    brandButton: document.querySelector("#brandButton"),
    recentList: document.querySelector("#recentList"),
    recentCount: document.querySelector("#recentCount"),
    emptyEditor: document.querySelector("#emptyEditor"),
    editorView: document.querySelector("#editorView"),
    draftTitle: document.querySelector("#draftTitle"),
    thesisText: document.querySelector("#thesisText"),
    syncText: document.querySelector("#syncText"),
    syncState: document.querySelector(".sync-state"),
    nodeStats: document.querySelector("#nodeStats"),
    outlineRoot: document.querySelector("#outlineRoot"),
    saveButton: document.querySelector("#saveButton"),
    sideSaveButton: document.querySelector("#sideSaveButton"),
    historyButton: document.querySelector("#historyButton"),
    viewAllHistory: document.querySelector("#viewAllHistory"),
    latestVersion: document.querySelector("#latestVersion"),
    versionDelta: document.querySelector("#versionDelta"),
    versionCaption: document.querySelector("#versionCaption"),
    draftState: document.querySelector("#draftState"),
    versionCount: document.querySelector("#versionCount"),
    versionList: document.querySelector("#versionList"),
    historyPreview: document.querySelector("#historyPreview"),
    drawerBackdrop: document.querySelector("#drawerBackdrop"),
    closeDrawer: document.querySelector("#closeDrawer"),
    drawerSummary: document.querySelector("#drawerSummary"),
    drawerHistory: document.querySelector("#drawerHistory"),
    versionModal: document.querySelector("#versionModal"),
    closeVersionModal: document.querySelector("#closeVersionModal"),
    versionModalKicker: document.querySelector("#versionModalKicker"),
    versionModalTitle: document.querySelector("#versionModalTitle"),
    versionPreview: document.querySelector("#versionPreview"),
    toastRegion: document.querySelector("#toastRegion"),
  };

  const actionGlyphs = {
    generate: "✦",
    title: "T",
    reorder: "↕",
    delete: "×",
    save: "✓",
    restore: "↺",
  };

  function element(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  }

  async function request(path, options = {}) {
    const response = await fetch(path, {
      ...options,
      headers: {
        ...(options.body ? { "Content-Type": "application/json" } : {}),
        ...(options.headers || {}),
      },
    });
    let payload = null;
    try {
      payload = await response.json();
    } catch {
      payload = null;
    }
    if (!response.ok) {
      throw new Error(payload?.error || "请求失败，请稍后重试");
    }
    return payload;
  }

  function showToast(message, type = "success") {
    const toast = element("div", `toast ${type === "error" ? "error" : ""}`, message);
    els.toastRegion.append(toast);
    window.setTimeout(() => toast.remove(), 3200);
  }

  function countNodes(nodes) {
    return nodes.reduce((total, node) => total + 1 + countNodes(node.children || []), 0);
  }

  function maxDepth(nodes, depth = 1) {
    if (!nodes.length) return 0;
    return nodes.reduce(
      (deepest, node) => Math.max(deepest, maxDepth(node.children || [], depth + 1)),
      depth,
    );
  }

  function findNode(nodes, id, parent = null) {
    for (let index = 0; index < nodes.length; index += 1) {
      const node = nodes[index];
      if (node.id === id) {
        return { node, nodes, parent, index };
      }
      const found = findNode(node.children || [], id, node);
      if (found) return found;
    }
    return null;
  }

  function timeLabel(value) {
    const date = new Date(value);
    const diff = Date.now() - date.getTime();
    if (Number.isNaN(diff)) return "";
    if (diff < 60_000) return "刚刚";
    if (diff < 3_600_000) return `${Math.floor(diff / 60_000)} 分钟前`;
    if (diff < 86_400_000) return `${Math.floor(diff / 3_600_000)} 小时前`;
    return new Intl.DateTimeFormat("zh-CN", {
      month: "numeric",
      day: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    }).format(date);
  }

  function fullTime(value) {
    return new Intl.DateTimeFormat("zh-CN", {
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
    }).format(new Date(value));
  }

  function updateCharCount() {
    const count = [...els.sourceInput.value].length;
    els.charCount.textContent = `${count.toLocaleString("zh-CN")} 字`;
    els.generateLabel.textContent = state.article ? "生成新提纲" : "生成三级提纲";
  }

  function markDirty() {
    state.dirty = true;
    state.revision += 1;
    renderSyncState("dirty");
    renderVersionCard();
  }

  function renderSyncState(mode) {
    els.syncState.classList.toggle("dirty", mode === "dirty");
    els.syncState.classList.toggle("saving", mode === "saving");
    els.syncText.textContent =
      mode === "saving" ? "正在同步…" : mode === "dirty" ? "有未保存修改" : "已同步";
  }

  function renderRecentArticles() {
    els.recentList.replaceChildren();
    els.recentCount.textContent = String(state.articles.length);
    if (!state.articles.length) {
      els.recentList.append(element("div", "recent-empty", "还没有文章，从一段原文开始。"));
      return;
    }
    state.articles.slice(0, 6).forEach((article) => {
      const button = element("button", "recent-item");
      button.type = "button";
      button.dataset.articleId = article.id;
      if (state.article?.id === article.id) button.classList.add("active");
      button.append(element("strong", "", article.title));
      const meta = element("span", "", `v${article.versionCount}`);
      if (article.dirty) meta.textContent += " · 草稿";
      button.append(meta);
      button.addEventListener("click", () => selectArticle(article.id));
      els.recentList.append(button);
    });
  }

  async function refreshArticles() {
    const payload = await request("/api/articles");
    state.articles = payload.articles || [];
    renderRecentArticles();
  }

  async function loadSample() {
    try {
      if (!state.sample) {
        state.sample = await request("/api/sample");
      }
      els.articleTitle.value = state.sample.title || "";
      els.sourceInput.value = state.sample.source || "";
      updateCharCount();
      els.sourceInput.focus();
      showToast("示例文章已载入，点击生成即可体验");
    } catch (error) {
      showToast(error.message, "error");
    }
  }

  function renderWorkspace() {
    const hasArticle = Boolean(state.article);
    els.emptyEditor.hidden = hasArticle;
    els.editorView.hidden = !hasArticle;
    if (!hasArticle) {
      renderRecentArticles();
      renderSyncState("synced");
      els.latestVersion.textContent = "—";
      els.versionDelta.textContent = "尚未开始";
      els.versionCaption.textContent = "生成提纲后，草稿和修改版本会显示在这里。";
      els.draftState.textContent = "等待输入";
      els.draftState.classList.remove("dirty");
      els.versionCount.textContent = "0";
      els.versionList.replaceChildren(element("div", "version-empty", "暂无已保存版本"));
      buildTimeline(els.historyPreview, []);
      els.sideSaveButton.disabled = true;
      els.saveButton.disabled = true;
      return;
    }

    els.draftTitle.value = state.article.draft.title;
    els.thesisText.textContent = state.article.draft.thesis;
    renderOutlineStats();
    renderOutline();
    renderVersionCard();
    renderVersions();
    renderHistory();
    renderRecentArticles();
    renderSyncState(state.dirty ? "dirty" : state.saving ? "saving" : "synced");
  }

  function renderOutlineStats() {
    const outline = state.article?.draft?.outline || [];
    const count = countNodes(outline);
    const depth = outline.length ? maxDepth(outline) : 0;
    els.nodeStats.textContent = `${depth} 级结构 · ${count} 个节点`;
  }

  function renderVersionCard() {
    const article = state.article;
    if (!article) return;
    const versions = article.versions || [];
    const latest = versions.length ? versions[versions.length - 1].number : 0;
    state.dirty = Boolean(article.dirty || state.dirty);
    els.latestVersion.textContent = String(latest);
    els.versionCount.textContent = String(versions.length);
    els.sideSaveButton.disabled = state.saving;
    els.saveButton.disabled = state.saving;
    els.draftState.classList.toggle("dirty", state.dirty);

    if (state.dirty) {
      els.draftState.textContent = "草稿有改动";
      els.versionDelta.textContent = "等待保存";
      els.versionCaption.textContent = `保存后生成 v${latest + 1}，上一版 v${latest} 不会被覆盖。`;
      els.sideSaveButton.querySelector("span:first-child").textContent = "保存草稿为新版本";
    } else {
      els.draftState.textContent = "已保存";
      els.versionDelta.textContent = latest ? "已保存版本" : "尚无版本";
      els.versionCaption.textContent = latest
        ? "当前内容已固化为版本，可继续调整或回看历史。"
        : "编辑完成后保存，生成第一个文章版本。";
      els.sideSaveButton.querySelector("span:first-child").textContent = "保存当前修改";
    }
  }

  function renderVersions() {
    els.versionList.replaceChildren();
    const versions = [...(state.article?.versions || [])].reverse();
    if (!versions.length) {
      els.versionList.append(element("div", "version-empty", "暂无已保存版本"));
      return;
    }
    versions.forEach((version, index) => {
      const button = element("button", `version-item ${index === 0 ? "current" : ""}`);
      button.type = "button";
      button.append(element("span", "version-badge", `v${version.number}`));
      const copy = element("span", "version-copy");
      copy.append(element("strong", "", version.title));
      copy.append(element("span", "", `${version.note || "文章版本"} · ${timeLabel(version.createdAt)}`));
      button.append(copy, element("span", "version-open", "↗"));
      button.addEventListener("click", () => openVersionPreview(version));
      els.versionList.append(button);
    });
  }

  function buildTimeline(container, entries, limit = entries.length) {
    container.replaceChildren();
    if (!entries.length) {
      container.append(element("div", "timeline empty", "还没有修改记录"));
      return;
    }
    entries.slice(0, limit).forEach((entry) => {
      const item = element("div", "timeline-item");
      item.dataset.action = entry.action;
      item.append(element("span", "timeline-dot", actionGlyphs[entry.action] || "·"));
      const copy = element("div", "timeline-copy");
      copy.append(element("strong", "", entry.label));
      if (entry.detail) copy.append(element("p", "", entry.detail));
      copy.append(element("time", "", timeLabel(entry.at)));
      item.append(copy);
      container.append(item);
    });
  }

  function renderHistory() {
    const entries = state.article?.history || [];
    buildTimeline(els.historyPreview, entries, 5);
    if (!els.drawerBackdrop.hidden) renderHistoryDrawer();
  }

  function renderHistoryDrawer() {
    const article = state.article;
    if (!article) return;
    const outline = article.draft.outline || [];
    els.drawerSummary.replaceChildren();
    const cells = [
      [countNodes(outline), "当前节点"],
      [article.versions.length, "已存版本"],
      [article.history.length, "条修改记录"],
    ];
    cells.forEach(([value, label]) => {
      const cell = element("div", "summary-cell");
      cell.append(element("strong", "", String(value)), element("span", "", label));
      els.drawerSummary.append(cell);
    });
    buildTimeline(els.drawerHistory, article.history || []);
  }

  function openHistoryDrawer() {
    if (!state.article) return;
    renderHistoryDrawer();
    els.drawerBackdrop.hidden = false;
    document.body.style.overflow = "hidden";
    els.closeDrawer.focus();
  }

  function closeHistoryDrawer() {
    els.drawerBackdrop.hidden = true;
    if (els.versionModal.hidden) document.body.style.overflow = "";
    els.historyButton?.focus();
  }

  function renderPreviewNodes(container, nodes, depth = 1) {
    nodes.forEach((node) => {
      const wrapper = element("div", `preview-node depth-${depth}`);
      const title = element("h3", "preview-node-title");
      title.append(element("span", "", `L${depth}`), document.createTextNode(node.title));
      wrapper.append(title);
      if (node.corePoint) {
        wrapper.append(element("p", "preview-node-core", `核心观点：${node.corePoint}`));
      }
      if (node.children?.length) {
        const children = element("div", "preview-children");
        renderPreviewNodes(children, node.children, depth + 1);
        wrapper.append(children);
      }
      container.append(wrapper);
    });
  }

  function openVersionPreview(version) {
    els.versionModalKicker.textContent = `VERSION SNAPSHOT · V${version.number}`;
    els.versionModalTitle.textContent = version.title;
    els.versionPreview.replaceChildren();
    const meta = element("div", "preview-meta");
    meta.append(
      element("span", "", fullTime(version.createdAt)),
      element("span", "", version.note || "文章版本"),
      element("span", "", `${countNodes(version.outline)} 个节点`),
    );
    els.versionPreview.append(meta);
    if (version.thesis) els.versionPreview.append(element("p", "preview-thesis", version.thesis));
    const nodes = element("div", "preview-outline");
    renderPreviewNodes(nodes, version.outline || []);
    els.versionPreview.append(nodes);
    els.versionModal.hidden = false;
    document.body.style.overflow = "hidden";
    els.closeVersionModal.focus();
  }

  function closeVersionPreview() {
    els.versionModal.hidden = true;
    if (els.drawerBackdrop.hidden) document.body.style.overflow = "";
    els.closeVersionModal.blur();
  }

  async function selectArticle(id, quiet = false) {
    if (state.article?.id === id) return;
    try {
      const synced = await flushPendingSync();
      if (!synced) {
        showToast("当前草稿同步失败，暂时无法切换文章", "error");
        return;
      }
      const article = await request(`/api/articles/${encodeURIComponent(id)}`);
      state.article = article;
      state.dirty = Boolean(article.dirty);
      state.revision = 0;
      state.syncedRevision = 0;
      state.syncPromise = Promise.resolve(true);
      els.articleTitle.value = article.draft.title;
      els.sourceInput.value = article.source;
      updateCharCount();
      renderWorkspace();
      if (!quiet) showToast("已载入文章草稿");
    } catch (error) {
      showToast(error.message, "error");
    }
  }

  async function startNewArticle() {
    const synced = await flushPendingSync();
    if (!synced) {
      showToast("草稿同步失败，暂时无法新建", "error");
      return;
    }
    state.article = null;
    state.dirty = false;
    state.revision = 0;
    state.syncedRevision = 0;
    els.articleTitle.value = "";
    els.sourceInput.value = "";
    updateCharCount();
    renderWorkspace();
    els.sourceInput.focus();
  }

  function renderOutline() {
    els.outlineRoot.replaceChildren();
    const outline = state.article?.draft?.outline || [];
    if (!outline.length) {
      const empty = element("div", "outline-empty");
      empty.append(element("strong", "", "提纲暂时是空的"), document.createTextNode("重新生成或返回原文调整内容。"));
      els.outlineRoot.append(empty);
      return;
    }
    outline.forEach((node, index) => {
      els.outlineRoot.append(createOutlineNode(node, 1, [index + 1]));
    });
  }

  function createOutlineNode(node, depth, path) {
    const wrapper = element("article", `outline-node level-${depth}`);
    wrapper.dataset.nodeId = node.id;
    const row = element("div", "node-row");

    const handle = element("button", "drag-handle");
    handle.type = "button";
    handle.draggable = true;
    handle.setAttribute("aria-label", `拖动「${node.title}」调整顺序`);
    handle.title = "拖动调整同层级顺序";

    const index = element("span", "node-index", path.join("."));
    const main = element("div", "node-main");
    const titleLine = element("div", "node-title-line");
    titleLine.append(element("span", "level-badge", `L${depth}`));

    const titleInput = element("input", "node-title");
    titleInput.type = "text";
    titleInput.maxLength = 120;
    titleInput.value = node.title;
    titleInput.setAttribute("aria-label", `L${depth} 节点标题`);
    titleInput.dataset.original = node.title;
    titleInput.addEventListener("input", () => {
      node.title = titleInput.value;
      markDirty();
    });
    titleInput.addEventListener("focus", () => {
      titleInput.dataset.original = node.title;
    });
    titleInput.addEventListener("keydown", (event) => {
      if (event.key === "Enter") {
        event.preventDefault();
        titleInput.blur();
      }
      if (event.key === "Escape") {
        event.preventDefault();
        node.title = titleInput.dataset.original || node.title;
        titleInput.value = node.title;
        titleInput.blur();
      }
    });
    titleInput.addEventListener("blur", () => finishNodeTitle(node, titleInput));
    titleLine.append(titleInput);
    main.append(titleLine);

    const core = element("div", "node-core");
    core.append(element("span", "core-label", depth === 1 ? "核心观点" : "观点"));
    core.append(element("p", "", node.corePoint));
    main.append(core);

    const remove = element("button", "node-delete", "×");
    remove.type = "button";
    remove.title = "删除节点";
    remove.setAttribute("aria-label", `删除「${node.title}」`);
    remove.addEventListener("click", (event) => {
      event.stopPropagation();
      deleteNode(node.id);
    });

    row.append(handle, index, main, remove);
    wrapper.append(row);

    handle.addEventListener("dragstart", (event) => beginDrag(event, node.id));
    handle.addEventListener("dragend", endDrag);
    row.addEventListener("dragover", (event) => handleDragOver(event, node.id));
    row.addEventListener("dragleave", (event) => {
      if (!row.contains(event.relatedTarget)) wrapper.classList.remove("drag-over", "drop-after");
    });
    row.addEventListener("drop", (event) => handleDrop(event, node.id));

    if (node.children?.length) {
      const children = element("div", `node-children level-${depth + 1}`);
      node.children.forEach((child, indexValue) => {
        children.append(createOutlineNode(child, depth + 1, [...path, indexValue + 1]));
      });
      wrapper.append(children);
    }
    return wrapper;
  }

  function finishNodeTitle(node, input) {
    const original = input.dataset.original || node.title;
    const next = input.value.trim();
    if (!next) {
      node.title = original;
      input.value = original;
      showToast("节点标题不能为空", "error");
      syncDraft("sync", "");
      return;
    }
    node.title = next;
    input.value = next;
    if (next === original) {
      if (state.dirty) syncDraft("sync", "");
      return;
    }
    syncDraft("title", `节点「${original}」改为「${next}」`);
  }

  function beginDrag(event, nodeId) {
    const found = findNode(state.article.draft.outline, nodeId);
    if (!found) return;
    state.drag = { id: nodeId, parentId: found.parent?.id || null };
    event.dataTransfer.effectAllowed = "move";
    event.dataTransfer.setData("text/plain", nodeId);
    const wrapper = event.currentTarget.closest(".outline-node");
    window.requestAnimationFrame(() => wrapper.classList.add("dragging"));
  }

  function endDrag() {
    document.querySelectorAll(".outline-node.dragging, .outline-node.drag-over").forEach((node) => {
      node.classList.remove("dragging", "drag-over", "drop-after");
    });
    state.drag = null;
  }

  function handleDragOver(event, targetId) {
    if (!state.drag || targetId === state.drag.id) return;
    const target = findNode(state.article.draft.outline, targetId);
    if (!target) return;
    const targetParentId = target.parent?.id || null;
    if (targetParentId !== state.drag.parentId) return;
    event.preventDefault();
    event.dataTransfer.dropEffect = "move";
    const wrapper = event.currentTarget.closest(".outline-node");
    const row = event.currentTarget.getBoundingClientRect();
    wrapper.classList.add("drag-over");
    wrapper.classList.toggle("drop-after", event.clientY > row.top + row.height / 2);
  }

  function handleDrop(event, targetId) {
    if (!state.drag) return;
    event.preventDefault();
    const source = findNode(state.article.draft.outline, state.drag.id);
    const target = findNode(state.article.draft.outline, targetId);
    if (!source || !target || source.nodes !== target.nodes || source.node === target.node) {
      endDrag();
      return;
    }
    const row = event.currentTarget.getBoundingClientRect();
    const placeAfter = event.clientY > row.top + row.height / 2;
    const originalOrder = source.nodes.map((item) => item.id).join(",");
    source.nodes.splice(source.index, 1);
    const targetIndex = source.nodes.indexOf(target.node);
    source.nodes.splice(placeAfter ? targetIndex + 1 : targetIndex, 0, source.node);
    const reordered = source.nodes.map((item) => item.id).join(",") !== originalOrder;
    const detail = `将「${source.node.title}」移到「${target.node.title}」${placeAfter ? "之后" : "之前"}`;
    endDrag();
    if (!reordered) return;
    markDirty();
    renderOutline();
    syncDraft("reorder", detail);
    showToast("已调整节点顺序");
  }

  function deleteNode(nodeId) {
    const found = findNode(state.article.draft.outline, nodeId);
    if (!found) return;
    if (!found.parent && found.nodes.length === 1) {
      showToast("提纲至少需要保留一个一级节点", "error");
      return;
    }
    const childCount = countNodes(found.node.children || []);
    const suffix = childCount ? `及其 ${childCount} 个子节点` : "";
    if (!window.confirm(`确定删除「${found.node.title}」${suffix}吗？`)) return;
    found.nodes.splice(found.index, 1);
    markDirty();
    renderOutline();
    renderOutlineStats();
    syncDraft("delete", `删除节点「${found.node.title}」${suffix}`);
    showToast("节点已删除，可保存为新版本");
  }

  function syncDraft(action, detail) {
    if (!state.article) return Promise.resolve(true);
    const articleId = state.article.id;
    const revision = state.revision;
    const payload = {
      title: state.article.draft.title,
      outline: state.article.draft.outline,
      action: action || "sync",
      detail: detail || "",
    };
    renderSyncState("saving");
    const run = state.syncPromise
      .catch(() => false)
      .then(async () => {
        const response = await request(`/api/articles/${encodeURIComponent(articleId)}/draft`, {
          method: "PATCH",
          body: JSON.stringify(payload),
        });
        if (state.article?.id !== articleId) return true;
        state.article.history = response.history;
        state.article.versions = response.versions;
        state.article.updatedAt = response.updatedAt;
        state.article.lastSavedAt = response.lastSavedAt;
        state.article.draft.updatedAt = response.draft.updatedAt;
        if (state.revision === revision) {
          state.article.draft.title = response.draft.title;
          state.article.draft.thesis = response.draft.thesis;
          state.article.dirty = response.dirty;
          state.dirty = response.dirty;
          state.syncedRevision = revision;
          renderSyncState(state.dirty ? "dirty" : "synced");
        } else {
          renderSyncState("dirty");
        }
        renderVersionCard();
        renderVersions();
        renderHistory();
        refreshArticles().catch(() => {});
        return true;
      })
      .catch((error) => {
        state.dirty = true;
        renderSyncState("dirty");
        renderVersionCard();
        showToast(error.message, "error");
        return false;
      });
    state.syncPromise = run;
    return run;
  }

  async function flushPendingSync() {
    const result = await state.syncPromise.catch(() => false);
    return result !== false;
  }

  async function generateArticle() {
    if (state.generating) return;
    const source = els.sourceInput.value.trim();
    const title = els.articleTitle.value.trim();
    if ([...source].length < 20) {
      showToast("请先粘贴至少 20 个字符的原文", "error");
      els.sourceInput.focus();
      return;
    }

    state.generating = true;
    els.generateButton.disabled = true;
    els.generateButton.classList.add("is-busy");
    els.generateLabel.textContent = "正在提取结构…";
    try {
      const synced = await flushPendingSync();
      if (!synced) {
        showToast("草稿同步失败，请重试", "error");
        return;
      }
      const article = await request("/api/articles", {
        method: "POST",
        body: JSON.stringify({ title, source }),
      });
      state.article = article;
      state.dirty = Boolean(article.dirty);
      state.revision = 0;
      state.syncedRevision = 0;
      state.syncPromise = Promise.resolve(true);
      await refreshArticles();
      renderWorkspace();
      document.querySelector(".outline-scroll")?.scrollTo({ top: 0 });
      showToast(`已生成 3 级提纲，共 ${countNodes(article.draft.outline)} 个节点`);
    } catch (error) {
      showToast(error.message, "error");
    } finally {
      state.generating = false;
      els.generateButton.disabled = false;
      els.generateButton.classList.remove("is-busy");
      updateCharCount();
    }
  }

  async function saveVersion() {
    if (!state.article || state.saving) return;
    if (!state.article.draft.title.trim()) {
      showToast("请先填写文章标题", "error");
      els.draftTitle.focus();
      return;
    }
    state.saving = true;
    renderSyncState("saving");
    els.saveButton.disabled = true;
    els.sideSaveButton.disabled = true;
    try {
      const synced = await flushPendingSync();
      if (!synced) {
        showToast("草稿同步失败，版本尚未保存", "error");
        return;
      }
      const article = await request(
        `/api/articles/${encodeURIComponent(state.article.id)}/versions`,
        {
          method: "POST",
          body: JSON.stringify({
            title: state.article.draft.title.trim(),
            outline: state.article.draft.outline,
            note: "编辑后保存",
          }),
        },
      );
      state.article = article;
      state.dirty = false;
      state.revision = 0;
      state.syncedRevision = 0;
      state.syncPromise = Promise.resolve(true);
      await refreshArticles();
      renderWorkspace();
      const latest = article.versions[article.versions.length - 1];
      showToast(`已保存为 v${latest?.number || article.versions.length}，可在右侧回看`);
    } catch (error) {
      showToast(error.message, "error");
    } finally {
      state.saving = false;
      renderVersionCard();
      renderSyncState(state.dirty ? "dirty" : "synced");
    }
  }

  function bindDraftTitleEvents() {
    els.draftTitle.addEventListener("input", () => {
      if (!state.article) return;
      state.article.draft.title = els.draftTitle.value;
      markDirty();
    });
    els.draftTitle.addEventListener("focus", () => {
      els.draftTitle.dataset.original = state.article?.draft.title || "";
    });
    els.draftTitle.addEventListener("keydown", (event) => {
      if (event.key === "Enter") {
        event.preventDefault();
        els.draftTitle.blur();
      }
      if (event.key === "Escape" && state.article) {
        event.preventDefault();
        state.article.draft.title = els.draftTitle.dataset.original || state.article.draft.title;
        els.draftTitle.value = state.article.draft.title;
        els.draftTitle.blur();
      }
    });
    els.draftTitle.addEventListener("blur", () => {
      if (!state.article) return;
      const original = els.draftTitle.dataset.original || state.article.draft.title;
      const next = els.draftTitle.value.trim();
      if (!next) {
        state.article.draft.title = original;
        els.draftTitle.value = original;
        showToast("文章标题不能为空", "error");
        syncDraft("sync", "");
        return;
      }
      state.article.draft.title = next;
      els.draftTitle.value = next;
      if (next === original) {
        if (state.dirty) syncDraft("sync", "");
        return;
      }
      syncDraft("title", `文章标题「${original}」改为「${next}」`);
    });
  }

  function bindEvents() {
    els.sourceInput.addEventListener("input", updateCharCount);
    els.sampleButton.addEventListener("click", loadSample);
    els.emptySampleButton.addEventListener("click", loadSample);
    els.generateButton.addEventListener("click", generateArticle);
    els.newArticleButton.addEventListener("click", startNewArticle);
    els.brandButton.addEventListener("click", startNewArticle);
    els.saveButton.addEventListener("click", saveVersion);
    els.sideSaveButton.addEventListener("click", saveVersion);
    els.historyButton.addEventListener("click", openHistoryDrawer);
    els.viewAllHistory.addEventListener("click", openHistoryDrawer);
    els.closeDrawer.addEventListener("click", closeHistoryDrawer);
    els.closeVersionModal.addEventListener("click", closeVersionPreview);
    els.drawerBackdrop.addEventListener("click", (event) => {
      if (event.target === els.drawerBackdrop) closeHistoryDrawer();
    });
    els.versionModal.addEventListener("click", (event) => {
      if (event.target.matches("[data-close-version]")) closeVersionPreview();
    });
    document.addEventListener("keydown", (event) => {
      if (event.key === "Escape") {
        if (!els.versionModal.hidden) closeVersionPreview();
        else if (!els.drawerBackdrop.hidden) closeHistoryDrawer();
        return;
      }
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "s") {
        event.preventDefault();
        saveVersion();
      }
    });
    window.addEventListener("beforeunload", (event) => {
      if (!state.dirty) return;
      event.preventDefault();
      event.returnValue = "";
    });
    bindDraftTitleEvents();
  }

  async function init() {
    bindEvents();
    updateCharCount();
    renderWorkspace();
    try {
      await refreshArticles();
      if (state.articles.length) {
        await selectArticle(state.articles[0].id, true);
      }
    } catch (error) {
      showToast(error.message, "error");
    }
  }

  init();
})();
