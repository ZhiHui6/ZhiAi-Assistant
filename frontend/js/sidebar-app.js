import { App, Calendar, WindowSvc, closeContextMenu, onEvent, toast } from './api.js';
import { initClock } from './clock.js';
import { createCalendar } from './calendar.js';
import { createMemos } from './memos.js';
import { createTodos } from './todos.js';
import { createShelf } from './shelf.js';
import { createLaunch } from './launch.js';
import { createTimers } from './timers.js';
import { createShutdown } from './shutdown.js';
import { createUsage } from './usage.js';
import { createBattery } from './battery.js';
import { setPrefs, pref } from './prefs.js';
import { captureStatic, dataText, getLocale, onLocaleChange, setLocale, t, tp } from './strings.js';

captureStatic();
setLocale(await App.locale().catch(() => 'zh-CN'));

const initialSettings = await App.getSettings().catch(() => null);
setPrefs(initialSettings);

const sidebarRoot = document.getElementById('sidebarRoot');
const panel = document.getElementById('panel');
const tabsEl = document.getElementById('tabs');
const pinBtn = document.getElementById('btnPin');
const settingsBtn = document.getElementById('btnSettings');
const settingsDot = document.getElementById('settingsDot');
const collapseBtn = document.getElementById('btnCollapse');
const edgeMark = document.getElementById('edgeMark');
const launchDock = document.getElementById('launchDock');
const shelfView = document.getElementById('view-shelf');
const appListEl = document.getElementById('launchList');
let launchGridCols = 5;

function updateLaunchCells() {
  if (!appListEl || !launchDock) return;
  const width = appListEl.clientWidth || 0;
  if (width <= 0) return;
  const cellW = Math.max(30, (width - (launchGridCols - 1) * 6) / launchGridCols);
  launchDock.style.setProperty('--launch-cell-w', cellW + 'px');
}

if (typeof ResizeObserver !== 'undefined' && appListEl) {
  new ResizeObserver(updateLaunchCells).observe(appListEl);
}
window.addEventListener('resize', updateLaunchCells);

const BATTERY_TICK_MS = 15000;

const TAB_IDS = ['memos', 'todos', 'shelf', 'timers', 'shutdown', 'usage', 'battery'];
let activeTab = 'memos';
let hiddenTabs = new Set();
let pinned = false;
let peekSetting = 6;
let windowDpi = 96;
let markTimer = null;
let idleMode = '';

const clock = initClock();

let todayDay = null;

function applyTodaySuffix() {
  if (!todayDay) return;
  const text = todayDay.kind === 'festival' || todayDay.kind === 'jieqi'
    ? dataText(todayDay.label)
    : dataText('农历' + todayDay.lunar);
  clock.setSuffix(text);
}

Calendar.today()
  .then((day) => {
    todayDay = day || null;
    applyTodaySuffix();
  })
  .catch(() => {});

const calendar = createCalendar({
  onSelect(dateStr) {
    todos.setDate(dateStr);
    if (dateStr) switchTab('todos');
  },
});

const memos = createMemos();

const todos = createTodos({
  onChanged() {
    calendar.refresh();
  },
});

const shelf = createShelf({ onChanged() {} });

const launcher = createLaunch();

const timers = createTimers();
const shutdown = createShutdown();
const usage = createUsage();
const battery = createBattery();

let pendingUpdateVersion = '';

function renderUpdateNotice(info) {
  if (!info || !info.latest || !info.hasUpdate) return;
  pendingUpdateVersion = info.latest;
  settingsDot.hidden = false;
  settingsBtn.title = tp('发现新版本 v{v}，点击查看', { v: info.latest });
}

function clearUpdateNotice() {
  pendingUpdateVersion = '';
  settingsDot.hidden = true;
  settingsBtn.title = t('设置');
}

onEvent('update:available', renderUpdateNotice);
App.updateNotice()
  .then((info) => {
    if (info) renderUpdateNotice(info);
  })
  .catch(() => {});

