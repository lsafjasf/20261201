const state = {
  calls: [],
  call: null,
  selectedId: null,
  viewVersion: null,
  filter: 'all',
  query: '',
  searchHits: [],
  searchTimer: null,
  focusSegmentId: null,
  focusFieldKey: null,
  editingField: null,
  activeTab: 'fields',
};

const fieldSymbols = {
  needs: '需',
  objections: '异',
  budget: '¥',
  timeline: '时',
  next_action: '→',
};

const auditLabels = {
  extract: 'AI 提取',
  version: '版本更新',
  edit: '人工修正',
  lock: '锁定变更',
};

const el = {
  callList: document.querySelector('#callList'),
  callCount: document.querySelector('#callCount'),
  callEyebrow: document.querySelector('#callEyebrow'),
  callTitle: document.querySelector('#callTitle'),
  callMeta: document.querySelector('#callMeta'),
  extractedStat: document.querySelector('#extractedStat'),
  lockedStat: document.querySelector('#lockedStat'),
  versionStat: document.querySelector('#versionStat'),
  transcriptVersion: document.querySelector('#transcriptVersion'),
  transcriptFile: document.querySelector('#transcriptFile'),
  transcriptTime: document.querySelector('#transcriptTime'),
  versionState: document.querySelector('#versionState'),
  versionBar: document.querySelector('#versionBar'),
  transcriptList: document.querySelector('#transcriptList'),
  transcriptFoot: document.querySelector('#transcriptFoot'),
  fieldList: document.querySelector('#fieldList'),
  fieldTabCount: document.querySelector('#fieldTabCount'),
  historyList: document.querySelector('#historyList'),
  historyTabCount: document.querySelector('#historyTabCount'),
  reviewChip: document.querySelector('#reviewChip'),
  fieldsView: document.querySelector('#fieldsView'),
  historyView: document.querySelector('#historyView'),
  uploadVersionBtn: document.querySelector('#uploadVersionBtn'),
  newCallBtn: document.querySelector('#newCallBtn'),
  refreshBtn: document.querySelector('#refreshBtn'),
  globalSearch: document.querySelector('#globalSearch'),
  searchResults: document.querySelector('#searchResults'),
  newCallModal: document.querySelector('#newCallModal'),
  versionModal: document.querySelector('#versionModal'),
  newCallForm: document.querySelector('#newCallForm'),
  versionForm: document.querySelector('#versionForm'),
  versionText: document.querySelector('#versionText'),
  versionFilename: document.querySelector('#versionFilename'),
  versionFile: document.querySelector('#versionFile'),
  lockNotice: document.querySelector('#lockNotice'),
  versionImpact: document.querySelector('#versionImpact'),
  versionSubmit: document.querySelector('#versionSubmit'),
  toastStack: document.querySelector('#toastStack'),
};

async function api(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: {
      'Content-Type': 'application/json',
      ...(options.headers || {}),
    },
  });
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(payload.error || `请求失败 (${response.status})`);
  }
  return payload;
}

async function loadCalls(selectPreferred = true) {
  const payload = await api('/api/calls');
  state.calls = payload.calls || [];
  el.callCount.textContent = state.calls.length;
  renderCallList();
  if (!selectPreferred || state.selectedId) return;
  const fromHash = location.hash.replace('#call-', '');
  const preferred = state.calls.find((call) => call.id === fromHash) || state.calls[0];
  if (preferred) await selectCall(preferred.id);
}

async function selectCall(id) {
  try {
    state.selectedId = id;
    state.call = await api(`/api/calls/${encodeURIComponent(id)}`);
    state.viewVersion = null;
    state.editingField = null;
    state.focusSegmentId = null;
    state.focusFieldKey = null;
    state.activeTab = 'fields';
    history.replaceState(null, '', `#call-${id}`);
    renderCallList();
    renderCall();
    setTab('fields');
  } catch (error) {
    toast(error.message, 'error');
  }
}

function syncCallSummary() {
  if (!state.call) return;
  const index = state.calls.findIndex((call) => call.id === state.call.id);
  if (index < 0) return;
  state.calls[index] = {
    ...state.calls[index],
    fields: structuredClone(state.call.fields),
    updatedAt: state.call.updatedAt,
    currentVersion: state.call.currentVersion,
  };
  renderCallList();
}

function escapeHTML(value = '') {
  return String(value)
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#039;');
}

