// 重复线索页：展示匹配键与候选卡片，选择保留记录后提交合并。
async function loadDuplicates() {
  const groups = await api.duplicates();
  const box = document.getElementById("dupGroups");
  if (groups.length === 0) {
    box.innerHTML = '<p class="hint">未发现疑似重复线索</p>';
    return;
  }
  box.innerHTML = groups.map((g, gi) => {
    const cards = g.leads.map((l, li) => `
      <div class="dup-card">
        <label>
          <input type="radio" name="surv-${gi}" value="${esc(l.id)}" ${li === 0 ? "checked" : ""} />
          ${esc(l.company)} <span class="hint">${esc(l.id)}</span>
        </label>
        <p>${esc(l.contactName)} · ${esc(l.email)} · ${esc(l.phone)}</p>
        <p>评分 <strong class="score ${scoreClass(l.score)}">${l.score}</strong>
           · 来源 ${sourceTags(l)}</p>
        <p class="hint">${fmtTime(l.updatedAt)} 更新</p>
      </div>`).join("");
    return `<div class="dup-group">
      <h3>重复组 ${gi + 1}：${esc(g.reason)}</h3>
      <p class="hint">命中规则：${g.keys.map(esc).join("、")}</p>
      <div class="dup-cards">${cards}</div>
      <div class="form-row">
        <input class="dup-operator" placeholder="操作人" value="sales-ops" />
        <input class="dup-reason" placeholder="合并备注（可选）" style="width:240px" />
        <button class="btn" onclick="mergeGroup(${gi})">合并选中组</button>
      </div>
    </div>`;
  }).join("");
  window._dupGroups = groups;
}

async function mergeGroup(index) {
  const group = window._dupGroups[index];
  const checked = document.querySelector(`input[name="surv-${index}"]:checked`);
  const operator = document.querySelectorAll(".dup-operator")[index].value.trim() || "anonymous";
  const reason = document.querySelectorAll(".dup-reason")[index].value.trim();
  if (!checked) { toast("请选择保留的线索", true); return; }
  if (!confirm(`确认合并？保留 ${checked.value}，其余线索将被标记为已合并（可在审计页撤销）。`)) return;
  try {
    await api.merge({
      survivorId: checked.value,
      leadIds: group.leads.map((l) => l.id),
      operator, reason,
    });
    toast("合并成功，来源已保留");
    await Promise.all([loadDuplicates(), loadLeads()]);
  } catch (e) {
    toast(e.message, true);
  }
}
