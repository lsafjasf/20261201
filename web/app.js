const state = {
  workspace: null,
  filter: "all",
  selectedClaim: null,
  selectedManual: null,
  busy: false,
};

const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];

const verdictMeta = {
  corroborated: { label: "多源互证", css: "green" },
  single_source: { label: "单一来源", css: "blue" },
  conflict: { label: "事实冲突", css: "red" },
  invalid: { label: "引用失效", css: "red" },
  unverified: { label: "待核实", css: "gray" },
};

const citationMeta = {
  verified: { label: "已对齐", css: "" },
  conflict: { label: "证据冲突", css: "is-conflict" },
  invalid: { label: "引用失效", css: "is-invalid" },
  source_updated: { label: "来源更新", css: "is-stale" },
  duplicate: { label: "重复引用", css: "is-duplicate" },
  weak: { label: "证据不足", css: "" },
};

const reasonLabels = {
  invalid_citation: "引用失效",
  source_updated: "来源更新",
  duplicate_citation: "重复引用",
  weak_evidence: "证据不足",
};

document.addEventListener("DOMContentLoaded", init);

async function init() {
  bindEvents();
  try {
    const workspace = await request("/api/workspace");
    setWorkspace(workspace, true);
  } catch (error) {
    toast(error.message, true);
    $("#claim-list").innerHTML = `<div class="all-clear">无法读取 JSON 数据：${escapeHTML(error.message)}</div>`;
  }
}

async function request(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  let payload = null;
  try {
    payload = await response.json();
  } catch {
    payload = {};
  }
  if (!response.ok) {
    throw new Error(payload.error || `请求失败 (${response.status})`);
  }
  return payload;
}

function setWorkspace(workspace, firstLoad = false) {
  state.workspace = workspace;
  if (firstLoad && !state.selectedClaim) {
    const priority = getPriorityClaims()[0] || workspace.claims[0];
    state.selectedClaim = priority?.id || null;
  }
  if (state.selectedClaim && !workspace.claims.some((claim) => claim.id === state.selectedClaim)) {
    state.selectedClaim = workspace.claims[0]?.id || null;
  }
  renderAll();
}

function renderAll() {
  const { report, stats, model, claims, source_groups: groups, manual_entries: manual, activity, generated_at: generatedAt } = state.workspace;
  $("#report-title").textContent = report.title;
  $("#report-subtitle").textContent = report.subtitle;
  $("#report-author").textContent = report.author;
  $("#report-date").textContent = report.published_at;
  $("#checked-at").textContent = formatDate(generatedAt, true);
  $("#issue-label").textContent = `ISSUE ${report.issue}`;
  $("#paper-issue").textContent = report.issue;
  $("#rail-title").textContent = report.title;
  $("#model-name").textContent = model.name;
  $("#model-version").textContent = `${model.version} · ${model.mode}`;

  const checked = claims.filter((claim) => claim.review_reasons.length === 0 && claim.verdict !== "conflict").length;
  const progress = claims.length ? Math.round((checked / claims.length) * 100) : 0;
  $("#rail-progress-bar").style.width = `${progress}%`;
  $("#rail-progress").textContent = `${progress}%`;

  $("#stat-total").textContent = stats.claims;
  $("#stat-corroborated").textContent = stats.corroborated;
  $("#stat-single").textContent = stats.single_source;
  $("#stat-conflict").textContent = stats.conflicts;
  $("#stat-review").textContent = stats.needs_review + stats.unresolved_manual;
  $("#review-detail").textContent = `${stats.invalid_citations}失效 · ${stats.stale_sources}更新 · ${stats.duplicate_citations}重复 · ${stats.unresolved_manual}人工`;
  $("#filter-all-count").textContent = claims.length;
  $("#source-count").textContent = groups.filter((group) => !group.uncited).length;
  $("#paper-footer-time").textContent = `LAST PASS ${formatDate(generatedAt, true)}`;

  renderClaims();
  renderManualEntries();
  renderSources();
  renderActivity();
  renderInspector();
  renderPriority();
  syncFilterButtons();
}

