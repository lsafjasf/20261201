const $ = (selector, root = document) => root.querySelector(selector);

const state = {
  doc: null,
  tones: [],
  tone: "professional",
  analysis: null,
  selected: new Set(),
  loading: false,
  applying: false,
  analyzeToken: 0,
  pendingCheckout: null,
};

const dom = {
  topDocumentTitle: $("#topDocumentTitle"),
  topVersionPill: $("#topVersionPill"),
  documentTitle: $("#documentTitle"),
  currentVersionLabel: $("#currentVersionLabel"),
  branchHint: $("#branchHint"),
  charCount: $("#charCount"),
  sentenceCount: $("#sentenceCount"),
  savedCount: $("#savedCount"),
  versionCount: $("#versionCount"),
  historyTree: $("#historyTree"),
  toneTabs: $("#toneTabs"),
  toneDescription: $("#toneDescription"),
  analysisSummary: $("#analysisSummary"),
  suggestionList: $("#suggestionList"),
  protectedTotal: $("#protectedTotal"),
  protectionGroups: $("#protectionGroups"),
  impactEmpty: $("#impactEmpty"),
  impactList: $("#impactList"),
  selectionCount: $("#selectionCount"),
  selectionTitle: $("#selectionTitle"),
  selectionDetail: $("#selectionDetail"),
  applyButton: $("#applyButton"),
  undoButton: $("#undoButton"),
  refreshButton: $("#refreshButton"),
  selectAllButton: $("#selectAllButton"),
  editSourceButton: $("#editSourceButton"),
  compareDialog: $("#compareDialog"),
  compareTitle: $("#compareTitle"),
  compareContent: $("#compareContent"),
  editDialog: $("#editDialog"),
  editForm: $("#editForm"),
  editTitle: $("#editTitle"),
  editText: $("#editText"),
  checkoutDialog: $("#checkoutDialog"),
  checkoutCopy: $("#checkoutCopy"),
  confirmCheckoutButton: $("#confirmCheckoutButton"),
  toast: $("#toast"),
};

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, (char) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;",
  })[char]);
}

function currentVersion() {
  if (!state.doc) return null;
  return state.doc.versions.find((version) => version.id === state.doc.currentVersionId) ?? null;
}

function versionById(id) {
  return state.doc?.versions.find((version) => version.id === id) ?? null;
}

function formatTime(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  return new Intl.DateTimeFormat("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(date);
}

function toast(message) {
  dom.toast.textContent = message;
  dom.toast.classList.add("is-visible");
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => dom.toast.classList.remove("is-visible"), 3200);
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: {
      "Content-Type": "application/json",
      ...(options.headers ?? {}),
    },
  });
  const data = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(data.error || `请求失败（${response.status}）`);
  }
  return data;
}

function renderDocument() {
  const version = currentVersion();
  if (!state.doc || !version) return;
  const parent = versionById(version.parentId);
  const siblingCount = parent
    ? state.doc.versions.filter((candidate) => candidate.parentId === parent.id).length
    : 0;
  const childCount = state.doc.versions.filter((candidate) => candidate.parentId === version.id).length;
  const charTotal = Array.from(version.text.replace(/\s/g, "")).length;

  dom.topDocumentTitle.textContent = state.doc.title;
  dom.topVersionPill.textContent = `V${version.number}`;
  dom.documentTitle.textContent = state.doc.title;
  dom.currentVersionLabel.textContent = `CURRENT VERSION · V${version.number}`;
  dom.charCount.textContent = String(charTotal);
  dom.sentenceCount.textContent = String(version.sentences.length);
  dom.savedCount.textContent = String(state.doc.versions.length);
  dom.versionCount.textContent = String(state.doc.versions.length);

  if (!parent) {
    dom.branchHint.textContent = childCount > 0 ? "分支根节点" : "原始版本";
  } else if (siblingCount > 1) {
    const index = state.doc.versions
      .filter((candidate) => candidate.parentId === parent.id)
      .sort((a, b) => a.number - b.number)
      .findIndex((candidate) => candidate.id === version.id);
    dom.branchHint.textContent = `分支 ${index + 1}/${siblingCount}`;
  } else {
    dom.branchHint.textContent = `继承 V${parent.number}`;
  }

  dom.undoButton.disabled = !parent || state.loading;
  dom.undoButton.title = parent ? `回到 V${parent.number}` : "已经是根版本";
  renderHistory();
}

