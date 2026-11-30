const api = async (path, opts) => {
  const res = await fetch(path, opts);
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error || res.statusText);
  return body;
};

const esc = (s) =>
  String(s ?? "").replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[c]));

// ---------- 标签页 ----------
document.querySelectorAll("nav button").forEach((btn) => {
  btn.addEventListener("click", () => {
    document.querySelectorAll("nav button").forEach((b) => b.classList.remove("active"));
    document.querySelectorAll(".tab").forEach((t) => t.classList.remove("active"));
    btn.classList.add("active");
    document.getElementById("tab-" + btn.dataset.tab).classList.add("active");
    if (btn.dataset.tab === "issues") loadIssues();
    if (btn.dataset.tab === "merges") loadMerges();
  });
});

// ---------- 客户请求列表 ----------
const selected = new Set();

async function loadIssues() {
  const issues = await api("/api/issues");
  const tbody = document.querySelector("#issue-table tbody");
  tbody.innerHTML = "";
  for (const i of issues) {
    const tr = document.createElement("tr");
    tr.className = "clickable";
    const openCommits = (i.commitments || []).filter((c) => !c.resolved).length;
    const merged = i.mergedInto
      ? `<span class="badge merged">已并入 ${esc(i.mergedInto)}</span>`
      : "—";
    tr.innerHTML = `
      <td><input type="checkbox" data-id="${esc(i.id)}" ${i.mergedInto ? "disabled" : ""}
        ${selected.has(i.id) ? "checked" : ""}></td>
      <td>${esc(i.id)}</td>
      <td>${esc(i.customer)}</td>
      <td>${esc(i.product)}</td>
      <td>${esc(i.title)}</td>
      <td><span class="badge ${esc(i.status)}">${i.status === "open" ? "未解决" : "已解决"}</span></td>
      <td>${openCommits}</td>
      <td>${merged}</td>`;
    tr.querySelector("input").addEventListener("click", (e) => e.stopPropagation());
    tr.querySelector("input").addEventListener("change", (e) => {
      e.target.checked ? selected.add(i.id) : selected.delete(i.id);
      renderMergeBar(issues);
    });
    tr.addEventListener("click", () => showIssueDetail(i.id));
    tbody.appendChild(tr);
  }
  renderMergeBar(issues);
}

function renderMergeBar(issues) {
  const bar = document.getElementById("merge-bar");
  if (selected.size < 2) {
    bar.classList.add("hidden");
    return;
  }
  bar.classList.remove("hidden");
  const sel = document.getElementById("merge-primary");
  sel.innerHTML = "";
  for (const id of selected) {
    const issue = issues.find((x) => x.id === id);
    const opt = document.createElement("option");
    opt.value = id;
    opt.textContent = `${id} ${issue ? issue.title : ""}`;
    sel.appendChild(opt);
  }
}

document.getElementById("do-merge").addEventListener("click", async () => {
  const primaryId = document.getElementById("merge-primary").value;
  const reason = document.getElementById("merge-reason").value.trim();
  const mergedIds = [...selected].filter((id) => id !== primaryId);
  if (!reason) return alert("请填写合并原因");
  try {
    await api("/api/merges", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ primaryId, mergedIds, reason }),
    });
    selected.clear();
    document.getElementById("merge-reason").value = "";
    loadIssues();
  } catch (e) {
    alert("合并失败：" + e.message);
  }
});

// ---------- 请求详情 + 相似匹配 ----------
async function showIssueDetail(id) {
  const [issue, matches] = await Promise.all([
    api("/api/issues/" + id),
    api("/api/issues/" + id + "/matches"),
  ]);
  const box = document.getElementById("issue-detail");
  const msgs = (issue.messages || [])
    .map(
      (m) => `<div class="msg ${esc(m.sender)}">
        <span class="meta">${m.sender === "customer" ? "客户" : "客服"} ${esc(m.at)}</span>${esc(m.text)}
      </div>`
    )
    .join("");
  const commits = (issue.commitments || [])
    .map((c) => `<li>${esc(c.text)} ${c.resolved ? "（已解决）" : "（未解决）"}</li>`)
    .join("");
  const matchRows = matches
    .map(
      (m) => `<tr>
        <td>${esc(m.issueId)}</td><td>${esc(m.title)}</td>
        <td class="score">${m.score.toFixed(3)}</td>
        <td><span class="badge ${m.level}">${m.level === "candidate" ? "重复候选" : "仅提示"}</span></td>
        <td>${m.openCommit ? "有未解决承诺" : "—"}</td>
      </tr>`
    )
    .join("");
  box.innerHTML = `
    <div class="panel">
      <h3>${esc(issue.id)} ${esc(issue.title)}</h3>
      <p>客户：${esc(issue.customer)} ｜ 产品：${esc(issue.product)}</p>
      <h4>消息记录</h4>${msgs || "<p>无消息</p>"}
      <h4>承诺</h4><ul>${commits || "<li>无</li>"}</ul>
      <h4>相似历史对话（按客户 + 产品 + 未解决承诺匹配）</h4>
      ${matchRows
        ? `<table><thead><tr><th>ID</th><th>标题</th><th>相似度</th><th>级别</th><th>承诺</th></tr></thead>
           <tbody>${matchRows}</tbody></table>`
        : "<p>无相似历史对话</p>"}
    </div>`;
}