function renderClaims() {
  const list = $("#claim-list");
  const claims = filteredClaims();
  if (!claims.length) {
    list.innerHTML = `<div class="all-clear"><svg><use href="#i-check"/></svg>当前筛选下没有条目。</div>`;
    return;
  }
  let lastSection = "";
  const parts = [];
  for (const claim of claims) {
    if (claim.section !== lastSection) {
      parts.push(`<div class="section-rule"><span>${escapeHTML(claim.section)} · ${escapeHTML(claim.section_name)}</span><i></i><small>${sectionEnglish(claim.section)}</small></div>`);
      lastSection = claim.section;
    }
    parts.push(claimMarkup(claim));
  }
  list.innerHTML = parts.join("");
}

function claimMarkup(claim) {
  const status = verdictMeta[claim.verdict] || verdictMeta.unverified;
  const selected = claim.id === state.selectedClaim ? " is-selected" : "";
  const flags = [];
  if (claim.verdict === "conflict") flags.push(`<span class="micro-flag is-red">事实冲突</span>`);
  for (const reason of claim.review_reasons) {
    if (reason === "weak_evidence") continue;
    flags.push(`<span class="micro-flag ${reason === "source_updated" ? "is-amber" : "is-red"}">${reasonLabels[reason]}</span>`);
  }
  return `
    <article class="claim-row${selected}" data-claim-row="${escapeAttr(claim.id)}" tabindex="0">
      <div class="claim-index"><b>${String(claim.order).padStart(2, "0")}</b><span>§${escapeHTML(claim.section)}</span></div>
      <div class="claim-copy">
        <p class="claim-text">${segmentsMarkup(claim)}</p>
        ${claim.note ? `<p class="claim-note"><svg><use href="#i-warn"/></svg>${escapeHTML(claim.note)}</p>` : ""}
      </div>
      <div class="claim-side">
        <span class="status-chip status-${status.css}">${status.label}</span>
        <span class="claim-source-count">${claim.source_count} SOURCE${claim.source_count === 1 ? "" : "S"} · ${Math.round(claim.confidence * 100)}%</span>
        <div class="claim-review-flags">${flags.join("")}</div>
      </div>
    </article>`;
}

function segmentsMarkup(claim) {
  return claim.segments.map((segment) => {
    if (segment.type === "text") return escapeHTML(segment.text);
    const meta = citationMeta[segment.status] || citationMeta.verified;
    const title = `${meta.label}${segment.duplicate ? " · 重复引用" : ""}`;
    return `<button class="cite-link ${meta.css}" data-cite="${escapeAttr(segment.citation_id)}" data-claim-id="${escapeAttr(claim.id)}" title="${escapeAttr(title)}" aria-label="引用 ${escapeAttr(segment.marker)}">${escapeHTML(segment.marker)}</button>`;
  }).join("");
}

function filteredClaims() {
  if (!state.workspace) return [];
  const claims = state.workspace.claims;
  switch (state.filter) {
    case "corroborated": return claims.filter((claim) => claim.verdict === "corroborated");
    case "single_source": return claims.filter((claim) => claim.verdict === "single_source");
    case "conflict": return claims.filter((claim) => claim.verdict === "conflict");
    case "review": return claims.filter((claim) => claim.review_reasons.length > 0);
    default: return claims;
  }
}

