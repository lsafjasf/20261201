const state = {
  candidates: [],
  selectedId: null,
  detail: null,
  tab: 'fields',
};

async function loadCandidates(keepDetail) {
  state.candidates = await API.listCandidates();
  renderCandidateList();
  if (state.selectedId) {
    if (keepDetail) {
      state.detail = await API.getCandidate(state.selectedId);
      renderDetail();
    } else {
      await openCandidate(state.selectedId);
    }
  }
}

function renderCandidateList() {
  const tbody = document.querySelector('#candidateTable tbody');
  tbody.innerHTML = state.candidates.map((c) => {
    const conflict = c.open_conflict > 0
      ? `<span class="badge conflict">${c.open_conflict} 个未解决</span>`
      : '<span class="badge resolved">无</span>';
    return `<tr class="clickable" data-id="${esc(c.id)}">
      <td>${esc(c.name)}</td>
      <td>${c.version_count}</td>
      <td>${conflict}</td>
      <td>${fmtTime(c.updated_at)}</td>
    </tr>`;
  }).join('');
  tbody.querySelectorAll('tr').forEach((tr) => {
    tr.addEventListener('click', () => openCandidate(tr.dataset.id));
  });
}

async function openCandidate(id) {
  state.selectedId = id;
  state.detail = await API.getCandidate(id);
  document.getElementById('detail').classList.remove('hidden');
  document.getElementById('candidateId').value = id;
  renderDetail();
}

function renderDetail() {
  const c = state.detail;
  document.getElementById('detailTitle').textContent = `${c.name} · 共 ${c.versions.length} 版`;
  renderFields();
  renderCompareSelectors();
  renderCompare();
  renderAudit();
  renderConflicts();
  switchTab(state.tab);
}

function renderFields() {
  const c = state.detail;
  const rows = FIELD_ORDER.map((key) => {
    const fs = c.fields[key];
    const ver = c.versions.find((v) => v.id === fs.source_version);
    const srcText = ver ? `${ver.id}（${esc(ver.source)}）` : esc(fs.source_version);
    const badge = `<span class="badge ${esc(fs.status)}">${esc(STATUS_LABELS[fs.status] || fs.status)}</span>`;
    return `<tr>
      <td>${esc(FIELD_LABELS[key])}</td>
      <td><div class="cell-value">${esc(fs.current)}</div><div class="src">来源 ${srcText}</div></td>
      <td>${badge}</td>
      <td>${fs.rev}</td>
      <td>
        <button class="small primary" data-act="accept" data-field="${key}" data-rev="${fs.rev}">采纳</button>
        <button class="small danger" data-act="reject" data-field="${key}" data-rev="${fs.rev}">拒绝</button>
      </td>
    </tr>`;
  }).join('');
  document.querySelector('#fieldTable tbody').innerHTML = rows;
  document.querySelectorAll('#fieldTable button[data-act]').forEach((btn) => {
    btn.addEventListener('click', () => onDecide(btn));
  });
}

async function onDecide(btn) {
  const reviewer = document.getElementById('reviewer').value;
  try {
    state.detail = await API.decide(state.selectedId, {
      field: btn.dataset.field,
      action: btn.dataset.act,
      reviewer,
      expected_rev: Number(btn.dataset.rev),
    });
    renderDetail();
    toast(`${reviewer} 已${btn.dataset.act === 'accept' ? '采纳' : '拒绝'}字段 ${FIELD_LABELS[btn.dataset.field]}`, 'success');
  } catch (err) {
    if (err.status === 409) {
      toast(`并发冲突：${err.message}\n该字段已被其他审核人更新，拒绝后写覆盖。请刷新后重新决策。`, 'error');
    } else {
      toast(err.message, 'error');
    }
    await loadCandidates(true);
  }
}

function versionLabel(v) {
  return `${v.id} · ${v.source} · ${fmtTime(v.uploaded_at)}`;
}

function renderCompareSelectors() {
  const c = state.detail;
  const options = c.versions.map((v, i) =>
    `<option value="${esc(v.id)}">${esc(versionLabel(v))}</option>`).join('');
  const left = document.getElementById('leftVer');
  const right = document.getElementById('rightVer');
  const prevLeft = left.value;
  const prevRight = right.value;
  left.innerHTML = options;
  right.innerHTML = options;
  left.value = prevLeft || c.versions[0].id;
  right.value = prevRight || c.versions[c.versions.length - 1].id;
  left.onchange = renderCompare;
  right.onchange = renderCompare;
}

function renderCompare() {
  if (!state.detail) return;
  const c = state.detail;
  const lv = c.versions.find((v) => v.id === document.getElementById('leftVer').value);
  const rv = c.versions.find((v) => v.id === document.getElementById('rightVer').value);
  if (!lv || !rv) return;
  document.getElementById('leftHead').textContent = versionLabel(lv);
  document.getElementById('rightHead').textContent = versionLabel(rv);
  document.querySelector('#compareTable tbody').innerHTML = FIELD_ORDER.map((key) => {
    const a = lv.values[key] ?? '';
    const b = rv.values[key] ?? '';
    const diff = a !== b ? 'diff' : '';
    return `<tr>
      <td>${esc(FIELD_LABELS[key])}</td>
      <td class="cell-value ${diff}">${esc(a)}</td>
      <td class="cell-value ${diff}">${esc(b)}</td>
    </tr>`;
  }).join('');
}

