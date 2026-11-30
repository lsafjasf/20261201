const api = async (url, method = "GET", body) => {
  const res = await fetch(url, {
    method,
    headers: { "Content-Type": "application/json" },
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
};

const esc = (s) =>
  String(s ?? "").replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c])
  );

const fmtTime = (t) => (t ? new Date(t).toLocaleString("zh-CN") : "-");

async function loadTasks() {
  const tasks = await api("/api/tasks");
  const box = document.getElementById("task-list");
  if (!tasks.length) {
    box.innerHTML = "<p>暂无跟进任务</p>";
    return;
  }
  box.innerHTML = tasks.map(renderTask).join("");
}

function renderTask(t) {
  const closed = t.status === "closed";
  const badges = [
    `<span class="badge ${closed ? "closed" : ""}">${closed ? "已关闭" : "进行中"}</span>`,
    t.reopen_count > 0 ? `<span class="badge reopen">重开 ${t.reopen_count} 次</span>` : "",
    `<span class="badge">反馈轮次 ${t.feedback_ids.length}</span>`,
  ].join("");

  const actions = (t.actions || [])
    .map(
      (a, i) =>
        `<li class="${a.done ? "done" : ""}" onclick="toggleAction('${t.id}', ${i})">${esc(a.text)}</li>`
    )
    .join("");

  const notes = (t.notes || [])
    .map((n) => `<div>[${fmtTime(n.created_at)}] ${esc(n.author)}: ${esc(n.text)}</div>`)
    .join("");

  return `
  <div class="task ${closed ? "closed" : ""}">
    <div class="task-head">
      <div><strong>${esc(t.customer_name)}</strong> (${esc(t.customer_id)}) ${badges}</div>
      <div>
        <button class="small gray" onclick="transfer('${t.id}')">变更负责人</button>
        ${closed ? "" : `<button class="small" onclick="closeTask('${t.id}')">关闭</button>`}
      </div>
    </div>
    <div class="meta">
      <div>负责人: ${esc(t.owner)} · 关联调查: ${esc(t.survey_id)} · 更新: ${fmtTime(t.updated_at)}</div>
      <div>主要原因: ${(t.reasons || []).map(esc).join("、")}</div>
      <div>最近联系: ${esc(t.last_contact)}</div>
      <div>已有承诺: ${(t.commitments || []).length ? t.commitments.map(esc).join("；") : "无"}</div>
    </div>
    <ul class="actions">${actions}</ul>
    <div class="notes">${notes || "<div>暂无备注</div>"}</div>
    <div class="note-form">
      <input id="note-${t.id}" placeholder="添加备注...">
      <button class="small" onclick="addNote('${t.id}')">备注</button>
    </div>
  </div>`;
}

async function loadSurveys() {
  const surveys = await api("/api/surveys");
  const box = document.getElementById("survey-list");
  box.innerHTML = surveys.length
    ? surveys
        .map(
          (s) =>
            `<div class="survey-item">[${fmtTime(s.created_at)}] ${esc(s.customer_name)} (${esc(
              s.customer_id
            )}) 评分 <span class="${s.score <= 6 ? "low" : ""}">${s.score}</span> · ${esc(s.comment)}</div>`
        )
        .join("")
    : "<p>暂无调查记录</p>";
}

async function toggleAction(id, idx) {
  await api(`/api/tasks/${id}/actions/${idx}`, "POST");
  loadTasks();
}

async function addNote(id) {
  const input = document.getElementById(`note-${id}`);
  if (!input.value.trim()) return;
  await api(`/api/tasks/${id}/notes`, "POST", { author: "客服", text: input.value.trim() });
  loadTasks();
}

async function closeTask(id) {
  await api(`/api/tasks/${id}/close`, "POST");
  loadTasks();
}

async function transfer(id) {
  const owner = prompt("输入新负责人姓名:");
  if (!owner || !owner.trim()) return;
  await api(`/api/tasks/${id}/owner`, "POST", { owner: owner.trim() });
  loadTasks();
}

document.getElementById("survey-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const fd = new FormData(e.target);
  const body = {
    customer_id: fd.get("customer_id").trim(),
    customer_name: fd.get("customer_name").trim(),
    score: Number(fd.get("score")),
    owner: fd.get("owner").trim(),
    comment: fd.get("comment").trim(),
  };
  const out = document.getElementById("submit-result");
  try {
    const res = await api("/api/surveys", "POST", body);
    const msg = {
      created: "已创建跟进任务",
      merged: "同一客户已有未关闭任务，反馈已合并（去重，未新建任务）",
      reopened: "任务已关闭，新低分反馈已重新打开该任务",
      none: "非低分反馈，无需跟进",
    }[res.result];
    out.textContent = `提交成功：${msg}`;
    e.target.reset();
    loadTasks();
    loadSurveys();
  } catch (err) {
    out.textContent = `提交失败：${err.message}`;
  }
});

loadTasks();
loadSurveys();
