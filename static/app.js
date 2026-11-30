const $ = (sel) => document.querySelector(sel);

async function api(path, method, body) {
  const res = await fetch(path, {
    method: method || "GET",
    headers: { "Content-Type": "application/json" },
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}

function toast(msg) {
  const el = document.createElement("div");
  el.id = "toast";
  el.textContent = msg;
  document.body.appendChild(el);
  setTimeout(() => el.remove(), 2500);
}

document.querySelectorAll("nav .tab").forEach((btn) => {
  btn.addEventListener("click", () => {
    document.querySelectorAll("nav .tab").forEach((b) => b.classList.remove("active"));
    document.querySelectorAll(".panel").forEach((p) => p.classList.remove("active"));
    btn.classList.add("active");
    $("#tab-" + btn.dataset.tab).classList.add("active");
    if (btn.dataset.tab === "rulesets") loadRuleSetTab();
    if (btn.dataset.tab === "exceptions") loadExceptions();
    if (btn.dataset.tab === "impact") loadImpactTab();
  });
});

let ruleSets = [];
let articles = [];
let currentArticleId = "";
let lastCheck = null;

async function refreshRuleSets() {
  ruleSets = await api("/api/rulesets");
  const opts = ruleSets.map((rs) =>
    `<option value="${rs.id}">${rs.name} (v${rs.version})</option>`).join("");
  $("#ruleSetSelect").innerHTML = `<option value="">自动匹配</option>` + opts;
  $("#impactRuleSet").innerHTML = opts;
}

async function refreshArticles() {
  articles = await api("/api/articles");
  $("#articleSelect").innerHTML = `<option value="">载入已有文章…</option>` +
    articles.map((a) =>
      `<option value="${a.id}">[${a.status === "published" ? "已发布" : "草稿"}] ${a.title}</option>`).join("");
}

$("#articleSelect").addEventListener("change", () => {
  const a = articles.find((x) => x.id === $("#articleSelect").value);
  if (!a) return;
  currentArticleId = a.id;
  $("#articleTitle").value = a.title;
  $("#editor").value = a.body;
  $("#channel").value = a.channel;
  $("#audience").value = a.audience;
  $("#articleType").value = a.articleType;
});

$("#saveDraftBtn").addEventListener("click", async () => {
  try {
    const a = await api("/api/articles", "POST", {
      title: $("#articleTitle").value || "未命名",
      body: $("#editor").value,
      channel: $("#channel").value,
      audience: $("#audience").value,
      articleType: $("#articleType").value,
    });
    currentArticleId = a.id;
    await refreshArticles();
    toast("草稿已保存 " + a.id);
  } catch (e) { toast(e.message); }
});

$("#publishBtn").addEventListener("click", async () => {
  if (!currentArticleId) { toast("请先保存草稿"); return; }
  try {
    await api(`/api/articles/${currentArticleId}/publish`, "POST");
    await refreshArticles();
    toast("已发布");
  } catch (e) { toast(e.message); }
});

$("#checkBtn").addEventListener("click", async () => {
  try {
    lastCheck = await api("/api/check", "POST", {
      text: $("#editor").value,
      articleId: currentArticleId,
      ruleSetId: $("#ruleSetSelect").value,
      channel: $("#channel").value,
      audience: $("#audience").value,
      articleType: $("#articleType").value,
    });
    renderResults();
  } catch (e) { toast(e.message); }
});

function renderResults() {
  $("#checkMeta").textContent =
    `使用规范：${lastCheck.ruleSetName} v${lastCheck.ruleSetVersion}，共 ${lastCheck.results.length} 句命中`;
  const box = $("#results");
  box.innerHTML = "";
  for (const sf of lastCheck.results) {
    const div = document.createElement("div");
    div.className = "sentence" + (sf.conflict ? " conflict" : "");
    const head = document.createElement("div");
    head.className = "text";
    head.textContent = sf.sentence;
    if (sf.conflict) {
      const badge = document.createElement("span");
      badge.className = "conflict-badge";
      badge.textContent = `冲突：${sf.findings.length} 条规则并列`;
      head.appendChild(badge);
    }
    div.appendChild(head);
    for (const f of sf.findings) {
      div.appendChild(renderFinding(sf.sentence, f));
    }
    box.appendChild(div);
  }
  if (!lastCheck.results.length) {
    box.innerHTML = `<p class="hint">未发现问题。</p>`;
  }
}

function renderFinding(sentence, f) {
  const el = document.createElement("div");
  el.className = "finding";
  const src = f.source === "mock-model" ? "模型建议" : "规则";
  el.innerHTML =
    `<span class="sev ${f.severity}">${f.severity}</span>` +
    `<b>${f.ruleName}</b><span class="src">${src} · ${f.ruleId}</span>` +
    (f.excepted ? `<span class="excepted-tag">已批准例外</span>` : "") +
    `<div>${f.message}</div><div class="hint">建议：${f.suggestion}</div>`;
  const actions = document.createElement("div");
  actions.className = "actions";
  const adoptBtn = document.createElement("button");
  adoptBtn.className = "small";
  adoptBtn.textContent = "采纳";
  adoptBtn.addEventListener("click", () => adopt(sentence, f));
  const excBtn = document.createElement("button");
  excBtn.className = "small";
  excBtn.textContent = "申请例外";
  excBtn.addEventListener("click", () => requestException(sentence, f));
  actions.append(adoptBtn, excBtn);
  el.appendChild(actions);
  return el;
}

async function adopt(sentence, f) {
  if (!currentArticleId) { toast("请先保存草稿再采纳"); return; }
  try {
    await api(`/api/articles/${currentArticleId}/adopt`, "POST", {
      ruleSetId: f.ruleSetId,
      ruleSetVersion: f.ruleSetVersion,
      ruleId: f.ruleId,
      source: f.source,
      sentence,
      note: "编辑采纳",
    });
    toast(`已采纳，记录规范版本 v${f.ruleSetVersion}`);
  } catch (e) { toast(e.message); }
}

async function requestException(sentence, f) {
  const reason = prompt("例外理由（需负责人审批）：");
  if (!reason) return;
  const by = prompt("申请人：", "editor") || "editor";
  try {
    await api("/api/exceptions", "POST", {
      ruleSetId: f.ruleSetId,
      ruleId: f.ruleId,
      scope: sentence,
      reason,
      requestedBy: by,
    });
    toast("例外申请已提交，等待负责人确认");
  } catch (e) { toast(e.message); }
}

// ---------- 规则集页签 ----------

async function loadRuleSetTab() {
  await refreshRuleSets();
  const box = $("#rulesetList");
  box.innerHTML = "";
  for (const rs of ruleSets) {
    const card = document.createElement("div");
    card.className = "card";
    card.innerHTML =
      `<h4>${rs.name} <span class="meta">v${rs.version} · ${rs.id}</span></h4>` +
      `<div class="meta">渠道 [${rs.channels}] 受众 [${rs.audiences}] 类型 [${rs.articleTypes}] · ${rs.rules.length} 条规则</div>`;
    const btn = document.createElement("button");
    btn.className = "small";
    btn.textContent = "编辑";
    btn.addEventListener("click", () => {
      $("#rulesetEditor").value = JSON.stringify(rs, null, 2);
      $("#saveRuleSetBtn").dataset.id = rs.id;
    });
    card.appendChild(btn);
    box.appendChild(card);
  }
}

$("#saveRuleSetBtn").addEventListener("click", async () => {
  const id = $("#saveRuleSetBtn").dataset.id;
  if (!id) { toast("请先在列表中选择要编辑的规则集"); return; }
  try {
    const body = JSON.parse($("#rulesetEditor").value);
    const saved = await api(`/api/rulesets/${id}`, "PUT", body);
    toast(`已保存，版本升级为 v${saved.version}`);
    loadRuleSetTab();
  } catch (e) { toast(e.message); }
});

// ---------- 例外审批页签 ----------

async function loadExceptions() {
  const list = await api("/api/exceptions");
  const box = $("#exceptionList");
  box.innerHTML = list.length ? "" : `<p class="hint">暂无例外申请。</p>`;
  for (const e of list) {
    const card = document.createElement("div");
    card.className = "card";
    card.innerHTML =
      `<h4>${e.ruleId} <span class="status-${e.status}">${e.status}</span></h4>` +
      `<div class="meta">规范 ${e.ruleSetId} · 申请人 ${e.requestedBy} · ${new Date(e.createdAt).toLocaleString()}</div>` +
      `<div>范围：${e.scope}</div><div>理由：${e.reason}</div>` +
      (e.reviewedBy ? `<div class="meta">负责人 ${e.reviewedBy} 已处理</div>` : "");
    if (e.status === "pending") {
      const row = document.createElement("div");
      row.className = "row";
      for (const [action, label] of [["approve", "批准"], ["reject", "驳回"]]) {
        const btn = document.createElement("button");
        btn.className = "small";
        btn.textContent = label;
        btn.addEventListener("click", async () => {
          const reviewer = prompt("负责人姓名（确认审批）：");
          if (!reviewer) return;
          try {
            await api(`/api/exceptions/${e.id}/review`, "POST", { action, reviewedBy: reviewer });
            toast("已" + label);
            loadExceptions();
          } catch (err) { toast(err.message); }
        });
        row.appendChild(btn);
      }
      card.appendChild(row);
    }
    box.appendChild(card);
  }
}

// ---------- 影响分析页签 ----------

async function loadImpactTab() { await refreshRuleSets(); }

$("#impactBtn").addEventListener("click", async () => {
  const id = $("#impactRuleSet").value;
  if (!id) { toast("请选择规则集"); return; }
  try {
    const items = await api(`/api/impact?ruleSetId=${id}`);
    const box = $("#impactResults");
    box.innerHTML = items.length ? "" : `<p class="hint">没有受影响的已发布内容。</p>`;
    for (const it of items) {
      const card = document.createElement("div");
      card.className = "card";
      card.innerHTML =
        `<h4>${it.title} <span class="meta">${it.articleId}</span></h4>` +
        `<div class="meta">采纳时版本 v${it.adoptedVersion} → 当前 v${it.currentVersion}，${it.results.length} 句需复查</div>`;
      for (const sf of it.results) {
        const p = document.createElement("div");
        p.className = "finding";
        p.innerHTML = `<b>${sf.sentence}</b> — ` +
          sf.findings.map((f) => `${f.ruleName}：${f.message}`).join("；");
        card.appendChild(p);
      }
      box.appendChild(card);
    }
  } catch (e) { toast(e.message); }
});

// ---------- 初始化 ----------

(async function init() {
  await refreshRuleSets();
  await refreshArticles();
})();