function renderManualEntries() {
  const entries = state.workspace.manual_entries;
  $("#manual-section").hidden = !entries.length;
  const visible = state.filter === "all" || state.filter === "review";
  $("#manual-section").hidden = !entries.length || !visible;
  $("#manual-list").innerHTML = entries.map((entry) => `
    <div class="manual-card ${entry.resolved ? "is-resolved" : ""}" data-manual-id="${escapeAttr(entry.id)}">
      <div class="manual-head"><svg><use href="#i-warn"/></svg>${entry.resolved ? "人工处理已完成" : "无法解析 · 原文保留"}</div>
      <div class="manual-raw">${escapeHTML(entry.raw)}</div>
      <p class="manual-reason">${escapeHTML(entry.reason)}</p>
      ${entry.note ? `<p class="manual-note">处理备注：${escapeHTML(entry.note)}</p>` : ""}
      <div class="manual-actions"><button class="button button-ghost" data-action="manual" data-manual="${escapeAttr(entry.id)}">${entry.resolved ? "查看处理记录" : "人工处理"}</button></div>
    </div>`).join("");
}

function renderSources() {
  $("#source-list").innerHTML = state.workspace.source_groups.map((group) => {
    const source = group.primary;
    const number = group.number || "—";
    const cited = group.cited_by || [];
    const stale = state.workspace.claims.some((claim) => claim.citations.some((citation) => citation.group_id === group.id && citation.source_updated));
    return `
      <div class="source-row ${group.uncited ? "is-uncited" : ""}">
        <div class="source-number ${group.uncited ? "is-empty" : ""}">${number}</div>
        <div class="source-main">
          <a href="${escapeAttr(source.url)}" target="_blank" rel="noreferrer">${escapeHTML(source.title)}</a>
          ${group.duplicate_count ? `<span class="source-merge"><svg><use href="#i-copy"/></svg>已合并 ${group.duplicate_count} 条重复记录</span>` : ""}
          <div class="source-meta">
            <span>${escapeHTML(source.publisher)}</span><i>/</i><span>${escapeHTML(source.published_at)}</span><i>/</i><span>v${escapeHTML(source.version)}</span>
            ${group.uncited ? "<i>/</i><span>尚未被正文引用</span>" : ""}
          </div>
        </div>
        <div class="source-side">
          <div class="backlinks">${cited.map((link) => `<button class="backlink" data-backlink="${escapeAttr(link.claim_id)}" title="返回第 ${link.order} 条主张">§${escapeHTML(link.section)}</button>`).join("")}</div>
          <span class="source-version ${stale ? "is-stale" : ""}">${stale ? "引用待同步" : "当前版本"}</span>
        </div>
      </div>`;
  }).join("");
}

function renderActivity() {
  const labels = {
    verified: "VERIFY", source_updated: "UPDATE", duplicate_found: "DEDUPE", duplicate_merged: "DEDUPE",
    manual: "MANUAL", manual_updated: "MANUAL", citation_repaired: "REPAIR", version_synced: "SYNC",
    source_refreshed: "SOURCE",
  };
  $("#activity-list").innerHTML = state.workspace.activity.map((entry) => `
    <div class="activity-row">
      <span class="activity-kind">${escapeHTML(labels[entry.kind] || entry.kind)}</span>
      <span class="activity-message">${escapeHTML(entry.message)}</span>
      <time class="activity-time">${formatDate(entry.at, true)}</time>
    </div>`).join("");
}

