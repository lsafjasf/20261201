"use strict";

const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];

const elements = {
  composeView: $("#composeView"),
  historyView: $("#historyView"),
  breadcrumbTitle: $("#breadcrumbTitle"),
  toChips: $("#toChips"),
  recipientInput: $("#recipientInput"),
  addRecipient: $("#addRecipient"),
  ccText: $("#ccText"),
  subjectInput: $("#subjectInput"),
  subjectField: $("#subjectField"),
  subjectCounter: $("#subjectCounter"),
  staleBadge: $("#staleBadge"),
  refreshSubjectBtn: $("#refreshSubjectBtn"),
  bodyInput: $("#bodyInput"),
  bodyCount: $("#bodyCount"),
  saveState: $("#saveState"),
  saveText: $("#saveText"),
  historyNavCount: $("#historyNavCount"),
  heroHistoryCount: $("#heroHistoryCount"),
  generateBtn: $("#generateBtn"),
  suggestContext: $("#suggestContext"),
  suggestCount: $("#suggestCount"),
  candidateList: $("#candidateList"),
  suggestEmpty: $("#suggestEmpty"),
  conflictNotice: $("#conflictNotice"),
  conflictTitle: $("#conflictTitle"),
  conflictText: $("#conflictText"),
  conflictInfo: $("#conflictInfo"),
  historySearch: $("#historySearch"),
  historyResultCount: $("#historyResultCount"),
  historyList: $("#historyList"),
  historyEmpty: $("#historyEmpty"),
  compareButton: $("#compareButton"),
  selectedCount: $("#selectedCount"),
  selectionBar: $("#selectionBar"),
  selectionLabel: $("#selectionLabel"),
  clearSelection: $("#clearSelection"),
  clearSearch: $("#clearSearch"),
  backToCompose: $("#backToCompose"),
  statTotal: $("#statTotal"),
  statAdopted: $("#statAdopted"),
  statRecent: $("#statRecent"),
  toast: $("#toast"),
  toastTitle: $("#toastTitle"),
  toastText: $("#toastText"),
  compareModal: $("#compareModal"),
  closeCompare: $("#closeCompare"),
  closeCompareFooter: $("#closeCompareFooter"),
  compareSummary: $("#compareSummary"),
  sharedTerms: $("#sharedTerms"),
  compareGrid: $("#compareGrid"),
};

const state = {
  draft: null,
  history: [],
  visibleHistory: [],
  candidates: [],
  filtered: [],
  selected: new Set(),
  view: "compose",
  saveTimer: null,
  generateTimer: null,
  searchTimer: null,
  toastTimer: null,
  editVersion: 0,
  generateSequence: 0,
  historyQuery: "",
  contactSequence: 1,
};

const sourceLabels = {
  body: "正文",
  recipient: "收件人",
  history: "历史",
};

const icons = {
  check: '<svg><use href="#i-check"/></svg>',
  arrow: '<svg><use href="#i-arrow"/></svg>',
  close: '<svg><use href="#i-close"/></svg>',
  users: '<svg><use href="#i-users"/></svg>',
  clock: '<svg><use href="#i-clock"/></svg>',
  layers: '<svg><use href="#i-layers"/></svg>',
};

function escapeHTML(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

function formatDate(value, withTime = false) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  const options = { month: "numeric", day: "numeric" };
  if (withTime) {
    options.hour = "2-digit";
    options.minute = "2-digit";
  }
  return new Intl.DateTimeFormat("zh-CN", options).format(date);
}

function initials(name) {
  const clean = String(name || "?").trim();
  return clean.slice(-1).toUpperCase();
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
  });
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(payload.error || `请求失败（${response.status}）`);
  }
  return payload;
}

function showToast(title, text, tone = "success") {
  clearTimeout(state.toastTimer);
  elements.toastTitle.textContent = title;
  elements.toastText.textContent = text;
  elements.toast.querySelector(".toast-icon").innerHTML =
    tone === "warning" ? '<svg><use href="#i-alert"/></svg>' : icons.check;
  elements.toast.classList.add("is-visible");
  state.toastTimer = setTimeout(() => elements.toast.classList.remove("is-visible"), 3200);
}

