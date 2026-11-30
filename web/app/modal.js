const modalMask = document.getElementById("modalMask");
const modalTitle = document.getElementById("modalTitle");
const modalBody = document.getElementById("modalBody");

document.getElementById("modalClose").addEventListener("click", closeModal);
modalMask.addEventListener("click", (e) => {
  if (e.target === modalMask) closeModal();
});
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape" && !modalMask.classList.contains("hidden")) closeModal();
});

function openModal(title, html) {
  modalTitle.textContent = title;
  modalBody.innerHTML = html;
  modalMask.classList.remove("hidden");
}

function closeModal() {
  modalMask.classList.add("hidden");
  modalBody.innerHTML = "";
}

let toastTimer = null;
function toast(message, isError = false) {
  const el = document.getElementById("toast");
  el.textContent = message;
  el.classList.toggle("error", isError);
  el.classList.remove("hidden");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => el.classList.add("hidden"), 2600);
}

function renderTicketChat(ticket) {
  const rows = ticket.messages.map((m) => `
    <div class="bubble ${m.role === "customer" ? "customer" : "agent"}">
      <div class="meta">${escapeHtml(m.author)} · ${fmtTime(m.createdAt)}</div>
      <div>${escapeHtml(m.content)}</div>
    </div>`).join("");
  return `<div class="chat">${rows}</div>`;
}

// 交接说明编辑器：摘要 + 风险/承诺/下一步三个可增删改的列表
function renderDraftEditor(draft) {
  const listBlock = (key, title, dot, items) => `
    <div class="section-card">
      <h4><span class="dot ${dot}"></span>${title}</h4>
      <div class="list-edit" data-list="${key}">
        ${items.map((item) => `
          <div class="row">
            <textarea data-item>${escapeHtml(item)}</textarea>
            <button type="button" class="btn danger small del">删除</button>
          </div>`).join("")}
      </div>
      <button type="button" class="btn ghost small add-line" data-add="${key}">+ 新增一条</button>
    </div>`;

  return `
    <div class="section-card">
      <h4><span class="dot blue"></span>交接摘要</h4>
      <div class="field" style="margin:0">
        <textarea id="draftSummary">${escapeHtml(draft.summary)}</textarea>
      </div>
    </div>
    ${listBlock("risks", "风险识别", "red", draft.risks)}
    ${listBlock("commitments", "客户承诺", "amber", draft.commitments)}
    ${listBlock("nextActions", "下一步动作", "blue", draft.nextActions)}`;
}

function bindDraftEditor(container) {
  container.querySelectorAll("[data-add]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const list = container.querySelector(`[data-list="${btn.dataset.add}"]`);
      const row = document.createElement("div");
      row.className = "row";
      row.innerHTML = `<textarea data-item></textarea>
        <button type="button" class="btn danger small del">删除</button>`;
      list.appendChild(row);
      row.querySelector(".del").addEventListener("click", () => row.remove());
      row.querySelector("textarea").focus();
    });
  });
  container.querySelectorAll(".del").forEach((btn) => {
    btn.addEventListener("click", () => btn.closest(".row").remove());
  });
}

function collectDraft(container) {
  const readList = (key) => Array.from(
    container.querySelectorAll(`[data-list="${key}"] [data-item]`),
  ).map((el) => el.value.trim()).filter(Boolean);

  return {
    summary: container.querySelector("#draftSummary").value.trim(),
    risks: readList("risks"),
    commitments: readList("commitments"),
    nextActions: readList("nextActions"),
  };
}

function renderMetaGrid(h) {
  const items = [
    ["工单号", h.ticketId], ["客户", h.customer], ["优先级", h.priority],
    ["发起人", h.fromAgent], ["接收人", h.toAgent], ["状态", statusLabel(h.status)],
    ["分类", h.category], ["创建时间", fmtTime(h.createdAt)],
    ["接手时间", fmtTime(h.acceptedAt)],
  ];
  return `<div class="meta-grid">${items.map(([k, v]) =>
    `<div class="meta-item"><div class="k">${k}</div><div class="v">${escapeHtml(v)}</div></div>`
  ).join("")}</div>
  <div class="field"><label>升级原因</label>
    <div class="meta-item">${escapeHtml(h.reason || "—")}</div></div>`;
}

function renderRevisions(h) {
  const actionText = { generate: "生成交接说明", update: "修改内容", accept: "确认接手" };
  return `<div class="section-card"><h4>修改与操作记录</h4>
    <div class="timeline">
      ${h.revisions.slice().reverse().map((r) => `
        <div class="node">
          <div class="t">${fmtTime(r.at)} · ${escapeHtml(r.editor)} · ${actionText[r.action] || r.action}</div>
          ${r.note ? `<div>${escapeHtml(r.note)}</div>` : ""}
        </div>`).join("")}
    </div></div>`;
}