function renderHistory() {
  if (!state.doc) return;
  const children = new Map();
  for (const version of state.doc.versions) {
    const key = version.parentId || "__root__";
    if (!children.has(key)) children.set(key, []);
    children.get(key).push(version);
  }
  for (const list of children.values()) {
    list.sort((a, b) => a.number - b.number);
  }

  const rows = [];
  const visited = new Set();
  const visit = (version, depth) => {
    if (visited.has(version.id)) return;
    visited.add(version.id);
    const branchChildren = children.get(version.id) ?? [];
    const isCurrent = version.id === state.doc.currentVersionId;
    const isBranch = branchChildren.length > 1;
    const changeLabel = version.change?.summary || version.label;
    rows.push(`
      <div class="history-node" data-depth="${depth}">
        <div class="version-node ${isCurrent ? "is-current" : ""} ${isBranch ? "is-branch" : ""}"
             data-version-id="${escapeHTML(version.id)}">
          <span class="version-topline">
            <span class="version-number">V${version.number}</span>
            ${isCurrent ? '<span class="version-current-tag">当前</span>' : ""}
          </span>
          <span class="version-title">${escapeHTML(changeLabel)}</span>
          <span class="version-meta">${formatTime(version.createdAt)} · ${version.sentences.length} 句</span>
          <span class="version-actions">
            <button class="version-action" type="button" data-history-action="compare"
                    data-version-id="${escapeHTML(version.id)}">对照</button>
            ${isCurrent ? "" : `
              <button class="version-action" type="button" data-history-action="checkout"
                      data-version-id="${escapeHTML(version.id)}">回到此版</button>`}
          </span>
        </div>
      </div>`);
    for (const child of branchChildren) visit(child, depth + 1);
  };

  const roots = children.get("__root__") ?? [];
  for (const root of roots) visit(root, 0);
  for (const version of state.doc.versions) visit(version, 0);
  dom.historyTree.innerHTML = rows.join("");
}

function renderTones() {
  dom.toneTabs.innerHTML = state.tones.map((tone, index) => `
    <button class="tone-tab ${tone.id === state.tone ? "is-active" : ""}" type="button"
            role="tab" aria-selected="${tone.id === state.tone}" data-tone="${escapeHTML(tone.id)}">
      <strong>${escapeHTML(tone.name)}</strong>
      <span>0${index + 1} · ${escapeHTML(tone.short)}</span>
    </button>`).join("");
  const active = state.tones.find((tone) => tone.id === state.tone);
  dom.toneDescription.textContent = active?.description ?? "";
}

function refreshInspector() {
  if (!state.analysis) {
    dom.protectedTotal.textContent = "0";
    dom.protectionGroups.innerHTML = "";
    return;
  }
  const items = state.analysis.protected ?? [];
  dom.protectedTotal.textContent = String(items.length);
  const groups = [
    ["term", "T", "术语"],
    ["number", "N", "数字"],
    ["quote", "Q", "引用"],
    ["negation", "!", "否定范围"],
  ];
  dom.protectionGroups.innerHTML = groups.map(([kind, icon, label]) => {
    const values = items.filter((item) => item.kind === kind);
    if (!values.length) return "";
    return `
      <details class="protection-group" data-kind="${kind}" ${kind === "term" ? "open" : ""}>
        <summary>
          <span class="protection-icon">${icon}</span>
          <strong>${label}</strong>
          <span class="protection-count">${values.length}</span>
        </summary>
        <div class="protection-values">
          ${values.map((item) => {
            const text = item.kind === "negation" ? item.scope : item.value;
            const count = item.occurrences > 1 ? ` ×${item.occurrences}` : "";
            return `<span class="protection-value" title="${escapeHTML(item.value)}">${escapeHTML(text)}${count}</span>`;
          }).join("")}
        </div>
      </details>`;
  }).join("") || '<p class="impact-empty">当前文稿没有识别到保护项。</p>';
}