function highlightHTML(text, query) {
  if (!query) return escapeHTML(text);
  const source = String(text);
  const lower = source.toLowerCase();
  const needle = query.toLowerCase();
  let cursor = 0;
  let output = '';
  let index = lower.indexOf(needle);
  while (index >= 0) {
    output += escapeHTML(source.slice(cursor, index));
    output += `<mark>${escapeHTML(source.slice(index, index + query.length))}</mark>`;
    cursor = index + query.length;
    index = lower.indexOf(needle, cursor);
  }
  return output + escapeHTML(source.slice(cursor));
}

function truncate(value, length) {
  const text = String(value || '');
  return text.length > length ? `${text.slice(0, length)}…` : text;
}

function formatClock(ms) {
  const seconds = Math.max(0, Math.round(Number(ms) / 1000));
  const minutes = Math.floor(seconds / 60);
  return `${String(minutes).padStart(2, '0')}:${String(seconds % 60).padStart(2, '0')}`;
}

function formatDate(value, withTime = false) {
  if (!value) return '—';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  const options = { month: '2-digit', day: '2-digit' };
  if (withTime) Object.assign(options, { hour: '2-digit', minute: '2-digit', hour12: false });
  return new Intl.DateTimeFormat('zh-CN', options).format(date);
}

function currentVersion() {
  if (!state.call || !state.call.versions.length) return null;
  return state.call.versions[state.call.versions.length - 1];
}

function visibleVersion() {
  if (!state.call || !state.call.versions.length) return null;
  return state.call.versions.find((version) => version.number === state.viewVersion) || currentVersion();
}

function renderVersionBar(version) {
  if (!version || !state.call) return;
  el.transcriptVersion.innerHTML = state.call.versions.map((item) => `
    <option value="${item.number}">v${item.number}</option>`).join('');
  el.transcriptVersion.value = String(version.number);
  el.transcriptFile.textContent = version.filename;
  el.transcriptTime.textContent = formatDate(version.uploadedAt, true);
  const historical = version.number !== state.call.currentVersion;
  el.versionState.textContent = historical ? '历史回查' : '当前';
  el.versionState.classList.toggle('history', historical);
  el.versionBar?.classList.toggle('historical', historical);
}

function speakerClass(speaker) {
  if (String(speaker).includes('销售')) return 'sales';
  if (String(speaker).includes('客户')) return 'customer';
  return '';
}

function speakerMark(speaker) {
  const name = String(speaker || '说');
  return escapeHTML(name.includes('销售') ? '销' : name.slice(0, 1));
}

function toast(message, kind = 'success') {
  const node = document.createElement('div');
  node.className = `toast ${kind}`;
  const text = document.createElement('span');
  text.textContent = message;
  node.append(text);
  el.toastStack.append(node);
  window.setTimeout(() => {
    node.style.opacity = '0';
    node.style.transform = 'translateY(8px)';
    window.setTimeout(() => node.remove(), 180);
  }, 3800);
}

function setBusy(button, busy, label) {
  if (!button) return;
  if (busy) {
    button.dataset.original = button.innerHTML;
    button.disabled = true;
    button.textContent = label || '处理中…';
  } else {
    button.disabled = false;
    if (button.dataset.original) button.innerHTML = button.dataset.original;
  }
}

function renderCallList() {
  const filtered = state.calls.filter((call) => {
    if (state.filter === 'locked') return call.fields.some((field) => field.locked);
    if (state.filter === 'version') return call.currentVersion > 1;
    return true;
  });
  el.callCount.textContent = filtered.length;
  if (!filtered.length) {
    el.callList.innerHTML = '<div class="sidebar-empty">当前筛选下没有通话</div>';
    return;
  }
  el.callList.innerHTML = filtered.map((call) => {
    const locked = call.fields.filter((field) => field.locked).length;
    const extracted = call.fields.filter((field) => field.value.trim()).length;
    return `
      <button class="call-item ${call.id === state.selectedId ? 'active' : ''}"
        type="button" data-call-id="${escapeHTML(call.id)}">
        <div class="call-item-top">
          <strong>${escapeHTML(call.customer)}</strong>
          <time>${escapeHTML(formatDate(call.updatedAt))}</time>
        </div>
        <h3>${escapeHTML(call.company)} · ${escapeHTML(call.title)}</h3>
        <div class="call-item-tags">
          <em class="tiny-tag">${extracted}/5 提取</em>
          <em class="tiny-tag version">v${call.currentVersion}</em>
          ${locked ? `<em class="tiny-tag locked">◉ ${locked} 锁定</em>` : ''}
        </div>
      </button>`;
  }).join('');
}