onLocaleChange(() => {
  applyTodaySuffix();
  clock.refresh();
  calendar.refresh();
  memos.refresh();
  todos.refresh();
  shelf.refresh();
  launcher.refresh();
  timers.refresh();
  shutdown.refresh();
  usage.refresh();
  if (pendingUpdateVersion) {
    settingsBtn.title = tp('发现新版本 v{v}，点击查看', { v: pendingUpdateVersion });
  }
  syncPinButton();
});

function syncPinButton() {
  pinBtn.classList.toggle('active', pinned);
  pinBtn.title = pinned ? t('恢复自动隐藏') : t('临时保持展开（取消/重启后恢复自动隐藏）');
}

function hexToRgb(hex) {
  const match = /^#?([0-9a-f]{6})$/i.exec(String(hex || ''));
  if (!match) return [10, 12, 17];
  const n = parseInt(match[1], 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

function applyAppearance(s) {
  if (!s) return;
  if (typeof s.opacity === 'number') {
    document.documentElement.style.setProperty('--tint-alpha', String(s.opacity));
  }
  if (typeof s.background === 'string') {
    document.documentElement.style.setProperty('--bg-rgb', hexToRgb(s.background).join(', '));
  }
  clock.set12h(!!s.clock12);
  const calendarCard = document.getElementById('calendarCard');
  if (calendarCard) calendarCard.hidden = s.showCalendar === false;
  if (launchDock) launchDock.hidden = !!s.hideLaunch;
  usage.setHiddenPlatforms(s.hiddenUsagePlatforms);
  usage.setProgressMode(s.usageProgressMode);
  if (calendar) calendar.setShowDetails(!s.hideCalendarFestivals);

  const cols = Math.max(3, Math.min(8, Number(s.launchColumns) || 5));
  const rows = Math.max(1, Math.min(3, Number(s.launchRows) || 1));
  const icon = Math.max(24, Math.min(40, Number(s.launchIconSize) || 32));
  const hideNames = !!s.hideLaunchNames;
  const cell = icon + (hideNames ? 14 : 25);
  launchGridCols = cols;
  launchDock.classList.toggle('hide-names', hideNames);
  launchDock.classList.remove('rows-1', 'rows-2', 'rows-3');
  launchDock.classList.add('rows-' + rows);
  launchDock.style.setProperty('--launch-icon', icon + 'px');
  launchDock.style.setProperty('--launch-cell', cell + 'px');
  updateLaunchCells();
  panel.classList.toggle('edge-left', s.edge === 'left');
  sidebarRoot.classList.toggle('edge-left', s.edge === 'left');
  sidebarRoot.classList.toggle('no-motion', !s.animations);
  document.body.classList.toggle('no-motion', !s.animations);
  collapseBtn.hidden = !!s.edgeEnabled;
  pinBtn.hidden = !s.edgeEnabled;
  if (typeof s.peek === 'number') peekSetting = s.peek;
  updatePeekVar();
  applyShelfView(s);
  applyTabVisibility(s);
}

function visibleTabIds() {
  return TAB_IDS.filter((id) => !hiddenTabs.has(id));
}

function applyTabVisibility(s) {
  const raw = s && Array.isArray(s.hiddenTabs) ? s.hiddenTabs : [];
  const hidden = new Set(raw.filter((id) => TAB_IDS.includes(id)));
  if (hidden.size >= TAB_IDS.length) hidden.clear();
  hiddenTabs = hidden;
  document.querySelectorAll('#tabs .tab').forEach((tab) => {
    tab.hidden = hiddenTabs.has(tab.dataset.tab);
  });
  if (hiddenTabs.has(activeTab)) {
    switchTab(visibleTabIds()[0] || 'memos');
    refreshTab(activeTab);
  }
}

const SHELF_SCALES = {
  compact: { cell: 48, icon: 24 },
  normal: { cell: 62, icon: 32 },
  large: { cell: 86, icon: 46 },
};

function applyShelfView(s) {
  const shelf = SHELF_SCALES[s.shelfScale] || SHELF_SCALES.normal;
  const mount = SHELF_SCALES[s.mountScale] || SHELF_SCALES.normal;
  document.documentElement.style.setProperty('--shelf-cell', shelf.cell + 'px');
  document.documentElement.style.setProperty('--shelf-icon', shelf.icon + 'px');
  document.documentElement.style.setProperty('--mount-cell', mount.cell + 'px');
  document.documentElement.style.setProperty('--mount-icon', mount.icon + 'px');
  sidebarRoot.classList.toggle('shelf-view-list', s.shelfView === 'list');
  sidebarRoot.classList.toggle('mount-view-grid', s.mountView === 'grid');
}

function updatePeekVar() {
  const value = Number(peekSetting);
  const visible = value >= 24 && value <= 40 ? value : 30;
  document.documentElement.style.setProperty('--peek-css', visible + 'px');
}

function applyWindowState(info) {
  if (!info) return;
  if (info.dpi) windowDpi = info.dpi;
  updatePeekVar();
  const manual = info.state === 'manual-idle';
  const auto = info.state === 'edge-idle';
  const closed = manual || auto;
  const left = info.edge === 'left';
  panel.classList.toggle('closed-right', closed && !left);
  panel.classList.toggle('closed-left', closed && left);
  panel.classList.toggle('edge-left', left);
  sidebarRoot.classList.toggle('edge-left', left);
  edgeMark.classList.toggle('manual', manual);
  edgeMark.classList.toggle('auto', auto);
  edgeMark.querySelector('use').setAttribute('href', left ? '#i-right' : '#i-left');

  const mode = manual ? 'manual' : auto ? 'auto' : '';
  if (mode === idleMode) return;
  idleMode = mode;
  if (markTimer) {
    clearTimeout(markTimer);
    markTimer = null;
  }
  edgeMark.hidden = true;
  if (!mode) return;
  const delay = sidebarRoot.classList.contains('no-motion') ? 0 : 220;
  markTimer = setTimeout(() => {
    edgeMark.hidden = false;
    markTimer = null;
  }, delay);
}

edgeMark.addEventListener('click', () => {
  if (!edgeMark.classList.contains('manual')) return;
  edgeMark.hidden = true;
  WindowSvc.reveal('').catch(() => {});
});

function commitActiveEditor() {
  const active = document.activeElement;
  if (active && (active.tagName === 'TEXTAREA' || active.tagName === 'INPUT')) {
    active.blur();
  }
}

function switchTab(tab) {
  if (!TAB_IDS.includes(tab) || hiddenTabs.has(tab)) {
    tab = visibleTabIds()[0] || 'memos';
  }
  commitActiveEditor();
  activeTab = tab;
  document.querySelectorAll('.tab').forEach((t) => t.classList.toggle('active', t.dataset.tab === tab));
  document.querySelectorAll('.view').forEach((v) => {
    v.classList.toggle('active', v.id === 'view-' + tab);
  });
}

tabsEl.addEventListener('click', (e) => {
  const tab = e.target.closest('.tab');
  if (tab) switchTab(tab.dataset.tab);
});

settingsBtn.addEventListener('click', () => {
  if (pendingUpdateVersion) {
    App.showSettingsPage('update').catch(() => toast(t('无法打开设置窗口')));
    return;
  }
  App.openSettingsWindow().catch(() => toast(t('无法打开设置窗口')));
});

collapseBtn.addEventListener('click', () => {
  WindowSvc.collapse().catch(() => {});
});

pinBtn.addEventListener('click', async () => {
  try {
    pinned = await WindowSvc.togglePin();
    syncPinButton();
  } catch (err) {
    toast(t('操作失败'));
  }
});

document.addEventListener(
  'mousedown',
  () => {
    WindowSvc.activate().catch(() => {});
  },
  true,
);

document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape') {
    const menu = document.querySelector('.ctx-menu');
    if (menu) {
      closeContextMenu();
      return;
    }
    const active = document.activeElement;
    if (active && active.tagName === 'TEXTAREA' && active.value) {
      return;
    }
    if (active && active.tagName === 'TEXTAREA') active.blur();
  }
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault();
    switchTab('memos');
    const search = document.getElementById('memoSearch');
    if (search) search.focus();
  }
});

