import { Battery, el, onEvent, toast } from './api.js';
import { pref } from './prefs.js';
import { onLocaleChange, t, tp } from './strings.js';

const ROLE = { keyboard: '键盘', mouse: '鼠标' };
const CONNECTION = { bluetooth: '蓝牙', '2.4g': '2.4G', usb: 'USB' };
const BOOST_MS = 120000;
const ALERT_RING_LIMIT = 60000;
const PREVIEW_ALERT_LIMIT = 6000;

function normalizeAlertEffect(value) {
  return value === 'sweep' || value === 'flash' || value === 'off' ? value : 'pulse';
}

function deviceKey(device) {
  return device?.hardwareId || `${device?.kind || ''}|${device?.name || ''}`;
}

function refreshIntervalMs() {
  const seconds = Number(pref('batteryRefreshSeconds', 60));
  return Number.isFinite(seconds) && seconds > 0 ? seconds * 1000 : 0;
}

function lowBatteryPercent() {
  const value = Number(pref('batteryLowPercent', 20));
  return Number.isFinite(value) && value > 0 ? value : 20;
}

function hideConnectionTag() {
  return !!pref('batteryHideConnection', false);
}

function updatedTime(value) {
  if (!value) return '';
  const at = new Date(value);
  if (Number.isNaN(at.getTime())) return '';
  const pad = (n) => String(n).padStart(2, '0');
  const clock = pad(at.getHours()) + ':' + pad(at.getMinutes()) + ':' + pad(at.getSeconds());
  const now = new Date();
  if (at.toDateString() === now.toDateString()) return clock;
  return pad(at.getMonth() + 1) + '-' + pad(at.getDate()) + ' ' + clock;
}

function batteryChanged(previous, next) {
  const before = new Map();
  (previous.devices || []).forEach((device) => {
    before.set(device.hardwareId || device.kind, device);
  });
  return (next.devices || []).some((device) => {
    const prior = before.get(device.hardwareId || device.kind);
    if (!prior) return false;
    return prior.percent !== device.percent || prior.supported !== device.supported;
  });
}

