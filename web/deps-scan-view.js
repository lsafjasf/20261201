// Dependency export dialog, health scan dialog and task action menu.
(function () {
  'use strict';
  const { API, state, esc, TYPE_LABEL } = window.App;
  const $ = (id) => document.getElementById(id);
  const toast = (m, e) => window.App.dialogs.toast(m, e);

  async function openDeps() {
    await renderDeps();
    $('dlg-deps').showModal();
  }

  async function renderDeps() {
    const params = new URLSearchParams();
    const q = $('d-q').value.trim();
    const act = $('d-activity').value;
    if (q) params.set('q', q);
    if (act) params.set('activity', act);
    const data = await API.dependencies('?' + params.toString());
    const tbody = document.querySelector('#deps-table tbody');
    tbody.innerHTML = data.edges.map((e) => `
      <tr>
        <td>${esc(e.activity)}</td>
        <td>${esc(e.fromId)} · ${esc(e.fromTitle)}</td>
        <td>${esc(TYPE_LABEL[e.fromType] || e.fromType)}</td>
        <td>${esc(e.fromDate)}</td>
        <td>${esc(e.toId)} · ${esc(e.toTitle)}</td>
        <td>${esc(TYPE_LABEL[e.toType] || e.toType)}</td>
        <td>${esc(e.toDate)}</td>
        <td>${e.toLocked ? '🔒 是' : '否'}</td>
      </tr>`).join('') || '<tr><td colspan="8" class="muted">无匹配依赖</td></tr>';
    window.App._lastEdges = data.edges;
  }

  function download(filename, text, mime) {
    const blob = new Blob([text], { type: mime });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = filename;
    a.click();
    URL.revokeObjectURL(url);
  }

  function exportJSON() {
    download('dependencies.json',
      JSON.stringify({ exportedAt: new Date().toISOString(), edges: window.App._lastEdges }, null, 2),
      'application/json');
  }

  function exportCSV() {
    const header = ['activity', 'fromId', 'fromTitle', 'fromType', 'fromDate',
      'toId', 'toTitle', 'toType', 'toDate', 'toLocked'];
    const rows = (window.App._lastEdges || []).map((e) =>
      header.map((k) => `"${String(e[k]).replace(/"/g, '""')}"`).join(','));
    download('dependencies.csv', [header.join(','), ...rows].join('\n'), 'text/csv');
  }

  async function openScan() {
    const data = await API.scan();
    const body = $('scan-body');
    if (!data.warnings.length) {
      body.innerHTML = '<p class="muted">所有任务均满足依赖约束，无跨周移动告警。</p>';
    } else {
      body.innerHTML = data.warnings.map((w) => `
        <div class="sug ${w.locked ? 'locked' : ''}">
          <div class="s-head">
            <span>${esc(w.taskId)} · ${esc(w.title)}</span>
            ${w.locked ? '<span class="badge lock">🔒 锁定</span>' : ''}
            ${w.crossWeek ? '<span class="badge move">跨周移动</span>' : ''}
          </div>
          <div class="s-dates">当前 ${esc(w.currentDate)}
            ${w.earliestDate ? '· 最早可执行 ' + esc(w.earliestDate) : ''}
            ${w.blocking && w.blocking.length ? '· 前置 ' + esc(w.blocking.join(', ')) : ''}
          </div>
          <div class="s-reason">${esc(w.reason)}</div>
        </div>`).join('');
    }
    $('dlg-scan').showModal();
  }

  async function toggleLock(id) {
    const t = state.tasks.find((x) => x.id === id);
    const locked = !t.lockedDate;
    try {
      await API.setLock(id, locked, locked ? t.plannedDate : '');
      toast(locked ? '日期已人工锁定' : '已解除锁定');
      await window.App.reload();
    } catch (err) {
      toast(err.message, true);
    }
  }

  async function removeTask(id) {
    if (!window.confirm(`确认删除任务 ${id}？引用它的依赖会一并移除。`)) return;
    try {
      await API.deleteTask(id);
      toast('任务已删除');
      await window.App.reload();
    } catch (err) {
      toast(err.message, true);
    }
  }

  // Lightweight native action menu; keeps the frontend dependency-free.
  function openTaskMenu(id) {
    const t = state.tasks.find((x) => x.id === id);
    const action = window.prompt(
      `任务 ${id} · ${t.title}\n\n` +
      '输入操作编号：\n' +
      '1 = 编辑\n' +
      '2 = 模拟延期并查看重排建议\n' +
      (t.lockedDate ? '3 = 解除人工锁定\n' : '3 = 人工锁定当前日期\n') +
      '4 = 删除', '1');
    if (!action) return;
    switch (action.trim()) {
      case '1': window.App.dialogs.openEditor(id); break;
      case '2': window.App.dialogs.askDateAndPreview(id); break;
      case '3': toggleLock(id); break;
      case '4': removeTask(id); break;
      default: toast('未知操作', true);
    }
  }

  window.App.depsView = { openDeps, renderDeps, exportJSON, exportCSV, openScan, openTaskMenu };
})();