function renderCall() {
  if (!state.call) return;
  const call = state.call;
  const recognized = call.fields.filter((field) => field.value.trim());
  const locked = call.fields.filter((field) => field.locked);

  el.callEyebrow.textContent = `${call.company} · ${call.owner} 负责`;
  el.callTitle.textContent = call.title;
  el.callMeta.innerHTML = `
    <span>客户 <strong>${escapeHTML(call.customer)}</strong></span>
    <span>${escapeHTML(call.company)}</span>
    <span>创建于 ${escapeHTML(formatDate(call.createdAt))}</span>
    <span>更新于 ${escapeHTML(formatDate(call.updatedAt, true))}</span>`;
  el.extractedStat.textContent = `${recognized.length} / 5`;
  el.lockedStat.textContent = `${locked.length} 个`;
  el.versionStat.textContent = `v${call.currentVersion}`;
  el.uploadVersionBtn.disabled = false;
  el.reviewChip.textContent = `${call.fields.length} 个字段 · ${locked.length} 锁定`;
  el.reviewChip.classList.toggle('warn', locked.length > 0);
  el.fieldTabCount.textContent = call.fields.length;
  el.historyTabCount.textContent = call.audit.length;

  renderVersionBar(visibleVersion());
  renderTranscript();
  renderFields();
  renderHistory();
}

function renderTranscript() {
  if (!state.call) return;
  const version = visibleVersion();
  if (!version || !version.segments.length) {
    el.transcriptList.innerHTML = '<div class="empty-state"><span class="empty-glyph">◌</span><p>当前版本没有可显示的转写片段。</p></div>';
    return;
  }
  const evidenceBySegment = new Map();
  for (const field of state.call.fields) {
    if (!field.evidence || field.evidence.version !== version.number) continue;
    const list = evidenceBySegment.get(field.evidence.segmentId) || [];
    list.push(field);
    evidenceBySegment.set(field.evidence.segmentId, list);
  }

  el.transcriptList.innerHTML = version.segments.map((segment) => {
    const linked = evidenceBySegment.get(segment.id) || [];
    const evidenceClass = linked.length ? 'evidence-segment' : '';
    const focusClass = state.focusSegmentId === segment.id ? 'focus-segment' : '';
    const title = linked.length ? `此句是「${linked.map((field) => field.label).join('、')}」的原文出处` : '';
    return `
      <div class="segment ${speakerClass(segment.speaker)} ${evidenceClass} ${focusClass}"
        id="segment-${escapeHTML(segment.id)}" data-segment-id="${escapeHTML(segment.id)}"
        title="${escapeHTML(title)}">
        <div class="segment-time">${formatClock(segment.startMs)}</div>
        <div class="speaker-avatar">${speakerMark(segment.speaker)}</div>
        <div class="segment-body">
          <div class="segment-speaker">${escapeHTML(segment.speaker)}
            ${linked.length ? `<em>${linked.length} 个字段出处</em>` : ''}
          </div>
          <p class="segment-text">${highlightHTML(segment.text, state.query)}</p>
        </div>
        ${linked.length ? `<button class="quote-btn" type="button" data-field-jump="${escapeHTML(linked[0].key)}">↑ 字段</button>` : ''}
      </div>`;
  }).join('');

  renderVersionBar(version);
  const start = version.segments[0]?.startMs || 0;
  const end = version.segments[version.segments.length - 1]?.endMs || 0;
  const historyPrefix = version.number !== state.call.currentVersion ? `历史版本 v${version.number} · 只读回查 · ` : '';
  el.transcriptFoot.textContent = `${historyPrefix}共 ${version.segments.length} 段 · ${formatClock(start)}–${formatClock(end)} · 原句位置可回查`;
  if (state.focusSegmentId) {
    requestAnimationFrame(() => {
      document.querySelector(`#segment-${CSS.escape(state.focusSegmentId)}`)
        ?.scrollIntoView({ behavior: 'smooth', block: 'center' });
    });
  }
}

function focusSegment(segmentId, fieldKey = null, versionNumber = null) {
  if (versionNumber) state.viewVersion = versionNumber;
  state.focusSegmentId = segmentId;
  state.focusFieldKey = fieldKey;
  renderTranscript();
  if (fieldKey) {
    window.setTimeout(() => {
      document.querySelector(`.field-card[data-key="${CSS.escape(fieldKey)}"]`)
        ?.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
    }, 80);
  }
}

