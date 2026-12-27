// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
import { api } from './api';

/** VAPID public keys are base64url; PushManager wants bytes. */
export function urlBase64ToBytes(s: string): Uint8Array<ArrayBuffer> {
  const b = atob(s.replace(/-/g, '+').replace(/_/g, '/') + '='.repeat((4 - (s.length % 4)) % 4));
  return Uint8Array.from(b, (c) => c.charCodeAt(0)) as Uint8Array<ArrayBuffer>;
}

export const pushSupported = () => 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;

/** Server has Web Push on iff it knows a VAPID key (the module is not mounted otherwise: 404). */
export async function pushKey(): Promise<string> {
  return (await api<{ public_key: string }>('GET', '/push/vapid-key').catch(() => ({ public_key: '' }))).public_key;
}

export async function currentSubscription() {
  if (!pushSupported()) return null;
  return (await navigator.serviceWorker.getRegistration())?.pushManager.getSubscription() ?? null;
}

export async function enablePush(key: string): Promise<'enabled' | 'denied'> {
  if ((await Notification.requestPermission()) !== 'granted') return 'denied';
  const reg = await navigator.serviceWorker.register('/sw.js');
  await navigator.serviceWorker.ready;
  const sub = (await reg.pushManager.getSubscription()) ?? (await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: urlBase64ToBytes(key) }));
  await save(sub);
  return 'enabled';
}

async function save(sub: PushSubscription) {
  const { endpoint, keys } = sub.toJSON(); // toJSON() also has expirationTime, which the server rejects as an unknown field
  await api('PUT', '/push/subscription', { endpoint, keys });
}

/** Notices on this browser are for the account in use: takes them over from another one. */
export async function claimPush() {
  const sub = await currentSubscription();
  if (sub) await save(sub);
}

/** Desktop notification from an open tab (the server only pushes to users without one). Clicks are handled in sw.js.
 *  Returns false when the user has not allowed notifications. */
export async function notifyLocal(title: string, body: string, convId: string): Promise<boolean> {
  if (!pushSupported() || Notification.permission !== 'granted') return false;
  const reg = await navigator.serviceWorker.getRegistration();
  if (!reg) return false;
  // Same tag as sw.js: one notice per conversation; it must not be empty. silent: the app plays its own sound.
  const opts: NotificationOptions & { renotify: boolean } = { body, tag: convId || 'erachat', renotify: true, silent: true, data: { conversation_id: convId } };
  return reg.showNotification(title, opts).then(() => true, () => false);
}

/** On logout, or when turned off: forget this browser on the server (R44) and locally. */
export async function disablePush() {
  const reg = pushSupported() ? await navigator.serviceWorker.getRegistration() : undefined;
  if (!reg) return;
  const sub = await reg.pushManager.getSubscription();
  if (sub) {
    await api('DELETE', '/push/subscription', { endpoint: sub.endpoint }).catch(() => {});
    await sub.unsubscribe().catch(() => {});
  }
  await reg.unregister(); // without it notifyLocal is off too
}