function setSaveState(mode, text) {
  elements.saveState.classList.toggle("is-saving", mode === "saving");
  elements.saveState.classList.toggle("is-error", mode === "error");
  elements.saveText.textContent = text;
}

function renderDraft() {
  const draft = state.draft;
  elements.bodyInput.value = draft.body || "";
  elements.subjectInput.value = draft.subject || "";
  elements.ccText.textContent =
    draft.cc?.length > 0 ? draft.cc.map((person) => person.name).join("、") : "无";
  renderRecipients();
  updateSubjectUI();
  updateBodyCount();
  updateLibraryCounts();
}

function renderRecipients() {
  const recipients = state.draft?.to || [];
  elements.toChips.innerHTML = recipients
    .map(
      (person, index) => `
        <span class="person-chip" title="${escapeHTML(person.email)}">
          <i>${escapeHTML(initials(person.name))}</i>
          <span>${escapeHTML(person.name)}</span>
          <button type="button" data-remove-recipient="${index}" aria-label="移除 ${escapeHTML(person.name)}">
            ${icons.close}
          </button>
        </span>`,
    )
    .join("");
}

function updateSubjectUI() {
  const subject = elements.subjectInput.value;
  elements.subjectCounter.textContent = `${Array.from(subject).length} / 80`;
  const stale = Boolean(state.draft?.subjectStale) && subject.trim() !== "";
  elements.staleBadge.hidden = !stale;
  elements.subjectField.classList.toggle("is-stale", stale);
}

function updateBodyCount() {
  const count = Array.from(elements.bodyInput.value).filter((char) => !/\s/.test(char)).length;
  elements.bodyCount.textContent = `${count} 字`;
}

function updateLibraryCounts() {
  const count = state.history.length;
  elements.historyNavCount.textContent = count;
  elements.heroHistoryCount.textContent = count;
  renderHistoryStats();
}

function renderHistoryStats() {
  const adopted = state.history.reduce((sum, item) => sum + (item.adoptedCount || 0), 0);
  const latest = state.history.reduce((current, item) => {
    if (!current) return item.createdAt;
    return new Date(item.createdAt) > new Date(current) ? item.createdAt : current;
  }, "");
  elements.statTotal.textContent = state.history.length;
  elements.statAdopted.textContent = adopted;
  elements.statRecent.textContent = latest ? formatDate(latest) : "—";
}

function switchView(view) {
  state.view = view;
  const isCompose = view === "compose";
  elements.composeView.hidden = !isCompose;
  elements.historyView.hidden = isCompose;
  elements.breadcrumbTitle.textContent = isCompose ? "新邮件" : "主题历史";
  $$(".nav-item").forEach((item) => {
    item.classList.toggle("is-active", item.dataset.view === view);
  });
  if (!isCompose) {
    elements.historySearch.focus({ preventScroll: true });
    loadHistory(state.historyQuery);
  }
}

function scheduleSave(delay = 500) {
  state.editVersion += 1;
  setSaveState("saving", "正在保存…");
  clearTimeout(state.saveTimer);
  state.saveTimer = setTimeout(saveDraft, delay);
}

async function saveDraft() {
  if (!state.draft) return;
  const version = state.editVersion;
  try {
    const response = await api("/api/draft", {
      method: "PUT",
      body: JSON.stringify({
        to: state.draft.to,
        cc: state.draft.cc,
        body: state.draft.body,
        subject: state.draft.subject,
        subjectStale: state.draft.subjectStale,
      }),
    });
    if (version === state.editVersion) {
      state.draft.updatedAt = response.draft.updatedAt;
      setSaveState("saved", "所有更改已保存");
    }
  } catch (error) {
    setSaveState("error", "保存失败，请重试");
    showToast("保存失败", error.message, "warning");
  }
}

