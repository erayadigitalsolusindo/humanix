// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
// Client-side file encryption for end-to-end encrypted chats (docs/E2EE.md, stage E2).
// Blob layout in the bucket: iv(12) || AES-256-GCM(key, iv, file, aad). The key is random per file and travels
// only inside the MLS-encrypted message. The media id is bound as AAD, so a server cannot serve the blob of one
// message under another message. The whole file is processed in memory (WebCrypto has no streaming AES-GCM).
import { ALLOWED } from '../media';

/** Files are encrypted and decrypted whole, in memory (no streaming AES-GCM in WebCrypto): cap the size so a weak device does not freeze (BACKLOG R59). */
export const E2EE_MAX_FILE = 10 * 1024 * 1024;
export const checkEncryptedSize = (size: number): string | null =>
  size > E2EE_MAX_FILE ? `File terlalu besar untuk percakapan terenkripsi (maksimal ${E2EE_MAX_FILE / 1024 / 1024} MB).` : null;

const IV = 12, TAG = 16;
export const OVERHEAD = IV + TAG; // ciphertext size = file size + OVERHEAD (known BEFORE uploading, so the upload can be requested first)
const enc = new TextEncoder(), dec = new TextDecoder();
const aad = (mediaId: string) => enc.encode('erachat-media-v1|' + mediaId);
const b64 = (b: Uint8Array) => { let s = ''; for (let i = 0; i < b.length; i += 0x8000) s += String.fromCharCode(...b.subarray(i, i + 0x8000)); return btoa(s); };
const unb64 = (s: string) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0));

export async function encryptFile(plain: Uint8Array, mediaId: string): Promise<{ blob: Uint8Array; key: string }> {
  const key = await crypto.subtle.generateKey({ name: 'AES-GCM', length: 256 }, true, ['encrypt']);
  const iv = crypto.getRandomValues(new Uint8Array(IV));
  const ct = new Uint8Array(await crypto.subtle.encrypt({ name: 'AES-GCM', iv, additionalData: aad(mediaId) }, key, plain as BufferSource));
  const blob = new Uint8Array(IV + ct.length);
  blob.set(iv); blob.set(ct, IV);
  return { blob, key: b64(new Uint8Array(await crypto.subtle.exportKey('raw', key))) };
}

/** Throws if the key, the media id, or any byte is wrong. */
export async function decryptFile(blob: Uint8Array, keyB64: string, mediaId: string, expectedSize: number): Promise<Uint8Array> {
  if (blob.length < OVERHEAD) throw new Error('blob too short');
  const key = await crypto.subtle.importKey('raw', unb64(keyB64) as BufferSource, 'AES-GCM', false, ['decrypt']);
  const plain = new Uint8Array(await crypto.subtle.decrypt({ name: 'AES-GCM', iv: blob.subarray(0, IV) as BufferSource, additionalData: aad(mediaId) }, key, blob.subarray(IV) as BufferSource));
  if (plain.length !== expectedSize) throw new Error('size mismatch');
  return plain;
}

// --- message envelope: what is encrypted inside the MLS message -----------------------------------------------
export type Envelope =
  | { v: 1; t: 'text'; text: string; reply_to?: string }
  | { v: 1; t: 'media'; media_id: string; key: string; name: string; mime: string; size: number; caption: string; reply_to?: string };

export const textEnvelope = (text: string, reply_to?: string): string => JSON.stringify({ v: 1, t: 'text', text, reply_to } satisfies Envelope);
export const mediaEnvelope = (m: Omit<Extract<Envelope, { t: 'media' }>, 'v' | 't'>): string => JSON.stringify({ v: 1, t: 'media', ...m } satisfies Envelope);

/** Parses a decrypted message. Messages from stage E1 were raw text: anything that is not a valid envelope is shown as text. */
export function parseEnvelope(plain: string): Envelope {
  try {
    const o = JSON.parse(plain);
    const reply = typeof o?.reply_to === 'string' ? { reply_to: o.reply_to as string } : {}; // id of the message this one answers
    if (o?.v === 1 && o.t === 'text' && typeof o.text === 'string') return { v: 1, t: 'text', text: o.text, ...reply };
    if (o?.v === 1 && o.t === 'media' && [o.media_id, o.key, o.name, o.mime, o.caption].every((x) => typeof x === 'string') && Number.isSafeInteger(o.size) && o.size >= 0)
      return { v: 1, t: 'media', media_id: o.media_id, key: o.key, name: o.name, mime: o.mime, size: o.size, caption: o.caption, ...reply };
  } catch { /* not JSON: legacy raw text */ }
  return { v: 1, t: 'text', text: plain };
}

/** The sender controls the declared type, so it is never trusted blindly: only the same allow-list as uploads
 *  (no HTML/SVG/script types) may be rendered; everything else becomes an opaque download. */
export const safeMime = (mime: string): string => (ALLOWED.has(mime) ? mime : 'application/octet-stream');

/** A file name from the sender is display text only: strip path parts and control characters. */
export const safeName = (n: string): string => Array.from(n.split(/[\\/]/).pop() ?? '').filter((c) => c.charCodeAt(0) >= 32 && c.charCodeAt(0) !== 127).join('').slice(0, 100) || 'file';
