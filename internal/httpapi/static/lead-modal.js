// 线索详情弹窗：资料、因子、趋势、历史原因、人工改分冻结、明确重算。
async function openLeadModal(id) {
  try {
    const lead = await api.lead(id);
    openModal(buildLeadHtml(lead));
    bindLeadActions(lead);
  } catch (e) {
    toast(e.message, true);
  }
}

function buildLeadHtml(l) {
  const factors = (l.lastFactors || []).map((f) =>
    `<tr><td>${esc(f.label)}</td><td>${f.points}</td><td class="hint">${esc(f.detail)}</td></tr>`).join("");
  return `
    <h2>${esc(l.company)} <span class="hint">${esc(l.id)}</span></h2>
    ${leadBadges(l)}
    <dl class="kv">
      <dt>联系人</dt><dd>${esc(l.contactName)}（${esc(l.attributes.contactTitle || "未知")}）</dd>
      <dt>邮箱/电话</dt><dd>${esc(l.email)} · ${esc(l.phone)}</dd>
      <dt>来源</dt><dd>${sourceTags(l)}</dd>
      <dt>当前评分</dt><dd><span class="score ${scoreClass(l.score)}">${l.score}</span>
        ${l.frozen ? "（冻结中，模型自动更新不会改分）" : ""}</dd>
    </dl>
    <div class="section-title">模型因子明细（本地 mock）</div>
    <table class="grid"><thead><tr><th>因子</th><th>得分</th><th>依据</th></tr></thead>
      <tbody>${factors || "<tr><td colspan=3 class=hint>暂无</td></tr>"}</tbody></table>
    <div class="section-title">评分历史趋势</div>
    ${renderTrend(l.history)}
    <div class="section-title">变化事件与触发原因</div>
    ${(l.history || []).slice().reverse().map(renderEvent).join("")}
    <div class="section-title">人工操作</div>
    <div class="form-row">
      <input id="opName" placeholder="操作人" value="sales-ops" />
    </div>
    <div class="form-row">
      <input id="manualScore" type="number" min="0" max="100" placeholder="人工分数 0-100" style="width:130px" />
      <input id="manualReason" placeholder="改分原因" style="width:220px" />
      <button id="btnManual" class="btn">人工改分并冻结</button>
      <button id="btnRescore" class="btn ghost">明确重算（解冻）</button>
      <button id="btnUnfreeze" class="btn ghost" ${l.frozen ? "" : "disabled"}>仅解冻</button>
    </div>
    <div class="section-title">模拟行为变化（更新属性触发自动评分）</div>
    <div class="form-row">
      <select id="attrPreset">
        <option value="">选择模拟场景…</option>
        <option value="hot">高意向：申请演示 + 频繁访问 + 近期活跃</option>
        <option value="cold">流失冷却：长期未活跃 + 无互动</option>
      </select>
      <button id="btnSimulate" class="btn ghost">应用并重算</button>
      <span class="hint" id="simHint"></span>
    </div>`;
}

function bindLeadActions(lead) {
  const operator = () => document.getElementById("opName").value.trim() || "anonymous";
  const refresh = async (id) => {
    const fresh = await api.lead(id);
    document.getElementById("modalBody").innerHTML = buildLeadHtml(fresh);
    bindLeadActions(fresh);
    await loadLeads();
  };

  document.getElementById("btnManual").addEventListener("click", async () => {
    const score = Number(document.getElementById("manualScore").value);
    const reason = document.getElementById("manualReason").value.trim();
    try {
      await api.manualScore(lead.id, { score, reason, operator: operator() });
      toast("人工改分成功，评分已冻结");
      refresh(lead.id);
    } catch (e) { toast(e.message, true); }
  });

  document.getElementById("btnRescore").addEventListener("click", async () => {
    try {
      await api.rescore(lead.id, operator());
      toast("已按模型重新评分并解冻");
      refresh(lead.id);
    } catch (e) { toast(e.message, true); }
  });

  document.getElementById("btnUnfreeze").addEventListener("click", async () => {
    try {
      await api.unfreeze(lead.id, operator());
      toast("已解冻");
      refresh(lead.id);
    } catch (e) { toast(e.message, true); }
  });

  document.getElementById("btnSimulate").addEventListener("click", async () => {
    const preset = document.getElementById("attrPreset").value;
    if (!preset) { toast("请先选择模拟场景", true); return; }
    const attrs = { ...lead.attributes };
    if (preset === "hot") {
      attrs.demoRequested = true;
      attrs.websiteVisits = Math.max(attrs.websiteVisits, 25);
      attrs.emailOpens = Math.max(attrs.emailOpens, 12);
      attrs.lastActivityDays = 1;
    } else {
      attrs.demoRequested = false;
      attrs.whitepaperDownload = false;
      attrs.websiteVisits = 0;
      attrs.emailOpens = 0;
      attrs.lastActivityDays = 60;
    }
    try {
      await api.updateLead(lead.id, {
        attributes: attrs, explicitRescore: true, operator: operator(),
      });
      toast("属性已更新，模型重新评分");
      refresh(lead.id);
    } catch (e) { toast(e.message, true); }
  });
}