function selectedItems() {
  if (!state.analysis) return [];
  return state.analysis.items.filter((item) => state.selected.has(item.id));
}

function renderSuggestions() {
  if (!state.analysis) {
    dom.suggestionList.innerHTML = `
      <div class="empty-card">
        <p>还没有可审阅的建议。</p>
        <button class="button button-outline" type="button" data-retry-analyze>重新生成</button>
      </div>`;
    dom.analysisSummary.textContent = "选择语气后生成逐句建议";
    renderSelection();
    return;
  }

  const items = state.analysis.items;
  const validIds = new Set(items.filter((item) => item.changed).map((item) => item.id));
  for (const id of state.selected) {
    if (!validIds.has(id)) state.selected.delete(id);
  }

  const singleCount = items.filter((item) => item.kind === "sentence").length;
  const crossCount = items.filter((item) => item.kind === "cross").length;
  dom.analysisSummary.textContent =
    `${singleCount} 条逐句建议${crossCount ? ` · ${crossCount} 条跨句建议` : ""} · 已检查 ${state.analysis.protected.length} 个保护片段`;
  dom.suggestionList.innerHTML = items.map((item, index) => suggestionCard(item, index)).join("");
  renderSelection();
}

function suggestionCard(item, index) {
  const selected = state.selected.has(item.id);
  const protectedCount = item.protected.length;
  const sourceRefs = item.originalSentences.flatMap((sentence) => sentence.sourceRefs ?? []);
  const kindLabel = item.kind === "cross" ? "跨句改写" : "单句改写";
  const indexLabel = item.kind === "cross" ? "↔" : String(index + 1).padStart(2, "0");
  const changedChips = item.changes.map((change) => `
    <span class="change-chip">${escapeHTML(change.label)} · ${escapeHTML(change.from)} → ${escapeHTML(change.to || "删除")}</span>
  `).join("");
  const protectedChips = item.protected.slice(0, 5).map((entry) => `
    <span class="protected-chip ${entry.kind === "negation" ? "negation" : ""}">${escapeHTML(entry.label)} · ${escapeHTML(entry.kind === "negation" ? entry.scope : entry.value)}</span>
  `).join("");
  const extraProtected = protectedCount > 5
    ? `<span class="protected-chip">另有 ${protectedCount - 5} 项</span>`
    : "";

  const comparison = item.kind === "cross"
    ? renderCrossComparison(item)
    : renderSingleComparison(item, sourceRefs);

  return `
    <article class="suggestion-card ${selected ? "is-selected" : ""} ${!item.changed ? "is-disabled" : ""} ${item.kind === "cross" ? "is-cross" : ""}"
             data-suggestion-id="${escapeHTML(item.id)}">
      <label class="card-check" title="${item.changed ? "选择此建议" : "建议保留原句"}">
        <input type="checkbox" data-select-id="${escapeHTML(item.id)}"
               ${selected ? "checked" : ""} ${!item.changed ? "disabled" : ""}>
        <span class="custom-check" aria-hidden="true"></span>
      </label>
      <div class="card-body">
        <header class="card-head">
          <span class="sentence-index">${indexLabel}</span>
          <span class="card-kind ${item.kind === "cross" ? "cross-kind" : ""}">${kindLabel}</span>
          ${item.kind === "cross" ? '<span class="mini-badge">跨句</span>' : ""}
          <span class="mini-badge safe">保护 ${protectedCount} 项</span>
          ${!item.changed ? '<span class="mini-badge">建议保留</span>' : ""}
          <span class="card-impact">${escapeHTML(item.impact)}</span>
          <button class="card-expand" type="button" data-compare-suggestion="${escapeHTML(item.id)}">放大对照</button>
        </header>
        ${comparison}
        ${item.kind === "cross" ? `
          <div class="impact-strip">
            <strong>影响范围</strong>
            <span>${escapeHTML(item.originalSentences.map((sentence) => (sentence.sourceRefs ?? []).join("、")).join(" → "))}</span>
            <span class="impact-arrow">/</span>
            <span>保留 ${item.originalSentences.length} 条原句引用</span>
          </div>` : ""}
        <div class="reason-panel">
          <span class="reason-mark">?</span>
          <p><strong>修改理由</strong>${escapeHTML(item.reason)}</p>
        </div>
        ${changedChips ? `<div class="change-chips">${changedChips}</div>` : ""}
        ${protectedChips ? `<div class="protected-chips">${protectedChips}${extraProtected}</div>` : ""}
      </div>
    </article>`;
}