function scheduleGenerate(delay = 900) {
  clearTimeout(state.generateTimer);
  if (!elements.bodyInput.value.trim()) return;
  state.generateTimer = setTimeout(() => generateSuggestions({ auto: true }), delay);
}

async function generateSuggestions({ auto = false } = {}) {
  const body = elements.bodyInput.value.trim();
  const sequence = ++state.generateSequence;
  if (!body) {
    state.candidates = [];
    state.filtered = [];
    renderCandidates();
    elements.suggestCount.textContent = "填写正文后可生成建议";
    elements.generateBtn.classList.remove("is-loading");
    return;
  }

  setGenerateLoading(true);
  if (!auto || state.candidates.length === 0) {
    renderSkeletons();
  }
  try {
    const result = await api("/api/suggest", {
      method: "POST",
      body: JSON.stringify({
        body: elements.bodyInput.value,
        to: state.draft.to,
        cc: state.draft.cc,
      }),
    });
    if (sequence !== state.generateSequence) return;
    state.candidates = result.candidates || [];
    state.filtered = result.filtered || [];
    renderCandidates();
    renderConflict();
    renderSuggestionContext(result);
  } catch (error) {
    if (sequence !== state.generateSequence) return;
    state.candidates = [];
    state.filtered = [];
    renderCandidates();
    renderConflict();
    elements.suggestCount.textContent = "生成失败";
    showToast("主题建议生成失败", error.message, "warning");
  } finally {
    if (sequence === state.generateSequence) {
      setGenerateLoading(false);
    }
  }
}

function setGenerateLoading(loading) {
  elements.generateBtn.disabled = loading;
  elements.generateBtn.classList.toggle("is-loading", loading);
  const label = $("strong", elements.generateBtn);
  const hint = $("small", elements.generateBtn);
  label.textContent = loading ? "正在生成…" : "生成主题建议";
  hint.textContent = loading ? "合并重复 · 排序中" : "合并重复 · 自动排序";
}

function renderSkeletons() {
  elements.suggestEmpty.hidden = true;
  elements.candidateList.hidden = false;
  elements.candidateList.innerHTML = Array.from(
    { length: 4 },
    (_, index) => `
      <div class="skeleton-card">
        <div class="skeleton-line" style="width:${78 - index * 7}%"></div>
        <div class="skeleton-line" style="width:52%"></div>
        <div class="skeleton-line" style="width:${34 + index * 4}%"></div>
      </div>`,
  ).join("");
  elements.suggestCount.textContent = "正在分析正文与收件对象";
}

function renderSuggestionContext(result) {
  const context = result.context || {};
  const recipientCount = context.recipientCount || 0;
  const historyCount = context.historyCount || 0;
  elements.suggestContext.textContent = `${recipientCount} 位收件人 · ${historyCount} 条历史主题`;
  const mergedGroups = state.candidates.reduce(
    (sum, candidate) => sum + Math.max(0, (candidate.mergedCount || 1) - 1),
    0,
  );
  const parts = [`${state.candidates.length} 条候选`];
  if (mergedGroups > 0) parts.push(`合并 ${mergedGroups} 条重复`);
  if (state.filtered.length > 0) parts.push(`${state.filtered.length} 条冲突已过滤`);
  elements.suggestCount.textContent = parts.join(" · ");
}

