import { Battery, el, svgIcon, toast } from './api.js';
import { onLocaleChange, t, tp } from './strings.js';

const ROLE = { keyboard: '键盘', mouse: '鼠标' };
const AUTO_REFRESH_MS = 60000;
const BOOST_MS = 120000;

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
  let state = { devices: [], updatedAt: '' };
  let loading = false;
  let loaded = false;
  let failed = false;
  let sequence = 0;
  let boostUntil = 0;
  let lastQueryAt = 0;

  function roleLabel(kind) {
    return t(ROLE[kind] || '设备');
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

  function renderCard(device) {
    const role = roleLabel(device.kind);
    const name = device.name || role;
    const meta = [device.hardwareId, device.protocol, device.source ? t(device.source) : ''].filter(Boolean).join(' · ');
    const subtitle = meta || (device.name ? role : '');
    const card = el('div', 'battery-card');
    card.dataset.kind = device.kind;

    const supported = !!device.supported;
    const percent = Math.max(0, Math.min(100, Math.round(Number(device.percent) || 0)));
    card.dataset.low = supported && percent <= 20 ? 'true' : 'false';

    const head = el('div', 'battery-card-head');
    const icon = el('div', 'battery-icon');
    icon.appendChild(svgIcon(device.kind === 'mouse' ? 'i-mouse' : 'i-keyboard'));
    const title = el('div', 'battery-title');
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
    const nameRow = el('div', 'battery-name-row');
    nameRow.appendChild(nameEl);
    nameRow.appendChild(el('span', 'battery-type-tag', roleLabel(device.kind)));
    title.appendChild(nameRow);
    if (subtitle) {
      title.appendChild(el('div', 'battery-role', subtitle));
    }
    const pct = el('div', 'battery-pct');
    pct.appendChild(el('span', 'battery-pct-num', supported ? String(percent) : '--'));
    if (supported) pct.appendChild(el('span', 'battery-pct-unit', '%'));
    head.appendChild(icon);
    head.appendChild(title);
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
    } else if (percent > 20) {
      foot.appendChild(el('span', 'battery-state', t('电量正常')));
    } else {
      foot.appendChild(el('span', 'battery-state low', t('电量偏低')));
    }
    if (device.freshness === 'cached') foot.appendChild(el('span', 'battery-state', t('上次读数')));
    card.appendChild(foot);
    return card;
  }

  function render() {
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
    state.devices.forEach((device) => listEl.appendChild(renderCard(device)));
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
    if (Date.now() < boostUntil || Date.now() - lastQueryAt >= AUTO_REFRESH_MS) load(true);
  }

  refreshBtn.addEventListener('click', () => refresh(true));
  onLocaleChange(render);

  function refresh(force) {
    if (force) boostUntil = Date.now() + BOOST_MS;
    load(true);
  }

  function activate() {
    if (loaded && !failed && Date.now() - lastQueryAt < AUTO_REFRESH_MS) {
      render();
      return;
    }
    refresh(true);
  }

  return { refresh, activate, tick };
}