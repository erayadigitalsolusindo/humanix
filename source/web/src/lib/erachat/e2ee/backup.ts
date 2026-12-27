// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
// Encrypted history archive (docs/E3-DESIGN.md §2-3): decrypted messages and contact pins, never key material of this device.
// A copied MLS ratchet would encrypt two different messages under one key, so none may ever get in here.
const enc = new TextEncoder(), dec = new TextDecoder();
const INFO = 'erachat-backup-v1';
const CHUNK = 1 << 20;
export const MAX_ARCHIVE = 25 * CHUNK; // same limit as the server

const unb64 = (s: string) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0));
const hex = (b: Uint8Array) => Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('');

/** One message as this device read it. Records from before E3 have only the text. */
export interface Saved { id: string; conv?: string; sender?: string; seq?: number; at?: string; exp?: string; text: string } // exp: when it must go
export type Pins = [identity: string, sigKey: string][];
/** at: when it was made (ms); it only grows, which is how an older archive is recognised. */
export interface Archive { at: number; user: string; pins: Pins; messages: Saved[] }

// --- recovery key: 32 random bytes + 3 bytes checksum = 56 characters, 8 groups of 7 ---------------------------
const ALPHABET = '0123456789ABCDEFGHJKMNPQRSTVWXYZ'; // Crockford: no I, L, O or U to misread
const BAD_KEY = 'Kunci pemulihan salah ketik atau tidak lengkap. Periksa lagi ke-8 kelompoknya.';

const checksum = async (key: Uint8Array) => new Uint8Array(await crypto.subtle.digest('SHA-256', new Uint8Array([...enc.encode('erachat-recovery-v1'), ...key]))).subarray(0, 3);

export const newRecoveryKey = () => crypto.getRandomValues(new Uint8Array(32));

export async function formatRecoveryKey(key: Uint8Array): Promise<string> {
  let bits = 0, n = 0, out = '';
  for (const b of [...key, ...(await checksum(key))]) {
    n = (n << 8) | b; bits += 8;
    while (bits >= 5) { bits -= 5; out += ALPHABET[(n >> bits) & 31]; }
    n &= 31;
  }
  return out.match(/.{7}/g)!.join('-');
}

export async function parseRecoveryKey(text: string): Promise<Uint8Array> {
  const chars = [...text.toUpperCase().replace(/[\s-]/g, '').replace(/O/g, '0').replace(/[IL]/g, '1')].map((c) => ALPHABET.indexOf(c));
  if (chars.length !== 56 || chars.includes(-1)) throw new Error(BAD_KEY);
  let bits = 0, n = 0;
  const out: number[] = [];
  for (const v of chars) {
    n = (n << 5) | v; bits += 5;
    if (bits >= 8) { bits -= 8; out.push((n >> bits) & 255); }
    n &= 255;
  }
  const key = new Uint8Array(out.slice(0, 32));
  if ((await checksum(key)).some((b, i) => b !== out[32 + i])) throw new Error(BAD_KEY);
  return key;
}

/** Non-extractable, so a browser can go on making backups without being able to show the recovery key again. */
export const importRecoveryKey = (key: Uint8Array) => crypto.subtle.importKey('raw', key as BufferSource, 'HKDF', false, ['deriveKey']);

// --- archive: version(1) | id(16) | chunk count(4), then per chunk: length(4) | iv(12) | AES-256-GCM ------------
// The id is random per archive and doubles as the HKDF salt. It is bound to every chunk with the chunk's place and the
// total, so chunks cannot be dropped, swapped, repeated or taken from another archive.
const HEAD = 21, IV = 12;
const derive = (key: CryptoKey, id: Uint8Array) =>
  crypto.subtle.deriveKey({ name: 'HKDF', hash: 'SHA-256', salt: id as BufferSource, info: enc.encode(INFO) }, key, { name: 'AES-GCM', length: 256 }, false, ['encrypt', 'decrypt']);
const aad = (id: Uint8Array, i: number, n: number) => enc.encode(`${INFO}|${hex(id)}|${i}|${n}`);

