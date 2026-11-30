// Calendar grid and task table rendering.
(function () {
  'use strict';
  const { state, toISODate, parseISO, addDays, esc, TYPE_LABEL, STATUS_LABEL } = window.App;

  const DOW = ['周一', '周二', '周三', '周四', '周五', '周六', '周日'];

  function filteredTasks() {
    const f = state.filters;
    const q = f.q.trim().toLowerCase();
    return state.tasks.filter((t) => {
      if (f.type && t.type !== f.type) return false;
      if (f.status && t.status !== f.status) return false;
      if (f.activity && t.activity !== f.activity) return false;
      if (f.locked === 'true' && !t.lockedDate) return false;
      if (f.locked === 'false' && t.lockedDate) return false;
      if (f.from && t.plannedDate < f.from) return false;
      if (f.to && t.plannedDate > f.to) return false;
      if (q) {
        const hay = [t.id, t.title, t.activity, t.owner, t.channel, t.note,
          (t.tags || []).join(' ')].join(' ').toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }

  function isoWeekLabel(d) {
    const date = new Date(Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()));
    const day = (date.getUTCDay() + 6) % 7;
    date.setUTCDate(date.getUTCDate() - day + 3);
    const firstThursday = new Date(Date.UTC(date.getUTCFullYear(), 0, 4));
    const fday = (firstThursday.getUTCDay() + 6) % 7;
    firstThursday.setUTCDate(firstThursday.getUTCDate() - fday + 3);
    const week = 1 + Math.round((date - firstThursday) / (7 * 864e5));
    return `${date.getUTCFullYear()} 第 ${week} 周`;
  }

  function renderCalendar() {
    const cal = document.getElementById('calendar');
    const ws = state.weekStart;
    const todayISO = toISODate(new Date());
    const end = addDays(ws, 6);
    document.getElementById('wk-label').textContent =
      `${toISODate(ws)} ~ ${toISODate(end)} · ${isoWeekLabel(ws)}`;

    const tasks = filteredTasks();
    document.getElementById('wk-count').textContent = `本周显示 ${tasks.length} 个任务`;
    const byDate = {};
    tasks.forEach((t) => {
      const key = t.lockedDate || t.plannedDate;
      (byDate[key] ||= []).push(t);
    });

    cal.innerHTML = '';
    for (let i = 0; i < 7; i++) {
      const d = addDays(ws, i);
      const iso = toISODate(d);
      const cell = document.createElement('div');
      cell.className = 'day' + (iso === todayISO ? ' today' : '');
      const movedHere = (byDate[iso] || []).some((t) => t.originalDate && t.originalDate !== t.plannedDate);
      cell.innerHTML = `
        <div class="day-head">
          <span class="dow">${DOW[i]}</span>
          <span class="dom">${d.getDate()}</span>
        </div>
        ${movedHere ? '<span class="week-tag">含跨周移动任务</span>' : ''}`;
      (byDate[iso] || []).forEach((t) => cell.appendChild(chip(t)));
      cal.appendChild(cell);
    }
  }

  function chip(t) {
    const el = document.createElement('div');
    const moved = t.originalDate && t.originalDate !== t.plannedDate;
    el.className = ['chip', `t-${t.type}`,
      t.lockedDate ? 'locked' : '', t.status === 'delayed' ? 'delayed' : '',
      t.status === 'done' ? 'done' : '', moved ? 'moved' : ''].join(' ');
    el.innerHTML = `
      <div class="c-title">
        <span>${esc(t.title)}</span>
        ${t.lockedDate ? '<span class="badge lock">🔒锁定</span>' : ''}
        ${moved ? '<span class="badge move">已移动</span>' : ''}
      </div>
      <div class="c-meta">
        ${esc(t.id)} · ${esc(TYPE_LABEL[t.type] || t.type)}
        ${t.activity ? ' · ' + esc(t.activity) : ''}
        ${t.owner ? ' · ' + esc(t.owner) : ''}
      </div>`;
    el.addEventListener('click', () => window.App.openTaskMenu(t.id));
    return el;
  }

  function renderList() {
    const tbody = document.querySelector('#task-table tbody');
    const tasks = filteredTasks();
    tbody.innerHTML = tasks.map((t) => {
      const moved = t.originalDate && t.originalDate !== t.plannedDate;
      const deps = (t.dependencies || []).map((d) => esc(d)).join(', ') || '—';
      return `<tr>
        <td>${esc(t.id)}</td>
        <td>${esc(t.title)}</td>
        <td>${esc(TYPE_LABEL[t.type] || t.type)}</td>
        <td>${esc(t.activity)}</td>
        <td>${esc(t.owner)}</td>
        <td><span class="pill ${t.status}">${esc(STATUS_LABEL[t.status] || t.status)}</span></td>
        <td>${esc(t.lockedDate || t.plannedDate)}${t.lockedDate ? ' 🔒' : ''}</td>
        <td>${esc(t.originalDate)}${moved ? ' <span class="badge move">跨周</span>' : ''}</td>
        <td>${t.lockedDate ? '是' : '否'}</td>
        <td>${deps}</td>
        <td><div class="row-actions">
          <button class="btn btn-mini" data-act="menu" data-id="${esc(t.id)}">操作</button>
        </div></td>
      </tr>`;
    }).join('');
    tbody.querySelectorAll('button[data-act="menu"]').forEach((b) =>
      b.addEventListener('click', () => window.App.openTaskMenu(b.dataset.id)));
  }

  function render() {
    renderCalendar();
    renderList();
  }

  window.App.calendarView = { render, filteredTasks, isoWeekLabel, parseISO };
})();
