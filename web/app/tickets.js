async function loadTickets() {
  const tbody = document.getElementById("ticketRows");
  try {
    const tickets = await API.listTickets();
    if (!tickets.length) {
      tbody.innerHTML = `<tr><td colspan="9" class="empty">暂无工单</td></tr>`;
      return;
    }
    tbody.innerHTML = tickets.map((t) => `
      <tr>
        <td>${escapeHtml(t.id)}</td>
        <td class="subject-cell">${escapeHtml(t.subject)}</td>
        <td>${escapeHtml(t.customer)}</td>
        <td><span class="tag gray">${escapeHtml(t.category)}</span></td>
        <td><span class="tag ${priorityClass(t.priority)}">${escapeHtml(t.priority)}</span></td>
        <td>${escapeHtml(t.status)}</td>
        <td>${escapeHtml(t.assignee)}</td>
        <td><button class="btn ghost small" data-chat="${t.id}">查看 ${t.messages.length} 条</button></td>
        <td><button class="btn primary small" data-escalate="${t.id}">升级</button></td>
      </tr>`).join("");

    tbody.querySelectorAll("[data-chat]").forEach((btn) => {
      btn.addEventListener("click", () => showConversation(btn.dataset.chat));
    });
    tbody.querySelectorAll("[data-escalate]").forEach((btn) => {
      btn.addEventListener("click", () => showEscalateForm(btn.dataset.escalate));
    });
  } catch (err) {
    toast(err.message, true);
  }
}

async function showConversation(ticketId) {
  try {
    const t = await API.getTicket(ticketId);
    openModal(`对话历史 · ${t.id} ${t.subject}`,
      `<p class="muted">客户：${escapeHtml(t.customer)} ｜ 负责人：${escapeHtml(t.assignee)}</p>` +
      renderTicketChat(t));
  } catch (err) {
    toast(err.message, true);
  }
}

async function showEscalateForm(ticketId) {
  try {
    const [t, meta] = await Promise.all([API.getTicket(ticketId), API.meta()]);
    const agentOptions = meta.agents.map((name) =>
      `<option value="${escapeHtml(name)}">${escapeHtml(name)}</option>`).join("");
    openModal(`升级工单 · ${t.id}`, `
      <div class="meta-grid">
        <div class="meta-item"><div class="k">主题</div><div class="v">${escapeHtml(t.subject)}</div></div>
        <div class="meta-item"><div class="k">客户</div><div class="v">${escapeHtml(t.customer)}</div></div>
        <div class="meta-item"><div class="k">优先级</div><div class="v">${escapeHtml(t.priority)}</div></div>
      </div>
      <div class="form-grid">
        <label>接收人
          <select id="escToAgent">
            <option value="">请选择…</option>${agentOptions}
          </select>
        </label>
        <label>或手动输入接收人 <input id="escToAgentCustom" placeholder="如 技术专家-郑工" /></label>
      </div>
      <div class="field">
        <label>升级原因（会参与交接说明生成）</label>
        <textarea id="escReason" placeholder="例：现场排障需要技术专家介入，客户已表达投诉意向"></textarea>
      </div>
      <div class="modal-foot" style="padding:0;border:none">
        <button class="btn ghost" id="escCancel">取消</button>
        <button class="btn primary" id="escSubmit">生成交接说明并发起升级</button>
      </div>`);

    document.getElementById("escCancel").addEventListener("click", closeModal);
    document.getElementById("escSubmit").addEventListener("click", () => submitEscalation(t));
  } catch (err) {
    toast(err.message, true);
  }
}

async function submitEscalation(ticket) {
  const selected = document.getElementById("escToAgent").value;
  const custom = document.getElementById("escToAgentCustom").value.trim();
  const reason = document.getElementById("escReason").value.trim();
  const toAgent = custom || selected;
  if (!toAgent) {
    toast("请选择或填写接收人", true);
    return;
  }
  const btn = document.getElementById("escSubmit");
  btn.disabled = true;
  try {
    const handover = await API.escalate(ticket.id, {
      toAgent, reason, editor: getIdentity(),
    });
    toast(`已生成交接单 ${handover.id}，状态：待接手`);
    closeModal();
    await loadHandovers();
    showHandoverDetail(handover.id);
    switchTab("handovers");
  } catch (err) {
    toast(err.message, true);
    btn.disabled = false;
  }
}