export async function sealArchive(key: CryptoKey, a: Archive): Promise<Uint8Array> {
  const { messages, ...head } = a;
  const chunks: string[] = [JSON.stringify(head)];
  let part: string[] = [], size = 0;
  const flush = () => { if (part.length) chunks.push(`[${part.join(',')}]`); part = []; size = 0; };
  for (const m of [...messages].sort((x, y) => (x.conv ?? '').localeCompare(y.conv ?? '') || (x.seq ?? 0) - (y.seq ?? 0))) {
    const s = JSON.stringify(m), len = enc.encode(s).length + 1;
    if (size + len >= CHUNK) flush();
    part.push(s); size += len;
  }
  flush();

  const id = crypto.getRandomValues(new Uint8Array(16)), k = await derive(key, id);
  const header = new Uint8Array(HEAD);
  header[0] = 1; header.set(id, 1); new DataView(header.buffer).setUint32(17, chunks.length);
  const out: Uint8Array[] = [header];
  for (const [i, c] of chunks.entries()) {
    const iv = crypto.getRandomValues(new Uint8Array(IV)), len = new Uint8Array(4);
    const ct = new Uint8Array(await crypto.subtle.encrypt({ name: 'AES-GCM', iv, additionalData: aad(id, i, chunks.length) }, k, enc.encode(c)));
    new DataView(len.buffer).setUint32(0, ct.length);
    out.push(len, iv, ct);
  }
  return new Uint8Array(await new Blob(out as BlobPart[]).arrayBuffer());
}

/** All or nothing: one bad byte or chunk refuses the whole archive. */
export async function openArchive(key: CryptoKey, blob: Uint8Array): Promise<Archive> {
  try {
    const view = new DataView(blob.buffer, blob.byteOffset, blob.length);
    if (blob[0] !== 1) throw new Error('version');
    const id = blob.slice(1, 17), n = view.getUint32(17), k = await derive(key, id);
    const parts: any[] = [];
    let at = HEAD;
    for (let i = 0; i < n; i++) {
      const len = view.getUint32(at), start = at + 4 + IV;
      if (start + len > blob.length) throw new Error('truncated');
      parts.push(JSON.parse(dec.decode(await crypto.subtle.decrypt({ name: 'AES-GCM', iv: blob.subarray(at + 4, start) as BufferSource, additionalData: aad(id, i, n) }, k, blob.subarray(start, start + len) as BufferSource))));
      at = start + len;
    }
    if (at !== blob.length) throw new Error('trailing data');
    return { ...parts[0], messages: parts.slice(1).flat() };
  } catch { throw new Error('Cadangan tidak bisa dibuka: kunci pemulihan salah, atau cadangannya rusak.'); }
}

/** The key file of before E3 ("erachat-kunci.json", v 1) held everything, device key and ratchets included. Only the history
 *  and the pins are taken from it; the rest is never even returned. */
export async function openLegacy(file: string, pass: string): Promise<{ pins: Pins; messages: Saved[] }> {
  try {
    const f = JSON.parse(file);
    if (f.v !== 1) throw new Error('version');
    const base = await crypto.subtle.importKey('raw', enc.encode(pass), 'PBKDF2', false, ['deriveKey']);
    const key = await crypto.subtle.deriveKey({ name: 'PBKDF2', hash: 'SHA-256', salt: unb64(f.salt), iterations: 600_000 }, base, { name: 'AES-GCM', length: 256 }, false, ['decrypt']);
    const all: Record<string, string> = JSON.parse(dec.decode(await crypto.subtle.decrypt({ name: 'AES-GCM', iv: unb64(f.iv) }, key, unb64(f.ct))));
    const text = (v: string) => dec.decode(unb64(v));
    return {
      pins: all.pins ? JSON.parse(text(all.pins)) : [],
      messages: Object.keys(all).filter((k) => k.startsWith('plain/')).map((k) => ({ id: k.slice(6), text: text(all[k]) })),
    };
  } catch { throw new Error('Berkas cadangan tidak valid atau kata sandi salah.'); }
}
