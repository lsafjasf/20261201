(() => {
  "use strict";

  const $ = (selector, root = document) => root.querySelector(selector);
  const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));
  const state = {
    bootstrap: null,
    report: null,
    period: "week",
    role: "all",
    status: "all",
    query: "",
    selectedTopic: null,
    selectedSnapshot: null,
    loading: false,
  };
  let requestSerial = 0;
  let searchTimer = null;

  document.addEventListener("DOMContentLoaded", init);

  async function init() {
    bindEvents();
    try {
      state.bootstrap = await api("/api/bootstrap");
      hydrateBootstrap();
      await loadReport();
    } catch (error) {
      showToast("无法载入报告：" + error.message, "error");
      renderFatal(error.message);
    }
  }

  async function api(path, options = {}) {
    const response = await fetch(path, {
      ...options,
      headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    });
    let data = null;
    try {
      data = await response.json();
    } catch (_) {
      data = {};
    }
    if (!response.ok) {
      throw new Error(data.error || "请求失败（" + response.status + "）");
    }
    return data;
  }

  function hydrateBootstrap() {
    const { roles, periods, tenants, departments, channels, model } = state.bootstrap;
    $("#model-name").textContent = model.name;
    $("#model-version").textContent = model.version;
    $("#model-threshold").textContent = model.threshold.toFixed(2);
    $("#role-select").innerHTML = roles.map((role) =>
      `<option value="${escapeAttr(role.key)}">${escapeHTML(role.label)} · ${escapeHTML(role.description)}</option>`
    ).join("");
    $("#evidence-tenant").innerHTML = tenants.map((item) =>
      `<option value="${escapeAttr(item)}">${escapeHTML(item)}</option>`
    ).join("");
    $("#evidence-department").innerHTML = departments.map((item) =>
      `<option value="${escapeAttr(item)}">${escapeHTML(item)}</option>`
    ).join("");
    $("#evidence-channel").innerHTML = channels.map((item) =>
      `<option value="${escapeAttr(item)}">${escapeHTML(item)}</option>`
    ).join("");
    $("#evidence-time").value = localDateTimeInput(new Date());
    $("#range-label").textContent = periods.find((item) => item.key === state.period)?.label || "";
  }

  async function loadReport() {
    const serial = ++requestSerial;
    state.loading = true;
    setControlsDisabled(true);
    try {
      const query = new URLSearchParams({ period: state.period, role: state.role });
      const report = await api("/api/report?" + query.toString());
      if (serial !== requestSerial) return;
      state.report = report;
      renderReport();
      $("#sync-time").textContent = "更新于 " + clockTime(report.generated_at);
    } catch (error) {
      if (serial === requestSerial) showToast("刷新报告失败：" + error.message, "error");
    } finally {
      if (serial === requestSerial) {
        state.loading = false;
        setControlsDisabled(false);
      }
    }
  }

  function setControlsDisabled(disabled) {
    $$("#period-control button, #role-select").forEach((button) => { button.disabled = disabled; });
  }

  function renderReport() {
    const report = state.report;
    if (!report) return;
    $$("#period-control button").forEach((button) => {
      button.classList.toggle("active", button.dataset.period === report.period.key);
    });
    $("#role-select").value = report.role.key;
    $("#role-avatar").textContent = ({ all: "全", service: "客", product: "产" })[report.role.key] || "全";
    $("#range-label").textContent = formatRange(report.start, report.end) + " · " + report.role.description;
    $("#dedup-note").textContent = report.dedup_note + "。";
    renderSummary(report);
    renderTrend(report);
    renderTopics(report);
    renderHistory(report);
  }

  function renderSummary(report) {
    const totals = report.totals;
    const previous = report.previous;
    const uniqueDelta = totals.unique_count - previous.unique_count;
    const evidenceDelta = totals.evidence_count - previous.evidence_count;
    const merged = Math.max(0, totals.evidence_count - totals.unique_count);

    animateNumber($("#unique-count"), totals.unique_count);
    $("#merged-count").textContent = merged;
    $("#active-count").textContent = totals.active_count;
    $("#ignored-count").textContent = totals.ignored_count;
    $("#department-count").textContent = totals.department_count;
    $("#all-time-count").textContent = report.all_time_unique;
    $("#unique-delta").textContent = deltaText(uniqueDelta, "个");
    $("#unique-delta").className = "delta-pill" + (uniqueDelta < 0 ? " down" : "");
    animateNumber($("#evidence-count"), totals.evidence_count);
    animateNumber($("#tenant-count"), totals.tenant_count);
    animateNumber($("#reopened-count"), totals.reopened_count);
    animateNumber($("#new-count"), totals.new_count);
    animateNumber($("#merged-count"), merged);

    $("#evidence-trend").textContent = deltaText(evidenceDelta, "条");
    $("#evidence-trend").className = "trend" + (evidenceDelta < 0 ? " down" : "");
    $("#evidence-ratio").textContent = totals.unique_count
      ? "平均每个主题 " + (totals.evidence_count / totals.unique_count).toFixed(1) + " 条证据"
      : "暂无证据";
    $("#tenant-note").textContent = "覆盖 " + totals.department_count + " 个部门";
    $("#variant-note").textContent = totals.variant_count + " 种不同问法";
    $("#topics").style.removeProperty("--unused");

    renderHeroSpark(report);
    renderSignal(report, merged);
  }

  function renderHeroSpark(report) {
    const daily = sumDaily(report);
    const totals = daily.map((item) => item.total);
    const max = Math.max(1, ...totals);
    const points = totals.map((value, index) => {
      const x = totals.length === 1 ? 150 : 8 + index * (284 / (totals.length - 1));
      const y = 88 - (value / max) * 67;
      return [x, y];
    });
    const path = points.map((point, index) =>
      (index === 0 ? "M" : "L") + point[0].toFixed(1) + " " + point[1].toFixed(1)
    ).join(" ");
    $("#hero-spark").innerHTML =
      `<path d="${path}" fill="none" stroke="#b8e986" stroke-width="1.5" opacity=".8"/>` +
      points.filter((_, index) => index % Math.max(1, Math.ceil(points.length / 5)) === 0)
        .map((point) => `<circle cx="${point[0].toFixed(1)}" cy="${point[1].toFixed(1)}" r="1.7" fill="#b8e986"/>`)
        .join("");
  }

  function renderSignal(report, merged) {
    const top = report.topics[0];
    if (!top) {
      $("#top-question").textContent = "本期暂无新证据";
      $("#top-question-meta").textContent = "切换更长的统计周期，或收录一条新问题。";
      $("#top-meter").style.width = "0%";
      $("#top-share").textContent = "0%";
    } else {
      const share = report.totals.evidence_count
        ? Math.round((top.evidence_count / report.totals.evidence_count) * 100)
        : 0;
      $("#top-question").textContent = top.representative_question;
      $("#top-question-meta").textContent =
        `${top.evidence_count} 条证据 · 来自 ${top.tenant_count} 个租户 / ${top.department_count} 个部门`;
      $("#top-meter").style.width = Math.max(4, share) + "%";
      $("#top-share").textContent = share + "%";
    }
    $("#net-merged").textContent = merged;
    $("#insight-reopened").textContent = report.totals.reopened_count;
  }

  function renderTrend(report) {
    const raw = sumDaily(report);
    const buckets = aggregateForChart(raw, report.period.days);
    const max = Math.max(1, ...buckets.map((bucket) => bucket.total));
    const peak = buckets.reduce((best, bucket) => bucket.total > best.total ? bucket : best, buckets[0] || { total: 0 });
    const columns = buckets.map((bucket) => {
      const height = bucket.total > 0 ? Math.max(6, Math.round((bucket.total / max) * 100)) : 0;
      const tooltip = `${bucket.label} · ${bucket.total} 条证据${bucket.newTopics ? " / " + bucket.newTopics + " 个新主题" : ""}`;
      return `<div class="chart-column">
        <div class="chart-bar${bucket.total ? "" : " zero"}" style="--h:${height}%">
          <span class="chart-tip">${escapeHTML(tooltip)}</span>
        </div>
        ${bucket.newTopics ? `<span class="chart-new" style="bottom:calc(${height}% + 7px)" title="${bucket.newTopics} 个新主题"></span>` : ""}
      </div>`;
    }).join("");
    $("#trend-chart").innerHTML = `
      <div class="chart-area">
        <div class="chart-stage">${columns}</div>
        <div class="chart-labels">${buckets.map((bucket) => `<span>${escapeHTML(bucket.shortLabel)}</span>`).join("")}</div>
        <div class="chart-summary">
          <span>共 <b>${report.totals.evidence_count}</b> 条证据，按发生时间落点</span>
          <span>峰值 <b>${escapeHTML(peak?.label || "--")}</b> · ${peak?.total || 0} 条</span>
        </div>
      </div>`;
  }

  function renderTopics(report) {
    $("#topic-total").textContent = report.totals.unique_count;
    const filtered = report.topics.filter(topicMatches);
    const rows = filtered.map((topic, index) => topicRow(topic, index)).join("");
    $("#topic-rows").innerHTML = rows || `<tr><td colspan="6"><div class="empty-state">
      <strong>没有符合条件的主题</strong><span>试试清除搜索条件，或切换统计周期与角色视图。</span>
    </div></td></tr>`;
    const filteredNote = filtered.length === report.topics.length
      ? `${report.totals.unique_count} 个主题按唯一意图归并 · ${report.totals.evidence_count} 条证据`
      : `显示 ${filtered.length} / ${report.totals.unique_count} 个主题`;
    $("#table-foot-note").textContent = filteredNote;
  }

  function topicMatches(topic) {
    if (state.status === "open" && topic.status !== "open") return false;
    if (state.status === "ignored" && topic.status !== "ignored") return false;
    if (state.status === "reopened" && topic.reopen_count < 1) return false;
    if (!state.query.trim()) return true;
    const haystack = [
      topic.representative_question, topic.canonical_intent,
      ...topic.variants, ...topic.sources.flatMap((source) =>
        [source.tenant, source.department, source.channel]),
    ].join(" ").toLocaleLowerCase();
    return haystack.includes(state.query.trim().toLocaleLowerCase());
  }

  function topicRow(topic, index) {
    const sources = topic.sources.slice(0, 2).map((source) =>
      `<span class="source-chip" title="${escapeAttr(source.channel)} · ${source.count} 条证据">${escapeHTML(source.tenant)} · ${escapeHTML(source.department)}</span>`
    ).join("");
    const moreSources = topic.sources.length > 2
      ? `<span class="source-more">+${topic.sources.length - 2}</span>` : "";
    const channels = new Set(topic.sources.map((source) => source.channel)).size;
    const spark = sparkBars(topic.daily_counts);
    const status = topic.status === "ignored"
      ? `<span class="status-badge ignored">已忽略</span>`
      : `<span class="status-badge open">待处理</span>`;
    const metaBadges = [
      topic.is_new ? `<span class="tiny-badge">本期新增</span>` : "",
      topic.reopen_count > 0 ? `<span class="tiny-badge reopen">已重开 ${topic.reopen_count}</span>` : "",
    ].join("");
    return `<tr data-topic-id="${escapeAttr(topic.id)}">
      <td><div class="topic-main">
        <span class="topic-rank">${String(index + 1).padStart(2, "0")}</span>
        <div><div class="topic-question">${escapeHTML(topic.representative_question)}</div>
          <div class="topic-meta"><span>${escapeHTML(topic.canonical_intent)}</span><span>·</span><span>${topic.variant_count} 种问法</span><span>·</span><span>${topic.session_count} 个会话</span>${metaBadges}</div>
        </div>
      </div></td>
      <td><div class="source-cell"><div class="source-chips">${sources}${moreSources}</div><div class="source-sub">${topic.tenant_count} 租户 · ${channels} 渠道 · ${topic.department_count} 部门</div></div></td>
      <td><div class="evidence-cell"><div class="evidence-number">${topic.evidence_count}<small>/ ${topic.total_evidence_count} 累计</small></div><div class="spark-bars">${spark}</div></div></td>
      <td><div class="time-window">${escapeHTML(shortDate(topic.first_seen))} — ${escapeHTML(shortDate(topic.last_seen))}<span>首次出现 → 最近证据</span></div></td>
      <td>${status}</td>
      <td><button class="row-more" type="button" aria-label="查看详情">${icon("arrow")}</button></td>
    </tr>`;
  }

  function sparkBars(values) {
    const sample = values.slice(-8);
    const max = Math.max(1, ...sample);
    return sample.map((value) => {
      const height = value ? Math.max(3, Math.round((value / max) * 11)) : 2;
      return `<i style="height:${height}px" title="${value} 条"></i>`;
    }).join("");
  }

  function renderHistory(report) {
    const snapshots = report.history.slice(0, 8);
    if (!snapshots.length) {
      $("#history-list").innerHTML = `<div class="history-empty">暂无快照。点击“立即归档”冻结当前报告。</div>`;
      return;
    }
    $("#history-list").innerHTML = snapshots.map((snapshot) => `
      <div class="history-card" data-snapshot-id="${escapeAttr(snapshot.id)}" role="button" tabindex="0">
        <div class="history-top">
          <span class="history-kind${snapshot.auto ? "" : " manual"}"><i></i>${snapshot.auto ? "自动快照" : "手动快照"}</span>
          <button class="snapshot-download" type="button" data-download-snapshot="${escapeAttr(snapshot.id)}" aria-label="导出此快照">${icon("download")}</button>
        </div>
        <div class="history-metrics"><strong>${snapshot.unique_count}<small> 主题</small></strong><span>${snapshot.evidence_count} 条证据</span></div>
        <div class="history-period">${escapeHTML(snapshot.period_label)} · ${escapeHTML(snapshot.role_label)}</div>
        <div class="history-date">${escapeHTML(snapshotDate(snapshot))}</div>
      </div>`).join("");
  }

  function sumDaily(report) {
    const arrays = report.topics.map((topic) => topic.daily_counts);
    const length = Math.max(report.period.days, ...arrays.map((item) => item.length), 1);
    const start = dayStart(new Date(report.start));
    const buckets = Array.from({ length }, (_, index) => {
      const date = new Date(start.getTime() + index * 86400000);
      return { date, key: dateKey(date), total: 0, newTopics: 0 };
    });
    arrays.forEach((items) => {
      items.forEach((value, index) => {
        if (buckets[index]) buckets[index].total += value;
      });
    });
    report.topics.forEach((topic) => {
      const key = dateKey(dayStart(new Date(topic.first_seen)));
      const bucket = buckets.find((item) => item.key === key);
      if (bucket) bucket.newTopics++;
    });
    return buckets;
  }

  function aggregateForChart(raw, periodDays) {
    const data = raw.length ? raw : [];
    if (periodDays <= 14) {
      return data.map((item) => ({
        ...item, label: monthDay(item.date), shortLabel: monthDay(item.date),
      }));
    }
    const groupSize = Math.ceil(data.length / 10);
    const buckets = [];
    for (let index = 0; index < data.length; index += groupSize) {
      const group = data.slice(index, index + groupSize);
      if (!group.length) continue;
      const start = group[0].date;
      const end = group[group.length - 1].date;
      buckets.push({
        date: start, total: group.reduce((sum, item) => sum + item.total, 0),
        newTopics: group.reduce((sum, item) => sum + item.newTopics, 0),
        label: monthDay(start) + " – " + monthDay(end),
        shortLabel: monthDay(start),
      });
    }
    return buckets;
  }

  function animateNumber(element, value) {
    if (!element) return;
    const target = Number(value) || 0;
    const from = Number(element.dataset.value || element.textContent) || 0;
    const start = performance.now();
    const duration = 380;
    element.dataset.value = target;
    const frame = (now) => {
      const progress = Math.min(1, (now - start) / duration);
      const eased = 1 - Math.pow(1 - progress, 3);
      element.textContent = Math.round(from + (target - from) * eased);
      if (progress < 1) requestAnimationFrame(frame);
    };
    requestAnimationFrame(frame);
  }

  function deltaText(value, unit) {
    if (value === 0) return "持平";
    return (value > 0 ? "+" : "") + value + " " + unit;
  }

  function formatRange(start, end) {
    const a = new Date(start);
    const b = new Date(end);
    return `${a.getMonth() + 1}月${a.getDate()}日 – ${b.getMonth() + 1}月${b.getDate()}日`;
  }

  function dayStart(date) {
    return new Date(date.getFullYear(), date.getMonth(), date.getDate());
  }

  function dateKey(date) {
    return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
  }

  function monthDay(date) {
    return `${date.getMonth() + 1}.${pad(date.getDate())}`;
  }

  function shortDate(value) {
    const date = new Date(value);
    return `${date.getMonth() + 1}.${pad(date.getDate())}`;
  }

  function clockTime(value) {
    const date = new Date(value);
    return `${pad(date.getHours())}:${pad(date.getMinutes())}`;
  }

  function snapshotDate(snapshot) {
    const date = new Date(snapshot.end);
    return `统计截至 ${date.getMonth() + 1}.${pad(date.getDate())} · 归档 ${clockTime(snapshot.captured_at)}`;
  }

  function localDateTimeInput(date) {
    return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
  }

  function pad(value) {
    return String(value).padStart(2, "0");
  }

  function icon(name) {
    return `<svg aria-hidden="true"><use href="#i-${name}"></use></svg>`;
  }

  function escapeHTML(value) {
    return String(value ?? "").replace(/[&<>"']/g, (character) => ({
      "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
    })[character]);
  }

  function escapeAttr(value) {
    return escapeHTML(value);
  }

  function bindEvents() {
    $("#period-control").addEventListener("click", (event) => {
      const button = event.target.closest("button[data-period]");
      if (!button || button.dataset.period === state.period) return;
      state.period = button.dataset.period;
      loadReport();
    });
    $("#role-select").addEventListener("change", (event) => {
      state.role = event.target.value;
      loadReport();
    });
    $("#status-filter").addEventListener("click", (event) => {
      const button = event.target.closest("button[data-status]");
      if (!button) return;
      state.status = button.dataset.status;
      $$("#status-filter button").forEach((item) => {
        item.classList.toggle("active", item === button);
      });
      if (state.report) renderTopics(state.report);
    });
    $("#topic-search").addEventListener("input", (event) => {
      window.clearTimeout(searchTimer);
      searchTimer = window.setTimeout(() => {
        state.query = event.target.value;
        if (state.report) renderTopics(state.report);
      }, 180);
    });
    $("#add-evidence-btn").addEventListener("click", () => openEvidenceModal(null));
    $("#modal-close").addEventListener("click", closeModal);
    $("#modal-cancel").addEventListener("click", closeModal);
    $("#modal-backdrop").addEventListener("click", (event) => {
      if (event.target === $("#modal-backdrop")) closeModal();
    });
    $("#evidence-form").addEventListener("submit", submitEvidence);
    $("#export-btn").addEventListener("click", (event) => {
      event.stopPropagation();
      const menu = $("#export-menu");
      menu.hidden = !menu.hidden;
      $("#export-btn").setAttribute("aria-expanded", String(!menu.hidden));
    });
    document.addEventListener("click", (event) => {
      if (!event.target.closest(".export-wrap")) closeExportMenu();
    });
    $$("#export-menu [data-export-format]").forEach((button) => {
      button.addEventListener("click", () => exportReport(button.dataset.exportFormat));
    });
    $("#archive-btn").addEventListener("click", archiveCurrent);
    $("#history-archive-btn").addEventListener("click", archiveCurrent);
    $("#topic-rows").addEventListener("click", (event) => {
      const row = event.target.closest("tr[data-topic-id]");
      if (!row) return;
      const topic = state.report?.topics.find((item) => item.id === row.dataset.topicId);
      if (topic) openTopic(topic);
    });
    $("#history-list").addEventListener("click", (event) => {
      const download = event.target.closest("[data-download-snapshot]");
      if (download) {
        event.stopPropagation();
        downloadSnapshot(download.dataset.downloadSnapshot, "csv");
        return;
      }
      const card = event.target.closest("[data-snapshot-id]");
      if (card) openSnapshot(card.dataset.snapshotId);
    });
    $("#history-list").addEventListener("keydown", (event) => {
      const card = event.target.closest("[data-snapshot-id]");
      if (card && (event.key === "Enter" || event.key === " ")) {
        event.preventDefault();
        openSnapshot(card.dataset.snapshotId);
      }
    });
    $("#drawer").addEventListener("click", handleDrawerClick);
    $("#drawer-backdrop").addEventListener("click", closeDrawer);
    document.addEventListener("keydown", (event) => {
      if (event.key !== "Escape") return;
      if (!$("#modal-backdrop").hidden) closeModal();
      else if ($("#drawer").classList.contains("open")) closeDrawer();
      else closeExportMenu();
    });
  }

  function handleDrawerClick(event) {
    if (event.target.closest("[data-drawer-close]")) {
      closeDrawer();
      return;
    }
    const action = event.target.closest("[data-action]");
    if (action && state.selectedTopic) {
      if (action.dataset.action === "ignore") ignoreTopic(state.selectedTopic);
      if (action.dataset.action === "reopen") reopenTopic(state.selectedTopic);
      if (action.dataset.action === "evidence") openEvidenceModal(state.selectedTopic);
    }
    const download = event.target.closest("[data-download-snapshot-drawer]");
    if (download) downloadSnapshot(download.dataset.downloadSnapshotDrawer, download.dataset.format || "csv");
  }

  function openTopic(topic) {
    state.selectedTopic = topic;
    state.selectedSnapshot = null;
    const status = topic.status === "ignored"
      ? `<span class="status-badge ignored">已忽略</span>`
      : `<span class="status-badge open">待处理</span>`;
    const reopen = topic.reopen_count
      ? `<span class="tiny-badge reopen">已重开 ${topic.reopen_count} 次</span>` : "";
    const variants = topic.variants.length
      ? topic.variants.map((question) => `<span class="variant-tag">${escapeHTML(question)}</span>`).join("")
      : `<span class="variant-tag">暂无其他问法</span>`;
    const sources = topic.sources.length
      ? topic.sources.map((source) => `
        <div class="source-row">
          <div class="source-name"><span class="source-initial">${escapeHTML(source.tenant.slice(0, 1))}</span>
            <div><strong>${escapeHTML(source.tenant)} · ${escapeHTML(source.department)}</strong><small>${escapeHTML(source.channel)} · 最近 ${escapeHTML(source.last_seen)}</small></div>
          </div><div class="source-count"><b>${source.count}</b>条证据</div>
        </div>`).join("")
      : `<div class="source-row"><div class="source-name"><strong>暂无来源</strong></div></div>`;
    const events = topic.events.length
      ? topic.events.map((item) => eventRow(item)).join("")
      : `<div class="timeline-item"><div class="timeline-body"><strong>暂无审计记录</strong></div></div>`;
    const actions = topic.status === "ignored"
      ? `<button class="btn btn-warn" type="button" data-action="reopen">${icon("refresh")}手动恢复</button>
         <button class="btn btn-primary" type="button" data-action="evidence">${icon("plus")}收录证据并重开</button>`
      : `<button class="btn btn-danger" type="button" data-action="ignore">忽略主题</button>
         <button class="btn btn-primary" type="button" data-action="evidence">${icon("plus")}收录新证据</button>`;
    $("#drawer").innerHTML = `
      <div class="drawer-head"><div>
        <div class="drawer-eyebrow">主题详情 · ${escapeHTML(topic.id)}</div>
        <h2 class="drawer-title">${escapeHTML(topic.representative_question)}</h2>
        <div class="drawer-subtitle">${status}<span>·</span><span>${escapeHTML(topic.canonical_intent)}</span><span>·</span><span>${topic.variant_count} 种问法</span>${reopen}</div>
      </div><button class="icon-btn" type="button" data-drawer-close aria-label="关闭">${icon("x")}</button></div>
      <div class="drawer-body">
        <div class="detail-stats">
          <div class="detail-stat"><span>本期证据</span><b>${topic.evidence_count}</b></div>
          <div class="detail-stat"><span>覆盖租户</span><b>${topic.tenant_count}</b></div>
          <div class="detail-stat"><span>覆盖部门</span><b>${topic.department_count}</b></div>
          <div class="detail-stat"><span>独立会话</span><b>${topic.session_count}</b></div>
        </div>
        <section class="detail-section"><div class="detail-section-head"><h3>代表问法</h3><span>保留原始用户表述</span></div>
          <div class="question-quote">${escapeHTML(topic.representative_question)}</div>
          <div class="detail-section-head" style="margin-top:14px"><h3>已归并问法</h3><span>${topic.variant_count} 种</span></div>
          <div class="variant-tags">${variants}</div>
        </section>
        <section class="detail-section"><div class="detail-section-head"><h3>证据来源</h3><span>${topic.sources.length} 个来源组合</span></div>
          <div class="source-list">${sources}</div>
        </section>
        <section class="detail-section"><div class="detail-section-head"><h3>审计时间线</h3><span>保留状态变更</span></div>
          <div class="timeline">${events}</div>
        </section>
      </div>
      <div class="drawer-foot">${actions}</div>`;
    showDrawer();
  }

  function eventRow(event) {
    const typeClass = event.type === "reopened" ? "reopened" : event.type === "ignored" ? "ignored" : "";
    const title = ({ created: "创建主题", ignored: "忽略主题", reopened: "重新打开主题", evidence: "收录证据" })[event.type] || event.type;
    return `<div class="timeline-item ${typeClass}"><div class="timeline-body">
      <strong>${escapeHTML(title)} · ${escapeHTML(event.actor)}</strong>
      <p>${escapeHTML(event.detail)}</p>
      <time>${escapeHTML(fullTime(event.at))}</time>
    </div></div>`;
  }

  async function openSnapshot(id) {
    const cached = state.report?.history.find((item) => item.id === id);
    try {
      const snapshot = cached || await api("/api/snapshots/" + encodeURIComponent(id));
      state.selectedSnapshot = snapshot;
      state.selectedTopic = null;
      const items = snapshot.items.length
        ? snapshot.items.map((item) => `
          <div class="source-row">
            <div class="source-name"><span class="source-initial">${escapeHTML(item.representative_question.slice(0, 1))}</span>
              <div><strong>${escapeHTML(item.representative_question)}</strong><small>${escapeHTML(item.topic_id)} · ${item.tenant_count} 租户 / ${item.department_count} 部门 · ${escapeHTML(shortDate(item.last_seen))}</small></div>
            </div><div class="source-count"><b>${item.evidence_count}</b>条证据</div>
          </div>`).join("")
        : `<div class="source-row"><div class="source-name"><strong>该快照没有主题</strong></div></div>`;
      $("#drawer").innerHTML = `
        <div class="drawer-head"><div><div class="drawer-eyebrow">历史报告快照 · ${escapeHTML(snapshot.id)}</div>
          <h2 class="drawer-title">${escapeHTML(snapshot.period_label)} · ${escapeHTML(snapshot.role_label)}</h2>
          <div class="drawer-subtitle"><span>${escapeHTML(formatRange(snapshot.start, snapshot.end))}</span><span>·</span><span>冻结于 ${escapeHTML(fullTime(snapshot.captured_at))}</span></div>
        </div><button class="icon-btn" type="button" data-drawer-close aria-label="关闭">${icon("x")}</button></div>
        <div class="drawer-body">
          <div class="form-note">${icon("shield")}<span>此报告已冻结；后续新增证据不会改变此处的数量与主题状态。</span></div>
          <div class="detail-stats" style="margin-top:14px">
            <div class="detail-stat"><span>去重主题</span><b>${snapshot.unique_count}</b></div>
            <div class="detail-stat"><span>证据</span><b>${snapshot.evidence_count}</b></div>
            <div class="detail-stat"><span>租户</span><b>${snapshot.tenant_count}</b></div>
            <div class="detail-stat"><span>部门</span><b>${snapshot.department_count}</b></div>
          </div>
          <section class="detail-section"><div class="detail-section-head"><h3>快照主题</h3><span>${snapshot.items.length} 个去重主题</span></div>
            <div class="source-list">${items}</div>
          </section>
        </div>
        <div class="drawer-foot">
          <button class="btn btn-quiet" type="button" data-download-snapshot-drawer="${escapeAttr(snapshot.id)}" data-format="json">${icon("download")}JSON</button>
          <button class="btn btn-primary" type="button" data-download-snapshot-drawer="${escapeAttr(snapshot.id)}" data-format="csv">${icon("download")}导出 CSV</button>
        </div>`;
      showDrawer();
    } catch (error) {
      showToast("读取快照失败：" + error.message, "error");
    }
  }

  function showDrawer() {
    const backdrop = $("#drawer-backdrop");
    backdrop.hidden = false;
    requestAnimationFrame(() => {
      backdrop.classList.add("visible");
      $("#drawer").classList.add("open");
      $("#drawer").setAttribute("aria-hidden", "false");
    });
  }

  function closeDrawer() {
    const backdrop = $("#drawer-backdrop");
    $("#drawer").classList.remove("open");
    $("#drawer").setAttribute("aria-hidden", "true");
    backdrop.classList.remove("visible");
    window.setTimeout(() => {
      if (!backdrop.classList.contains("visible")) backdrop.hidden = true;
    }, 280);
  }

  async function ignoreTopic(topic) {
    const confirmed = window.confirm(
      "忽略后主题仍会保留在报告和历史快照中。若后续收到同主题新证据，系统将自动重新打开。继续？"
    );
    if (!confirmed) return;
    try {
      await api("/api/topics/" + encodeURIComponent(topic.id) + "/ignore", {
        method: "POST",
        body: JSON.stringify({ actor: "知识运营", reason: "用户手动忽略" }),
      });
      closeDrawer();
      await loadReport();
      showToast("主题已忽略；新证据到达时将自动重开");
    } catch (error) {
      showToast("忽略失败：" + error.message, "error");
    }
  }

  async function reopenTopic(topic) {
    try {
      await api("/api/topics/" + encodeURIComponent(topic.id) + "/reopen", {
        method: "POST",
        body: JSON.stringify({ actor: "知识运营" }),
      });
      closeDrawer();
      await loadReport();
      showToast("主题已恢复跟踪", "reopened");
    } catch (error) {
      showToast("恢复失败：" + error.message, "error");
    }
  }

  async function archiveCurrent() {
    if (state.loading) return;
    try {
      const snapshot = await api("/api/snapshots", {
        method: "POST",
        body: JSON.stringify({ period: state.period, role: state.role }),
      });
      await loadReport();
      showToast(`已归档快照：${snapshot.unique_count} 个主题 / ${snapshot.evidence_count} 条证据`);
    } catch (error) {
      showToast("归档失败：" + error.message, "error");
    }
  }

  function exportReport(format) {
    const params = new URLSearchParams({
      format, period: state.period, role: state.role,
    });
    triggerDownload("/api/export?" + params.toString());
    closeExportMenu();
    showToast("正在生成 " + format.toUpperCase() + " 报告");
  }

  function downloadSnapshot(id, format) {
    triggerDownload("/api/export?" + new URLSearchParams({ format, snapshot: id }).toString());
    showToast("正在生成快照 " + format.toUpperCase());
  }

  function triggerDownload(url) {
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.style.display = "none";
    document.body.appendChild(anchor);
    anchor.click();
    anchor.remove();
  }

  function closeExportMenu() {
    $("#export-menu").hidden = true;
    $("#export-btn").setAttribute("aria-expanded", "false");
  }

  function openEvidenceModal(topic) {
    state.evidenceTopic = topic;
    const isIgnored = topic?.status === "ignored";
    $("#modal-kicker").textContent = topic ? "补充同主题证据" : "新增证据";
    $("#modal-title").textContent = isIgnored ? "为已忽略主题补充证据" : "收录一条真实问题";
    $("#modal-hint").textContent = isIgnored
      ? "命中此主题后将自动重开"
      : "不会创建重复主题";
    $("#evidence-question").value = topic ? topic.representative_question : "";
    $("#evidence-time").value = localDateTimeInput(new Date());
    $("#evidence-tenant").value = topic?.sources[0]?.tenant || (state.bootstrap.tenants[0] || "");
    $("#evidence-department").value = topic?.sources[0]?.department || (state.bootstrap.departments[0] || "");
    $("#evidence-channel").value = topic?.sources[0]?.channel || (state.bootstrap.channels[0] || "");
    $("#modal-backdrop").hidden = false;
    window.setTimeout(() => $("#evidence-question").focus(), 70);
  }

  function closeModal() {
    $("#modal-backdrop").hidden = true;
    state.evidenceTopic = null;
  }

  async function submitEvidence(event) {
    event.preventDefault();
    const question = $("#evidence-question").value.trim();
    if (!question) {
      showToast("请先填写用户问法", "error");
      $("#evidence-question").focus();
      return;
    }
    const button = $("#evidence-submit");
    const original = button.innerHTML;
    button.disabled = true;
    button.textContent = "本地模型归并中…";
    const askedAt = $("#evidence-time").value
      ? new Date($("#evidence-time").value).toISOString()
      : new Date().toISOString();
    const body = {
      tenant: $("#evidence-tenant").value,
      department: $("#evidence-department").value,
      channel: $("#evidence-channel").value,
      question,
      asked_at: askedAt,
      actor: "知识运营",
    };
    try {
      const result = await api("/api/evidence", { method: "POST", body: JSON.stringify(body) });
      closeModal();
      if (result.reopened) {
        showToast("新证据命中已忽略主题，已自动重新打开", "reopened");
      } else if (result.created) {
        showToast("已识别为新的知识缺口");
      } else {
        showToast("已归并到：" + result.topic.representative_question);
      }
      await loadReport();
      const topic = state.report?.topics.find((item) => item.id === result.topic.id);
      if (topic) openTopic(topic);
      else closeDrawer();
    } catch (error) {
      showToast("收录失败：" + error.message, "error");
    } finally {
      button.disabled = false;
      button.innerHTML = original;
    }
  }

  function showToast(message, type = "success") {
    const stack = $("#toast-stack");
    const toast = document.createElement("div");
    toast.className = "toast " + type;
    toast.innerHTML = icon(type === "error" ? "alert" : type === "reopened" ? "refresh" : "check") +
      `<span>${escapeHTML(message)}</span>`;
    stack.appendChild(toast);
    window.setTimeout(() => toast.remove(), 3600);
  }

  function fullTime(value) {
    const date = new Date(value);
    return `${date.getFullYear()}.${pad(date.getMonth() + 1)}.${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
  }

  function renderFatal(message) {
    $("#topic-rows").innerHTML = `<tr><td colspan="6"><div class="empty-state">
      <strong>报告载入失败</strong><span>${escapeHTML(message)}</span>
    </div></td></tr>`;
    $("#trend-chart").innerHTML = `<div class="chart-loading">时间序列暂不可用</div>`;
  }
})();