function renderSingleComparison(item, sourceRefs) {
  return `
    <div class="compare-stack">
      <div class="compare-column original">
        <span class="quote-label">原文 ${sourceRefs.map((ref) => `<span class="source-ref">${escapeHTML(ref)}</span>`).join("")}</span>
        <p class="sentence-copy">${escapeHTML(item.originalSentences[0]?.text ?? "")}</p>
      </div>
      <div class="compare-column proposed">
        <span class="quote-label">建议 <span class="source-ref">${item.changed ? "已保护关键片段" : "保持原样"}</span></span>
        <p class="sentence-copy">${escapeHTML(item.proposedSentences[0] ?? "")}</p>
      </div>
    </div>`;
}

function renderCrossComparison(item) {
  const original = item.originalSentences.map((sentence) => `
    <div class="cross-source">
      <span class="cross-source-index">${escapeHTML((sentence.sourceRefs ?? []).join("、") || "原句")}</span>
      <p class="sentence-copy">${escapeHTML(sentence.text)}</p>
    </div>`).join("");
  const proposed = item.proposedSentences.map((text, index) => `
    <p class="sentence-copy"><span class="cross-source-index">${String(index + 1).padStart(2, "0")}</span> ${escapeHTML(text)}</p>
  `).join("");
  return `
    <div class="cross-compare">
      <div class="compare-column original cross-column">
        <span class="quote-label">原句引用 ${item.originalSentences.map((sentence) => `<span class="source-ref">${escapeHTML((sentence.sourceRefs ?? []).join("、"))}</span>`).join("")}</span>
        ${original}
      </div>
      <div class="compare-column proposed cross-column">
        <span class="quote-label">跨句建议 <span class="source-ref">逐句对照</span></span>
        ${proposed}
      </div>
    </div>`;
}