function renderCandidates() {
  const candidates = state.candidates;
  elements.candidateList.innerHTML = "";
  elements.suggestEmpty.hidden = candidates.length > 0;
  elements.candidateList.hidden = candidates.length === 0;
  if (candidates.length === 0) return;

  elements.candidateList.innerHTML = candidates
    .map((candidate, index) => {
      const adopted =
        state.draft?.subject && state.draft.subject.trim() === candidate.subject.trim();
      const sources = [...new Set(candidate.sources || [])]
        .filter((source) => sourceLabels[source])
        .sort((left, right) => {
          const order = { body: 0, recipient: 1, history: 2 };
          return order[left] - order[right];
        })
        .map(
          (source) =>
            `<span class="source-tag" data-source="${source}">${sourceLabels[source]}</span>`,
        )
        .join("");
      const merged =
        candidate.mergedCount > 1
          ? `<span class="merge-tag" title="${escapeHTML((candidate.variants || []).join(" / "))}">
              ${icons.layers} 合并 ${candidate.mergedCount} 条
            </span>`
          : "";
      return `
        <article class="candidate-card ${index === 0 ? "is-top" : ""} ${adopted ? "is-adopted" : ""}"
          data-candidate-id="${escapeHTML(candidate.id)}">
          <div class="candidate-top">
            <span class="rank-badge">${String(index + 1).padStart(2, "0")}</span>
            <div class="candidate-copy">
              <h3>${escapeHTML(candidate.subject)}</h3>
              <div class="candidate-meta">${sources}${merged}</div>
            </div>
            <button class="adopt-button" type="button" data-adopt="${escapeHTML(candidate.id)}">
              ${adopted ? icons.check : icons.arrow}
              ${adopted ? "已采用" : "采用"}
            </button>
          </div>
          <div class="candidate-score">
            <div class="score-label"><span>信息完整度</span><strong>${candidate.completeness}%</strong></div>
            <div class="score-track"><i style="width:${candidate.completeness}%"></i></div>
            <span class="length-value">${candidate.charCount} 字 · 长度 ${candidate.lengthScore}</span>
          </div>
        </article>`;
    })
    .join("");
}

function renderConflict() {
  const items = state.filtered;
  elements.conflictNotice.hidden = items.length === 0;
  if (items.length === 0) return;
  elements.conflictTitle.textContent = `已过滤 ${items.length} 条收件人冲突`;
  elements.conflictText.textContent = items.map((item) => item.reason).join("；");
  elements.conflictText.classList.remove("is-hidden");
}

async function adoptCandidate(candidateId) {
  const candidate = state.candidates.find((item) => item.id === candidateId);
  if (!candidate) return;
  if (state.draft.subject?.trim() === candidate.subject.trim() && !state.draft.subjectStale) {
    showToast("该主题已在草稿中", "继续修改正文时会提示主题可能过期");
    return;
  }
  const button = $(`[data-adopt="${candidateId}"]`, elements.candidateList);
  if (button) {
    button.disabled = true;
    button.textContent = "写入中…";
  }
  try {
    const response = await api("/api/draft/accept", {
      method: "POST",
      body: JSON.stringify({
        subject: candidate.subject,
        body: elements.bodyInput.value,
        to: state.draft.to,
        cc: state.draft.cc,
        sources: candidate.sources,
        topicId: candidate.id,
      }),
    });
    state.draft = response.draft;
    elements.subjectInput.value = response.draft.subject;
    state.draft.subjectStale = false;
    upsertHistory(response.historyEntry);
    updateSubjectUI();
    updateLibraryCounts();
    renderCandidates();
    setSaveState("saved", "主题已写入草稿");
    showToast("主题已采用", "候选已写入草稿，并同步到主题历史");
  } catch (error) {
    if (button) {
      button.disabled = false;
      button.innerHTML = `${icons.arrow} 采用`;
    }
    showToast("采用失败", error.message, "warning");
  }
}

function upsertHistory(entry) {
  if (!entry) return;
  const index = state.history.findIndex((item) => item.id === entry.id);
  if (index >= 0) {
    state.history[index] = entry;
  } else {
    state.history.unshift(entry);
  }
  state.history.sort((left, right) => new Date(right.createdAt) - new Date(left.createdAt));
}

async function loadHistory(query = state.historyQuery) {
  try {
    const data = await api(`/api/history?q=${encodeURIComponent(query)}`);
    state.visibleHistory = data.items || [];
    if (!query) {
      state.history = state.visibleHistory;
    }
    const existing = new Set(state.history.map((item) => item.id));
    for (const id of [...state.selected]) {
      if (!existing.has(id)) state.selected.delete(id);
    }
    renderHistory();
    updateLibraryCounts();
  } catch (error) {
    showToast("历史主题加载失败", error.message, "warning");
  }
}

