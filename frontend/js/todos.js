import { Todos, el, svgIcon, todayStr, toast, onEvent } from './api.js';
import { t, tp } from './strings.js';
import { enhanceSelect, refreshSelect } from './select.js';

export function createTodos({ onChanged }) {
  const searchEl = document.getElementById('todoSearch');
  const priorityEl = document.getElementById('todoPriorityFilter');
  const repeatEl = document.getElementById('todoNewRepeat');
  const remindEl = document.getElementById('todoNewRemind');
  const listEl = document.getElementById('todoList');
  const scopesEl = document.getElementById('todoScopes');
  const dateChip = document.getElementById('dateChip');
  const newPanel = document.getElementById('todoNewPanel');
  const newBtn = document.getElementById('todoNewBtn');
  const batchBtn = document.getElementById('todoBatchBtn');
  const batchBar = document.getElementById('todoBatchBar');
  const batchCountEl = document.getElementById('todoBatchCount');
  const ctxMenu = document.getElementById('todoCtxMenu');
  const dateInput = document.getElementById('todoNewDateInput');
  const timeInput = document.getElementById('todoNewTimeInput');
  const dateBtn = document.getElementById('todoNewDateBtn');
  const timeBtn = document.getElementById('todoNewTimeBtn');
  const dateLabel = document.getElementById('todoNewDateLabel');
  const timeLabel = document.getElementById('todoNewTimeLabel');
  const datePop = el('div', 'date-picker-pop');
  datePop.hidden = true;
  document.body.appendChild(datePop);
  let pickerKind = '';
  let pickerYear = new Date().getFullYear();
  let pickerMonth = new Date().getMonth();

  enhanceSelect(priorityEl);
  enhanceSelect(repeatEl);
  enhanceSelect(remindEl);

  let scope = 'today';
  let dateFilter = null;
  let keyword = '';
  let priorityFilter = '';
  let items = [];
  let stats = null;
  let loadSeq = 0;
  let doneLimit = 50;
  let batchMode = false;
  const selected = new Set();
  let dragId = '';

  const REPEAT_LABELS = { daily: '每天', weekly: '每周', monthly: '每月', weekday: '每个工作日' };

  function repeatLabel(kind) {
    return REPEAT_LABELS[kind] ? t(REPEAT_LABELS[kind]) : '';
  }

  function remindLabel(minutes) {
    if (minutes === undefined || minutes === null) return '';
    return minutes === 0 ? t('准时提醒') : tp('提前 {n} 分钟', { n: minutes });
  }

  function currentFilter() {
    if (dateFilter) return { scope: 'date', date: dateFilter, limit: 0 };
    if (scope === 'done') return { scope, date: '', limit: doneLimit };
    return { scope, date: '', limit: 0 };
  }

  function applyScope(next) {
    scope = next;
    dateFilter = null;
    doneLimit = 50;
    dateChip.hidden = true;
    scopesEl.scrollLeft = 0;
    [...scopesEl.querySelectorAll('.chip')].forEach((c) => {
      if (c.id !== 'dateChip') c.classList.toggle('active', c.dataset.scope === scope);
    });
  }

  async function load(keepScroll) {
    const seq = ++loadSeq;
    const top = keepScroll ? listEl.scrollTop : 0;
    const [listRes, statsRes] = await Promise.allSettled([Todos.list(currentFilter()), Todos.stats()]);
    if (seq !== loadSeq) return;
    items = listRes.status === 'fulfilled' ? listRes.value : [];
    if (statsRes.status === 'fulfilled') stats = statsRes.value;
    render();
    renderCounts();
    renderMore();
    listEl.scrollTop = top;
  }

  function filteredItems(list) {
    const needle = keyword.trim().toLowerCase();
    return list.filter((todo) => {
      if (priorityFilter !== '' && (todo.priority ?? 1) !== Number(priorityFilter)) return false;
      if (!needle) return true;
      return [todo.title, todo.note].some((value) => (value || '').toLowerCase().includes(needle));
    });
  }

  function renderMore() {
    if (dateFilter || scope !== 'done' || !items.length || !stats || stats.done <= items.length) return;
    const more = el('button', 'todo-more', tp('显示更早的 {n} 条', { n: stats.done - items.length }));
    more.addEventListener('click', () => {
      doneLimit += 50;
      load(true);
    });
    listEl.appendChild(more);
  }

  function renderCounts() {
    const values = stats
      ? {
          today: stats.today + stats.todayDone,
          week: stats.week,
          month: stats.month,
          overdue: stats.overdue,
          open: stats.open,
          done: stats.done,
        }
      : {};
    scopesEl.querySelectorAll('.chip[data-scope]').forEach((chip) => {
      const count = chip.querySelector('.chip-count');
      if (!count) return;
      const value = values[chip.dataset.scope];
      count.textContent = value ? String(value) : '';
      if (chip.dataset.scope === 'open') {
        chip.classList.toggle('alert', stats && stats.overdue > 0);
      }
    });
  }

  function render() {
    listEl.innerHTML = '';
    const shown = filteredItems(items);
    if (!shown.length) {
      const messages = {
        today: t('今天没有到期的待办\n添加一条开始吧'),
        week: t('本周暂无待办'),
        month: t('本月暂无待办'),
        overdue: t('没有逾期的待办'),
        open: t('没有未完成的待办'),
        done: t('还没有完成的待办'),
        date: t('这天没有安排'),
      };
      listEl.appendChild(el('div', 'empty', messages[dateFilter ? 'date' : scope] || t('暂无待办')));
      return;
    }
    shown.forEach((todo) => listEl.appendChild(todoRow(todo)));
  }

  function revealItem(id) {
    const row = listEl.querySelector(`.todo[data-id="${id}"]`);
    if (!row) return;
    row.scrollIntoView({ block: 'nearest' });
    row.classList.add('flash');
    setTimeout(() => row.classList.remove('flash'), 1200);
  }

  function formatDue(dateStr) {
    const d = new Date(dateStr + 'T00:00:00');
    const today = todayStr();
    if (dateStr === today) return t('今天');
    const tomorrow = new Date();
    tomorrow.setDate(tomorrow.getDate() + 1);
    if (dateStr === todayStr(tomorrow)) return t('明天');
    return `${d.getMonth() + 1}/${d.getDate()}`;
  }

  function todoRow(todo) {
    const row = el('div', 'todo');
    row.dataset.id = todo.id;
    if (todo.done) row.classList.add('done');
    if (batchMode) row.classList.add('selectable');
    if (selected.has(todo.id)) row.classList.add('selected');

    if (batchMode) {
      const pick = el('button', 'todo-pick');
      pick.appendChild(svgIcon('i-check'));
      pick.addEventListener('click', (e) => {
        e.stopPropagation();
        toggleSelect(todo.id);
      });
      row.appendChild(pick);
    }

    const body = el('div', 'todo-body');
    const title = el('div', 'todo-title', todo.title);
    title.addEventListener('click', () => {
      if (batchMode) return;
      openEditForm(todo);
    });

    const sub = el('div', 'todo-sub');
    const prioLabel = [t('低优先级'), t('中优先级'), t('高优先级')][todo.priority ?? 1] || '';
    const prio = el('span', 'todo-prio');
    prio.appendChild(el('i', 'prio p' + (todo.priority ?? 1)));
    prio.appendChild(el('span', '', prioLabel));
    prio.title = prioLabel;
    sub.appendChild(prio);
    if (todo.dueDate) {
      const due = el('span', 'due', formatDue(todo.dueDate) + (todo.dueTime ? ' ' + todo.dueTime : ''));
      const today = todayStr();
      if (!todo.done && todo.dueDate < today) due.classList.add('overdue');
      else if (todo.dueDate === today) due.classList.add('today');
      sub.appendChild(due);
    }
    if (todo.repeat) {
      const flag = el('span', 'todo-flag');
      flag.appendChild(svgIcon('i-refresh', 'icon'));
      flag.appendChild(el('span', '', repeatLabel(todo.repeat)));
      flag.title = repeatLabel(todo.repeat);
      sub.appendChild(flag);
    }
    if (todo.remind !== undefined && todo.remind !== null) {
      const flag = el('span', 'todo-flag');
      flag.appendChild(svgIcon('i-bell', 'icon'));
      flag.title = remindLabel(todo.remind);
      sub.appendChild(flag);
    }
    if (todo.subtasks && todo.subtasks.length) {
      const doneCount = todo.subtasks.filter((item) => item.done).length;
      const flag = el('span', 'todo-flag', `${doneCount}/${todo.subtasks.length}`);
      flag.title = t('子任务');
      sub.appendChild(flag);
    }
    if (todo.note) sub.appendChild(el('span', 'todo-note', `[${todo.note.slice(0, 40)}]`));

    body.appendChild(title);
    body.appendChild(sub);
    row.appendChild(body);

    if (!batchMode) {
      row.addEventListener('contextmenu', (e) => {
        e.preventDefault();
        openContextMenu(todo, e.clientX, e.clientY);
      });
    }
    return row;
  }

  function toggleSelect(id) {
    if (selected.has(id)) selected.delete(id);
    else selected.add(id);
    render();
    updateBatchCount();
  }

  function updateBatchCount() {
    batchCountEl.textContent = t('已选 {n} 项', { n: selected.size });
  }

  function enterBatch() {
    batchMode = true;
    selected.clear();
    batchBar.hidden = false;
    batchBtn.classList.add('active');
    render();
    updateBatchCount();
  }

  function exitBatch() {
    batchMode = false;
    selected.clear();
    batchBar.hidden = true;
    batchBtn.classList.remove('active');
    render();
  }

  async function batchAction(kind) {
    const ids = [...selected];
    if (!ids.length) return;
    try {
      if (kind === 'done') await Todos.batchDone(ids, true);
      else if (kind === 'undone') await Todos.batchDone(ids, false);
      else if (kind === 'delete') await Todos.batchDelete(ids);
      else if (kind === 'due') {
        const date = document.getElementById('todoBatchDate').value;
        if (date) await Todos.batchDue(ids, date);
      }
      await load(true);
      onChanged && onChanged();
      exitBatch();
    } catch (err) {
      toast(t('操作失败'));
    }
  }

  // ---- 新建表单 ----
  let newPrio = 1;
  let newDue = null;
  let newDueTime = null;
  let newSubs = [];
  let editingId = null;

  function resetNewForm() {
    document.getElementById('todoNewTitle').value = '';
    document.getElementById('todoNewNote').value = '';
    newPrio = 1;
    newDue = null;
    newDueTime = null;
    newSubs = [];
    editingId = null;
    document.getElementById('todoNewSave').textContent = t('保存');
    document.getElementById('todoNewDateInput').value = '';
    document.getElementById('todoNewTimeInput').value = '';
    updateDateLabels();
    repeatEl.value = '';
    refreshSelect(repeatEl);
    remindEl.value = '';
    refreshSelect(remindEl);
    [...document.getElementById('todoNewPrio').querySelectorAll('.tmenu-chip')].forEach((c) => {
      c.classList.toggle('on', Number(c.dataset.p) === newPrio);
    });
    renderNewSubs();
  }

  function renderNewSubs() {
    const box = document.getElementById('todoNewSubList');
    box.innerHTML = '';
    newSubs.forEach((sub, idx) => {
      const row = el('div', 'todo-sub-edit-row');
      const check = el('input', 'todo-sub-check');
      check.type = 'checkbox';
      check.checked = !!sub.done;
      check.addEventListener('change', () => {
        sub.done = check.checked;
      });
      const input = el('input', 'todo-edit-input');
      input.value = sub.title;
      input.placeholder = t('子任务');
      input.addEventListener('input', () => {
        sub.title = input.value;
      });
      const del = el('button', 'icon-btn sm');
      del.appendChild(svgIcon('i-trash'));
      del.addEventListener('click', () => {
        newSubs.splice(idx, 1);
        renderNewSubs();
      });
      row.append(check, input, del);
      box.appendChild(row);
    });
  }

  function openNewForm() {
    resetNewForm();
    newPanel.hidden = false;
    newBtn.classList.add('active');
    newBtn.setAttribute('aria-expanded', 'true');
    document.getElementById('todoNewTitle').focus();
  }

  function closeNewForm() {
    newPanel.hidden = true;
    newBtn.classList.remove('active');
    newBtn.setAttribute('aria-expanded', 'false');
  }

  function openEditForm(todo) {
    resetNewForm();
    editingId = todo.id;
    document.getElementById('todoNewTitle').value = todo.title;
    document.getElementById('todoNewNote').value = todo.note || '';
    newPrio = todo.priority ?? 1;
    newDue = todo.dueDate || null;
    newDueTime = todo.dueTime || null;
    dateInput.value = newDue || '';
    timeInput.value = newDueTime || '';
    updateDateLabels();
    repeatEl.value = todo.repeat || '';
    refreshSelect(repeatEl);
    remindEl.value = todo.remind === null || todo.remind === undefined ? '' : String(todo.remind);
    refreshSelect(remindEl);
    newSubs = (todo.subtasks || []).map((s) => ({ id: s.id, title: s.title, done: !!s.done }));
    renderNewSubs();
    [...document.getElementById('todoNewPrio').querySelectorAll('.tmenu-chip')].forEach((c) => {
      c.classList.toggle('on', Number(c.dataset.p) === newPrio);
    });
    newPanel.hidden = false;
    newBtn.classList.add('active');
    newBtn.setAttribute('aria-expanded', 'true');
    document.getElementById('todoNewTitle').focus();
  }

  async function saveNew() {
    const title = document.getElementById('todoNewTitle').value.trim();
    if (!title) {
      document.getElementById('todoNewTitle').focus();
      return;
    }
    const note = document.getElementById('todoNewNote').value.trim();
    const repeat = document.getElementById('todoNewRepeat').value;
    const remindSel = document.getElementById('todoNewRemind').value;
    const remind = remindSel ? Number(remindSel) : null;
    const subtasks = newSubs
      .map((s) => ({ id: s.id, title: s.title.trim(), done: !!s.done }))
      .filter((s) => s.title);
    if (editingId) {
      const patch = { title, note, priority: newPrio, repeat, subtasks };
      if (newDue) patch.dueDate = newDue;
      else patch.clearDue = true;
      if (newDueTime) patch.dueTime = newDueTime;
      else patch.clearDueTime = true;
      if (remind !== null) patch.remind = remind;
      else patch.clearRemind = true;
      try {
        await Todos.update(editingId, patch);
        closeNewForm();
        await load(true);
        revealItem(editingId);
        onChanged && onChanged();
      } catch (err) {
        toast(t('保存失败'));
      }
      return;
    }
    const input = {
      title,
      note,
      priority: newPrio,
      dueDate: newDue,
      dueTime: newDueTime,
      repeat,
      remind,
      subtasks: subtasks.map((s) => ({ title: s.title, done: false })),
    };
    try {
      const created = await Todos.create(input);
      closeNewForm();
      if (!dateFilter && (scope === 'overdue' || scope === 'done')) applyScope('today');
      await load(true);
      revealItem(created.id);
      onChanged && onChanged();
    } catch (err) {
      toast(t('添加失败'));
    }
  }

  // ---- 右键菜单 ----
  let ctxX = 0;
  let ctxY = 0;

  function closeContextMenu() {
    if (ctxMenu) ctxMenu.hidden = true;
  }

  function positionContextMenu() {
    if (!ctxMenu || ctxMenu.hidden) return;
    const rect = ctxMenu.getBoundingClientRect();
    let left = ctxX;
    let top = ctxY;
    if (left + rect.width > window.innerWidth - 4) left = Math.max(4, window.innerWidth - rect.width - 4);
    if (top + rect.height > window.innerHeight - 4) top = Math.max(4, window.innerHeight - rect.height - 4);
    ctxMenu.style.left = left + 'px';
    ctxMenu.style.top = top + 'px';
  }

  function openContextMenu(todo, x, y) {
    ctxX = x;
    ctxY = y;
    ctxMenu.innerHTML = '';
    const addCmd = (icon, label, action, danger) => {
      const btn = el('button', danger ? 'tmenu-item danger' : 'tmenu-item');
      btn.appendChild(svgIcon(icon, 'icon'));
      btn.appendChild(el('span', '', label));
      btn.addEventListener('click', () => {
        closeContextMenu();
        action();
      });
      ctxMenu.appendChild(btn);
    };
    const addChip = (label, patch) => {
      const chipBtn = el('button', 'tmenu-chip');
      chipBtn.appendChild(el('span', '', label));
      chipBtn.addEventListener('click', () => {
        closeContextMenu();
        patchTodo(todo.id, patch);
      });
      ctxMenu.appendChild(chipBtn);
    };

    addCmd('i-edit', t('编辑'), () => openEditForm(todo));
    addCmd('i-check', todo.done ? t('标记为未完成') : t('标记为完成'), async () => {
      try {
        await Todos.toggle(todo.id, !todo.done);
        await load(true);
        onChanged && onChanged();
      } catch (err) {
        toast(t('操作失败'));
      }
    });
    ctxMenu.appendChild(el('div', 'tmenu-sep'));
    addChip(t('清除日期'), { clearDue: true });
    ctxMenu.appendChild(el('div', 'tmenu-sep'));
    addCmd('i-trash', t('删除'), async () => {
      try {
        await Todos.remove(todo.id);
        await load(true);
        onChanged && onChanged();
        toast(tp('已删除「{title}」', { title: todo.title.slice(0, 12) }), {
          action: t('撤销'),
          duration: 4200,
          onAction: async () => {
            try {
              await Todos.restore(todo);
              await load(true);
              onChanged && onChanged();
            } catch (err) {
              toast(t('撤销失败'));
            }
          },
        });
      } catch (err) {
        toast(t('删除失败'));
      }
    }, true);
    ctxMenu.hidden = false;
    positionContextMenu();
  }

  async function patchTodo(id, patch) {
    try {
      await Todos.update(id, patch);
      await load(true);
      onChanged && onChanged();
    } catch (err) {
      toast(t('操作失败'));
    }
  }

  function updateDateLabels() {
    dateLabel.textContent = dateInput.value ? dateInput.value.slice(5).replace('-', '/') : t('日期');
    timeLabel.textContent = timeInput.value || t('时间');
    dateBtn.classList.toggle('has-value', !!dateInput.value);
    timeBtn.classList.toggle('has-value', !!timeInput.value);
  }

  function closePicker() {
    pickerKind = '';
    datePop.hidden = true;
  }

  function positionPicker(anchor) {
    datePop.hidden = false;
    const rect = anchor.getBoundingClientRect();
    const pop = datePop.getBoundingClientRect();
    let left = rect.left;
    let top = rect.bottom + 4;
    if (left + pop.width > window.innerWidth - 4) left = Math.max(4, window.innerWidth - pop.width - 4);
    if (top + pop.height > window.innerHeight - 4) top = Math.max(4, rect.top - pop.height - 4);
    datePop.style.left = left + 'px';
    datePop.style.top = top + 'px';
  }

  function setHiddenValue(input, value) {
    input.value = value;
    input.dispatchEvent(new Event('change', { bubbles: true }));
    if (input === dateInput) {
      document.querySelectorAll('#todoNewDate .tmenu-chip').forEach((c) => c.classList.remove('on'));
    }
    updateDateLabels();
  }

  function footButton(label, onClick) {
    const btn = el('button', '', label);
    btn.type = 'button';
    btn.addEventListener('click', (e) => {
      e.stopPropagation();
      onClick();
    });
    return btn;
  }

  function renderDatePicker() {
    datePop.innerHTML = '';
    const head = el('div', 'date-pick-head');
    const prev = el('button', 'date-pick-nav');
    prev.type = 'button';
    prev.appendChild(svgIcon('i-left'));
    prev.addEventListener('click', (e) => {
      e.stopPropagation();
      const d = new Date(pickerYear, pickerMonth - 1, 1);
      pickerYear = d.getFullYear();
      pickerMonth = d.getMonth();
      renderDatePicker();
    });
    const title = el('span', 'date-pick-title', tp('{y}年{m}月', { y: pickerYear, m: pickerMonth + 1 }));
    const next = el('button', 'date-pick-nav');
    next.type = 'button';
    next.appendChild(svgIcon('i-right'));
    next.addEventListener('click', (e) => {
      e.stopPropagation();
      const d = new Date(pickerYear, pickerMonth + 1, 1);
      pickerYear = d.getFullYear();
      pickerMonth = d.getMonth();
      renderDatePicker();
    });
    head.append(prev, title, next);
    datePop.appendChild(head);

    const week = el('div', 'date-pick-week');
    ['一', '二', '三', '四', '五', '六', '日'].forEach((label) => week.appendChild(el('span', '', label)));
    datePop.appendChild(week);

    const grid = el('div', 'date-pick-grid');
    const firstWeekday = (new Date(pickerYear, pickerMonth, 1).getDay() + 6) % 7;
    const daysInMonth = new Date(pickerYear, pickerMonth + 1, 0).getDate();
    const totalCells = Math.ceil((firstWeekday + daysInMonth) / 7) * 7;
    const todayKey = todayStr();
    for (let i = 0; i < totalCells; i++) {
      const dayNum = i - firstWeekday + 1;
      const inMonth = dayNum >= 1 && dayNum <= daysInMonth;
      const dateObj = new Date(pickerYear, pickerMonth, dayNum);
      const key = todayStr(dateObj);
      const day = el('button', 'date-pick-day', String(dateObj.getDate()));
      day.type = 'button';
      if (!inMonth) day.classList.add('other');
      if (key === todayKey) day.classList.add('today');
      if (key === dateInput.value) day.classList.add('selected');
      day.addEventListener('click', (e) => {
        e.stopPropagation();
        setHiddenValue(dateInput, key);
        closePicker();
      });
      grid.appendChild(day);
    }
    datePop.appendChild(grid);

    const foot = el('div', 'date-pick-foot');
    foot.appendChild(footButton(t('清除'), () => {
      setHiddenValue(dateInput, '');
      document.querySelectorAll('#todoNewDate .tmenu-chip').forEach((c) => c.classList.remove('on'));
      closePicker();
    }));
    foot.appendChild(footButton(t('今天'), () => {
      setHiddenValue(dateInput, todayStr());
      closePicker();
    }));
    datePop.appendChild(foot);
  }

  function renderTimePicker() {
    datePop.innerHTML = '';
    const parts = (timeInput.value || '').split(':');
    const hour = el('input', 'date-pick-num');
    hour.type = 'number';
    hour.min = '0';
    hour.max = '23';
    hour.value = String(Math.max(0, Math.min(23, Number(parts[0]) || 0)));
    const minute = el('input', 'date-pick-num');
    minute.type = 'number';
    minute.min = '0';
    minute.max = '59';
    minute.value = String(Math.max(0, Math.min(59, Number(parts[1]) || 0)));
    const wrap = el('div', 'date-pick-time');
    wrap.append(hour, el('span', 'date-pick-colon', ':'), minute);
    datePop.appendChild(wrap);

    const apply = () => {
      const h = Math.max(0, Math.min(23, Number(hour.value) || 0));
      const m = Math.max(0, Math.min(59, Number(minute.value) || 0));
      setHiddenValue(timeInput, String(h).padStart(2, '0') + ':' + String(m).padStart(2, '0'));
      closePicker();
    };
    [hour, minute].forEach((input) => input.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') apply();
    }));

    const foot = el('div', 'date-pick-foot');
    foot.appendChild(footButton(t('清除'), () => {
      setHiddenValue(timeInput, '');
      closePicker();
    }));
    foot.appendChild(footButton(t('完成'), apply));
    datePop.appendChild(foot);
  }

  function openPicker(kind, anchor) {
    if (pickerKind === kind && !datePop.hidden) {
      closePicker();
      return;
    }
    pickerKind = kind;
    if (kind === 'date') {
      const base = dateInput.value ? new Date(dateInput.value + 'T00:00:00') : new Date();
      pickerYear = base.getFullYear();
      pickerMonth = base.getMonth();
      renderDatePicker();
    } else {
      renderTimePicker();
    }
    positionPicker(anchor);
  }

  updateDateLabels();

  // ---- 事件绑定 ----
  newBtn.addEventListener('click', () => {
    if (newPanel.hidden) openNewForm();
    else closeNewForm();
  });
  document.getElementById('todoNewCancel').addEventListener('click', closeNewForm);
  document.getElementById('todoNewSave').addEventListener('click', saveNew);
  document.getElementById('todoNewTitle').addEventListener('keydown', (e) => {
    if (e.key === 'Enter') {
      e.preventDefault();
      saveNew();
    }
  });
  document.getElementById('todoNewPrio').addEventListener('click', (e) => {
    const chip = e.target.closest('.tmenu-chip');
    if (!chip) return;
    newPrio = Number(chip.dataset.p);
    [...document.getElementById('todoNewPrio').querySelectorAll('.tmenu-chip')].forEach((c) => {
      c.classList.toggle('on', c === chip);
    });
  });
  document.getElementById('todoNewDate').addEventListener('click', (e) => {
    const chip = e.target.closest('.tmenu-chip');
    if (!chip) return;
    newDue = todayStr();
    dateInput.value = newDue;
    updateDateLabels();
    [...document.getElementById('todoNewDate').querySelectorAll('.tmenu-chip')].forEach((c) => {
      c.classList.toggle('on', c === chip);
    });
  });
  dateBtn.addEventListener('click', (e) => {
    e.stopPropagation();
    openPicker('date', dateBtn);
  });
  timeBtn.addEventListener('click', (e) => {
    e.stopPropagation();
    openPicker('time', timeBtn);
  });
  dateInput.addEventListener('change', (e) => {
    newDue = e.target.value || null;
    updateDateLabels();
  });
  timeInput.addEventListener('change', (e) => {
    newDueTime = e.target.value || null;
    updateDateLabels();
  });
  document.getElementById('todoNewSubInput').addEventListener('keydown', (e) => {
    if (e.key === 'Enter') {
      e.preventDefault();
      const value = e.target.value.trim();
      if (value) {
        newSubs.push({ id: '', title: value, done: false });
        e.target.value = '';
        renderNewSubs();
      }
    }
  });

  batchBtn.addEventListener('click', () => {
    if (batchMode) exitBatch();
    else enterBatch();
  });
  document.getElementById('todoBatchExit').addEventListener('click', exitBatch);
  batchBar.querySelectorAll('.todo-batch-btn').forEach((btn) => {
    btn.addEventListener('click', () => batchAction(btn.dataset.batch));
  });

  searchEl.addEventListener('input', () => {
    keyword = searchEl.value;
    render();
  });
  priorityEl.addEventListener('change', () => {
    priorityFilter = priorityEl.value;
    render();
  });

  scopesEl.addEventListener('click', (e) => {
    const chip = e.target.closest('.chip');
    if (!chip || !chip.dataset.scope || chip.id === 'dateChip') return;
    applyScope(chip.dataset.scope);
    load();
  });

  document.addEventListener('click', (e) => {
    if (ctxMenu && !ctxMenu.hidden && !ctxMenu.contains(e.target)) closeContextMenu();
    if (!datePop.hidden && !datePop.contains(e.target) && !e.target.closest('.todo-date-btn')) closePicker();
  });
  window.addEventListener('resize', () => {
    positionContextMenu();
    closePicker();
  });
  window.addEventListener('blur', () => {
    closeContextMenu();
    closePicker();
  });

  load();

  return {
    refresh: load,
    focusInput: () => document.getElementById('todoNewTitle').focus(),
    setDate(dateStr) {
      if (dateStr) {
        dateFilter = dateStr;
        dateChip.hidden = false;
        dateChip.textContent = `${dateStr.slice(5)} ×`;
        [...scopesEl.querySelectorAll('.chip')].forEach((c) => c.classList.remove('active'));
      } else {
        applyScope(scope);
      }
      load();
    },
  };
}
