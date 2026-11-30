/* 已提交记录：本地 IndexedDB 为主，联网时与服务端 JSON 状态对账。 */
(function () {
  const { $, escapeHTML, formatTime } = window.App;

  function checkpointName(id) {
    const cp = window.App.state.checkpoints.find((item) => item.id === id);
    return cp ? cp.name : id;
  }

  async function refresh() {
    const local = await InspectionDB.getRecords();
    $("record-count").textContent = String(local.length);
    $("records-empty").hidden = local.length > 0;

    const list = $("record-list");
    list.innerHTML = local
      .map((record) => {
        const photos = (record.photos || [])
          .map((photo) => `<img src="${photo.dataURL}" alt="${escapeHTML(photo.name)}" />`)
          .join("");
        const analyses = (record.photos || [])
          .filter((photo) => photo.analysis)
          .map((photo) => `<div class="card-row">${escapeHTML(photo.analysis)}</div>`)
          .join("");
        return `
        <li class="card">
          <div class="card-head">
            <span class="card-title">${escapeHTML(checkpointName(record.checkpoint))}</span>
            <span class="status-pill status-sent">已提交 #${record.serverId ?? "-"}</span>
          </div>
          <div class="card-row"><span class="muted">结果：</span>${escapeHTML(record.result)}</div>
          <div class="card-row"><span class="muted">备注：</span>${escapeHTML(record.note || "无")}</div>
          <div class="card-row card-time">提交于 ${formatTime(record.submittedAt || record.createdAt)}</div>
          ${photos ? `<div class="card-photos">${photos}</div>` : ""}
          ${analyses}
        </li>`;
      })
      .join("");
  }

  // 联网时拉取服务端记录，补齐换设备/清缓存后本地缺失的条目。
  async function syncFromServer() {
    if (!InspectionAPI.isOnline()) return;
    try {
      const serverRecords = await InspectionAPI.getRecords();
      for (const rec of serverRecords) {
        const existing = (await InspectionDB.getRecords()).find(
          (item) => item.clientId === rec.clientId
        );
        if (!existing) {
          await InspectionDB.putRecord({ ...rec, status: "sent" });
        }
      }
      await refresh();
    } catch (err) {
      // 静默降级：本地记录仍可正常展示。
      console.warn("同步服务端记录失败:", err.message);
    }
  }

  window.RecordsModule = { refresh, syncFromServer };
})();