function lockIcon(locked) {
  if (locked) {
    return '<svg viewBox="0 0 24 24" aria-hidden="true"><rect x="5" y="11" width="14" height="10" rx="2"></rect><path d="M8 11V7a4 4 0 0 1 8 0v4"></path></svg>';
  }
  return '<svg viewBox="0 0 24 24" aria-hidden="true"><rect x="5" y="11" width="14" height="10" rx="2"></rect><path d="M8 11V7a4 4 0 0 1 7.6-1.8"></path></svg>';
}

function renderFields() {
  if (!state.call) return;
  el.fieldList.innerHTML = state.call.fields.map((field) => {
    const missing = !field.value.trim();
    const editing = state.editingField === field.key;
    const sourceClass = missing ? 'empty' : field.source;
    const sourceText = missing ? '待提取' : field.source === 'manual' ? '人工修正' : 'AI 提取';
    const confidence = field.source === 'model' && field.confidence
      ? `置信度 ${Math.round(field.confidence * 100)}%`
      : '';
    const evidence = field.evidence;
    const focusClass = state.focusFieldKey === field.key ? 'focus-field' : '';
    return `
      <section class="field-card ${field.locked ? 'locked' : ''} ${editing ? 'editing' : ''} ${focusClass}"
        data-key="${escapeHTML(field.key)}">
        <div class="field-card-head">
          <span class="field-symbol">${escapeHTML(fieldSymbols[field.key] || '·')}</span>
          <span class="field-title">${escapeHTML(field.label)}</span>
          <span class="source-badge ${sourceClass}">${sourceText}</span>
          <span class="lock-badge ${field.locked ? 'locked' : 'unlocked'}">${field.locked ? '◉ 已锁定' : '○ 未锁定'}</span>
          <div class="field-actions">
            <button class="field-action ${field.locked ? 'locked' : ''}" type="button"
              data-lock-field="${escapeHTML(field.key)}" aria-pressed="${field.locked}"
              title="${field.locked ? '解锁字段' : '锁定字段'}">${lockIcon(field.locked)}</button>
            <button class="field-action" type="button" data-edit-field="${escapeHTML(field.key)}"
              title="编辑字段"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m4 20 4.5-1 10-10a2.8 2.8 0 0 0-4-4l-10 10L4 20Z"></path><path d="m13.5 6.5 4 4"></path></svg></button>
          </div>
        </div>
        <div class="field-body">
          ${editing ? `
            <div class="field-editor">
              <textarea data-field-editor="${escapeHTML(field.key)}" rows="3">${escapeHTML(field.value)}</textarea>
              <div class="editor-actions">
                <button class="btn btn-ghost" type="button" data-cancel-edit>取消</button>
                <button class="btn btn-primary" type="button" data-save-field="${escapeHTML(field.key)}">保存修正</button>
              </div>
            </div>` : `
            <p class="field-value ${missing ? 'missing' : ''}">${missing ? '未从当前转写中识别到内容' : highlightHTML(field.value, state.query)}</p>
            ${evidence ? `
              <button class="field-evidence" type="button"
                data-evidence-segment="${escapeHTML(evidence.segmentId)}"
                data-evidence-field="${escapeHTML(field.key)}"
                data-evidence-version="${evidence.version}"
                title="回到 v${evidence.version} 原句">
                <svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M9 18l6-6-6-6"></path></svg>
                <span>${escapeHTML(evidence.speaker)} · ${escapeHTML(evidence.quote)}</span>
                <time>${formatClock(evidence.startMs)}</time>
              </button>` : ''}
            <div class="field-meta">
              <span>${escapeHTML([confidence, `修订 ${field.revision}`, `v${evidence?.version || state.call.currentVersion}`].filter(Boolean).join(' · '))}</span>
              <span>${escapeHTML(field.updatedBy)} · ${escapeHTML(formatDate(field.updatedAt, true))}</span>
            </div>`}
        </div>
      </section>`;
  }).join('');
}

