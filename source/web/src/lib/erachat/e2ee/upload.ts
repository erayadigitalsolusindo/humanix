// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
import { api } from '../api';
import { checkFile } from '../media';
import { OVERHEAD, checkEncryptedSize, encryptFile } from './files';

/** Encrypts a file in the browser and uploads only the ciphertext. The server and the bucket see an opaque
 *  "blob.bin" of size+28 bytes; the real name, type and the key go inside the MLS message. */
export async function uploadEncrypted(file: File): Promise<{ mediaId: string; key: string }> {
  const bad = checkFile(file) ?? checkEncryptedSize(file.size);
  if (bad) throw new Error(bad);
  // Ask for the upload first: the media id is bound into the encryption (AAD) and the size is known in advance.
  const up = await api<{ media_id: string; upload_url: string; headers: Record<string, string> }>('POST', '/media/upload-url',
    { filename: 'blob.bin', mime_type: 'application/octet-stream', size_bytes: file.size + OVERHEAD });
  const { blob, key } = await encryptFile(new Uint8Array(await file.arrayBuffer()), up.media_id);
  const put = await fetch(up.upload_url, { method: 'PUT', headers: up.headers, body: blob as BodyInit });
  if (!put.ok) throw new Error('Unggah ke penyimpanan gagal');
  await api('POST', `/media/${up.media_id}/complete`);
  return { mediaId: up.media_id, key };
}