function renderSelection() {
  const items = selectedItems();
  const affected = new Set();
  for (const item of items) {
    for (const id of item.sentenceIds) affected.add(id);
  }
  const crossCount = items.filter((item) => item.kind === "cross").length;
  dom.selectionCount.textContent = String(items.length);
  dom.applyButton.disabled = state.loading || state.applying || items.length === 0;
  dom.applyButton.innerHTML = state.applying
    ? "正在应用…"
    : '应用已选改写 <span aria-hidden="true">→</span>';
  dom.impactEmpty.hidden = items.length > 0;
  dom.impactList.hidden = items.length === 0;

  if (!items.length) {
    dom.selectionTitle.textContent = "尚未选择建议";
    dom.selectionDetail.textContent = "勾选句子后可部分采纳，其余内容保持原样";
    dom.impactList.innerHTML = "";
  } else {
    dom.selectionTitle.textContent = `已选 ${items.length} 处建议`;
    dom.selectionDetail.textContent =
      `${affected.size} 句受影响${crossCount ? ` · 含 ${crossCount} 处跨句改写` : ""} · 未选内容保持原样`;
    dom.impactList.innerHTML = items.map((item) => `
      <div class="impact-item ${item.kind === "cross" ? "cross" : ""}">
        <strong>${item.kind === "cross" ? "跨句改写" : "单句改写"}</strong>
        <span>${escapeHTML(item.impact)}</span>
      </div>`).join("") + `
      <div class="impact-total">
        <span>实际影响</span>
        <strong>${items.length} 处建议 / ${affected.size} 句</strong>
      </div>`;
  }

  const singles = state.analysis?.items.filter((item) => item.kind === "sentence" && item.changed) ?? [];
  const allSinglesSelected = singles.length > 0 && singles.every((item) => state.selected.has(item.id));
  dom.selectAllButton.textContent = allSinglesSelected ? "清空选择" : "全选可改写句";
  dom.selectAllButton.disabled = singles.length === 0 || state.loading;
}

async function analyze() {
  if (!state.doc) return;
  const token = ++state.analyzeToken;
  state.loading = true;
  state.selected.clear();
  dom.suggestionList.innerHTML = `
    <div class="loading-card">
      <span class="spinner"></span>
      <p>正在检查保护项并生成建议…</p>
    </div>`;
  dom.refreshButton.disabled = true;
  renderTones();
  renderSelection();
  try {
    const result = await api(`/api/documents/${encodeURIComponent(state.doc.id)}/analyze`, {
      method: "POST",
      body: JSON.stringify({ tone: state.tone }),
    });
    if (token !== state.analyzeToken) return;
    state.analysis = result;
    state.loading = false;
    dom.refreshButton.disabled = false;
    renderSuggestions();
    refreshInspector();
  } catch (error) {
    if (token !== state.analyzeToken) return;
    state.loading = false;
    state.analysis = null;
    dom.refreshButton.disabled = false;
    dom.suggestionList.innerHTML = `
      <div class="empty-card">
        <p>${escapeHTML(error.message)}</p>
        <button class="button button-outline" type="button" data-retry-analyze>重试</button>
      </div>`;
    toast(error.message);
    renderSelection();
    refreshInspector();
  }
}

async function applySelected() {
  const items = selectedItems();
  if (!items.length || !state.analysis || state.loading || state.applying) return;
  state.applying = true;
  renderSelection();
  try {
    const data = await api(`/api/documents/${encodeURIComponent(state.doc.id)}/apply`, {
      method: "POST",
      body: JSON.stringify({
        baseVersionId: state.analysis.baseVersionId,
        tone: state.analysis.tone,
        suggestionIds: items.map((item) => item.id),
      }),
    });
    state.doc = data.document;
    state.analysis = null;
    state.selected.clear();
    state.applying = false;
    renderDocument();
    toast(data.message);
    await analyze();
  } catch (error) {
    state.applying = false;
    toast(error.message);
    renderSelection();
    if (error.message.includes("重新生成") || error.message.includes("重叠")) {
      await analyze();
    }
  }
}

function openSuggestionCompare(id) {
  const item = state.analysis?.items.find((candidate) => candidate.id === id);
  if (!item) return;
  const originals = item.originalSentences.map((sentence) => `
    <div class="cross-source">
      <span class="cross-source-index">${escapeHTML((sentence.sourceRefs ?? []).join("、") || "原句")}</span>
      <p class="sentence-copy">${escapeHTML(sentence.text)}</p>
    </div>`).join("");
  const proposals = item.proposedSentences.map((text) => `
    <p class="sentence-copy">${escapeHTML(text)}</p>`).join("");
  dom.compareTitle.textContent = `${item.kind === "cross" ? "跨句" : "单句"}建议对照`;
  dom.compareContent.innerHTML = `
    <div class="compare-content-grid">
      <div class="compare-pane before">
        <h3>原句引用</h3>
        ${originals}
      </div>
      <div class="compare-pane after">
        <h3>建议版本${item.changed ? "" : " · 建议保留"}</h3>
        ${proposals}
      </div>
    </div>
    <div class="impact-strip">
      <strong>影响范围</strong>
      <span>${escapeHTML(item.impact)}</span>
    </div>
    <div class="reason-panel">
      <span class="reason-mark">?</span>
      <p><strong>修改理由</strong>${escapeHTML(item.reason)}</p>
    </div>`;
  dom.compareDialog.showModal();
}

