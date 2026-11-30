// 合并审计页：列出合并记录，支持按快照撤销并记录操作人。
async function loadMerges() {
  const merges = await api.merges();
  const tbody = document.getElementById("mergeRows");
  if (merges.length === 0) {
    tbody.innerHTML = "<tr><td colspan='7' class='hint'>暂无合并记录</td></tr>";
    return;
  }
  tbody.innerHTML = merges.map((m) => {
    const status = m.undone
      ? `<span class="badge merged">已撤销 · ${esc(m.undoneBy || "-")}</span>`
      : '<span class="badge frozen">生效中</span>';
    const action = m.undone
      ? '<button class="btn small" disabled>不可重复撤销</button>'
      : `<button class="btn small danger" onclick="undo('${m.id}')">撤销合并</button>`;
    return `<tr>
      <td>${esc(m.id)}</td>
      <td>${esc(m.survivorId)}</td>
      <td>${m.mergedIds.map(esc).join("、")}</td>
      <td>${esc(m.operator || "-")}${m.reason ? `<div class="hint">${esc(m.reason)}</div>` : ""}</td>
      <td>${fmtTime(m.createdAt)}${m.undoneAt ? `<div class="hint">撤销于 ${fmtTime(m.undoneAt)}</div>` : ""}</td>
      <td>${status}</td>
      <td>${action}</td>
    </tr>`;
  }).join("");
}

async function undo(mergeId) {
  const operator = prompt("请输入撤销操作人：", "sales-ops");
  if (operator === null) return;
  try {
    await api.undoMerge(mergeId, operator.trim() || "anonymous");
    toast("已按快照还原，并记录撤销操作人");
    await Promise.all([loadMerges(), loadLeads()]);
  } catch (e) {
    toast(e.message, true);
  }
}
