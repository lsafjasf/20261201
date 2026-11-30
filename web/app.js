"use strict";

const state = {
  documents: [],
  batches: [],
  selected: new Set(),
  filter: "all",
};

const els = {
  form: document.getElementById("ingestForm"),
  name: document.getElementById("docName"),
  body: document.getElementById("docBody"),
  rows: document.getElementById("docRows"),
  selectAll: document.getElementById("selectAll"),
  archiveBtn: document.getElementById("archiveBtn"),
  selectedCount: document.getElementById("selectedCount"),
  batchList: document.getElementById("batchList"),
  filters: document.getElementById("statusFilters"),
  toast: document.getElementById("toast"),
  seedBtn: document.getElementById("seedBtn"),
  refreshBatches: document.getElementById("refreshBatches"),
};

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const payload = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(payload.error || `请求失败 (${res.status})`);
  }
  return payload;
}

function toast(message, isError = false) {
  els.toast.textContent = message;
  els.toast.className = isError ? "toast error" : "toast";
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => els.toast.classList.add("hidden"), 3500);
}

function esc(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

function issueBadges(issues) {
  if (!issues || issues.length === 0) return '<span class="summary">—</span>';
  const labels = {
    duplicate: "重复内容",
    same_name: "同名",
    conflict: "分类冲突",
  };
  return `<span class="tag-row">${issues
    .map((it) => `<span class="badge ${it}">${labels[it] || esc(it)}</span>`)
    .join("")}</span>`;
}

function priorityBadge(priority) {
  const labels = { high: "高", normal: "中", low: "低" };
  return `<span class="badge ${esc(priority)}">${labels[priority] || esc(priority)}</span>`;
}

function renderDocuments() {
  const visible = state.documents.filter((doc) =>
    state.filter === "all" ? true : doc.status === state.filter);
  if (visible.length === 0) {
    els.rows.innerHTML = '<tr><td colspan="7" class="empty">暂无文档，先在上方录入或载入示例数据。</td></tr>';
  } else {
    els.rows.innerHTML = visible.map((doc) => {
      const disabled = doc.status !== "inbox";
      const checked = state.selected.has(doc.id) ? "checked" : "";
      return `<tr>
        <td><input type="checkbox" data-id="${esc(doc.id)}" ${checked} ${disabled ? "disabled" : ""} /></td>
        <td>${esc(doc.name)}<div class="summary">${esc(doc.id)}</div></td>
        <td>${esc(doc.dir)}</td>
        <td>${priorityBadge(doc.priority)}</td>
        <td>${issueBadges(doc.issues)}</td>
        <td class="reasons">${esc((doc.reasons || []).join("；"))}</td>
        <td><span class="badge ${esc(doc.status)}">${doc.status === "inbox" ? "收件箱" : "已归档"}</span></td>
      </tr>`;
    }).join("");
  }
  syncSelectionUI();
}

function syncSelectionUI() {
  const inboxIds = state.documents.filter((d) => d.status === "inbox").map((d) => d.id);
  const checkedInbox = inboxIds.filter((id) => state.selected.has(id));
  els.selectAll.checked = inboxIds.length > 0 && checkedInbox.length === inboxIds.length;
  els.selectedCount.textContent = state.selected.size;
  els.archiveBtn.disabled = state.selected.size === 0;
}

function renderFilters() {
  const filters = [["all", "全部"], ["inbox", "收件箱"], ["archived", "已归档"]];
  els.filters.innerHTML = filters.map(([key, label]) =>
    `<button class="${state.filter === key ? "active" : ""}" data-filter="${key}">${label}</button>`
  ).join("");
}

const itemLabels = {
  archived: "已归档",
  review: "待复核",
  skipped: "已跳过",
  failed: "失败",
  pending: "待处理",
  rolled_back: "已回滚",
};
const batchLabels = {
  completed: "已完成",
  partial: "部分失败",
  rolled_back: "已回滚",
};

function renderBatches() {
  if (state.batches.length === 0) {
    els.batchList.innerHTML = '<p class="empty">还没有批次。勾选收件箱文档后点击“批量归档”。</p>';
    return;
  }
  els.batchList.innerHTML = state.batches.map((batch) => {
    const counts = batch.results.reduce((acc, item) => {
      acc[item.status] = (acc[item.status] || 0) + 1;
      return acc;
    }, {});
    const summary = ["archived", "review", "skipped", "failed", "rolled_back"]
      .filter((key) => counts[key])
      .map((key) => `${itemLabels[key]} ${counts[key]}`)
      .join(" · ");
    const hasFailed = batch.results.some((item) => item.status === "failed");
    const closed = batch.status === "rolled_back";

    const rows = batch.results.map((item) => `<tr>
      <td>${esc(item.name)}</td>
      <td>${esc(item.targetDir)}</td>
      <td>${priorityBadge(item.priority)}</td>
      <td><span class="badge ${esc(item.issue || item.status)}">${itemLabels[item.status] || esc(item.status)}</span></td>
      <td class="reason">${esc(item.reason || "")}${item.attempts > 1 ? `（第 ${item.attempts} 次尝试）` : ""}</td>
    </tr>`).join("");

    return `<article class="batch-card">
      <div class="batch-title">
        <span class="id">${esc(batch.id)}</span>
        <span class="badge ${esc(batch.status)}">${batchLabels[batch.status] || esc(batch.status)}</span>
        <span class="summary">创建于 ${new Date(batch.createdAt).toLocaleString()}</span>
      </div>
      <div class="summary">${summary || "—"}</div>
      <table class="item-list">
        <thead><tr><th>文件</th><th>目录</th><th>优先级</th><th>结果</th><th>原因</th></tr></thead>
        <tbody>${rows}</tbody>
      </table>
      <div class="batch-actions">
        ${hasFailed && !closed ? `<button class="small" data-action="retry" data-id="${esc(batch.id)}">重试失败项</button>` : ""}
        ${!closed ? `<button class="small danger" data-action="rollback" data-id="${esc(batch.id)}">撤销本批次</button>` : ""}
      </div>
    </article>`;
  }).join("");
}

async function refresh() {
  try {
    const [documents, batches] = await Promise.all([
      api("/api/documents"),
      api("/api/batches"),
    ]);
    state.documents = documents;
    state.batches = batches;
    pruneSelection();
    renderFilters();
    renderDocuments();
    renderBatches();
  } catch (err) {
    toast(err.message, true);
  }
}

function pruneSelection() {
  const valid = new Set(state.documents
    .filter((doc) => doc.status === "inbox")
    .map((doc) => doc.id));
  for (const id of [...state.selected]) {
    if (!valid.has(id)) state.selected.delete(id);
  }
}

const seedData = [
  { name: "invoice-q4.pdf", body: "Q4 invoice payment due, please process the billing receipt." },
  { name: "contract-renewal.doc", body: "Master service agreement and NDA renewal for the legal team." },
  { name: "resume-alice.txt", body: "Candidate resume for backend engineer onboarding next sprint." },
  { name: "campaign-plan.md", body: "Newsletter and brand promotion campaign for the spring season." },
  { name: "mixed-notes.txt", body: "invoice billing and refund details attached for finance review." },
  { name: "invoice-q4.pdf", body: "A second file reusing an existing name to exercise same-name handling." },
  { name: "duplicate-letter.eml", body: "exact same body as another letter for duplicate content detection." },
  { name: "duplicate-letter-copy.eml", body: "exact same body as another letter for duplicate content detection." },
  { name: "invoice-q4.pdf", body: "Q4 invoice payment due, please process the billing receipt." },
  { name: "ops-report__fail__.csv", body: "Deploy incident report; the fail marker simulates an I/O error." },
];

async function seed() {
  els.seedBtn.disabled = true;
  try {
    for (const item of seedData) {
      await api("/api/documents", {
        method: "POST",
        body: JSON.stringify(item),
      });
    }
    toast("示例数据已载入收件箱");
    await refresh();
  } catch (err) {
    toast(err.message, true);
  } finally {
    els.seedBtn.disabled = false;
  }
}

async function archiveSelected() {
  const ids = [...state.selected];
  if (ids.length === 0) return;
  els.archiveBtn.disabled = true;
  try {
    const batch = await api("/api/batches", {
      method: "POST",
      body: JSON.stringify({ documentIds: ids }),
    });
    const result = await api(`/api/batches/${batch.id}/run`, { method: "POST" });
    state.selected.clear();
    toast(`批次 ${result.id} 已执行：${result.status === "partial" ? "存在失败项，可重试或回滚" : "全部完成"}`);
    await refresh();
  } catch (err) {
    toast(err.message, true);
    els.archiveBtn.disabled = false;
  }
}

async function runBatchAction(action, id) {
  try {
    const path = action === "retry"
      ? `/api/batches/${id}/run`
      : `/api/batches/${id}/rollback`;
    const batch = await api(path, { method: "POST" });
    toast(`${batch.id} ${action === "retry" ? "重试完成" : "已回滚"}`);
    await refresh();
  } catch (err) {
    toast(err.message, true);
  }
}

els.form.addEventListener("submit", async (event) => {
  event.preventDefault();
  try {
    await api("/api/documents", {
      method: "POST",
      body: JSON.stringify({ name: els.name.value.trim(), body: els.body.value }),
    });
    els.form.reset();
    toast("已添加并完成分类建议");
    await refresh();
  } catch (err) {
    toast(err.message, true);
  }
});

els.rows.addEventListener("change", (event) => {
  const checkbox = event.target;
  if (!checkbox.dataset.id) return;
  if (checkbox.checked) state.selected.add(checkbox.dataset.id);
  else state.selected.delete(checkbox.dataset.id);
  syncSelectionUI();
});

els.selectAll.addEventListener("change", () => {
  const inbox = state.documents.filter((doc) => doc.status === "inbox");
  state.selected = new Set(els.selectAll.checked ? inbox.map((doc) => doc.id) : []);
  renderDocuments();
});

els.filters.addEventListener("click", (event) => {
  if (!event.target.dataset.filter) return;
  state.filter = event.target.dataset.filter;
  renderFilters();
  renderDocuments();
});

els.batchList.addEventListener("click", (event) => {
  const button = event.target.closest("button[data-action]");
  if (!button) return;
  runBatchAction(button.dataset.action, button.dataset.id);
});

els.archiveBtn.addEventListener("click", archiveSelected);
els.seedBtn.addEventListener("click", seed);
els.refreshBatches.addEventListener("click", refresh);

refresh();
