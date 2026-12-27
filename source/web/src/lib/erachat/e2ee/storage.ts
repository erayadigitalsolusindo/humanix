// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
// Device keys and MLS state live only in this browser, encrypted at rest. SecureKV encrypts every value with
// an AES-GCM key that is stored NON-EXTRACTABLE in IndexedDB: it stops someone who copies the profile files from
// reading the data, but NOT script running in the page (XSS can call the key). That limit is accepted and stated
// in the UI (docs/E2EE.md, decision 4).
export interface RawStore {
  get(store: 'kv' | 'meta', key: string): Promise<unknown>;
  put(store: 'kv' | 'meta', key: string, value: unknown): Promise<void>;
  del(store: 'kv' | 'meta', key: string): Promise<void>;
  keys(store: 'kv' | 'meta', prefix: string): Promise<string[]>;
  clear(): Promise<void>;
}

export class MemStore implements RawStore {
  private m = { kv: new Map<string, unknown>(), meta: new Map<string, unknown>() };
  async get(s: 'kv' | 'meta', k: string) { return this.m[s].get(k); }
  async put(s: 'kv' | 'meta', k: string, v: unknown) { this.m[s].set(k, v); }
  async del(s: 'kv' | 'meta', k: string) { this.m[s].delete(k); }
  async keys(s: 'kv' | 'meta', p: string) { return [...this.m[s].keys()].filter((k) => k.startsWith(p)); }
  async clear() { this.m.kv.clear(); this.m.meta.clear(); }
}

/** One IndexedDB per user, so two accounts in one browser never share keys. */
export function openIdb(userId: string): Promise<RawStore> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(`erachat-e2ee-${userId}`, 1);
    req.onupgradeneeded = () => { req.result.createObjectStore('kv'); req.result.createObjectStore('meta'); };
    req.onerror = () => reject(req.error);
    req.onsuccess = () => {
      const db = req.result;
      const run = <T>(store: string, mode: IDBTransactionMode, f: (s: IDBObjectStore) => IDBRequest<T>) =>
        new Promise<T>((res, rej) => { const r = f(db.transaction(store, mode).objectStore(store)); r.onsuccess = () => res(r.result); r.onerror = () => rej(r.error); });
      resolve({
        get: (s, k) => run(s, 'readonly', (o) => o.get(k)),
        put: async (s, k, v) => { await run(s, 'readwrite', (o) => o.put(v, k)); },
        del: async (s, k) => { await run(s, 'readwrite', (o) => o.delete(k)); },
        keys: async (s, p) => (await run(s, 'readonly', (o) => o.getAllKeys())).map(String).filter((k) => k.startsWith(p)),
        clear: async () => { for (const s of ['kv', 'meta']) await run(s, 'readwrite', (o) => o.clear()); },
      });
    };
  });
}

/** One at a time across all tabs of this browser: they share the store. (Tests run without Web Locks; every browser that is
 *  recent enough for this app has them wherever crypto.subtle works.) */
export const withLock = <T>(name: string, f: () => Promise<T>): Promise<T> =>
  navigator.locks ? (navigator.locks.request(`erachat-e2ee/${name}`, f) as Promise<T>) : f();

export class SecureKV {
  private wiped = false;
  private constructor(private raw: RawStore, private key: CryptoKey, private id: unknown) {}

  /** Locked, or two tabs opening a new store at once would each make a key and one could not read the other's records. */
  static open(raw: RawStore): Promise<SecureKV> { return withLock('open', () => SecureKV.openLocked(raw)); }
  private static async openLocked(raw: RawStore): Promise<SecureKV> {
    let key = (await raw.get('meta', 'wrapKey')) as CryptoKey | undefined;
    if (!key) {
      key = await crypto.subtle.generateKey({ name: 'AES-GCM', length: 256 }, false, ['encrypt', 'decrypt']);
      await raw.put('meta', 'wrapKey', key);
    }
    let id = await raw.get('meta', 'id'); // names this key: see write
    if (!id) await raw.put('meta', 'id', (id = crypto.randomUUID()));
    return new SecureKV(raw, key, id);
  }

  /** Not after a wipe, here or in another tab: the next sign-in makes a new key and could not read what the old one wrote. */
  private async write(store: 'kv' | 'meta', k: string, v: unknown) {
    const id = await this.raw.get('meta', 'id');
    if (this.wiped || id !== this.id) throw new Error('Data enkripsi di browser ini sudah dihapus. Muat ulang halaman.');
    await this.raw.put(store, k, v);
  }

  async get(k: string): Promise<Uint8Array | undefined> {
    const rec = (await this.raw.get('kv', k)) as { iv: Uint8Array; ct: ArrayBuffer } | undefined;
    if (!rec) return undefined;
    // The record name is bound as additional data: a value copied under another name fails to decrypt.
    return new Uint8Array(await crypto.subtle.decrypt({ name: 'AES-GCM', iv: rec.iv as BufferSource, additionalData: new TextEncoder().encode(k) }, this.key, rec.ct));
  }

  async put(k: string, v: Uint8Array): Promise<void> {
    const iv = crypto.getRandomValues(new Uint8Array(12));
    const ct = await crypto.subtle.encrypt({ name: 'AES-GCM', iv, additionalData: new TextEncoder().encode(k) }, this.key, v as BufferSource);
    await this.write('kv', k, { iv, ct });
  }

  async getJSON<T>(k: string): Promise<T | undefined> { const b = await this.get(k); return b && JSON.parse(new TextDecoder().decode(b)); }
  putJSON(k: string, v: unknown) { return this.put(k, new TextEncoder().encode(JSON.stringify(v))); }
  del(k: string) { return this.raw.del('kv', k); }
  keys(prefix: string) { return this.raw.keys('kv', prefix); }
  /** Named CryptoKeys, kept as such so that they stay non-extractable. */
  async getKey(name: string) { return (await this.raw.get('meta', name)) as CryptoKey | undefined; }
  putKey(name: string, key: CryptoKey) { return this.write('meta', name, key); }
  delKey(name: string) { return this.raw.del('meta', name); }
  /** "Keep keys on logout" is the default; this is the explicit "log out and delete data on this device". */
  wipe() { this.wiped = true; return this.raw.clear(); }
}
