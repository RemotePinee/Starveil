const STORAGE_KEY = 'starveil.web.search-history.v1';
const MAX_ITEMS = 8;
const MAX_TERM_LENGTH = 60;

export function parseSearchHistory(raw: string | null): string[] {
  if (!raw) return [];
  try {
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    const seen = new Set<string>();
    const out: string[] = [];
    for (const item of parsed) {
      if (typeof item !== 'string') continue;
      const clean = item.trim().slice(0, MAX_TERM_LENGTH);
      if (!clean || seen.has(clean)) continue;
      seen.add(clean);
      out.push(clean);
      if (out.length >= MAX_ITEMS) break;
    }
    return out;
  } catch {
    return [];
  }
}

export function readSearchHistory(): string[] {
  if (typeof window === 'undefined') return [];
  try {
    return parseSearchHistory(window.localStorage.getItem(STORAGE_KEY));
  } catch {
    return [];
  }
}

export function recordSearchHistory(term: string): string[] {
  const clean = term.trim().slice(0, MAX_TERM_LENGTH);
  const current = readSearchHistory();
  if (!clean) return current;
  const next = [clean, ...current.filter((item) => item !== clean)].slice(0, MAX_ITEMS);
  if (typeof window !== 'undefined') {
    try {
      window.localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
    } catch {
      // 隐私模式或配额不足时静默跳过。
    }
  }
  return next;
}

export function clearSearchHistory(): string[] {
  if (typeof window !== 'undefined') {
    try {
      window.localStorage.removeItem(STORAGE_KEY);
    } catch {
      // 同上
    }
  }
  return [];
}