onEvent('state:changed', (info) => {
  if (!info) return;
  applyWindowState(info);
  pinned = !!info.pinned;
  syncPinButton();
});

onEvent('panel:shown', (payload) => {
  clock.refresh();
  setTimeout(() => reportLayout('shown'), 120);
  const view = payload && payload.view;
  if (view) switchTab(view);
  if (activeTab === 'todos') todos.refresh();
  if (activeTab === 'memos') memos.refresh();
  if (activeTab === 'shelf') shelf.refresh();
  if (activeTab === 'timers') timers.refresh();
  if (activeTab === 'shutdown') shutdown.refresh();
  if (activeTab === 'usage') usage.refresh();
  if (activeTab === 'battery') battery.activate();
  calendar.refresh();
});

onEvent('settings:changed', (s) => {
  const prevHidePreview = pref('hideMemoPreview', false);
  setPrefs(s);
  if (pref('hideMemoPreview', false) !== prevHidePreview) memos.refresh();
  battery.applySettings();
  applyAppearance(s);
  if (s && s.language) {
    App.locale()
      .then((loc) => {
        if (loc !== getLocale()) setLocale(loc);
      })
      .catch(() => {});
  }
  if (s && !s.edgeEnabled && pinned) {
    pinned = false;
    WindowSvc.setPinned(false).catch(() => {});
    syncPinButton();
  }
});
onEvent('settings:preview', applyAppearance);