function renderHistory() {
  if (!state.call) return;
  if (!state.call.audit.length) {
    el.historyList.innerHTML = '<div class="empty-state"><p>暂无变更记录。</p></div>';
    return;
  }
  el.historyList.innerHTML = [...state.call.audit].reverse().map((entry) => `
    <div class="timeline-entry ${escapeHTML(entry.type)}">
      <span class="timeline-dot"></span>
      <div class="timeline-content">
        <p>${escapeHTML(entry.message)}</p>
        <div class="timeline-meta">
          <span>${escapeHTML(auditLabels[entry.type] || entry.type)}</span>
          ${entry.version ? `<span class="version-tag">v${entry.version}</span>` : ''}
          <time>${escapeHTML(formatDate(entry.at, true))}</time>
        </div>
      </div>
    </div>`).join('');
}

function setTab(tab) {
  state.activeTab = tab;
  document.querySelectorAll('.panel-tab').forEach((button) => {
    const active = button.dataset.tab === tab;
    button.classList.toggle('active', active);
    button.setAttribute('aria-selected', String(active));
  });
  el.fieldsView.hidden = tab !== 'fields';
  el.historyView.hidden = tab !== 'history';
}

function renderSearchResults() {
  if (!state.query) {
    el.searchResults.hidden = true;
    return;
  }
  el.searchResults.hidden = false;
  if (!state.searchHits.length) {
    el.searchResults.innerHTML = `<div class="search-empty">没有找到「${escapeHTML(state.query)}」<br><small>试试客户原话中的关键词</small></div>`;
    return;
  }
  const fields = state.searchHits.map((hit, index) => ({ hit, index })).filter((item) => item.hit.kind === 'field');
  const transcript = state.searchHits.map((hit, index) => ({ hit, index })).filter((item) => item.hit.kind === 'transcript');
  const group = (title, items) => items.length ? `
    <div class="search-group-title">${title}</div>
    ${items.map(({ hit, index }) => `
      <button class="search-hit" type="button" data-hit-index="${index}">
        <span class="hit-kind">${hit.kind === 'field' ? escapeHTML(fieldSymbols[hit.fieldKey] || '·') : '文'}</span>
        <span>
          <strong>${escapeHTML(hit.callTitle)}${hit.fieldLabel ? ` · ${escapeHTML(hit.fieldLabel)}` : ''}</strong>
          <p>${highlightHTML(truncate(hit.text, 90), state.query)}</p>
        </span>
        <time>${hit.kind === 'transcript' ? formatClock(hit.startMs) : `v${hit.version}`}</time>
      </button>`).join('')}` : '';
  el.searchResults.innerHTML = group('结构化字段', fields) + group('通话原文', transcript);
}

async function runSearch(rawQuery) {
  const query = rawQuery.trim();
  state.query = query;
  if (!query) {
    state.searchHits = [];
    renderSearchResults();
    renderTranscript();
    renderFields();
    return;
  }
  renderTranscript();
  renderFields();
  try {
    const payload = await api(`/api/search?q=${encodeURIComponent(query)}`);
    if (state.query !== query) return;
    state.searchHits = payload.hits || [];
    renderSearchResults();
  } catch (error) {
    toast(error.message, 'error');
  }
}

async function openSearchHit(index) {
  const hit = state.searchHits[index];
  if (!hit) return;
  state.query = hit.match;
  el.globalSearch.value = hit.match;
  el.searchResults.hidden = true;
  if (hit.callId !== state.selectedId) {
    await selectCall(hit.callId);
  }
  if (hit.kind === 'field' && hit.version) state.viewVersion = hit.version;
  state.focusFieldKey = hit.kind === 'field' ? hit.fieldKey : null;
  if (hit.kind === 'field') {
    setTab('fields');
    renderFields();
    window.setTimeout(() => {
      document.querySelector(`.field-card[data-key="${CSS.escape(hit.fieldKey)}"]`)
        ?.scrollIntoView({ behavior: 'smooth', block: 'center' });
    }, 30);
  }
  if (hit.segmentId) focusSegment(hit.segmentId, hit.fieldKey || null, hit.kind === 'field' ? hit.version : null);
}

function openModal(modal) {
  modal.hidden = false;
  const firstInput = modal.querySelector('input, textarea, button');
  window.setTimeout(() => firstInput?.focus(), 30);
}

function closeModal(modal) {
  modal.hidden = true;
}

function closeAllModals() {
  closeModal(el.newCallModal);
  closeModal(el.versionModal);
  el.searchResults.hidden = true;
}