function renderInspector() {
  const claim = state.workspace?.claims.find((item) => item.id === state.selectedClaim);
  if (!claim) {
    $("#inspector-empty").hidden = false;
    $("#inspector-content").hidden = true;
    return;
  }
  $("#inspector-empty").hidden = true;
  $("#inspector-content").hidden = false;
  const status = verdictMeta[claim.verdict] || verdictMeta.unverified;
  const canSync = claim.citations.some((citation) => citation.source_updated);
  const canRepair = claim.citations.some((citation) => citation.status === "invalid");
  const canDedupe = claim.duplicate_count > 0;

  const evidence = claim.citations.map((citation) => evidenceMarkup(citation)).join("");
  const actions = [];
  if (canRepair) {
    const invalid = claim.citations.find((citation) => citation.status === "invalid");
    actions.push(`<button class="button button-accent" data-action="repair" data-claim="${escapeAttr(claim.id)}" data-citation="${escapeAttr(invalid.citation_id)}">修复引用</button>`);
  }
  if (canSync) {
    const stale = claim.citations.find((citation) => citation.source_updated);
    actions.push(`<button class="button" data-action="sync" data-claim="${escapeAttr(claim.id)}" data-citation="${escapeAttr(stale.citation_id)}">同步至当前版本</button>`);
  }
  if (canDedupe) {
    actions.push(`<button class="button" data-action="dedupe" data-claim="${escapeAttr(claim.id)}">合并 ${claim.duplicate_count} 个重复引用</button>`);
  }

  $("#inspector-content").innerHTML = `
    <div class="inspector-head">
      <div class="inspector-top">
        <span class="inspector-order">第 ${String(claim.order).padStart(2, "0")} 条 · §${escapeHTML(claim.section)}</span>
        <span class="status-chip status-${status.css}">${status.label}</span>
      </div>
      <h3 class="inspector-title">${escapeHTML(claim.section_name)}</h3>
      <p class="inspector-quote">${escapeHTML(claim.rendered_text)}</p>
      <p class="inspector-explanation">${escapeHTML(claim.explanation)}</p>
    </div>
    <div class="inspector-body">
      <section class="inspector-section">
        <div class="section-label"><span>CLAIM ↔ SOURCE ALIGNMENT</span><b>${claim.support_count} SUPPORT · ${Math.round(claim.confidence * 100)}% CONF.</b></div>
        ${evidence || `<div class="all-clear">该主张没有可用的来源引用。</div>`}
      </section>
      <section class="inspector-section">
        <div class="section-label"><span>REVIEW STATUS</span><b>${escapeHTML(state.workspace.model.version)}</b></div>
        ${reviewStatusMarkup(claim)}
      </section>
    </div>
    ${actions.length ? `<div class="inspector-actions">${actions.join("")}</div>` : ""}
    <div class="action-meta">LOCAL MOCK · ${state.workspace.model.latency_ms}ms · 对齐 ${claim.citations.length} 条引用 · 回链 ${claim.source_count} 个来源</div>`;
}

function evidenceMarkup(citation) {
  if (citation.status === "invalid") {
    return `
      <div class="evidence-card">
        <div class="evidence-head">
          <span class="evidence-number">[?]</span>
          <div class="evidence-source"><b>来源记录缺失</b><span>${escapeHTML(citation.source_id || "unknown source")}</span></div>
          <span class="relation-chip relation-conflict">失效</span>
        </div>
        <div class="invalid-note"><svg><use href="#i-warn"/></svg>${escapeHTML(citation.note)}</div>
        <div class="evidence-meta"><span>捕获版本 ${escapeHTML(citation.captured_version || "—")}</span><span class="sep">/</span><span>正文中的原始标记已保留</span></div>
      </div>`;
  }
  const relationLabel = citation.relation === "support" ? "支持" : citation.relation === "conflict" ? "矛盾" : "不足";
  const relationClass = citation.relation === "support" ? "relation-support" : citation.relation === "conflict" ? "relation-conflict" : "relation-weak";
  return `
    <div class="evidence-card">
      <div class="evidence-head">
        <a class="evidence-number" href="${escapeAttr(citation.source_url)}" target="_blank" rel="noreferrer" title="打开来源">${citation.number || "—"}</a>
        <div class="evidence-source"><b>${escapeHTML(citation.source_title || "未知来源")}</b><span>${escapeHTML(citation.publisher || "")}</span></div>
        <span class="relation-chip ${relationClass}">${relationLabel}</span>
      </div>
      ${citation.relation ? `
      <div class="ratio-row"><span class="ratio-track"><i style="width:${Math.max(4, Math.round(citation.score * 100))}%"></i></span><small>${Math.round(citation.score * 100)}% MATCH</small></div>
      <blockquote class="evidence-quote">${highlightText(citation.evidence, citation.matched_terms)}</blockquote>` : ""}
      ${citation.note ? `<div class="${citation.status === "source_updated" ? "update-note" : citation.status === "duplicate" ? "duplicate-note" : citation.status === "conflict" ? "invalid-note" : "update-note"}"><svg><use href="#i-warn"/></svg>${escapeHTML(citation.note)}</div>` : ""}
      <div class="evidence-meta">
        <span>捕获 v${escapeHTML(citation.captured_version || "—")}</span><span class="sep">/</span>
        <span>当前 v${escapeHTML(citation.current_version || "—")}</span>
        ${citation.source_updated ? `<span class="sep">/</span><span style="color:var(--amber)">版本已变化</span>` : ""}
        ${citation.duplicate ? `<span class="sep">/</span><span style="color:var(--amber)">同源重复</span>` : ""}
      </div>
    </div>`;
}

