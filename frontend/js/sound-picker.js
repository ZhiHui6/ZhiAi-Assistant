import { t } from './strings.js';

export const SOUND_OPTIONS = [
  ['chime', '清脆铃'],
  ['bell', '大钟'],
  ['marimba', '木琴'],
  ['arpeggio', '三连音'],
  ['dawn', '晨光'],
  ['pulse', '脉冲'],
  ['drop', '水滴'],
  ['chord', '和弦'],
  ['wood', '木鱼'],
  ['dingdong', '叮咚'],
  ['none', '静音'],
];

const LEGACY_SOUNDS = {
  exclaim: 'chime',
  asterisk: 'dingdong',
  hand: 'pulse',
  question: 'arpeggio',
  ok: 'chord',
};

export function normalizeSound(value) {
  if (value && value.startsWith('file:')) return value;
  if (LEGACY_SOUNDS[value]) return LEGACY_SOUNDS[value];
  if (SOUND_OPTIONS.some(([v]) => v === value)) return value;
  return 'chime';
}

function addCustomOption(selectEl, stored) {
  const path = stored.slice(5);
  const name = path.split(/[\\/]/).pop() || path;
  const option = document.createElement('option');
  option.value = stored;
  option.textContent = t('自定义：') + name;
  const choose = selectEl.querySelector('option[value="__choose__"]');
  selectEl.insertBefore(option, choose || null);
}

export function addCustomSoundOption(selectEl, stored) {
  Array.from(selectEl.options).forEach((option) => {
    if (option.value.startsWith('file:')) option.remove();
  });
  addCustomOption(selectEl, stored);
  selectEl.value = stored;
}

export function fillSoundOptions(selectEl, value) {
  const saved = normalizeSound(value);
  selectEl.innerHTML = '';
  SOUND_OPTIONS.forEach(([soundValue, label]) => {
    const option = document.createElement('option');
    option.value = soundValue;
    option.textContent = t(label);
    selectEl.appendChild(option);
  });
  if (saved.startsWith('file:')) addCustomOption(selectEl, saved);
  const choose = document.createElement('option');
  choose.value = '__choose__';
  choose.textContent = t('自定义 WAV…');
  selectEl.appendChild(choose);
  selectEl.value = saved;
  return saved;
}
