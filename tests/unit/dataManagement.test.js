// Tests for the page's stored-data handling: browser cache list/remove, history and session removal, size formatting.
import { describe, expect, it } from 'vitest';
import { createCache } from '../../src/core/cache.js';
import { createStore } from '../../src/core/sessionStore.js';
import { formatBytes } from '../../src/ui/dataManager.js';

// Fake Storage (enumerable like the real one).
function fakeStorage() {
  const data = {};
  return new Proxy(
    {
      getItem: (k) => data[k] ?? null,
      setItem: (k, v) => {
        data[k] = String(v);
      },
      removeItem: (k) => {
        delete data[k];
      },
    },
    {
      ownKeys: () => Reflect.ownKeys(data),
      getOwnPropertyDescriptor: (t, k) =>
        k in data
          ? { value: data[k], enumerable: true, configurable: true }
          : Reflect.getOwnPropertyDescriptor(t, k),
    },
  );
}

describe('renderer cache list/remove', () => {
  it('lists labeled entries newest first without their values, and removes one', () => {
    let t = 1000;
    const c = createCache({ storage: fakeStorage(), now: () => t });
    c.set('a', { big: 'x'.repeat(50) }, 60, { label: 'Gene search: TP53', kind: 'gene' });
    t = 2000;
    c.set('b', 1, 60, { label: 'Reactome release information', kind: 'other' });
    const list = c.list();
    expect(list.map((e) => e.key)).toEqual(['b', 'a']);
    expect(list[1]).toMatchObject({ label: 'Gene search: TP53', kind: 'gene', cachedAt: 1000 });
    expect(list[1].bytes).toBeGreaterThan(50);
    expect(list[0]).not.toHaveProperty('value');
    c.remove('a');
    expect(c.list().map((e) => e.key)).toEqual(['b']);
    expect(c.get('a')).toBeNull();
  });
  it('lists persisted entries after a "reload" (fresh memory) and labels unlabeled ones generically', () => {
    const storage = fakeStorage();
    createCache({ storage }).set('k', 'v', 60, { label: 'X', kind: 'pathway' });
    createCache({ storage }).set('old', 'v', 60);
    const fresh = createCache({ storage }).list();
    expect(fresh.find((e) => e.key === 'k')).toMatchObject({ label: 'X', kind: 'pathway' });
    expect(fresh.find((e) => e.key === 'old')).toMatchObject({
      label: 'Cached response',
      kind: 'other',
    });
    const c = createCache({ storage });
    c.clear();
    expect(c.list()).toEqual([]);
  });
});

describe('store removal', () => {
  it('removes one history entry, clears history, and deletes all sessions with their payloads', () => {
    const storage = fakeStorage();
    const store = createStore(storage);
    store.addHistory({ type: 'gene', key: 'TP53', label: 'Gene TP53' });
    store.addHistory({ type: 'pathway', key: 'R-HSA-1', label: 'P' });
    store.removeHistory('gene', 'TP53');
    expect(store.getHistory().map((h) => h.key)).toEqual(['R-HSA-1']);
    store.removeHistory('gene', 'nothing');
    expect(store.getHistory()).toHaveLength(1);
    store.clearHistory();
    expect(store.getHistory()).toEqual([]);
    const s = (id) => ({
      id,
      createdAt: '2026-01-01T00:00:00.000Z',
      inputIdentifiers: ['A'],
      unmappedIdentifiers: [],
      parameters: {},
      reactomeToken: null,
      rows: [],
      dataVersion: '98',
    });
    store.saveSession(s('a'));
    store.saveSession(s('b'));
    store.clearSessions();
    expect(store.listSessions()).toEqual([]);
    expect(store.getSession('a')).toBeNull();
    expect(Object.keys(storage).filter((k) => k.startsWith('ps:session:'))).toEqual([]);
  });
});

describe('formatBytes', () => {
  it('formats sizes', () => {
    expect(formatBytes(0)).toBe('0 B');
    expect(formatBytes(512)).toBe('512 B');
    expect(formatBytes(1500)).toBe('1.5 KB');
    expect(formatBytes(3_900_000)).toBe('3.9 MB');
    expect(formatBytes(NaN)).toBe('0 B');
  });
});