function reviewStatusMarkup(claim) {
  const items = [];
  if (claim.verdict === "conflict") items.push(["red", "来源数值不一致", "同一指标在来源原文中出现不同数值，暂不应发布。"]);
  if (claim.review_reasons.includes("invalid_citation")) items.push(["red", "引用失效", "无法定位来源记录，正文原标记保留。"]);
  if (claim.review_reasons.includes("source_updated")) items.push(["amber", "来源已更新", "引用建立后来源出现新版本，需确认修订内容。"]);
  if (claim.review_reasons.includes("duplicate_citation")) items.push(["amber", "重复引用", "同一来源组被重复标记，可合并。"]);
  if (claim.review_reasons.includes("weak_evidence")) items.push(["amber", "证据不足", "来源原文与主张的重合度较低。"]);
  if (!items.length) {
    return `<div class="all-clear"><svg><use href="#i-check"/></svg>证据对齐完成，无待处理项。</div>`;
  }
  return items.map(([tone, title, copy]) => `
    <div class="${tone === "red" ? "invalid-note" : "update-note"}" style="margin-bottom:7px">
      <svg><use href="#i-warn"/></svg><span><b>${escapeHTML(title)}</b><br>${escapeHTML(copy)}</span>
    </div>`).join("");
}

function renderPriority() {
  const priorities = getPriorityClaims().slice(0, 3);
  const target = $("#empty-priority");
  if (!target) return;
  if (!priorities.length) {
    target.innerHTML = `<div class="queue-item"><b>✓</b><span>没有待处理主张</span></div>`;
    return;
  }
  target.innerHTML = priorities.map((claim) => {
    const color = claim.verdict === "conflict" || claim.review_reasons.includes("invalid_citation") ? "var(--red)" : "var(--amber)";
    return `<div class="queue-item" data-queue-claim="${escapeAttr(claim.id)}"><b>${String(claim.order).padStart(2, "0")}</b><span>${escapeHTML(claim.rendered_text.slice(0, 24))}</span><i style="background:${color}"></i></div>`;
  }).join("");
}

function getPriorityClaims() {
  if (!state.workspace) return [];
  const weight = (claim) => {
    if (claim.verdict === "conflict") return 5;
    if (claim.review_reasons.includes("invalid_citation")) return 4;
    if (claim.review_reasons.includes("source_updated")) return 3;
    if (claim.review_reasons.includes("duplicate_citation")) return 2;
    if (claim.review_reasons.length) return 1;
    return 0;
  };
  return [...state.workspace.claims].filter((claim) => weight(claim) > 0).sort((a, b) => weight(b) - weight(a) || a.order - b.order);
}

function highlightText(text, terms = []) {
  if (!text) return "";
  let output = escapeHTML(text);
  const unique = [...new Set(terms)].filter(Boolean).sort((a, b) => b.length - a.length).slice(0, 8);
  for (const term of unique) {
    const escaped = escapeHTML(term);
    if (!escaped) continue;
    output = output.replace(new RegExp(escapeRegExp(escaped), "gi"), (match) => `<mark>${match}</mark>`);
  }
  return output;
}

