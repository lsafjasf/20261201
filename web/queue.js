/* 草稿队列：渲染、逐条提交、失败重试、联网自动补报。 */
(function () {
  const { $, escapeHTML, formatTime, switchTab } = window.App;

  let flushing = false;

  function toServerPayload(draft) {
    return {
      clientId: draft.clientId,
      checkpoint: draft.checkpoint,
      result: draft.result,
      note: draft.note,
      photos: draft.photos,
      createdAt: draft.createdAt,
    };
  }

  // 提交单条草稿；成功后从 drafts 移到 records。
  // 服务端按 clientId 幂等处理，重复请求不会产生第二条记录。
  async function submitOne(clientId) {
    const drafts = await InspectionDB.getDrafts();
    const draft = drafts.find((item) => item.clientId === clientId);
    if (!draft) return false;

    draft.status = "queued";
    draft.error = "";
    draft.updatedAt = new Date().toISOString();
    await InspectionDB.putDraft(draft);
    refresh();

    try {
      const resp = await InspectionAPI.submitRecord(toServerPayload(draft));
      await InspectionDB.putRecord({
        ...draft,
        status: "sent",
        serverId: resp.serverId,
        submittedAt: resp.submittedAt,
      });
      await InspectionDB.deleteDraft(clientId);
      refresh();
      window.RecordsModule.refresh();
      return true;
    } catch (err) {
      draft.status = "failed";
      draft.error = err.message;
      draft.updatedAt = new Date().toISOString();
      await InspectionDB.putDraft(draft);
      refresh();
      return false;
    }
  }

  // 逐条顺序提交全部草稿，避免并发重复与请求风暴。
  async function retryAll() {
    if (flushing) return;
    flushing = true;
    const button = $("retry-all");
    button.disabled = true;
    button.textContent = "提交中…";
    try {
      const drafts = await InspectionDB.getDrafts();
      for (const draft of drafts) {
        await submitOne(draft.clientId);
      }
    } finally {
      flushing = false;
      button.disabled = false;
      button.textContent = "联网后逐条提交全部";
    }
  }

  async function removeDraft(clientId) {
    await InspectionDB.deleteDraft(clientId);
    refresh();
  }

  const STATUS_TEXT = {
    draft: ["草稿", "status-draft"],
    queued: ["排队中", "status-queued"],
    failed: ["提交失败", "status-failed"],
  };

  async function refresh() {
    const drafts = await InspectionDB.getDrafts();
    $("draft-count").textContent = String(drafts.length);
    $("drafts-empty").hidden = drafts.length > 0;

    const list = $("draft-list");
    list.innerHTML = drafts
      .map((draft) => {
        const [text, cls] = STATUS_TEXT[draft.status] || STATUS_TEXT.draft;
        const photos = (draft.photos || [])
          .map((photo) => `<img src="${photo.dataURL}" alt="${escapeHTML(photo.name)}" />`)
          .join("");
        return `
        <li class="card">
          <div class="card-head">
            <span class="card-title">${escapeHTML(draft.checkpointName || draft.checkpoint)}</span>
            <span class="status-pill ${cls}">${text}</span>
          </div>
          <div class="card-row"><span class="muted">结果：</span>${escapeHTML(draft.result)}</div>
          <div class="card-row"><span class="muted">备注：</span>${escapeHTML(draft.note || "无")}</div>
          <div class="card-row card-time">创建于 ${formatTime(draft.createdAt)}</div>
          ${photos ? `<div class="card-photos">${photos}</div>` : ""}
          ${draft.error ? `<div class="error-text">失败原因：${escapeHTML(draft.error)}</div>` : ""}
          <div class="card-actions">
            <button type="button" class="btn btn-primary btn-small" data-retry="${draft.clientId}">
              重试提交
            </button>
            <button type="button" class="btn btn-danger btn-small" data-delete="${draft.clientId}">
              删除草稿
            </button>
          </div>
        </li>`;
      })
      .join("");

    list.querySelectorAll("[data-retry]").forEach((btn) => {
      btn.addEventListener("click", () => submitOne(btn.dataset.retry));
    });
    list.querySelectorAll("[data-delete]").forEach((btn) => {
      btn.addEventListener("click", () => removeDraft(btn.dataset.delete));
    });
  }

  // 恢复在线时自动补报一次；离线期间不做任何请求。
  function handleOnline() {
    window.App.updateNetBadge();
    retryAll();
  }

  window.QueueModule = { refresh, submitOne, retryAll, handleOnline };
})();
