// Modal dialogs: task editor, reschedule preview, dependency export, scan.
(function () {
  'use strict';
  const { API, state, esc, TYPE_LABEL, STATUS_LABEL, toISODate } = window.App;

  const $ = (id) => document.getElementById(id);

  function toast(msg, isErr) {
    const el = $('toast');
    el.textContent = msg;
    el.className = 'toast' + (isErr ? ' err' : '');
    el.hidden = false;
    clearTimeout(toast._t);
    toast._t = setTimeout(() => { el.hidden = true; }, 3200);
  }

  function fillSelect(sel, items, labelMap, placeholder) {
    sel.innerHTML = `<option value="">${placeholder}</option>` +
      items.map((v) => `<option value="${esc(v)}">${esc(labelMap[v] || v)}</option>`).join('');
  }

  function initFilters() {
    fillSelect($('f-type'), state.meta.types, TYPE_LABEL, '全部类型');
    fillSelect($('f-status'), state.meta.statuses, STATUS_LABEL, '全部状态');
    fillSelect($('f-activity'), state.meta.activities, {}, '全部活动');
    fillSelect($('d-activity'), state.meta.activities, {}, '全部活动');
    fillSelect($('t-type'), state.meta.types, TYPE_LABEL, '请选择');
    fillSelect($('t-status'), state.meta.statuses, STATUS_LABEL, '请选择');
    const dlAct = $('dl-activities');
    const dlOwn = $('dl-owners');
    dlAct.innerHTML = state.meta.activities.map((a) => `<option value="${esc(a)}">`).join('');
    dlOwn.innerHTML = state.meta.owners.map((a) => `<option value="${esc(a)}">`).join('');
  }

  function openEditor(id) {
    const t = id ? state.tasks.find((x) => x.id === id) : null;
    $('dlg-title').textContent = t ? `编辑任务 ${t.id}` : '新建任务';
    $('t-id').value = t ? t.id : '';
    $('t-title').value = t ? t.title : '';
    $('t-type').value = t ? t.type : (state.meta.types[0] || '');
    $('t-status').value = t ? t.status : 'planned';
    $('t-activity').value = t ? t.activity : '';
    $('t-owner').value = t ? t.owner : '';
    $('t-channel').value = t ? t.channel : '';
    $('t-date').value = t ? t.plannedDate : toISODate(new Date());
    $('t-tags').value = t ? (t.tags || []).join(', ') : '';
    $('t-note').value = t ? t.note : '';
    $('t-error').hidden = true;

    const deps = $('t-deps');
    deps.innerHTML = state.tasks
      .filter((x) => !t || x.id !== t.id)
      .map((x) => `<option value="${esc(x.id)}">${esc(x.id)} · ${esc(x.title)}</option>`)
      .join('');
    if (t) Array.from(deps.options).forEach((o) => {
      o.selected = t.dependencies.includes(o.value);
    });
    $('dlg-task').showModal();
  }

  async function saveEditor() {
    const id = $('t-id').value;
    const body = {
      title: $('t-title').value.trim(),
      type: $('t-type').value,
      status: $('t-status').value,
      activity: $('t-activity').value.trim(),
      owner: $('t-owner').value.trim(),
      channel: $('t-channel').value.trim(),
      plannedDate: $('t-date').value,
      tags: $('t-tags').value.split(',').map((s) => s.trim()).filter(Boolean),
      note: $('t-note').value.trim(),
      dependencies: Array.from($('t-deps').selectedOptions).map((o) => o.value),
    };
    try {
      if (id) {
        await API.updateTask(id, body);
        toast('任务已更新');
      } else {
        await API.createTask(body);
        toast('任务已创建');
      }
      $('dlg-task').close();
      await window.App.reload();
    } catch (err) {
      const e = $('t-error');
      e.textContent = err.message;
      e.hidden = false;
    }
  }

  async function askDateAndPreview(id) {
    const t = state.tasks.find((x) => x.id === id);
    const date = window.prompt(`模拟「${t.title}」延期到哪一天？(YYYY-MM-DD)`, t.lockedDate || t.plannedDate);
    if (!date) return;
    if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) {
      toast('日期格式应为 YYYY-MM-DD', true);
      return;
    }
    try {
      const result = await API.preview(id, date);
      showPreview(id, date, result);
    } catch (err) {
      toast(err.message, true);
    }
  }

  function showPreview(id, date, result) {
    const all = [...result.changes, ...result.blocked];
    $('pv-summary').textContent = all.length
      ? `将 ${id} 移至 ${date}，共影响 ${result.changes.length} 个可重排任务、${result.blocked.length} 个锁定任务。`
      : `将 ${id} 移至 ${date} 不会影响后续任务。`;
    const box = $('pv-changes');
    box.innerHTML = all.map((c) => `
      <div class="sug ${c.locked ? 'locked' : ''} ${c.conflict ? 'conflict' : ''}">
        <div class="s-head">
          <span>${esc(c.taskId)} · ${esc(c.title)}</span>
          ${c.locked ? '<span class="badge lock">🔒 人工锁定</span>' : ''}
          ${c.conflict ? '<span class="badge" style="background:#fee2e2;color:#991b1b">同日冲突</span>' : ''}
        </div>
        <div class="s-dates">当前 ${esc(c.currentDate)} → 建议 <b>${esc(c.suggestedDate)}</b>
          ${c.crossWeek ? '<span class="badge move">跨周</span>' : ''}</div>
        <div class="s-reason">${esc(c.reason)}</div>
        <div class="tags"><span class="muted">前置: ${esc(c.blocking.join(', '))}</span></div>
      </div>`).join('') || '<p class="muted">无需重排。</p>';
    $('pv-apply').onclick = async () => {
      try {
        const r = await API.applyReschedule(id, date);
        $('dlg-preview').close();
        toast(`已应用 ${r.applied.length} 项，锁定跳过 ${r.skippedLocked.length} 项`);
        await window.App.reload();
      } catch (err) {
        toast(err.message, true);
      }
    };
    $('dlg-preview').showModal();
  }

  window.App.dialogs = { toast, initFilters, openEditor, saveEditor, askDateAndPreview };
})();