function bindEvents() {
  document.addEventListener("click", (event) => {
    const filter = event.target.closest("[data-filter]");
    if (filter) {
      setFilter(filter.dataset.filter);
      return;
    }
    const cite = event.target.closest("[data-cite]");
    if (cite) {
      selectClaim(cite.dataset.claimId);
      return;
    }
    const backlink = event.target.closest("[data-backlink]");
    if (backlink) {
      selectClaim(backlink.dataset.backlink, true);
      return;
    }
    const queue = event.target.closest("[data-queue-claim]");
    if (queue) {
      selectClaim(queue.dataset.queueClaim, true);
      return;
    }
    const row = event.target.closest("[data-claim-row]");
    if (row) {
      selectClaim(row.dataset.claimRow);
      return;
    }
    const action = event.target.closest("[data-action]");
    if (action) {
      if (action.dataset.action === "manual") {
        openManualModal(action.dataset.manual);
        return;
      }
      handleClaimAction(action.dataset.action, action.dataset.claim, action.dataset.citation);
      return;
    }
    const scroll = event.target.closest("[data-scroll]");
    if (scroll) {
      const target = scroll.dataset.scroll === "top" ? $("#top") : document.getElementById(scroll.dataset.scroll);
      target?.scrollIntoView({ behavior: "smooth", block: "start" });
      return;
    }
    const modalAction = event.target.closest("[data-modal-action]");
    if (modalAction) {
      handleModalAction(modalAction.dataset.modalAction);
    }
  });

  document.addEventListener("keydown", (event) => {
    if ((event.key === "Enter" || event.key === " ") && event.target.matches("[data-claim-row]")) {
      event.preventDefault();
      selectClaim(event.target.dataset.claimRow);
    }
    if (event.key === "Escape" && !$("#modal").hidden) closeModal();
  });

  $("#verify-button").addEventListener("click", () => postCommand("/api/verify", {}));
  $("#reset-button").addEventListener("click", openResetModal);
  $("#legend-button").addEventListener("click", openLegendModal);
  $("#modal-close").addEventListener("click", closeModal);
  $("#modal").addEventListener("click", (event) => {
    if (event.target.id === "modal") closeModal();
  });
}

function selectClaim(claimId, scroll = false) {
  if (!state.workspace?.claims.some((claim) => claim.id === claimId)) return;
  state.selectedClaim = claimId;
  renderClaims();
  renderInspector();
  if (scroll) {
    const row = document.querySelector(`[data-claim-row="${CSS.escape(claimId)}"]`);
    row?.scrollIntoView({ behavior: "smooth", block: "center" });
  } else if (window.innerWidth < 940) {
    $("#inspector")?.scrollIntoView({ behavior: "smooth", block: "start" });
  }
}

function setFilter(filter) {
  state.filter = filter;
  const visible = filteredClaims();
  if (visible.length && !visible.some((claim) => claim.id === state.selectedClaim)) {
    state.selectedClaim = visible[0].id;
  }
  renderClaims();
  renderManualEntries();
  renderInspector();
  syncFilterButtons();
}

function syncFilterButtons() {
  $$("[data-filter]").forEach((button) => button.classList.toggle("is-active", button.dataset.filter === state.filter));
}

async function withBusy(task) {
  if (state.busy) return false;
  state.busy = true;
  const button = $("#verify-button");
  button.disabled = true;
  try {
    return await task();
  } catch (error) {
    toast(error.message, true);
    return false;
  } finally {
    state.busy = false;
    button.disabled = false;
  }
}

async function postCommand(path, body, options = {}) {
  return withBusy(async () => {
    const result = await request(path, { method: "POST", body: JSON.stringify(body || {}) });
    setWorkspace(result.workspace);
    if (options.claimId) state.selectedClaim = options.claimId;
    renderInspector();
    if (options.closeModal) closeModal();
    toast(result.message || "操作已完成。", false);
    return true;
  });
}