function openVersionCompare(versionId) {
  const target = versionById(versionId);
  const current = currentVersion();
  if (!target || !current) return;
  dom.compareTitle.textContent = `当前 V${current.number} 与 V${target.number} 对照`;
  dom.compareContent.innerHTML = `
    <div class="compare-content-grid">
      <div class="compare-pane before">
        <h3>CURRENT · V${current.number} · ${escapeHTML(current.label)}</h3>
        ${renderVersionSentences(current)}
      </div>
      <div class="compare-pane after">
        <h3>HISTORY · V${target.number} · ${escapeHTML(target.label)}</h3>
        ${renderVersionSentences(target)}
      </div>
    </div>
    <p class="modal-note">对照只读；回到历史版本不会删除当前版本，后续改写会从所选版本生成新分支。</p>`;
  dom.compareDialog.showModal();
}

function renderVersionSentences(version) {
  return version.sentences.map((sentence) => `
    <div class="cross-source">
      <span class="cross-source-index">${escapeHTML((sentence.sourceRefs ?? []).join("、") || sentence.id)}</span>
      <p class="sentence-copy">${escapeHTML(sentence.text)}</p>
    </div>`).join("");
}

function openCheckout(versionId) {
  const target = versionById(versionId);
  const current = currentVersion();
  if (!target || !current) return;
  state.pendingCheckout = versionId;
  dom.checkoutCopy.textContent = `当前为 V${current.number}（${current.label}），将回到 V${target.number}（${target.label}）。`;
  dom.checkoutDialog.showModal();
}

async function confirmCheckout() {
  if (!state.pendingCheckout || state.loading) return;
  const versionId = state.pendingCheckout;
  dom.confirmCheckoutButton.disabled = true;
  dom.confirmCheckoutButton.textContent = "正在切换…";
  try {
    const data = await api(`/api/documents/${encodeURIComponent(state.doc.id)}/checkout`, {
      method: "POST",
      body: JSON.stringify({ versionId }),
    });
    state.doc = data.document;
    state.analysis = null;
    state.selected.clear();
    state.pendingCheckout = null;
    dom.checkoutDialog.close();
    renderDocument();
    toast(data.message);
    await analyze();
  } catch (error) {
    toast(error.message);
  } finally {
    dom.confirmCheckoutButton.disabled = false;
    dom.confirmCheckoutButton.textContent = "回到此版本";
  }
}

function openEditor() {
  const current = currentVersion();
  if (!current) return;
  dom.editTitle.value = state.doc.title;
  dom.editText.value = current.text;
  dom.editDialog.showModal();
  dom.editTitle.focus();
}

async function saveSource(event) {
  event.preventDefault();
  const title = dom.editTitle.value.trim();
  const text = dom.editText.value.trim();
  if (!text) {
    toast("原文不能为空");
    return;
  }
  const submit = dom.editForm.querySelector('[type="submit"]');
  submit.disabled = true;
  submit.textContent = "正在保存…";
  try {
    const data = await api(`/api/documents/${encodeURIComponent(state.doc.id)}/source`, {
      method: "PUT",
      body: JSON.stringify({ title, text }),
    });
    state.doc = data.document;
    state.analysis = null;
    state.selected.clear();
    dom.editDialog.close();
    renderDocument();
    toast(data.message);
    await analyze();
  } catch (error) {
    toast(error.message);
  } finally {
    submit.disabled = false;
    submit.textContent = "保存为新版本";
  }
}

