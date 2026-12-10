let current = {};

export function setPrefs(s) {
  if (s && typeof s === 'object') current = s;
}

export function pref(key, fallback) {
  const v = current[key];
  return v === undefined || v === null ? fallback : v;
}
