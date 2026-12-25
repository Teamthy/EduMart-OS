import { isExpired, hasUnsent, type DownloadContent, type DownloadInfo, type Sealed, type SetRecord } from "./record";

// Downloaded sets in IndexedDB. The questions, answers and explanations are encrypted with a
// key of their own that the browser will use but not reveal. That stops casual copying from
// the phone's storage; it cannot stop someone determined who can already see the questions.

const DB = "edumart-offline";
const STORE = "sets";

function open(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open(DB, 1);
    request.onupgradeneeded = () => request.result.createObjectStore(STORE, { keyPath: "id" });
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error ?? new Error("storage unavailable"));
    request.onblocked = () => reject(new Error("storage busy"));
  });
}

/** One transaction. `work` may only wait on the store itself, or the transaction ends early. */
async function transact<T>(mode: IDBTransactionMode, work: (store: IDBObjectStore, done: (value: T) => void) => void): Promise<T> {
  const db = await open();
  try {
    return await new Promise<T>((resolve, reject) => {
      const tx = db.transaction(STORE, mode);
      let value: T;
      work(tx.objectStore(STORE), (v) => (value = v));
      tx.oncomplete = () => resolve(value);
      tx.onerror = tx.onabort = () => reject(tx.error ?? new Error("could not save"));
    });
  } finally {
    db.close();
  }
}

function all(): Promise<SetRecord[]> {
  return transact("readonly", (store, done) => {
    const request = store.getAll();
    request.onsuccess = () => done(request.result as SetRecord[]);
  });
}

export function put(record: SetRecord): Promise<void> {
  return transact("readwrite", (store) => void store.put(record));
}

export function get(id: string): Promise<SetRecord | undefined> {
  return transact("readonly", (store, done) => {
    const request = store.get(id);
    request.onsuccess = () => done(request.result as SetRecord | undefined);
  });
}

/**
 * Reads, changes and writes one set in a single step, so a tab that is syncing and a tab that
 * is being answered do not overwrite each other. Returning null deletes the set.
 */
export function change(id: string, fn: (record: SetRecord) => SetRecord | null): Promise<SetRecord | null> {
  return transact("readwrite", (store, done) => {
    const request = store.get(id);
    request.onsuccess = () => {
      const before = request.result as SetRecord | undefined;
      const after = before ? fn(before) : null;
      if (after) store.put(after);
      else if (before) store.delete(id);
      done(after);
    };
  });
}

/** Lets go of the questions. The record stays only while it holds answers still to be sent. */
export function dropContent(id: string): Promise<SetRecord | null> {
  return change(id, (r) => (hasUnsent(r) ? { ...r, sealed: null } : null));
}

/** A student's sets on this phone, expired ones cleared away first. */
export async function listFor(userId: string, now = Date.now()): Promise<SetRecord[]> {
  const kept: SetRecord[] = [];
  for (const record of await all()) {
    if (isExpired(record, now)) {
      const left = await dropContent(record.id);
      if (left && left.userId === userId) kept.push(left);
    } else if (record.userId === userId) {
      if (now > record.seenAt) void change(record.id, (r) => ({ ...r, seenAt: Math.max(r.seenAt, now) }));
      kept.push(record);
    }
  }
  return kept.sort((a, b) => b.info.createdAt.localeCompare(a.info.createdAt));
}

export async function clearAll(): Promise<void> {
  await new Promise<void>((resolve) => {
    const request = indexedDB.deleteDatabase(DB);
    // Blocked only means another tab still has it open; it goes when that tab lets go.
    request.onsuccess = request.onerror = request.onblocked = () => resolve();
  });
}

export async function seal(content: DownloadContent): Promise<Sealed> {
  const key = await crypto.subtle.generateKey({ name: "AES-GCM", length: 256 }, false, ["encrypt", "decrypt"]);
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const data = await crypto.subtle.encrypt({ name: "AES-GCM", iv }, key, new TextEncoder().encode(JSON.stringify(content)));
  return { key, iv, data };
}

export async function unseal(sealed: Sealed): Promise<DownloadContent> {
  const plain = await crypto.subtle.decrypt({ name: "AES-GCM", iv: sealed.iv }, sealed.key, sealed.data);
  return JSON.parse(new TextDecoder().decode(plain)) as DownloadContent;
}

/** Whether this browser can really keep an encrypted set. Asked before anything is charged. */
export async function canStore(): Promise<boolean> {
  try {
    const key = await crypto.subtle.generateKey({ name: "AES-GCM", length: 256 }, false, ["encrypt", "decrypt"]);
    await transact("readwrite", (store) => {
      store.put({ id: "probe", key });
      store.delete("probe");
    });
    return true;
  } catch {
    return false;
  }
}

/** Seals and saves a download. A set already here keeps the answers given on this phone. */
export async function save(userId: string, content: DownloadContent): Promise<SetRecord> {
  const sealed = await seal(content);
  const info: DownloadInfo = { ...content.download, byteSize: sealed.data.byteLength };
  const existing = await get(info.id);
  const record: SetRecord = existing
    ? { ...existing, info, sealed }
    : { id: info.id, userId, info, sealed, answers: [], finished: content.set.status !== "in_progress", finishedSent: content.set.status !== "in_progress", seenAt: Date.now() };
  await put(record);
  return record;
}