function renderAudit() {
  const c = state.detail;
  const events = [...c.audit].reverse();
  document.querySelector('#auditTable tbody').innerHTML = events.map((ev) => {
    const canRollback = (ev.action === 'upload' || ev.action === 'init' || ev.action === 'rollback')
      && ev.field;
    const rollbackBtn = canRollback
      ? `<button class="small" data-rollback="${esc(ev.id)}" data-field="${esc(ev.field)}">回退到此值</button>`
      : '';
    return `<tr>
      <td>${fmtTime(ev.at)}</td>
      <td>${esc(ev.id)}</td>
      <td>${esc(ACTION_LABELS[ev.action] || ev.action)}</td>
      <td>${esc(FIELD_LABELS[ev.field] || ev.field || '')}</td>
      <td>${esc(ev.reviewer || '系统')}</td>
      <td class="cell-value">${esc(ev.note)}${ev.to_value ? `<br><span class="src">值: ${esc(ev.to_value)}</span>` : ''}</td>
      <td>${rollbackBtn}</td>
    </tr>`;
  }).join('');
  document.querySelectorAll('#auditTable button[data-rollback]').forEach((btn) => {
    btn.addEventListener('click', () => onRollback(btn));
  });
}

async function onRollback(btn) {
  const reviewer = document.getElementById('reviewer').value;
  try {
    state.detail = await API.rollback(state.selectedId, {
      field: btn.dataset.field,
      event_id: btn.dataset.rollback,
      reviewer,
    });
    renderDetail();
    toast(`已回退字段 ${FIELD_LABELS[btn.dataset.field]}，状态重置为待确认`, 'success');
  } catch (err) {
    toast(err.message, 'error');
  }
}

function renderConflicts() {
  const c = state.detail;
  const rows = [...c.conflicts].reverse().map((cf) => {
    const status = cf.resolved
      ? '<span class="badge resolved">已解决</span>'
      : '<span class="badge conflict">未解决</span>';
    return `<tr>
      <td>${fmtTime(cf.at)}</td>
      <td>${esc(FIELD_LABELS[cf.field] || cf.field)}</td>
      <td>${esc(cf.attempted_by)}</td>
      <td>${esc(ACTION_LABELS[cf.attempted_action] || cf.attempted_action)}</td>
      <td>${cf.expected_rev}</td>
      <td>${cf.current_rev}（${esc(cf.current_by || '其他审核人')}）</td>
      <td>${status}</td>
    </tr>`;
  }).join('');
  document.querySelector('#conflictTable tbody').innerHTML = rows
    || '<tr><td colspan="7" class="hint">暂无冲突记录</td></tr>';
}

function switchTab(tab) {
  state.tab = tab;
  document.querySelectorAll('.tabs button').forEach((btn) =>
    btn.classList.toggle('active', btn.dataset.tab === tab));
  ['fields', 'compare', 'audit', 'conflicts'].forEach((name) => {
    document.getElementById('tab-' + name).classList.toggle('hidden', name !== tab);
  });
}

async function onUpload(isCreate) {
  const raw = document.getElementById('rawContent').value;
  const source = document.getElementById('source').value.trim() || 'manual-upload';
  if (!raw.trim()) {
    toast('请填写简历内容', 'error');
    return;
  }
  try {
    if (isCreate) {
      const c = await API.createCandidate(raw, source);
      document.getElementById('rawContent').value = '';
      await loadCandidates();
      await openCandidate(c.id);
      toast('已创建候选人并导入首版简历', 'success');
    } else {
      if (!state.selectedId) {
        toast('请先选择一个候选人，或使用“为新候选人建首版”', 'error');
        return;
      }
      state.detail = await API.uploadVersion(state.selectedId, raw, source);
      document.getElementById('rawContent').value = '';
      renderDetail();
      await loadCandidates(true);
      toast('新版已对齐：变化字段进入待确认', 'success');
    }
  } catch (err) {
    toast(err.message, 'error');
  }
}

function bindEvents() {
  document.getElementById('refreshBtn').addEventListener('click', () => loadCandidates(true));
  document.getElementById('uploadBtn').addEventListener('click', () => onUpload(false));
  document.getElementById('createBtn').addEventListener('click', () => onUpload(true));
  document.querySelectorAll('.tabs button').forEach((btn) =>
    btn.addEventListener('click', () => switchTab(btn.dataset.tab)));
}

async function init() {
  bindEvents();
  await loadCandidates();
  setInterval(() => loadCandidates(true).catch((err) => console.warn(err)), 5000);
}

init().catch((err) => toast('初始化失败: ' + err.message, 'error'));