async function handleClaimAction(action, claimId, citationId) {
  if (action === "repair") {
    openRepairModal(claimId, citationId);
    return;
  }
  if (action === "sync") {
    await postCommand(`/api/claims/${encodeURIComponent(claimId)}/citations/${encodeURIComponent(citationId)}/sync`, {}, { claimId });
    return;
  }
  if (action === "dedupe") {
    await postCommand(`/api/claims/${encodeURIComponent(claimId)}/dedupe`, {}, { claimId });
  }
}

function openRepairModal(claimId, citationId) {
  const claim = state.workspace.claims.find((item) => item.id === claimId);
  const citation = claim?.citations.find((item) => item.citation_id === citationId);
  if (!claim || !citation) return;
  const groups = [...state.workspace.source_groups].sort((a, b) => {
    if (a.uncited !== b.uncited) return a.uncited ? -1 : 1;
    return (a.number || 999) - (b.number || 999);
  });
  const recommended = groups.find((group) => group.uncited) || groups[0];
  state.modalContext = { type: "repair", claimId, citationId };
  openModal({
    kicker: "FIX CITATION",
    title: "修复失效引用",
    body: `
      <p class="modal-intro">为第 ${String(claim.order).padStart(2, "0")} 条主张重新关联来源。原标记 ${escapeHTML(citation.marker || "[?]")} 将替换为新的来源编号，正文与来源清单会同步刷新。</p>
      <div class="source-options">
        ${groups.map((group) => {
          const source = group.primary;
          return `<label class="source-option">
            <input type="radio" name="replacement-source" value="${escapeAttr(source.id)}" ${group.id === recommended?.id ? "checked" : ""}>
            <span class="source-option-copy"><b>${escapeHTML(source.title)}</b><span>${escapeHTML(source.publisher)} · v${escapeHTML(source.version)}</span></span>
            <span class="option-badge">${group.uncited ? "未被引用 · 推荐" : `现编号 [${group.number}]`}</span>
          </label>`;
        }).join("")}
      </div>
      <label class="form-field"><span>引用说明（可选）</span><textarea id="repair-quote" placeholder="记录选择该来源的依据或原文摘录">${escapeHTML(citation.quote || "")}</textarea></label>`,
    footer: `<button class="button button-ghost" data-modal-action="cancel">取消</button><button class="button button-accent" data-modal-action="repair-submit">确认修复并重排编号</button>`,
  });
}

function openManualModal(manualId) {
  const entry = state.workspace.manual_entries.find((item) => item.id === manualId);
  if (!entry) return;
  state.modalContext = { type: "manual", manualId };
  openModal({
    kicker: "MANUAL REVIEW",
    title: "人工处理附注",
    body: `
      <p class="modal-intro">系统无法解析该条目，原始文本将始终保留。你可以补充处理说明，并在完成核验后归档。</p>
      <div class="manual-raw">${escapeHTML(entry.raw)}</div>
      <p class="manual-reason">${escapeHTML(entry.reason)}</p>
      <label class="form-field"><span>处理备注</span><textarea id="manual-note" placeholder="例如：已向省工信厅申请补充访谈纪要链接">${escapeHTML(entry.note || "")}</textarea></label>
      <label class="toggle-row"><span>标记为已完成人工处理</span><input type="checkbox" id="manual-resolved" ${entry.resolved ? "checked" : ""}></label>`,
    footer: `<button class="button button-ghost" data-modal-action="cancel">取消</button><button class="button button-accent" data-modal-action="manual-submit">保存处理记录</button>`,
  });
}

function openResetModal() {
  state.modalContext = { type: "reset" };
  openModal({
    kicker: "RESET DEMO",
    title: "恢复演示数据",
    body: `<p class="modal-intro">这会覆盖当前 <code>data/report.json</code> 中的修复、合并与人工处理记录，并从 seed 文件恢复初始核查状态。</p>`,
    footer: `<button class="button button-ghost" data-modal-action="cancel">取消</button><button class="button button-danger" data-modal-action="reset-submit">确认重置</button>`,
  });
}