function openVersionModal() {
  if (!state.call) return;
  const locked = state.call.fields.filter((field) => field.locked);
  const unlocked = state.call.fields.filter((field) => !field.locked);
  el.lockNotice.innerHTML = locked.length ? `
    <span>◉</span>
    <div><strong>${locked.length} 个锁定字段会被保留</strong>
    ${locked.map((field) => escapeHTML(field.label)).join('、')} 不会变化；其余 ${unlocked.length} 个未锁定字段将按新版转写重新提取。</div>` : `
    <span>○</span>
    <div><strong>当前没有锁定字段</strong>本次上传会重新提取全部 5 个字段。需要保留的内容请先回到字段卡片锁定。</div>`;
  el.versionImpact.textContent = `${unlocked.length} 个字段会更新 · ${locked.length} 个保留`;
  el.versionFilename.value = `通话转写-v${state.call.currentVersion + 1}.txt`;
  el.versionText.value = '';
  el.versionFile.value = '';
  openModal(el.versionModal);
}

async function saveField(key) {
  const editor = document.querySelector(`[data-field-editor="${CSS.escape(key)}"]`);
  if (!editor) return;
  const value = editor.value.trim();
  if (!value) {
    toast('字段内容不能为空', 'error');
    editor.focus();
    return;
  }
  try {
    state.call = await api(`/api/calls/${encodeURIComponent(state.call.id)}/fields/${encodeURIComponent(key)}`, {
      method: 'PATCH',
      body: JSON.stringify({ value }),
    });
    state.editingField = null;
    renderCall();
    syncCallSummary();
    toast('字段已修正，并标记为人工来源');
  } catch (error) {
    toast(error.message, 'error');
  }
}

async function toggleLock(key) {
  const field = state.call?.fields.find((item) => item.key === key);
  if (!field) return;
  try {
    state.call = await api(`/api/calls/${encodeURIComponent(state.call.id)}/fields/${encodeURIComponent(key)}/lock`, {
      method: 'PUT',
      body: JSON.stringify({ locked: !field.locked }),
    });
    if (state.editingField === key) state.editingField = null;
    renderCall();
    syncCallSummary();
    toast(field.locked ? `已解锁「${field.label}」` : `已锁定「${field.label}」，新版转写不会覆盖`);
  } catch (error) {
    toast(error.message, 'error');
  }
}