function bindEvents() {
  dom.toneTabs.addEventListener("click", (event) => {
    const button = event.target.closest("[data-tone]");
    if (!button || button.dataset.tone === state.tone) return;
    state.tone = button.dataset.tone;
    renderTones();
    analyze();
  });

  dom.refreshButton.addEventListener("click", analyze);
  dom.applyButton.addEventListener("click", applySelected);
  dom.editSourceButton.addEventListener("click", openEditor);
  dom.editForm.addEventListener("submit", saveSource);
  dom.confirmCheckoutButton.addEventListener("click", confirmCheckout);

  dom.undoButton.addEventListener("click", () => {
    const current = currentVersion();
    if (current?.parentId) openCheckout(current.parentId);
  });

  dom.selectAllButton.addEventListener("click", () => {
    if (!state.analysis) return;
    const singles = state.analysis.items.filter((item) => item.kind === "sentence" && item.changed);
    const allSelected = singles.length > 0 && singles.every((item) => state.selected.has(item.id));
    state.selected.clear();
    if (!allSelected) {
      for (const item of singles) state.selected.add(item.id);
    }
    renderSuggestions();
  });

  dom.suggestionList.addEventListener("change", (event) => {
    const checkbox = event.target.closest("[data-select-id]");
    if (!checkbox) return;
    const item = state.analysis?.items.find((candidate) => candidate.id === checkbox.dataset.selectId);
    if (!item) return;
    if (checkbox.checked) {
      const conflicts = selectedItems().filter((selected) =>
        selected.sentenceIds.some((id) => item.sentenceIds.includes(id)));
      for (const conflict of conflicts) state.selected.delete(conflict.id);
      state.selected.add(item.id);
      if (conflicts.length) {
        toast("已取消与跨句范围重叠的选择，避免重复改写");
      }
    } else {
      state.selected.delete(item.id);
    }
    renderSuggestions();
  });

  dom.suggestionList.addEventListener("click", (event) => {
    const compareButton = event.target.closest("[data-compare-suggestion]");
    if (compareButton) {
      openSuggestionCompare(compareButton.dataset.compareSuggestion);
      return;
    }
    if (event.target.closest("[data-retry-analyze]")) analyze();
  });

  dom.historyTree.addEventListener("click", (event) => {
    const action = event.target.closest("[data-history-action]");
    if (action) {
      if (action.dataset.historyAction === "compare") openVersionCompare(action.dataset.versionId);
      if (action.dataset.historyAction === "checkout") openCheckout(action.dataset.versionId);
      return;
    }
    const node = event.target.closest("[data-version-id]");
    if (node) openVersionCompare(node.dataset.versionId);
  });

  document.querySelectorAll("[data-close-dialog]").forEach((button) => {
    button.addEventListener("click", () => {
      document.getElementById(button.dataset.closeDialog)?.close();
    });
  });

  for (const dialog of document.querySelectorAll("dialog")) {
    dialog.addEventListener("click", (event) => {
      if (event.target === dialog) dialog.close();
    });
  }
}

async function init() {
  bindEvents();
  try {
    const data = await api("/api/bootstrap");
    state.doc = data.document;
    state.tones = data.tones;
    state.tone = data.tones[0]?.id ?? "professional";
    renderDocument();
    renderTones();
    refreshInspector();
    renderSelection();
    await analyze();
  } catch (error) {
    dom.suggestionList.innerHTML = `
      <div class="empty-card">
        <p>${escapeHTML(error.message)}</p>
        <button class="button button-outline" type="button" onclick="location.reload()">刷新重试</button>
      </div>`;
    dom.analysisSummary.textContent = "无法连接本地服务";
    toast(error.message);
  }
}

init();
