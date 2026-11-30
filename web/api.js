// Thin fetch wrapper and shared client state.
(function () {
  'use strict';

  async function request(method, url, body) {
    const opts = { method, headers: {} };
    if (body !== undefined) {
      opts.headers['Content-Type'] = 'application/json';
      opts.body = JSON.stringify(body);
    }
    const res = await fetch(url, opts);
    if (res.status === 204) return null;
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      throw new Error(data.error || ('请求失败: ' + res.status));
    }
    return data;
  }

  const API = {
    listTasks: (params = '') => request('GET', '/api/tasks' + params),
    createTask: (body) => request('POST', '/api/tasks', body),
    updateTask: (id, body) => request('PUT', '/api/tasks/' + id, body),
    deleteTask: (id) => request('DELETE', '/api/tasks/' + id),
    setLock: (id, locked, date) =>
      request('POST', `/api/tasks/${id}/lock`, { locked, date }),
    preview: (taskId, date) =>
      request('POST', '/api/schedule/preview', { taskId, date }),
    applyReschedule: (taskId, date) =>
      request('POST', '/api/schedule/apply', { taskId, date }),
    scan: () => request('GET', '/api/schedule/scan'),
    dependencies: (params = '') =>
      request('GET', '/api/dependencies' + params),
    meta: () => request('GET', '/api/meta'),
  };

  const state = {
    tasks: [],
    meta: { types: [], statuses: [], activities: [], owners: [] },
    weekStart: startOfWeek(new Date()),
    filters: { q: '', type: '', status: '', activity: '', locked: '', from: '', to: '' },
  };

  function startOfWeek(d) {
    const x = new Date(d);
    x.setHours(0, 0, 0, 0);
    const day = (x.getDay() + 6) % 7; // Monday = 0
    x.setDate(x.getDate() - day);
    return x;
  }

  function toISODate(d) {
    const y = d.getFullYear();
    const m = String(d.getMonth() + 1).padStart(2, '0');
    const day = String(d.getDate()).padStart(2, '0');
    return `${y}-${m}-${day}`;
  }

  function parseISO(s) {
    const [y, m, d] = s.split('-').map(Number);
    return new Date(y, m - 1, d);
  }

  function addDays(d, n) {
    const x = new Date(d);
    x.setDate(x.getDate() + n);
    return x;
  }

  function esc(s) {
    return String(s ?? '').replace(/[&<>"']/g, (c) => ({
      '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
    }[c]));
  }

  const TYPE_LABEL = {
    asset: '素材', approval: '审批', campaign: '活动', publishing: '发布',
  };
  const STATUS_LABEL = {
    planned: '计划中', in_progress: '进行中', delayed: '已延期', done: '已完成',
  };

  window.App = {
    API, state, startOfWeek, toISODate, parseISO, addDays, esc,
    TYPE_LABEL, STATUS_LABEL,
  };
})();
