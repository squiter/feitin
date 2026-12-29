import type { LocalState, SyncMutation, User } from '../domain/types';

const DB_NAME = 'feitin-local-v1';
const STORE_NAME = 'kv';
const STATE_KEY = 'state';
const OUTBOX_MIRROR_KEY = 'feitin_outbox_mirror_v1';
const CACHED_USER_KEY = 'feitin_cached_user_v1';

export const EMPTY_LOCAL_STATE: LocalState = {
  cursor: 0,
  projects: [],
  sections: [],
  tasks: [],
  comments: [],
  outbox: [],
};

function openDB(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, 1);
    req.onupgradeneeded = () => {
      const db = req.result;
      if (!db.objectStoreNames.contains(STORE_NAME)) {
        db.createObjectStore(STORE_NAME);
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
}

// Synchronous mirror ensures rapid reloads/tab closes never drop newly queued mutations before IndexedDB flushes.
export function persistOutboxSync(outbox: SyncMutation[]): void {
  try {
    if (typeof localStorage === 'undefined') return;
    if (outbox.length === 0) {
      localStorage.removeItem(OUTBOX_MIRROR_KEY);
    } else {
      localStorage.setItem(OUTBOX_MIRROR_KEY, JSON.stringify(outbox));
    }
  } catch {
    // Ignore quota errors
  }
}

export function loadMirroredOutbox(): SyncMutation[] {
  try {
    if (typeof localStorage === 'undefined') return [];
    const raw = localStorage.getItem(OUTBOX_MIRROR_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw) as unknown;
    return Array.isArray(parsed) ? (parsed as SyncMutation[]) : [];
  } catch {
    return [];
  }
}

export function mergeOutboxes(primary: SyncMutation[], mirror: SyncMutation[]): SyncMutation[] {
  const seen = new Set<string>();
  const merged: SyncMutation[] = [];
  for (const m of [...primary, ...mirror]) {
    if (seen.has(m.mutation_id)) continue;
    seen.add(m.mutation_id);
    merged.push(m);
  }
  return merged;
}

export function saveCachedUser(user: User | null): void {
  try {
    if (typeof localStorage === 'undefined') return;
    if (!user) {
      localStorage.removeItem(CACHED_USER_KEY);
    } else {
      localStorage.setItem(CACHED_USER_KEY, JSON.stringify(user));
    }
  } catch {
    // Ignore quota errors
  }
}

export function loadCachedUser(): User | null {
  try {
    if (typeof localStorage === 'undefined') return null;
    const raw = localStorage.getItem(CACHED_USER_KEY);
    if (!raw) return null;
    return JSON.parse(raw) as User;
  } catch {
    return null;
  }
}

export async function loadLocalState(): Promise<LocalState> {
  const mirror = loadMirroredOutbox();
  try {
    const db = await openDB();
    const loaded = await new Promise<LocalState>((resolve, reject) => {
      const tx = db.transaction(STORE_NAME, 'readonly');
      const req = tx.objectStore(STORE_NAME).get(STATE_KEY);
      req.onsuccess = () => {
        const val = req.result as LocalState | undefined;
        resolve(val ? { ...EMPTY_LOCAL_STATE, ...val } : { ...EMPTY_LOCAL_STATE });
      };
      req.onerror = () => reject(req.error);
    });
    return {
      ...loaded,
      outbox: mergeOutboxes(loaded.outbox, mirror),
    };
  } catch {
    return { ...EMPTY_LOCAL_STATE, outbox: mirror };
  }
}

export async function saveLocalState(state: LocalState): Promise<void> {
  persistOutboxSync(state.outbox);
  try {
    const db = await openDB();
    await new Promise<void>((resolve, reject) => {
      const tx = db.transaction(STORE_NAME, 'readwrite');
      tx.objectStore(STORE_NAME).put(state, STATE_KEY);
      tx.oncomplete = () => resolve();
      tx.onerror = () => reject(tx.error);
    });
  } catch {
    // IndexedDB unavailable; synchronous localStorage mirror still protects the outbox.
  }
}

export async function clearLocalState(): Promise<void> {
  persistOutboxSync([]);
  saveCachedUser(null);
  await saveLocalState({ ...EMPTY_LOCAL_STATE });
}
