// Bootstrap: state loading, global events and view switching.
(function () {
  'use strict';
  const { API, state, toISODate } = window.App;
  const $ = (id) => document.getElementById(id);

  async function reload() {
    const [tasks, meta] = await Promise.all([API.listTasks(), API.meta()]);
    state.tasks = tasks.tasks;
    state.meta = meta;
    window.App.dialogs.initFilters();
    restoreFilterValues();
    window.App.calendarView.render();
  }
  window.App.reload = reload;
  window.App.openTaskMenu = (id) => window.App.depsView.openTaskMenu(id);

  function restoreFilterValues() {
    const f = state.filters;
    $('f-type').value = f.type;
    $('f-status').value = f.status;
    $('f-activity').value = f.activity;
    $('f-locked').value = f.locked;
  }

  function bindFilters() {
    let timer;
    const apply = () => {
      state.filters = {
        q: $('f-q').value,
        type: $('f-type').value,
        status: $('f-status').value,
        activity: $('f-activity').value,
        locked: $('f-locked').value,
        from: $('f-from').value,
        to: $('f-to').value,
      };
      window.App.calendarView.render();
    };
    $('f-q').addEventListener('input', () => {
      clearTimeout(timer);
      timer = setTimeout(apply, 200);
    });
    ['f-type', 'f-status', 'f-activity', 'f-locked', 'f-from', 'f-to']
      .forEach((id) => $(id).addEventListener('change', apply));
    $('f-clear').addEventListener('click', () => {
      ['f-q', 'f-from', 'f-to'].forEach((id) => { $(id).value = ''; });
      ['f-type', 'f-status', 'f-activity', 'f-locked'].forEach((id) => { $(id).value = ''; });
      apply();
    });
  }

  function bindWeekNav() {
    const shift = (n) => {
      const d = new Date(state.weekStart);
      d.setDate(d.getDate() + n * 7);
      state.weekStart = d;
      window.App.calendarView.render();
    };
    $('wk-prev').addEventListener('click', () => shift(-1));
    $('wk-next').addEventListener('click', () => shift(1));
    $('wk-today').addEventListener('click', () => {
      state.weekStart = window.App.startOfWeek(new Date());
      window.App.calendarView.render();
    });
  }

  function bindTabs() {
    document.querySelectorAll('.tab').forEach((tab) => {
      tab.addEventListener('click', () => {
        document.querySelectorAll('.tab').forEach((t) => t.classList.remove('active'));
        tab.classList.add('active');
        const name = tab.dataset.tab;
        $('view-calendar').classList.toggle('hidden', name !== 'calendar');
        $('view-list').classList.toggle('hidden', name !== 'list');
      });
    });
  }

  function bindDialogs() {
    $('btn-new').addEventListener('click', () => window.App.dialogs.openEditor(null));
    $('t-save').addEventListener('click', (e) => {
      e.preventDefault();
      window.App.dialogs.saveEditor();
    });
    $('btn-deps').addEventListener('click', () => window.App.depsView.openDeps());
    $('btn-scan').addEventListener('click', () => window.App.depsView.openScan());
    $('d-q').addEventListener('input', debounce(() => window.App.depsView.renderDeps()));
    $('d-activity').addEventListener('change', () => window.App.depsView.renderDeps());
    $('d-export').addEventListener('click', () => window.App.depsView.exportJSON());
    $('d-export-csv').addEventListener('click', () => window.App.depsView.exportCSV());
  }

  function debounce(fn) {
    let t;
    return () => { clearTimeout(t); t = setTimeout(fn, 200); };
  }

  function bindDatalistRefresh() {
    // Ensure filter dropdowns stay in sync after edits.
    document.addEventListener('close', (e) => {
      if (e.target.id === 'dlg-task') reload().catch(console.error);
    });
  }

  async function init() {
    bindFilters();
    bindWeekNav();
    bindTabs();
    bindDialogs();
    bindDatalistRefresh();
    try {
      await reload();
      console.log('content calendar ready, week starting', toISODate(state.weekStart));
    } catch (err) {
      window.App.dialogs.toast('加载失败: ' + err.message, true);
    }
  }

  document.addEventListener('DOMContentLoaded', init);
})();
