// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
// The settings of a channel, as the server keeps them (GET and PUT .../access). The server decides; this is for the dialog.
export type Perm = 'view_channel' | 'send_messages' | 'send_in_threads' | 'create_threads' | 'attach_files' | 'add_reactions' | 'read_history' | 'manage_messages';
/** true: allowed, false: denied, absent: not set. */
export type Perms = Partial<Record<Perm, boolean>>;
/** members: by user id; their own settings come before those for everyone. */
export interface Access { everyone: Perms; members: Record<string, Perms> }

export const PERMS: { id: Perm; label: string; note: string }[] = [
  { id: 'view_channel', label: 'Lihat channel', note: 'Termasuk masuk ke ruang suaranya.' },
  { id: 'send_messages', label: 'Kirim pesan', note: 'Di channel ini, tidak termasuk thread.' },
  { id: 'send_in_threads', label: 'Kirim pesan di thread', note: 'Di semua thread channel ini.' },
  { id: 'create_threads', label: 'Buat thread', note: 'Membuka thread baru.' },
  { id: 'attach_files', label: 'Lampirkan file', note: 'Termasuk gambar dan voice note.' },
  { id: 'add_reactions', label: 'Beri reaksi', note: 'Bila ditolak, reaksi yang sudah ada tetap bisa diikuti.' },
  { id: 'read_history', label: 'Baca riwayat pesan', note: 'Bila ditolak, hanya pesan sejak saat itu atau sejak bergabung yang terlihat.' },
  { id: 'manage_messages', label: 'Kelola pesan', note: 'Menghapus pesan orang lain dan memasang pin. Bawaan: tidak bisa menghapus, dan yang bisa menulis bisa memasang pin.' },
];

const WRITE: Perm[] = ['send_messages', 'send_in_threads', 'create_threads'];
export const isReadOnly = (p: Perms) => WRITE.every((k) => p[k] === false);
/** Read-only denies all writing; the way back leaves it unset. */
export function setReadOnly(p: Perms, on: boolean) { for (const k of WRITE) if (on) p[k] = false; else delete p[k]; }

/** Without the members who have nothing set. */
export const tidy = (a: Access): Access => ({ everyone: a.everyone, members: Object.fromEntries(Object.entries(a.members).filter(([, p]) => Object.keys(p).length)) });