onEvent('monitors:changed', () => {
  calendar.refresh();
});

onEvent('calendar:holidays', () => {
  calendar.refresh();
});

async function handleFileDrop(x, y, paths) {
  if (!paths || !paths.length) return;
  const memoId = hoverMemoId;
  hoverMemoId = '';
  if (memoId) {
    const card = document.querySelector(`#memoList .memo[data-memo-id="${memoId}"]`);
    if (card) card.classList.remove('memo-drop-target');
    await memos.addPaths(memoId, paths);
    return;
  }
  const target = document.elementFromPoint(x, y);
  const memoCard = target && target.closest('#memoList .memo[data-memo-id]');
  if (memoCard) {
    memoCard.classList.remove('memo-drop-target');
    await memos.addPaths(memoCard.dataset.memoId, paths);
    return;
  }
  const inLaunch = target && target.closest('#launchDock');
  if (inLaunch) {
    await launcher.handleDrop(x, y, paths);
    return;
  }

  switchTab('shelf');
  await shelf.handleDrop(x, y, paths);
}

if (window.runtime && typeof window.runtime.OnFileDrop === 'function') {
  window.runtime.OnFileDrop((x, y, paths) => {
    handleFileDrop(x, y, paths);
  }, true);
} else {
  onEvent('wails:file-drop', (data) => {
    if (data) handleFileDrop(data.x, data.y, data.paths);
  });
}

function isFileDrag(e) {
  return !!e.dataTransfer && Array.from(e.dataTransfer.types || []).indexOf('Files') !== -1;
}

let hoverMemoId = '';
let shelfSwitchTimer = null;

function clearFileDropTargets() {
  document.body.classList.remove('file-drag-mount', 'file-drag-shelf', 'file-drag-memo');
  document.querySelectorAll('.shelf-group.file-drop-target').forEach((el) => {
    el.classList.remove('file-drop-target');
  });
  document.querySelectorAll('.memo-drop-target').forEach((el) => {
    el.classList.remove('memo-drop-target');
  });
}