function openLegendModal() {
  state.modalContext = { type: "legend" };
  openModal({
    kicker: "STATUS GUIDE",
    title: "核查状态说明",
    body: `<div class="legend-list">
      <div class="legend-row"><span class="status-chip status-green">多源互证</span><p>至少两个独立来源组的原文支持同一主张。</p></div>
      <div class="legend-row"><span class="status-chip status-blue">单一来源</span><p>只有一个独立来源支持，建议补充第二来源。</p></div>
      <div class="legend-row"><span class="status-chip status-red">事实冲突</span><p>来源之间或来源与主张之间的关键数值、表述不一致。</p></div>
      <div class="legend-row"><span class="status-chip status-red">引用失效</span><p>来源记录缺失或无法解析；正文原标记保留并转人工处理。</p></div>
      <div class="legend-row"><span class="status-chip status-amber">待复核</span><p>来源版本更新、重复引用或证据不足，需要编辑确认。</p></div>
    </div>`,
    footer: `<button class="button button-dark" data-modal-action="cancel">知道了</button>`,
  });
}

function openModal({ kicker, title, body, footer }) {
  $("#modal-kicker").textContent = kicker;
  $("#modal-title").textContent = title;
  $("#modal-body").innerHTML = body;
  $("#modal-foot").innerHTML = footer;
  $("#modal").hidden = false;
  document.body.style.overflow = "hidden";
}

function closeModal() {
  $("#modal").hidden = true;
  document.body.style.overflow = "";
  state.modalContext = null;
}

async function handleModalAction(action) {
  if (action === "cancel") {
    closeModal();
    return;
  }
  const context = state.modalContext;
  if (!context) return;
  if (action === "repair-submit" && context.type === "repair") {
    const selected = $('input[name="replacement-source"]:checked', $("#modal-body"));
    if (!selected) {
      toast("请选择一个替换来源。", true);
      return;
    }
    const quote = $("#repair-quote")?.value || "";
    await postCommand(`/api/claims/${encodeURIComponent(context.claimId)}/repair`, {
      citation_id: context.citationId,
      source_id: selected.value,
      quote,
    }, { claimId: context.claimId, closeModal: true });
    return;
  }
  if (action === "manual-submit" && context.type === "manual") {
    await postCommand(`/api/manual/${encodeURIComponent(context.manualId)}`, {
      note: $("#manual-note")?.value || "",
      resolved: Boolean($("#manual-resolved")?.checked),
    }, { closeModal: true });
    return;
  }
  if (action === "reset-submit" && context.type === "reset") {
    const success = await postCommand("/api/reset", {}, { closeModal: true });
    if (success) {
      state.selectedClaim = null;
      setWorkspace(state.workspace, true);
    }
  }
}

function toast(message, isError = false) {
  const item = document.createElement("div");
  item.className = `toast${isError ? " is-error" : ""}`;
  item.innerHTML = `<svg><use href="#${isError ? "i-warn" : "i-check"}"/></svg><span>${escapeHTML(message)}</span>`;
  $("#toast-region").appendChild(item);
  window.setTimeout(() => {
    item.style.opacity = "0";
    item.style.transform = "translateY(6px)";
    item.style.transition = "180ms ease";
    window.setTimeout(() => item.remove(), 200);
  }, 4200);
}

function formatDate(value, withTime = false) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return String(value);
  const options = withTime
    ? { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hour12: false }
    : { year: "numeric", month: "2-digit", day: "2-digit" };
  return new Intl.DateTimeFormat("zh-CN", options).format(date).replace(/\//g, "-");
}

function sectionEnglish(section) {
  return {
    "01": "EXECUTIVE SUMMARY",
    "02": "MOBILITY & BATTERY",
    "03": "POWER SYSTEMS",
    "04": "EMERGING TECH",
  }[section] || "REPORT SECTION";
}

function escapeRegExp(value) {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, (character) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[character]));
}

function escapeAttr(value) {
  return escapeHTML(value);
}
