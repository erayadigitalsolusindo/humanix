import { notify } from '#lib/alerts.svelte.ts';
import { ApiError } from '#lib/api';

export function errText(err: unknown, fallback: string): string {
  if (!(err instanceof ApiError)) return fallback;
  const fields = err.details?.fields as Record<string, string> | undefined;
  return fields ? `${err.message} ${Object.entries(fields).map(([k, v]) => `${k}: ${v}`).join('; ')}` : err.message;
}

/** Jalankan aksi lalu beri tahu hasilnya; false = gagal. */
export async function act(fn: () => Promise<unknown>, ok: string, fallback: string): Promise<boolean> {
  try {
    await fn();
    notify('success', ok);
    return true;
  } catch (err) {
    notify('danger', errText(err, fallback), undefined, 10000);
    return false;
  }
}