function bindEvents() {
  el.newCallBtn.addEventListener('click', () => {
    el.newCallForm.reset();
    openModal(el.newCallModal);
  });

  el.uploadVersionBtn.addEventListener('click', openVersionModal);

  el.refreshBtn.addEventListener('click', async () => {
    try {
      await loadCalls(false);
      if (state.selectedId) await selectCall(state.selectedId);
      toast('数据已刷新');
    } catch (error) {
      toast(error.message, 'error');
    }
  });

  el.callList.addEventListener('click', (event) => {
    const item = event.target.closest('[data-call-id]');
    if (item) selectCall(item.dataset.callId);
  });

  document.querySelectorAll('.filter-chip').forEach((button) => {
    button.addEventListener('click', () => {
      state.filter = button.dataset.filter;
      document.querySelectorAll('.filter-chip').forEach((chip) => chip.classList.toggle('active', chip === button));
      renderCallList();
    });
  });

  document.querySelectorAll('.panel-tab').forEach((button) => {
    button.addEventListener('click', () => setTab(button.dataset.tab));
  });

  el.transcriptList.addEventListener('click', (event) => {
    const jump = event.target.closest('[data-field-jump]');
    if (!jump) return;
    state.focusFieldKey = jump.dataset.fieldJump;
    setTab('fields');
    renderFields();
    document.querySelector(`.field-card[data-key="${CSS.escape(jump.dataset.fieldJump)}"]`)
      ?.scrollIntoView({ behavior: 'smooth', block: 'center' });
  });

  el.transcriptVersion.addEventListener('change', () => {
    state.viewVersion = Number(el.transcriptVersion.value);
    state.focusSegmentId = null;
    renderTranscript();
  });

  el.fieldList.addEventListener('click', (event) => {
    const edit = event.target.closest('[data-edit-field]');
    if (edit) {
      state.editingField = edit.dataset.editField;
      state.focusFieldKey = state.editingField;
      renderFields();
      const editor = document.querySelector(`[data-field-editor="${CSS.escape(state.editingField)}"]`);
      editor?.focus();
      editor?.setSelectionRange(editor.value.length, editor.value.length);
      return;
    }
    const save = event.target.closest('[data-save-field]');
    if (save) {
      saveField(save.dataset.saveField);
      return;
    }
    const cancel = event.target.closest('[data-cancel-edit]');
    if (cancel) {
      state.editingField = null;
      renderFields();
      return;
    }
    const lock = event.target.closest('[data-lock-field]');
    if (lock) {
      toggleLock(lock.dataset.lockField);
      return;
    }
    const evidence = event.target.closest('[data-evidence-segment]');
    if (evidence) {
      focusSegment(
        evidence.dataset.evidenceSegment,
        evidence.dataset.evidenceField,
        Number(evidence.dataset.evidenceVersion),
      );
    }
  });

  el.fieldList.addEventListener('keydown', (event) => {
    if (!event.target.matches('[data-field-editor]')) return;
    if ((event.metaKey || event.ctrlKey) && event.key === 'Enter') {
      event.preventDefault();
      saveField(event.target.dataset.fieldEditor);
    }
    if (event.key === 'Escape') {
      state.editingField = null;
      renderFields();
    }
  });

  el.globalSearch.addEventListener('input', () => {
    const value = el.globalSearch.value;
    window.clearTimeout(state.searchTimer);
    state.searchTimer = window.setTimeout(() => runSearch(value), 180);
  });

  el.globalSearch.addEventListener('focus', () => {
    if (state.query) {
      el.searchResults.hidden = false;
      renderSearchResults();
    }
  });

  el.globalSearch.addEventListener('keydown', (event) => {
    if (event.key === 'Escape') {
      el.searchResults.hidden = true;
      el.globalSearch.blur();
    }
    if (event.key === 'Enter' && state.searchHits.length) {
      event.preventDefault();
      openSearchHit(0);
    }
  });

  el.searchResults.addEventListener('click', (event) => {
    const result = event.target.closest('[data-hit-index]');
    if (result) openSearchHit(Number(result.dataset.hitIndex));
  });

  document.addEventListener('click', (event) => {
    if (!event.target.closest('#searchWrap')) el.searchResults.hidden = true;
  });

  document.addEventListener('keydown', (event) => {
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
      event.preventDefault();
      el.globalSearch.focus();
      el.globalSearch.select();
    }
    if (event.key === 'Escape') closeAllModals();
  });

  document.querySelectorAll('[data-close-modal]').forEach((button) => {
    button.addEventListener('click', () => closeModal(button.closest('.modal-layer')));
  });

  el.versionFile.addEventListener('change', async () => {
    const file = el.versionFile.files[0];
    if (!file) return;
    el.versionText.value = await file.text();
    el.versionFilename.value = file.name;
    toast(`已读取 ${file.name}`);
  });

  el.newCallForm.addEventListener('submit', async (event) => {
    event.preventDefault();
    const button = el.newCallForm.querySelector('[type="submit"]');
    const data = Object.fromEntries(new FormData(el.newCallForm).entries());
    setBusy(button, true, '正在提取…');
    try {
      const created = await api('/api/calls', { method: 'POST', body: JSON.stringify(data) });
      closeModal(el.newCallModal);
      el.newCallForm.reset();
      await loadCalls(false);
      await selectCall(created.id);
      toast('通话已创建，5 个字段已完成提取');
    } catch (error) {
      toast(error.message, 'error');
    } finally {
      setBusy(button, false);
    }
  });

  el.versionForm.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (!state.call) return;
    const data = Object.fromEntries(new FormData(el.versionForm).entries());
    setBusy(el.versionSubmit, true, '正在更新…');
    try {
      const result = await api(`/api/calls/${encodeURIComponent(state.call.id)}/versions`, {
        method: 'POST',
        body: JSON.stringify(data),
      });
      state.call = result.call;
      state.viewVersion = result.call.currentVersion;
      state.editingField = null;
      state.focusSegmentId = null;
      closeModal(el.versionModal);
      setTab('fields');
      renderCall();
      syncCallSummary();
      toast(`v${result.call.currentVersion} 已应用：更新 ${result.updated} 个字段，保留 ${result.preserved} 个锁定字段`);
    } catch (error) {
      toast(error.message, 'error');
    } finally {
      setBusy(el.versionSubmit, false);
    }
  });
}

async function init() {
  bindEvents();
  try {
    await loadCalls();
  } catch (error) {
    toast(`载入失败：${error.message}`, 'error');
  }
}

init();