function renderHistory() {
  const items = state.visibleHistory;
  elements.historyResultCount.textContent = `共 ${items.length} 条`;
  elements.historyEmpty.hidden = items.length > 0;
  elements.historyList.hidden = items.length === 0;
  if (items.length === 0) {
    elements.historyList.innerHTML = "";
    updateSelectionUI();
    return;
  }

  elements.historyList.innerHTML = items
    .map((item) => {
      const checked = state.selected.has(item.id);
      const recipients = (item.to || []).map((person) => person.name).join("、") || "未记录";
      const sourceClass = item.source === "已采用" ? "" : "is-historical";
      return `
        <article class="history-row ${checked ? "is-selected" : ""}" data-history-id="${escapeHTML(item.id)}">
          <label class="select-check" title="选择用于比较">
            <input type="checkbox" data-select-history="${escapeHTML(item.id)}" ${checked ? "checked" : ""}>
            <span></span>
          </label>
          <div class="history-main">
            <div class="history-title-line">
              <h3 title="${escapeHTML(item.subject)}">${escapeHTML(item.subject)}</h3>
              <span class="source-badge ${sourceClass}">${escapeHTML(item.source || "历史主题")}</span>
            </div>
            <p class="history-excerpt">${escapeHTML(item.bodyExcerpt || "暂无正文摘要")}</p>
            <div class="history-meta">
              <span>${icons.users}${escapeHTML(recipients)}</span>
              <span>${icons.clock}${formatDate(item.createdAt, true)}</span>
              <span>${Array.from(item.subject).length} 字</span>
            </div>
          </div>
          <div class="history-side">
            <span class="adopt-count"><strong>${item.adoptedCount || 0}</strong><span>次采用</span></span>
            <button class="row-use" type="button" data-use-history="${escapeHTML(item.id)}" title="写入当前草稿">
              ${icons.arrow}
            </button>
          </div>
        </article>`;
    })
    .join("");
  updateSelectionUI();
}

function updateSelectionUI() {
  const count = state.selected.size;
  elements.selectedCount.textContent = count;
  elements.selectionLabel.textContent = count;
  elements.selectionBar.hidden = count === 0;
  elements.compareButton.disabled = count < 2;
  $$(".history-row", elements.historyList).forEach((row) => {
    row.classList.toggle("is-selected", state.selected.has(row.dataset.historyId));
  });
  $$("[data-select-history]", elements.historyList).forEach((checkbox) => {
    const selected = state.selected.has(checkbox.dataset.selectHistory);
    checkbox.disabled = count >= 5 && !selected;
    checkbox.closest(".select-check").title = checkbox.disabled ? "一次最多比较 5 条" : "选择用于比较";
  });
}

function toggleHistorySelection(id, checked) {
  if (checked) {
    if (state.selected.size >= 5) {
      showToast("最多选择 5 条", "先取消一条，再添加新的主题", "warning");
      renderHistory();
      return;
    }
    state.selected.add(id);
  } else {
    state.selected.delete(id);
  }
  updateSelectionUI();
}

async function useHistorySubject(id) {
  const item = state.history.find((entry) => entry.id === id);
  if (!item || !state.draft) return;
  try {
    const response = await api("/api/draft/accept", {
      method: "POST",
      body: JSON.stringify({
        subject: item.subject,
        body: state.draft.body,
        to: state.draft.to,
        cc: state.draft.cc,
        sources: item.sources || ["history"],
        topicId: item.id,
      }),
    });
    state.draft = response.draft;
    elements.subjectInput.value = response.draft.subject;
    updateSubjectUI();
    upsertHistory(response.historyEntry);
    await loadHistory(state.historyQuery);
    switchView("compose");
    setSaveState("saved", "历史主题已写入草稿");
    showToast("已使用历史主题", "主题已写入草稿，可继续生成新的候选");
  } catch (error) {
    showToast("使用失败", error.message, "warning");
  }
}