window.addEventListener('dragover', (e) => {
  if (!isFileDrag(e)) return;
  const first = document.elementFromPoint(e.clientX, e.clientY);
  const inLaunch = !!first && !!first.closest('#launchDock');
  const memoCard = first && first.closest('#memoList .memo[data-memo-id]');
  hoverMemoId = memoCard ? memoCard.dataset.memoId : '';
  if (!inLaunch && !memoCard && !shelfView.classList.contains('active')) {
    if (!shelfSwitchTimer) {
      shelfSwitchTimer = setTimeout(() => {
        shelfSwitchTimer = null;
        if (hoverMemoId || shelfView.classList.contains('active')) return;
        switchTab('shelf');
      }, 450);
    }
  } else if (shelfSwitchTimer) {
    clearTimeout(shelfSwitchTimer);
    shelfSwitchTimer = null;
  }
  const target = document.elementFromPoint(e.clientX, e.clientY);
  const inMount = !!target && !!target.closest('.mount-section');
  const inShelf = !!target && !!target.closest('.shelf-section');
  const groupEl = inShelf ? target.closest('.shelf-group') : null;
  const multiGroup = inShelf && document.querySelectorAll('.shelf-section .shelf-group').length > 1;
  document.body.classList.toggle('file-drag-mount', inMount);
  document.body.classList.toggle('file-drag-shelf', inShelf && !groupEl && !multiGroup);
  document.querySelectorAll('.shelf-group.file-drop-target').forEach((el) => {
    if (el !== groupEl) el.classList.remove('file-drop-target');
  });
  if (groupEl) groupEl.classList.add('file-drop-target');
  document.querySelectorAll('.memo-drop-target').forEach((el) => {
    if (el !== memoCard) el.classList.remove('memo-drop-target');
  });
  if (memoCard) memoCard.classList.add('memo-drop-target');
  document.body.classList.toggle('file-drag-memo', !!memoCard);
  launchDock.classList.toggle('drag-over', inLaunch);
});

window.addEventListener('dragleave', (e) => {
  if (!e.relatedTarget) {
    hoverMemoId = '';
    if (shelfSwitchTimer) {
      clearTimeout(shelfSwitchTimer);
      shelfSwitchTimer = null;
    }
    launchDock.classList.remove('drag-over');
    clearFileDropTargets();
  }
});

window.addEventListener('drop', () => {
  launchDock.classList.remove('drag-over');
  clearFileDropTargets();
});

applyAppearance(initialSettings);

WindowSvc.getInfo()
  .then((info) => {
    applyWindowState(info);
    pinned = !!info.pinned;
    syncPinButton();
  })
  .catch(() => {});

function reportLayout(tag) {
  if (!window.__debug) return;
  try {
    const rects = {};
    document
      .querySelectorAll('.tab, #todoInput, #memoSearch, #btnPin, #btnSettings, #btnCollapse')
      .forEach((node, i) => {
        const r = node.getBoundingClientRect();
        if (r.width === 0 && r.height === 0) return;
        const key = (node.id || node.dataset.tab || node.className) + '#' + i;
        rects[key] = [Math.round(r.left), Math.round(r.top), Math.round(r.width), Math.round(r.height)];
      });
    App.debugLog(tag + ' ' + JSON.stringify({ dpr: window.devicePixelRatio, w: innerWidth, h: innerHeight, rects }));
  } catch (err) {
  }
}

App.isDebug()
  .then((v) => {
    window.__debug = !!v;
    if (window.__debug) setTimeout(() => reportLayout('ready'), 300);
  })
  .catch(() => {});

function refreshTab(tab) {
  if (tab === 'shelf') shelf.refresh();
  if (tab === 'todos') todos.refresh();
  if (tab === 'memos') memos.refresh();
  if (tab === 'timers') timers.refresh();
  if (tab === 'shutdown') shutdown.refresh();
  if (tab === 'usage') usage.refresh();
  if (tab === 'battery') battery.activate();
}

TAB_IDS.forEach((tab) => {
  document.querySelector(`.tab[data-tab="${tab}"]`).addEventListener('click', () => {
    if (activeTab === tab) return;
    refreshTab(tab);
  });
});

setInterval(() => {
  if (activeTab === 'battery' && !idleMode) battery.tick();
}, BATTERY_TICK_MS);

