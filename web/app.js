"use strict";

const state = {
  campaigns: [],
  campaign: null,
  rules: { active: null, history: [] },
  ruleDetails: {},
  selectedRule: null,
  dirty: new Set(),
  busy: false,
};

const channelMeta = {
  xiaohongshu: { monogram: "红", code: "XIAOHONGSHU" },
  weibo: { monogram: "博", code: "WEIBO" },
  wechat: { monogram: "公", code: "WECHAT" },
};

const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));

class APIError extends Error {
  constructor(message, status, code) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

function escapeHTML(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

function runeLength(value) {
  return Array.from(value || "").length;
}

function countLinks(value) {
  return ((value || "").match(/https?:\/\/[a-z0-9._~:/?#\[\]@!$&'()*+,;=%-]+/gi) || []).length;
}

function formatDate(value, withTime = false) {
  if (!value) return "—";
  const options = withTime
    ? { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" }
    : { year: "numeric", month: "2-digit", day: "2-digit" };
  return new Intl.DateTimeFormat("zh-CN", { ...options, timeZone: "Asia/Shanghai" }).format(new Date(value));
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: {
      Accept: "application/json",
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
    throw new APIError(payload?.message || `请求失败（${response.status}）`, response.status, payload?.code);
  }
  return payload;
}

async function loadBootstrap() {
  try {
    const data = await api("/api/bootstrap");
    state.campaigns = data.campaigns || [];
    state.rules = data.rules || { active: null, history: [] };
    if (state.rules.active) {
      state.ruleDetails[state.rules.active.version] = state.rules.active;
    }
    renderSidebar();
    renderRuleLabel();
    if (!state.campaigns.length) {
      showEmpty();
      return;
    }
    await loadCampaign(state.campaigns[0].id);
  } catch (error) {
    $("#loading-state").hidden = false;
    $("#loading-state").innerHTML = `<div class="empty-state"><span class="empty-index">ERROR</span><h1>本地服务未响应。</h1><p>${escapeHTML(error.message)}</p></div>`;
    toast(error.message, "error");
  }
}

async function loadCampaign(id) {
  try {
    const campaign = await api(`/api/campaigns/${encodeURIComponent(id)}`);
    state.campaign = campaign;
    state.dirty.clear();
    renderCampaign();
    renderSidebar();
  } catch (error) {
    toast(error.message, "error");
  }
}

function showEmpty() {
  state.campaign = null;
  $("#loading-state").hidden = true;
  $("#project-view").hidden = true;
  $("#empty-state").hidden = false;
  $("#project-code").textContent = "尚无项目";
}

function renderSidebar() {
  const list = $("#project-list");
  list.innerHTML = state.campaigns.map((campaign) => `
    <button class="project-link ${state.campaign?.id === campaign.id ? "active" : ""}" type="button" data-project-id="${escapeHTML(campaign.id)}">
      <strong>${escapeHTML(campaign.title)}</strong>
      <span>REV ${String(campaign.revision).padStart(2, "0")} · ${formatDate(campaign.updatedAt)}</span>
    </button>
  `).join("");
}

function renderRuleLabel() {
  const version = state.rules.active?.version || "未载入";
  $("#active-rule-label").textContent = version;
}

function renderCampaign() {
  const campaign = state.campaign;
  if (!campaign) return;
  $("#loading-state").hidden = true;
  $("#empty-state").hidden = true;
  $("#project-view").hidden = false;
  $("#project-code").textContent = campaign.id.toUpperCase();
  $("#project-title").textContent = campaign.title;
  $("#project-brief").textContent = campaign.brief || "未填写传播简报。";
  $("#last-updated").textContent = `UPDATED ${formatDate(campaign.updatedAt, true)}`;
  $("#project-meta").innerHTML = `
    <span class="meta-chip"><strong>${campaign.variants.length}</strong> 渠道</span>
    <span class="meta-chip">REV <strong>${String(campaign.revision).padStart(2, "0")}</strong></span>
    <span class="meta-chip">角度 <strong>${new Set(campaign.variants.map((item) => item.angle.id)).size}</strong></span>
    <span class="meta-chip">${escapeHTML(state.rules.active?.version || "RULE")}</span>
  `;
  renderFacts();
  renderReview();
  renderVariants();
}

function renderFacts() {
  $("#fact-list").innerHTML = state.campaign.facts.map((fact) => {
    const isLink = fact.key === "url";
    const value = isLink
      ? `<a href="${escapeHTML(fact.value)}" target="_blank" rel="noreferrer">${escapeHTML(fact.value)}</a>`
      : escapeHTML(fact.value);
    return `
      <dl class="fact-item">
        <dt>${escapeHTML(fact.label)}</dt>
        <dd title="${escapeHTML(fact.value)}">${value}</dd>
      </dl>
    `;
  }).join("");
}

function renderReview() {
  const review = state.campaign.angleReview;
  const banner = $("#angle-review");
  banner.className = `review-banner ${review.valid ? "" : "invalid"}`;
  const details = (review.details || []).map((detail) => `<li>${escapeHTML(detail)}</li>`).join("");
  banner.innerHTML = `
    <span class="review-icon">${review.valid ? "✓" : "!"}</span>
    <div class="review-copy">
      <strong>${review.valid ? "三条变体角度差异检查通过" : "跨变体检查发现冲突"}</strong>
      <span>${escapeHTML(review.summary || "")}</span>
    </div>
    <span class="review-tag">${review.valid ? "DISTINCT" : "NEEDS REVIEW"}</span>
    ${details ? `<ul class="review-details">${details}</ul>` : ""}
  `;
}

function renderVariants() {
  $("#variant-grid").innerHTML = state.campaign.variants.map(renderVariantCard).join("");
  $$(".copy-editor").forEach((editor) => {
    editor.addEventListener("input", handleEditorInput);
    editor.addEventListener("keydown", (event) => {
      if ((event.metaKey || event.ctrlKey) && event.key === "Enter") {
        event.preventDefault();
        saveChannel(editor.dataset.channel);
      }
    });
  });
}

function renderVariantCard(variant) {
  const meta = channelMeta[variant.channel] || { monogram: "文", code: variant.channel.toUpperCase() };
  const dirty = state.dirty.has(variant.channel);
  const invalid = !variant.check.valid;
  const count = runeLength(variant.content);
  const limit = variant.check.limit;
  const ratio = limit ? count / limit : 0;
  const progressClass = ratio > 1 ? "over" : ratio > 0.9 ? "near" : "";
  const issues = (variant.check.issues || []).map((issue) => `
    <span class="issue-item">${escapeHTML(issue.message)}</span>
  `).join("");
  return `
    <article class="variant-card channel-${escapeHTML(variant.channel)} ${dirty ? "dirty" : ""} ${invalid ? "has-issues" : ""}" data-card-channel="${escapeHTML(variant.channel)}">
      <div class="variant-accent"></div>
      <header class="variant-top">
        <div class="channel-id">
          <span class="channel-monogram">${escapeHTML(meta.monogram)}</span>
          <span>
            <strong>${escapeHTML(variant.channelName)}</strong>
            <small>${escapeHTML(meta.code)}</small>
          </span>
        </div>
        <span class="check-badge ${invalid ? "invalid" : ""}">${invalid ? "!" : "✓"} ${invalid ? `${variant.check.issues.length} 项问题` : "规则通过"}</span>
      </header>
      <div class="angle-block">
        <span class="angle-label">${escapeHTML(variant.angle.label)}</span>
        <p class="angle-hook">${escapeHTML(variant.angle.hook)}</p>
        <div class="claim-line">核心主张 <span>${escapeHTML(variant.angle.claim)}</span></div>
      </div>
      <div class="editor-wrap">
        <textarea class="copy-editor" data-channel="${escapeHTML(variant.channel)}" aria-label="${escapeHTML(variant.channelName)}文案" spellcheck="false">${escapeHTML(variant.content)}</textarea>
      </div>
      ${invalid ? `<div class="issue-list">${issues}</div>` : ""}
      <footer class="variant-foot">
        <div class="meter-row">
          <span><strong data-count="${escapeHTML(variant.channel)}">${count}</strong> / ${limit} 字符</span>
          <span data-links="${escapeHTML(variant.channel)}">链接 ${countLinks(variant.content)}</span>
        </div>
        <progress class="meter-progress ${progressClass}" max="${limit}" value="${Math.min(count, limit)}" aria-label="字符使用量"></progress>
        <button class="rule-version-button" type="button" data-rule-version="${escapeHTML(variant.rulesVersion)}">▣ 规则 ${escapeHTML(variant.rulesVersion)} · 查看来源</button>
        <div class="variant-actions">
          <button class="save-button" type="button" data-save-channel="${escapeHTML(variant.channel)}" ${dirty ? "" : "disabled"}>${dirty ? "保存此渠道" : "已同步"}</button>
          <button class="card-icon-button" type="button" data-copy-channel="${escapeHTML(variant.channel)}" title="复制文案" aria-label="复制文案">⧉</button>
          <button class="card-icon-button" type="button" data-reset-channel="${escapeHTML(variant.channel)}" title="撤销未保存修改" aria-label="撤销未保存修改">↺</button>
        </div>
      </footer>
    </article>
  `;
}

function handleEditorInput(event) {
  const editor = event.currentTarget;
  const channel = editor.dataset.channel;
  const variant = state.campaign?.variants.find((item) => item.channel === channel);
  if (!variant) return;
  variant.content = editor.value;
  state.dirty.add(channel);

  const card = editor.closest(".variant-card");
  const count = runeLength(editor.value);
  const ratio = variant.check.limit ? count / variant.check.limit : 0;
  const progress = $(".meter-progress", card);
  card.classList.add("dirty");
  const countNode = $(`[data-count="${channel}"]`, card);
  const linksNode = $(`[data-links="${channel}"]`, card);
  const saveButton = $(`[data-save-channel="${channel}"]`, card);
  if (countNode) {
    countNode.textContent = count;
    countNode.classList.toggle("over", count > variant.check.limit);
  }
  if (linksNode) linksNode.textContent = `链接 ${countLinks(editor.value)}`;
  if (progress) {
    progress.max = variant.check.limit;
    progress.value = Math.min(count, variant.check.limit);
    progress.classList.toggle("over", ratio > 1);
    progress.classList.toggle("near", ratio <= 1 && ratio > 0.9);
  }
  if (saveButton) {
    saveButton.disabled = false;
    saveButton.textContent = "保存此渠道";
  }
}

async function saveChannel(channel) {
  if (state.busy || !state.campaign || !state.dirty.has(channel)) return;
  const variant = state.campaign.variants.find((item) => item.channel === channel);
  if (!variant) return;
  const button = $(`[data-save-channel="${channel}"]`);
  state.busy = true;
  if (button) {
    button.disabled = true;
    button.textContent = "保存中…";
  }
  try {
    const updated = await api(
      `/api/campaigns/${encodeURIComponent(state.campaign.id)}/channels/${encodeURIComponent(channel)}`,
      {
        method: "PATCH",
        body: JSON.stringify({
          content: variant.content,
          expectedRevision: state.campaign.revision,
        }),
      },
    );
    state.campaign = updated;
    state.dirty.delete(channel);
    const summary = state.campaigns.find((item) => item.id === updated.id);
    if (summary) {
      summary.revision = updated.revision;
      summary.updatedAt = updated.updatedAt;
    }
    renderCampaign();
    renderSidebar();
    const result = updated.variants.find((item) => item.channel === channel);
    if (result?.check.valid) {
      toast(`${result.channelName}已独立更新。其余变体与共享事实保持不变。`);
    } else {
      toast(`${result.channelName}已保存，但仍有 ${result.check.issues.length} 项规则问题。`, "error");
    }
  } catch (error) {
    if (error.status === 409) {
      await loadCampaign(state.campaign.id);
      toast("项目已在其他窗口更新，已载入最新版本。", "error");
    } else {
      toast(error.message, "error");
    }
  } finally {
    state.busy = false;
  }
}

function resetChannel(channel) {
  const variant = state.campaign?.variants.find((item) => item.channel === channel);
  if (!variant) return;
  state.dirty.delete(channel);
  renderVariants();
}

async function copyChannel(channel) {
  const variant = state.campaign?.variants.find((item) => item.channel === channel);
  if (!variant) return;
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(variant.content);
    } else {
      const helper = document.createElement("textarea");
      helper.value = variant.content;
      helper.setAttribute("readonly", "");
      helper.className = "copy-helper";
      document.body.append(helper);
      helper.select();
      document.execCommand("copy");
      helper.remove();
    }
    toast(`${variant.channelName}文案已复制。`);
  } catch {
    toast("浏览器未允许复制，请手动选择文案。", "error");
  }
}

function toast(message, type = "success") {
  const node = document.createElement("div");
  node.className = `toast ${type === "error" ? "error" : ""}`;
  node.textContent = message;
  $("#toast-stack").append(node);
  window.setTimeout(() => {
    node.classList.add("leaving");
    window.setTimeout(() => node.remove(), 180);
  }, 4200);
}

async function openRules(version) {
  const dialog = $("#rules-dialog");
  if (!dialog.open) dialog.showModal();
  state.selectedRule = version || state.rules.active?.version || state.rules.history[0]?.version;
  await selectRule(state.selectedRule);
}

async function selectRule(version) {
  if (!version) return;
  state.selectedRule = version;
  renderVersionList();
  if (!state.ruleDetails[version]) {
    $("#version-detail").innerHTML = `<div class="loading-state"><div class="loader"></div><p>正在读取规则版本…</p></div>`;
    try {
      state.ruleDetails[version] = await api(`/api/rules/${encodeURIComponent(version)}`);
    } catch (error) {
      $("#version-detail").innerHTML = `<p class="form-error">${escapeHTML(error.message)}</p>`;
      return;
    }
  }
  renderVersionDetail(state.ruleDetails[version]);
}

function renderVersionList() {
  $("#version-list").innerHTML = (state.rules.history || []).map((item) => `
    <button class="version-item ${state.selectedRule === item.version ? "active" : ""}" type="button" data-version="${escapeHTML(item.version)}">
      <span class="version-item-top">
        <span>${escapeHTML(item.version)}</span>
        ${item.active ? `<span class="active-pill">当前</span>` : ""}
      </span>
      <p>${escapeHTML(item.note)}</p>
    </button>
  `).join("");
}

function renderVersionDetail(version) {
  const channelOrder = ["xiaohongshu", "weibo", "wechat"];
  const policyLabels = { required: "必须含链接", forbidden: "禁止链接", allowed: "允许链接" };
  const channels = channelOrder.map((key) => {
    const rule = version.channels[key];
    if (!rule) return "";
    return `
      <div class="rule-channel channel-${escapeHTML(key)}">
        <div class="rule-channel-name">
          <strong>${escapeHTML(rule.name)}</strong>
          <small>${escapeHTML(key.toUpperCase())}</small>
        </div>
        <div class="rule-facts">
          字数 <strong>≤ ${rule.maxLength}</strong> · 链接 <strong>≤ ${rule.maxLinks}</strong><br>
          禁用：${escapeHTML(rule.forbiddenPhrases.join(" · ") || "无")}
        </div>
        <span class="link-policy">${escapeHTML(policyLabels[rule.linkPolicy] || rule.linkPolicy)}</span>
      </div>
    `;
  }).join("");
  const changes = (version.changes || []).map((item) => `<li>${escapeHTML(item)}</li>`).join("");
  $("#version-detail").innerHTML = `
    <div class="version-detail-head">
      <div>
        <h3>${escapeHTML(version.version)}</h3>
        <time>生效于 ${formatDate(version.effectiveAt, true)}</time>
      </div>
      <a class="export-button" href="/api/rules/${encodeURIComponent(version.version)}/export" download>导出 JSON ↓</a>
    </div>
    ${changes ? `<ul class="change-list">${changes}</ul>` : ""}
    <div class="rule-channel-grid">${channels}</div>
  `;
}

function openCreateDialog() {
  const dialog = $("#create-dialog");
  const form = $("#create-form");
  form.reset();
  $("#create-error").hidden = true;
  if (!dialog.open) dialog.showModal();
  window.setTimeout(() => form.elements.namedItem("title")?.focus(), 40);
}

async function handleCreate(event) {
  event.preventDefault();
  const form = event.currentTarget;
  const submit = $("#create-submit");
  const errorNode = $("#create-error");
  const factLabels = {
    product: "产品名称",
    audience: "目标人群",
    feature: "核心事实",
    offer: "活动信息",
    url: "落地页",
  };
  const facts = Object.keys(factLabels).map((key) => ({
    key,
    label: factLabels[key],
    value: form.elements.namedItem(key).value.trim(),
  }));
  submit.disabled = true;
  submit.textContent = "本地生成中…";
  errorNode.hidden = true;
  try {
    const campaign = await api("/api/campaigns", {
      method: "POST",
      body: JSON.stringify({
        title: form.elements.namedItem("title").value.trim(),
        brief: form.elements.namedItem("brief").value.trim(),
        facts,
      }),
    });
    state.campaign = campaign;
    state.dirty.clear();
    state.campaigns.unshift({
      id: campaign.id,
      title: campaign.title,
      revision: campaign.revision,
      updatedAt: campaign.updatedAt,
    });
    $("#create-dialog").close();
    renderCampaign();
    renderSidebar();
    toast("项目已创建，三条差异角度全部通过检查。");
  } catch (error) {
    errorNode.textContent = error.message;
    errorNode.hidden = false;
  } finally {
    submit.disabled = false;
    submit.textContent = "生成三条变体";
  }
}

function bindEvents() {
  $("#project-list").addEventListener("click", (event) => {
    const button = event.target.closest("[data-project-id]");
    if (!button) return;
    loadCampaign(button.dataset.projectId);
  });

  ["#new-project-top", "#new-project-button", "#new-project-compact", "#empty-create-button"].forEach((selector) => {
    $(selector)?.addEventListener("click", openCreateDialog);
  });

  ["#rules-button", "#top-rules-button"].forEach((selector) => {
    $(selector)?.addEventListener("click", () => openRules());
  });

  $("#variant-grid").addEventListener("click", (event) => {
    const save = event.target.closest("[data-save-channel]");
    if (save) {
      saveChannel(save.dataset.saveChannel);
      return;
    }
    const copy = event.target.closest("[data-copy-channel]");
    if (copy) {
      copyChannel(copy.dataset.copyChannel);
      return;
    }
    const reset = event.target.closest("[data-reset-channel]");
    if (reset) {
      resetChannel(reset.dataset.resetChannel);
      return;
    }
    const rule = event.target.closest("[data-rule-version]");
    if (rule) openRules(rule.dataset.ruleVersion);
  });

  $("#version-list").addEventListener("click", (event) => {
    const button = event.target.closest("[data-version]");
    if (button) selectRule(button.dataset.version);
  });

  $("#create-form").addEventListener("submit", handleCreate);

  $$("[data-close]").forEach((button) => {
    button.addEventListener("click", () => {
      const dialog = document.getElementById(button.dataset.close);
      dialog?.close();
    });
  });

  $$("dialog").forEach((dialog) => {
    dialog.addEventListener("click", (event) => {
      if (event.target === dialog) dialog.close();
    });
  });
}

bindEvents();
loadBootstrap();