async function compareSelected() {
  if (state.selected.size < 2) return;
  elements.compareButton.disabled = true;
  try {
    const result = await api("/api/history/compare", {
      method: "POST",
      body: JSON.stringify({ ids: [...state.selected] }),
    });
    renderComparison(result);
    elements.compareModal.hidden = false;
    document.body.style.overflow = "hidden";
  } catch (error) {
    showToast("比较失败", error.message, "warning");
  } finally {
    elements.compareButton.disabled = state.selected.size < 2;
  }
}

function renderComparison(result) {
  elements.compareSummary.textContent = result.summary;
  elements.sharedTerms.innerHTML =
    result.shared?.length > 0
      ? result.shared.map((term) => `<span class="term-chip">${escapeHTML(term)}</span>`).join("")
      : '<span class="term-chip is-empty">没有完全共同的关键词</span>';

  elements.compareGrid.innerHTML = result.items
    .map((item, index) => {
      const shared = new Set(result.shared || []);
      const keywords = item.uniqueKeywords || [];
      const tags = keywords.length > 0
        ? keywords
        .map(
          (term) =>
            `<i class="${shared.has(term) ? "is-shared" : ""}">${escapeHTML(term)}</i>`,
        )
        .join("")
        : "<i>无独有关键词</i>";
      return `
        <article class="compare-column">
          <div class="compare-column-index">
            <span>${String(index + 1).padStart(2, "0")}</span>
            <small>${escapeHTML(item.id)}</small>
          </div>
          <h3>${escapeHTML(item.subject)}</h3>
          <div class="compare-metrics">
            <div><span>主题长度</span><strong>${item.length} 字</strong></div>
            <div><span>采用次数</span><strong>${item.adoptedCount} 次</strong></div>
            <div><span>收件人</span><strong>${escapeHTML((item.recipients || []).join("、") || "未记录")}</strong></div>
            <div><span>最近使用</span><strong>${formatDate(item.createdAt)}</strong></div>
          </div>
          <div class="compare-block">
            <span>差异关键词</span>
            <div class="compare-tags">${tags}</div>
          </div>
        </article>`;
    })
    .join("");
}

function closeComparison() {
  elements.compareModal.hidden = true;
  document.body.style.overflow = "";
}

function parseRecipient(raw) {
  const value = raw.trim();
  const bracketed = value.match(/^(.+?)\s*<([^<>@\s]+@[^<>\s]+)>$/);
  if (bracketed) {
    return { name: bracketed[1].trim(), email: bracketed[2].trim() };
  }
  if (/^[^@\s]+@[^@\s]+$/.test(value)) {
    return { name: value.split("@")[0], email: value };
  }
  state.contactSequence += 1;
  return { name: value, email: `contact${state.contactSequence}@example.com` };
}

function addRecipientFromInput() {
  const raw = elements.recipientInput.value.trim();
  if (!raw || !state.draft) return;
  const person = parseRecipient(raw);
  const duplicate = state.draft.to.some(
    (recipient) =>
      recipient.email.toLowerCase() === person.email.toLowerCase() ||
      recipient.name.trim() === person.name.trim(),
  );
  if (duplicate) {
    showToast("收件人已存在", `${person.name} 已经在收件人列表中`, "warning");
    elements.recipientInput.value = "";
    return;
  }
  state.draft.to.push(person);
  elements.recipientInput.value = "";
  renderRecipients();
  scheduleSave();
  scheduleGenerate(650);
}

