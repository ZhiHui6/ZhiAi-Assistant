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
    } else {
      const check = el('button', 'todo-check');
      check.appendChild(svgIcon('i-check'));
      check.title = todo.done ? t('标记为未完成') : t('标记为完成');
      check.addEventListener('click', async () => {
        try {
          await Todos.toggle(todo.id, !todo.done);
          await load(true);
          onChanged && onChanged();
        } catch (err) {
          toast(t('操作失败'));
        }
      });
      row.appendChild(check);
    }

    const body = el('div', 'todo-body');
    const title = el('div', 'todo-title', todo.title);
    title.addEventListener('click', () => {
      if (batchMode) return;
      startEdit(row, todo);
    });

    const sub = el('div', 'todo-sub');
    const prio = el('i', 'prio p' + (todo.priority ?? 1));
    prio.title = [t('低优先级'), t('中优先级'), t('高优先级')][todo.priority] || '';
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
    if (todo.note) sub.appendChild(el('span', 'todo-note', todo.note.slice(0, 40)));

    body.appendChild(title);
    body.appendChild(sub);
    row.appendChild(body);

    if (!batchMode) {
      const actions = el('div', 'todo-actions');
      const editBtn = el('button', 'icon-btn sm');
      editBtn.appendChild(svgIcon('i-edit'));
      editBtn.title = t('编辑');
      editBtn.addEventListener('click', (e) => {
        e.stopPropagation();
        startEdit(row, todo);
      });
      actions.appendChild(editBtn);
      const delBtn = el('button', 'icon-btn sm');
      delBtn.appendChild(svgIcon('i-trash'));
      delBtn.title = t('删除');
      delBtn.addEventListener('click', async (e) => {
        e.stopPropagation();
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
      });
      actions.appendChild(delBtn);
      row.appendChild(actions);

      row.addEventListener('contextmenu', (e) => {
        e.preventDefault();
        openContextMenu(todo, e.clientX, e.clientY);
      });
    }
    return row;
  }

  function startEdit(row, todo) {
    const body = row.querySelector('.todo-body');
    if (!body) return;
    body.innerHTML = '';
    const form = el('div', 'todo-edit');
    const titleInput = el('input', 'todo-edit-input');
    titleInput.value = todo.title;
    const noteInput = el('input', 'todo-edit-input');
    noteInput.placeholder = t('备注');
    noteInput.value = todo.note || '';
    form.appendChild(titleInput);
    form.appendChild(noteInput);
    body.appendChild(form);
    titleInput.focus();
    titleInput.setSelectionRange(titleInput.value.length, titleInput.value.length);
    let done = false;
    const finish = async (commit) => {
      if (done) return;
      done = true;
      if (commit) {
        const patch = { title: titleInput.value.trim() };
        if (noteInput.value.trim() !== (todo.note || '')) patch.note = noteInput.value.trim();
        try {
          await Todos.update(todo.id, patch);
          onChanged && onChanged();
        } catch (err) {
          toast(t('保存失败'));
        }
      }
      await load(true);
    };
    titleInput.addEventListener('blur', () => finish(true));
    noteInput.addEventListener('blur', () => finish(true));
    form.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') {
        e.stopPropagation();
        finish(false);
      }
      if (e.key === 'Enter') {
        e.preventDefault();
        finish(true);
      }
    });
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

  function resetNewForm() {
    document.getElementById('todoNewTitle').value = '';
    document.getElementById('todoNewNote').value = '';
    newPrio = 1;
    newDue = null;
    newDueTime = null;
    newSubs = [];
    document.getElementById('todoNewDateInput').value = '';
    document.getElementById('todoNewTimeInput').value = '';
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
      const input = el('input', 'todo-edit-input');
      input.value = sub;
      input.placeholder = t('子任务');
      const del = el('button', 'icon-btn sm');
      del.appendChild(svgIcon('i-trash'));
      del.addEventListener('click', () => {
        newSubs.splice(idx, 1);
        renderNewSubs();
      });
      row.appendChild(input);
      row.appendChild(del);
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
    const input = {
      title,
      note,
      priority: newPrio,
      dueDate: newDue,
      dueTime: newDueTime,
      repeat,
      remind,
      subtasks: newSubs.map((s) => ({ title: s, done: false })),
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

    addCmd('i-edit', t('编辑'), () => startEdit(listEl.querySelector(`.todo[data-id="${todo.id}"]`), todo));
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
    addChip(t('今天'), { dueDate: todayStr() });
    addChip(t('明天'), { dueDate: todayStr(addDays(1)) });
    addChip(t('清除日期'), { clearDue: true });
    ctxMenu.appendChild(el('div', 'tmenu-sep'));
    addChip(t('低优先级'), { priority: 0 });
    addChip(t('中优先级'), { priority: 1 });
    addChip(t('高优先级'), { priority: 2 });
    ctxMenu.appendChild(el('div', 'tmenu-sep'));
    addCmd('i-trash', t('删除'), async () => {
      try {
        await Todos.remove(todo.id);
        await load(true);
        onChanged && onChanged();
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

  function addDays(n) {
    const d = new Date();
    d.setDate(d.getDate() + n);
    return d;
  }

  function nextMonday() {
    const d = new Date();
    const day = d.getDay();
    const diff = day === 0 ? 1 : 8 - day;
    d.setDate(d.getDate() + diff);
    return d;
  }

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
    if (chip.dataset.days !== undefined) newDue = todayStr(addDays(Number(chip.dataset.days)));
    else if (chip.dataset.nextmon) newDue = todayStr(nextMonday());
    [...document.getElementById('todoNewDate').querySelectorAll('.tmenu-chip')].forEach((c) => {
      c.classList.toggle('on', c === chip);
    });
  });
  document.getElementById('todoNewDateInput').addEventListener('change', (e) => {
    newDue = e.target.value || null;
  });
  document.getElementById('todoNewTimeInput').addEventListener('change', (e) => {
    newDueTime = e.target.value || null;
  });
  document.getElementById('todoNewSubInput').addEventListener('keydown', (e) => {
    if (e.key === 'Enter') {
      e.preventDefault();
      const value = e.target.value.trim();
      if (value) {
        newSubs.push(value);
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
  });
  window.addEventListener('resize', positionContextMenu);
  window.addEventListener('blur', closeContextMenu);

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
