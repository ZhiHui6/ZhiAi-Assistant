import { App, resolveLocale } from './api.js';
import { captureStatic, setLocale, t, tp } from './strings.js';

captureStatic();
setLocale(await resolveLocale(await App.locale().catch(() => '')));

const versionEl = document.getElementById('notesVersion');
const dateEl = document.getElementById('notesDate');
const contentEl = document.getElementById('notesContent');
const statusEl = document.getElementById('notesStatus');
const releaseBtn = document.getElementById('notesRelease');
const closeBtns = [document.getElementById('notesClose'), document.getElementById('notesCloseFooter')];

let pageUrl = '';

function render(info) {
  if (!info) return;
  if (info.pageUrl) pageUrl = info.pageUrl;
  versionEl.textContent = info.latest ? tp('最新版本 v{v}', { v: info.latest }) : '—';
  dateEl.textContent = info.publishedAt || '';
  const notes = (info.notes || '').trim();
  contentEl.classList.remove('notes-error');
  contentEl.textContent = notes || t('该版本没有提供更新说明。');
}

function fail(err) {
  contentEl.classList.add('notes-error');
  contentEl.textContent = String(err).replace(/^Error:\s*/, '');
}

async function init() {
  try {
    const about = await App.aboutInfo();
    pageUrl = about.releasesUrl || '';
  } catch (err) {}

  const cached = await App.updateNotice().catch(() => null);
  if (cached) {
    render(cached);
  } else {
    contentEl.textContent = t('正在检查更新…');
  }

  await App.showNotesWindow().catch(() => {});

  statusEl.textContent = t('正在检查更新…');
  try {
    const info = await App.checkUpdate();
    statusEl.textContent = '';
    if (info && info.hasUpdate) {
      render(info);
    } else if (info && info.current) {
      if (info.latest) versionEl.textContent = tp('最新版本 v{v}', { v: info.latest });
      dateEl.textContent = '';
      contentEl.classList.remove('notes-error');
      contentEl.textContent = tp('已是最新版本（v{v}）', { v: info.current });
    }
  } catch (err) {
    statusEl.textContent = '';
    if (!cached) fail(err);
  }
}

releaseBtn.addEventListener('click', () => {
  if (pageUrl) App.openExternal(pageUrl).catch(() => {});
});

closeBtns.forEach((btn) => {
  if (btn) btn.addEventListener('click', () => App.closeNotesWindow().catch(() => {}));
});

document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape') App.closeNotesWindow().catch(() => {});
});

await init();