// ---------- 新建请求 ----------
document.getElementById("new-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const fd = new FormData(e.target);
  const commitments = (fd.get("commitments") || "")
    .split("\n")
    .map((s) => s.trim())
    .filter(Boolean)
    .map((text) => ({ text, resolved: false }));
  try {
    const { issue, matches } = await api("/api/issues", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        customer: fd.get("customer"),
        product: fd.get("product"),
        title: fd.get("title"),
        message: fd.get("message"),
        commitments,
      }),
    });
    const rows = (matches || [])
      .map(
        (m) => `<tr>
          <td>${esc(m.issueId)}</td><td>${esc(m.title)}</td>
          <td class="score">${m.score.toFixed(3)}</td>
          <td><span class="badge ${m.level}">${m.level === "candidate" ? "重复候选" : "仅提示（低于阈值）"}</span></td>
        </tr>`
      )
      .join("");
    document.getElementById("new-result").innerHTML = `
      <div class="panel">
        <h3>已创建 ${esc(issue.id)}</h3>
        ${rows
          ? `<p>命中 ${matches.length} 条相似历史对话：</p>
             <table><thead><tr><th>ID</th><th>标题</th><th>相似度</th><th>级别</th></tr></thead>
             <tbody>${rows}</tbody></table>`
          : "<p>未发现相似历史对话。</p>"}
      </div>`;
    e.target.reset();
  } catch (err) {
    alert("创建失败：" + err.message);
  }
});

// ---------- 合并记录 ----------
async function loadMerges() {
  const merges = await api("/api/merges");
  const tbody = document.querySelector("#merge-table tbody");
  tbody.innerHTML = "";
  for (const m of merges) {
    const tr = document.createElement("tr");
    tr.className = "clickable";
    tr.innerHTML = `
      <td>${esc(m.id)}</td>
      <td>${esc(m.primaryId)}</td>
      <td>${m.mergedIds.map(esc).join(", ")}</td>
      <td>${esc(m.reason)}</td>
      <td>${m.active ? "生效中" : "已拆分 " + esc(m.splitAt || "")}</td>
      <td></td>`;
    const td = tr.lastElementChild;
    const viewBtn = document.createElement("button");
    viewBtn.textContent = "查看原始消息";
    viewBtn.addEventListener("click", (e) => {
      e.stopPropagation();
      showMergeDetail(m.id);
    });
    td.appendChild(viewBtn);
    if (m.active) {
      const splitBtn = document.createElement("button");
      splitBtn.textContent = "拆分";
      splitBtn.className = "danger";
      splitBtn.style.marginLeft = "6px";
      splitBtn.addEventListener("click", async (e) => {
        e.stopPropagation();
        if (!confirm(`确认拆分 ${m.id}？将恢复各请求的原始关联。`)) return;
        try {
          await api(`/api/merges/${m.id}/split`, { method: "POST" });
          loadMerges();
        } catch (err) {
          alert("拆分失败：" + err.message);
        }
      });
      td.appendChild(splitBtn);
    }
    tr.addEventListener("click", () => showMergeDetail(m.id));
    tbody.appendChild(tr);
  }
}

async function showMergeDetail(id) {
  const { record, originals } = await api("/api/merges/" + id);
  const box = document.getElementById("merge-detail");
  const blocks = originals
    .map((i) => {
      const role = i.id === record.primaryId ? "主请求" : "被合并请求";
      const msgs = (i.messages || [])
        .map(
          (m) => `<div class="msg ${esc(m.sender)}">
            <span class="meta">${m.sender === "customer" ? "客户" : "客服"} ${esc(m.at)}</span>${esc(m.text)}
          </div>`
        )
        .join("");
      return `<div class="panel">
        <h3>${esc(i.id)}（${role}）${esc(i.title)}</h3>
        <p>客户：${esc(i.customer)} ｜ 产品：${esc(i.product)} ｜ 状态：${i.status === "open" ? "未解决" : "已解决"}</p>
        ${msgs || "<p>无消息</p>"}
      </div>`;
    })
    .join("");
  box.innerHTML = `
    <div class="panel">
      <h3>合并记录 ${esc(record.id)}</h3>
      <p>合并原因：${esc(record.reason)}</p>
      <p>状态：${record.active ? "生效中" : "已拆分 " + esc(record.splitAt || "")} ｜ 创建于 ${esc(record.createdAt)}</p>
    </div>
    ${blocks}`;
}

loadIssues();