function bindEvents() {
  $$(".nav-item").forEach((item) => {
    item.addEventListener("click", () => switchView(item.dataset.view));
  });
  elements.backToCompose.addEventListener("click", () => switchView("compose"));
  elements.generateBtn.addEventListener("click", () => generateSuggestions());
  elements.refreshSubjectBtn.addEventListener("click", () => {
    generateSuggestions();
    elements.candidateList.scrollTop = 0;
  });

  elements.bodyInput.addEventListener("input", () => {
    state.draft.body = elements.bodyInput.value;
    if (elements.subjectInput.value.trim() !== "") {
      state.draft.subjectStale = true;
    }
    updateBodyCount();
    updateSubjectUI();
    scheduleSave();
    scheduleGenerate();
  });

  elements.subjectInput.addEventListener("input", () => {
    state.draft.subject = elements.subjectInput.value;
    state.draft.subjectStale = false;
    updateSubjectUI();
    renderCandidates();
    scheduleSave();
  });

  elements.addRecipient.addEventListener("click", addRecipientFromInput);
  elements.recipientInput.addEventListener("keydown", (event) => {
    if (event.key === "Enter") {
      event.preventDefault();
      addRecipientFromInput();
    }
    if (event.key === "Escape") elements.recipientInput.value = "";
  });
  elements.toChips.addEventListener("click", (event) => {
    const button = event.target.closest("[data-remove-recipient]");
    if (!button) return;
    state.draft.to.splice(Number(button.dataset.removeRecipient), 1);
    renderRecipients();
    scheduleSave();
    scheduleGenerate(650);
  });

  elements.candidateList.addEventListener("click", (event) => {
    const button = event.target.closest("[data-adopt]");
    if (button) adoptCandidate(button.dataset.adopt);
  });
  elements.conflictInfo.addEventListener("click", () => {
    elements.conflictText.classList.toggle("is-hidden");
  });

  elements.historySearch.addEventListener("input", () => {
    clearTimeout(state.searchTimer);
    state.searchTimer = setTimeout(() => {
      state.historyQuery = elements.historySearch.value.trim();
      loadHistory(state.historyQuery);
    }, 220);
  });
  elements.clearSearch.addEventListener("click", () => {
    elements.historySearch.value = "";
    state.historyQuery = "";
    loadHistory("");
  });
  elements.historyList.addEventListener("change", (event) => {
    const checkbox = event.target.closest("[data-select-history]");
    if (!checkbox) return;
    toggleHistorySelection(checkbox.dataset.selectHistory, checkbox.checked);
  });
  elements.historyList.addEventListener("click", (event) => {
    const button = event.target.closest("[data-use-history]");
    if (button) useHistorySubject(button.dataset.useHistory);
  });
  elements.clearSelection.addEventListener("click", () => {
    state.selected.clear();
    renderHistory();
  });
  elements.compareButton.addEventListener("click", compareSelected);
  elements.closeCompare.addEventListener("click", closeComparison);
  elements.closeCompareFooter.addEventListener("click", closeComparison);
  elements.compareModal.addEventListener("click", (event) => {
    if (event.target === elements.compareModal) closeComparison();
  });

  document.addEventListener("keydown", (event) => {
    const command = event.metaKey || event.ctrlKey;
    if (command && event.key.toLowerCase() === "k") {
      event.preventDefault();
      switchView("history");
    }
    if (command && event.key === "Enter" && state.view === "compose") {
      event.preventDefault();
      generateSuggestions();
    }
    if (event.key === "Escape" && !elements.compareModal.hidden) {
      closeComparison();
    }
  });
}

async function bootstrap() {
  try {
    const data = await api("/api/bootstrap");
    state.draft = data.draft;
    state.draft.to ||= [];
    state.draft.cc ||= [];
    state.history = data.history || [];
    state.visibleHistory = [...state.history];
    renderDraft();
    renderHistory();
    setSaveState("saved", "所有更改已保存");
    if (elements.bodyInput.value.trim()) {
      generateSuggestions({ auto: true });
    } else {
      renderCandidates();
    }
  } catch (error) {
    setSaveState("error", "无法载入工作区");
    showToast("加载失败", error.message, "warning");
  }
}

async function init() {
  bindEvents();
  await bootstrap();
}

init();
