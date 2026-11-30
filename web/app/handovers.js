let cachedAgents = [];

async function loadHandovers() {
  const filter = {
    status: document.getElementById("fStatus").value,
    toAgent: document.getElementById("fToAgent").value,
    ticketId: document.getElementById("fTicketId").value.trim(),
    q: document.getElementById("fKeyword").value.trim(),
  };
  const tbody = document.getElementById("handoverRows");
  const empty = document.getElementById("handoverEmpty");
  try {
    const items = await API.listHandovers(filter);
    document.getElementById("handoverCount").textContent = items.length;
    empty.classList.toggle("hidden", items.length > 0);
    tbody.innerHTML = items.map((h) => `
      <tr>
        <td>${escapeHtml(h.id)}</td>
        <td class="subject-cell">
          <div>${escapeHtml(h.ticketId)}</div>
          <div class="muted">${escapeHtml(h.ticketSubject)}</div>
        </td>
        <td>${escapeHtml(h.customer)}</td>
        <td><span class="tag ${priorityClass(h.priority)}">${escapeHtml(h.priority)}</span></td>
        <td>${escapeHtml(h.fromAgent)}</td>
        <td>${escapeHtml(h.toAgent)}</td>
        <td><span class="tag ${h.status === "accepted" ? "accepted" : "pending"}">${statusLabel(h.status)}</span></td>
        <td>${fmtTime(h.createdAt)}</td>
        <td><button class="btn primary small" data-detail="${h.id}">
          ${h.status === "accepted" ? "查看" : "处理 / 接手"}</button></td>
      </tr>`).join("");
    tbody.querySelectorAll("[data-detail]").forEach((btn) => {
      btn.addEventListener("click", () => showHandoverDetail(btn.dataset.detail));
    });
  } catch (err) {
    toast(err.message, true);
  }
}

async function showHandoverDetail(id) {
  try {
    const h = await API.getHandover(id);
    const editable = h.status === "pending";
    openModal(`交接单 ${h.id}`, `
      ${renderMetaGrid(h)}
      <div id="draftArea">${renderDraftEditor(h.draft)}</div>
      ${editable ? `
        <div class="field">
          <label>本次修改 / 接手备注（可选）</label>
          <textarea id="handoverNote" placeholder="记录补充依据或接手说明，会写入操作记录"></textarea>
        </div>
        <div class="modal-foot">
          <button class="btn ghost" id="hdClose">关闭</button>
          <button class="btn" id="hdSave">保存修改</button>
          <button class="btn primary" id="hdAccept">确认接手</button>
        </div>` : `
        <div class="modal-foot">
          <button class="btn ghost" id="hdClose">关闭</button>
        </div>`}
      ${renderRevisions(h)}`);

    const draftArea = document.getElementById("draftArea");
    bindDraftEditor(draftArea);
    document.getElementById("hdClose").addEventListener("click", closeModal);

    if (!editable) {
      draftArea.querySelectorAll("textarea").forEach((el) => { el.disabled = true; });
      return;
    }

    document.getElementById("hdSave").addEventListener("click", async () => {
      const draft = collectDraft(draftArea);
      if (!validateDraft(draft)) return;
      const btn = document.getElementById("hdSave");
      btn.disabled = true;
      try {
        await API.updateHandover(h.id, {
          draft,
          note: document.getElementById("handoverNote").value.trim(),
          editor: getIdentity(),
        });
        toast("交接说明已保存，修改已记录");
        closeModal();
        await loadHandovers();
      } catch (err) {
        toast(err.message, true);
        btn.disabled = false;
      }
    });

    document.getElementById("hdAccept").addEventListener("click", async () => {
      const draft = collectDraft(draftArea);
      if (!validateDraft(draft)) return;
      if (!window.confirm("确认接手该工单？接手后交接内容将锁定不可修改。")) return;
      const btn = document.getElementById("hdAccept");
      btn.disabled = true;
      try {
        const note = document.getElementById("handoverNote").value.trim();
        if (hasDraftChanged(h.draft, draft)) {
          await API.updateHandover(h.id, { draft, note, editor: getIdentity() });
        }
        const updated = await API.acceptHandover(h.id, {
          note: note || "接收人确认接手",
          editor: getIdentity(),
        });
        toast(`已确认接手 ${updated.id}`);
        closeModal();
        await loadHandovers();
        await loadTickets();
      } catch (err) {
        toast(err.message, true);
        btn.disabled = false;
      }
    });
  } catch (err) {
    toast(err.message, true);
  }
}

function validateDraft(draft) {
  if (!draft.summary) {
    toast("交接摘要不能为空", true);
    return false;
  }
  if (!draft.risks.length || !draft.commitments.length || !draft.nextActions.length) {
    toast("风险、客户承诺、下一步动作均至少保留一条", true);
    return false;
  }
  return true;
}

function hasDraftChanged(origin, current) {
  return JSON.stringify(origin) !== JSON.stringify(current);
}

function populateAgentFilter(agents) {
  const select = document.getElementById("fToAgent");
  const current = select.value;
  select.innerHTML = `<option value="">全部</option>` +
    agents.map((a) => `<option value="${escapeHtml(a)}">${escapeHtml(a)}</option>`).join("");
  select.value = current;
}