export function createBattery() {
  const listEl = document.getElementById('batteryList');
  const hintEl = document.getElementById('batteryHint');
  const countEl = document.getElementById('batteryCount');
  const refreshBtn = document.getElementById('batteryRefresh');
  const alertEl = document.getElementById('batteryAlert');
  const alertText = document.getElementById('batteryAlertText');
  const alertClose = document.getElementById('batteryAlertClose');
  let state = { devices: [], updatedAt: '' };
  let loading = false;
  let loaded = false;
  let failed = false;
  let sequence = 0;
  let boostUntil = 0;
  let lastQueryAt = 0;
  let alertActive = false;
  let alertEffect = 'pulse';
  let alertPreview = false;
  let alertKeys = new Set();
  let alertTimer = null;

  function roleLabel(kind) {
    return t(ROLE[kind] || '设备');
  }

  function connectionLabel(connection) {
    const label = CONNECTION[connection];
    return label ? t(label) : connection || '';
  }

  function syncCount() {
    if (!countEl) return;
    if (!loaded) {
      countEl.textContent = '';
      return;
    }
    const total = state.devices.length;
    const readable = state.devices.filter((device) => device.supported).length;
    countEl.textContent = tp('{n}/{total} 台可读取', { n: readable, total });
  }

  function syncHint() {
    if (!hintEl) return;
    if (loading) {
      hintEl.textContent = t('正在读取…');
      return;
    }
    if (failed) {
      hintEl.textContent = t('读取失败，点刷新重试');
      return;
    }
    const time = updatedTime(state.updatedAt);
    hintEl.textContent = time ? t('更新于') + ' ' + time : t('读取键盘与鼠标电量');
  }

  function renderCard(device, index) {
    const role = roleLabel(device.kind);
    const name = device.name || role;
    const card = el('div', 'battery-card ring-target');
    card.dataset.kind = device.kind;
    const alerting = alertActive && (alertPreview ? index === 0 : alertKeys.has(deviceKey(device)));
    if (alerting && alertEffect !== 'off') card.classList.add('battery-ringing', alertEffect);

    const supported = !!device.supported;
    const percent = Math.max(0, Math.min(100, Math.round(Number(device.percent) || 0)));
    const lowPercent = lowBatteryPercent();
    card.dataset.low = supported && percent <= lowPercent ? 'true' : 'false';

    const head = el('div', 'battery-card-head');
    const nameEl = el('button', 'battery-name', name);
    nameEl.type = 'button';
    nameEl.title = t('打开配置程序');
    nameEl.addEventListener('click', () => {
      try {
        Battery.openDriver(device.hardwareId).catch((err) => toast(String(err).replace(/^Error:\s*/, '')));
      } catch (err) {
        toast(String(err).replace(/^Error:\s*/, ''));
      }
    });
    const pct = el('div', 'battery-pct');
    pct.appendChild(el('span', 'battery-pct-num', supported ? String(percent) : '--'));
    if (supported) pct.appendChild(el('span', 'battery-pct-unit', '%'));
    head.appendChild(nameEl);
    head.appendChild(el('span', 'battery-type-tag', roleLabel(device.kind)));
    head.appendChild(pct);
    card.appendChild(head);

    const bar = el('div', 'battery-bar');
    if (supported) {
      const fill = el('i');
      fill.style.width = percent + '%';
      bar.appendChild(fill);
    }
    card.appendChild(bar);

    const foot = el('div', 'battery-card-foot');
    const connected = el('span', 'battery-connected');
    connected.appendChild(el('i', 'battery-dot'));
    connected.appendChild(el('span', '', device.online === false ? t('休眠或未响应') : t('已连接')));
    foot.appendChild(connected);
    const connLabel = hideConnectionTag() ? '' : connectionLabel(device.connection);
    const connText = connLabel ? '[ ' + connLabel + ' ]' : '';
    if (connText) {
      const connTag = el('span', 'battery-conn-tag', connText);
      connTag.dataset.connection = device.connection;
      foot.appendChild(connTag);
    }
    if (!supported) {
      foot.appendChild(el('span', 'battery-state', t('未提供电量')));
      card.appendChild(foot);
      card.appendChild(el('div', 'battery-tip', t('该设备没有向系统提供电量信息')));
      return card;
    }
    if (device.charging) {
      foot.appendChild(el('span', 'battery-state charging', t('充电中')));
    } else if (percent >= 100) {
      foot.appendChild(el('span', 'battery-state ok', t('电量充满')));
    } else if (percent > 60) {
      foot.appendChild(el('span', 'battery-state ok', t('电量充足')));
    } else if (percent > lowPercent) {
      foot.appendChild(el('span', 'battery-state', t('电量正常')));
    } else {
      foot.appendChild(el('span', 'battery-state low', t('电量偏低')));
    }
    if (device.freshness === 'cached') foot.appendChild(el('span', 'battery-state', t('上次读数')));
    card.appendChild(foot);
    return card;
  }

  function render() {
    document.body.classList.toggle('battery-alerting', alertActive);
    syncHint();
    syncCount();
    listEl.innerHTML = '';
    if (!loaded) {
      if (loading) listEl.appendChild(el('div', 'battery-empty', t('正在读取…')));
      else if (failed) listEl.appendChild(el('div', 'battery-empty', t('读取失败，点刷新重试')));
      return;
    }
    if (!state.devices.length) {
      listEl.appendChild(el('div', 'battery-empty', t('未检测到键盘或鼠标')));
      return;
    }
    state.devices.forEach((device, index) => listEl.appendChild(renderCard(device, index)));
  }

  function stopAlert(clearBanner = false) {
    if (alertTimer) {
      clearTimeout(alertTimer);
      alertTimer = null;
    }
    alertActive = false;
    alertPreview = false;
    alertKeys = new Set();
    document.body.classList.remove('battery-alerting');
    render();
    if (clearBanner && alertEl) alertEl.hidden = true;
  }

  function startAlert(payload) {
    if (alertTimer) clearTimeout(alertTimer);
    alertActive = true;
    alertPreview = !!payload?.preview;
    alertEffect = normalizeAlertEffect(payload?.effect || pref('batteryLowEffect', 'pulse'));
    alertKeys = new Set((payload?.devices || []).map(deviceKey).filter(Boolean));
    alertTimer = setTimeout(() => stopAlert(alertPreview), alertPreview ? PREVIEW_ALERT_LIMIT : ALERT_RING_LIMIT);
    render();
  }

  function hasReadableBattery(state) {
    const devices = state && Array.isArray(state.devices) ? state.devices : [];
    return devices.length > 0 && devices.some((device) => device.supported);
  }

  async function load(force, allowRetry = true) {
    if (loading) return;
    const token = ++sequence;
    const previous = state;
    const hadLoaded = loaded;
    let needRetry = false;
    loading = true;
    failed = false;
    refreshBtn.disabled = true;
    render();
    try {
      lastQueryAt = Date.now();
      const next = await Battery.read(force);
      if (token !== sequence) return;
      state = next && Array.isArray(next.devices) ? next : { devices: [], updatedAt: '' };
      if (hadLoaded && batteryChanged(previous, state)) boostUntil = Date.now() + BOOST_MS;
      loaded = true;
      needRetry = !hasReadableBattery(state);
    } catch (err) {
      if (token !== sequence) return;
      failed = true;
      needRetry = true;
    } finally {
      if (token === sequence) {
        loading = false;
        refreshBtn.disabled = false;
        render();
        if (needRetry && allowRetry) setTimeout(() => load(true, false), 1200);
      }
    }
  }

  function tick() {
    if (!loaded || loading) return;
    const interval = refreshIntervalMs();
    if (interval <= 0) return;
    if (Date.now() < boostUntil || Date.now() - lastQueryAt >= interval) load(true);
  }

  refreshBtn.addEventListener('click', () => refresh(true));
  if (alertClose) {
    alertClose.addEventListener('click', () => stopAlert(true));
  }
  onEvent('battery:low', (payload) => {
    const message = payload?.message || t('电量偏低');
    if (alertText) alertText.textContent = message;
    if (alertEl) alertEl.hidden = false;
    startAlert(payload);
    load(false);
  });
  onLocaleChange(render);

  function refresh(force) {
    if (force) boostUntil = Date.now() + BOOST_MS;
    load(true);
  }

  function activate() {
    const interval = refreshIntervalMs();
    if (loaded && !failed && (interval <= 0 || Date.now() - lastQueryAt < interval)) {
      render();
      return;
    }
    refresh(true);
  }

  function applySettings() {
    if (!loaded) return;
    if (alertActive) alertEffect = normalizeAlertEffect(pref('batteryLowEffect', 'pulse'));
    render();
  }

  return { refresh, activate, tick, applySettings };
}