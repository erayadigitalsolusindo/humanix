// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
// REST client. The access token lives only in memory; the refresh token in sessionStorage
// (survives reload, dies with the tab; never localStorage, see PRD Phase 8).
// In the panel of an outside app the server keeps it in an HttpOnly cookie instead (internal/auth/panel.go), shared by all tabs.
let server = ''; // '' = the origin of this page
/** For a page of an outside app (HR) that shows the chat itself: where EraChat is. The server must list that page in EMBED_ORIGINS. */
export function setServer(origin: string) { server = origin; }
const url = (path: string) => `${server}/api/v1${path}`;
export const socketUrl = () => `${(server || location.origin).replace(/^http/, 'ws')}/api/v1/ws`;
const RT = 'erachat.rt';
const PARKED = 'erachat.others';

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string) {
    super(message);
  }
}

let access = '';
let skew = 0; // how far the server's clock is ahead of this device's (ms); its answers give the time in whole seconds
/** The time on the server's clock: a device with a wrong one must not take messages away too early. */
export const serverNow = () => Date.now() + skew;
let refreshing: Promise<boolean> | null = null;
export let onSignedOut: () => void = () => {};
export const setOnSignedOut = (f: () => void) => (onSignedOut = f);

let panel = ''; // the key of the login in the outside app
let held = ''; // in a panel, in place of the refresh token that we cannot see: whether there may be one
/** From here on the session is that of the panel with this key. */
export function usePanel(key: string) { panel = key; held = 'cookie'; access = ''; }
/** Asks the outside app for a pass, so that whoever is signed in there need not sign in here. null: sign in with the password only. */
let askPass: ((key: string) => Promise<string>) | null = null;
export const setPanelPass = (f: typeof askPass) => (askPass = f);
const panelHeader = (): Record<string, string> => (panel ? { 'X-Erachat-Panel': panel } : {});
/** The cookie of the panel goes to its own routes only, also when they are on another origin. */
const credentials = (): RequestCredentials => (panel ? 'include' : 'same-origin');
/** Starts the panel over when another tab signed in with another account: its page is more than the chat and must not reload. */
let onOtherAccount: () => void = () => {};
export const setOnOtherAccount = (f: () => void) => (onOtherAccount = f);

const readRT = () => { if (panel) return held; try { return sessionStorage.getItem(RT) ?? ''; } catch { return ''; } };
const writeRT = (v: string) => { if (panel) { held = v; return; } try { v ? sessionStorage.setItem(RT, v) : sessionStorage.removeItem(RT); } catch { /* private mode: stay in memory only */ } };

export const accessToken = () => access;
export const hasStoredSession = () => readRT() !== '';

export function setTokens(t: { access_token: string; refresh_token?: string }) {
  access = t.access_token;
  writeRT(t.refresh_token ?? 'cookie');
}

export function clearTokens() {
  access = '';
  writeRT('');
}

/** An account that is signed in in this tab but not in use. As short-lived as the session itself: gone with the tab. */
export interface Account { id: string; username: string; display_name: string; rt: string }
export function parked(): Account[] { try { return JSON.parse(sessionStorage.getItem(PARKED) ?? '[]'); } catch { return []; } }
const park = (list: Account[]) => sessionStorage.setItem(PARKED, JSON.stringify(list));
/** Signed in again here: the older session of that account is not offered any more. */
export function unpark(id: string) { const all = parked(); if (all.some((a) => a.id === id)) park(all.filter((a) => a.id !== id)); }

/** Sets me aside (null: nobody is signed in) and makes account id the stored session, '' = none. The page must reload right after.
 *  Throws, with nothing changed, where the browser stores nothing: the session would be lost. */
export async function swapAccount(me: Omit<Account, 'rt'> | null, id: string) {
  await refreshing; // or a token that was just replaced would be put away
  const all = parked(), rt = readRT();
  park([...all.filter((a) => a.id !== id && a.id !== me?.id), ...(me && rt ? [{ id: me.id, username: me.username, display_name: me.display_name, rt }] : [])]);
  access = ''; // a late answer to the old account must not refresh with the new one's token
  writeRT(all.find((a) => a.id === id)?.rt ?? '');
}

const panelPost = (path: string, body?: object) => fetch(url(`/auth/panel/${path}`), {
  method: 'POST', headers: { ...panelHeader(), ...(body && { 'Content-Type': 'application/json' }) }, credentials: credentials(), keepalive: true, body: body && JSON.stringify(body),
}); // keepalive: the new cookie also arrives when the page is left now
/** One tab at a time: a cookie that was just replaced ends the session when it is sent again. */
const alone = <T>(run: () => Promise<T>): Promise<T> => (navigator.locks ? navigator.locks.request('erachat-panel', run) as Promise<T> : run());

/** Another tab of the outside app may have signed in with another account in the meantime. */
const userOf = (token: string): string => JSON.parse(atob(token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/'))).sub;

async function refreshPanel(): Promise<boolean> {
  let r = await panelPost('refresh').catch(() => null);
  if (r?.status === 401 && askPass) {
    const pass = await askPass(panel).catch(() => '');
    if (pass) r = await panelPost('signin', { pass, device_name: navigator.userAgent.slice(0, 60), platform: 'web' }).catch(() => null);
  }
  if (r?.ok) {
    const t = await r.json();
    if (access && userOf(access) !== userOf(t.access_token)) {
      onOtherAccount();
      throw new Error('another account signed in'); // nothing of this page may go on in the name of the other account
    }
    setTokens(t);
    return true;
  }
  if (r?.status === 401 || r?.status === 403) clearTokens(); // 403: the password is still a temporary one
  return false;
}

/** Ends the session that another login in the outside app left behind. True: there was one. */
export async function endOtherPanel(): Promise<boolean> {
  const r = await panelPost('end');
  return r.ok && (await r.json()).ended;
}

/** Exchanges the stored refresh token. Concurrent callers share one request (tokens rotate once). */
export function refresh(): Promise<boolean> {
  refreshing ??= (async () => {
    if (panel) return alone(refreshPanel);
    const rt = readRT();
    if (!rt) return false;
    const r = await fetch(url('/auth/refresh'), {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ refresh_token: rt }),
    }).catch(() => null);
    if (r?.ok) { setTokens(await r.json()); return true; }
    if (r && (r.status === 401 || r.status === 400)) clearTokens(); // rejected: the session is gone
    return false;
  })().finally(() => (refreshing = null));
  return refreshing;
}

async function request(path: string, init: RequestInit, retry = true): Promise<Response> {
  const auth = path.startsWith('/auth/');
  const r = await fetch(url(path), { ...init, ...(auth && { credentials: credentials() }), headers: { ...init.headers, ...(auth ? panelHeader() : {}), ...(access ? { Authorization: `Bearer ${access}` } : {}) } });
  const at = Date.parse(r.headers.get('Date') ?? '');
  if (at) skew = at - Date.now();
  if (r.status === 401 && retry && access) {
    if (await refresh()) return request(path, init, false);
    onSignedOut();
  }
  if (r.ok) return r;
  const j = await r.json().catch(() => ({}));
  throw new ApiError(r.status, j?.error?.code ?? 'error', j?.error?.message ?? `HTTP ${r.status}`);
}

export async function api<T>(method: string, path: string, body?: unknown): Promise<T> {
  const r = await request(path, {
    method,
    headers: body ? { 'Content-Type': 'application/json' } : {},
    body: body ? JSON.stringify(body) : undefined,
    keepalive: true, // lets a final request (leave a call on tab close) outlive the page; bodies are tiny JSON
  });
  return (r.status === 204 ? undefined : await r.json().catch(() => ({}))) as T;
}

/** The encrypted history archive: bytes instead of JSON, and too large for keepalive (64 KB). version 0 = none stored yet. */
export async function putBackup(blob: Uint8Array, version: number): Promise<number> {
  const r = await request('/e2ee/backup', { method: 'PUT', headers: { 'Content-Type': 'application/octet-stream', 'If-Match': `"${version}"` }, body: blob as BodyInit });
  return (await r.json()).version;
}
export async function getBackup(): Promise<{ blob: Uint8Array; version: number }> {
  const r = await request('/e2ee/backup', { method: 'GET' });
  return { blob: new Uint8Array(await r.arrayBuffer()), version: Number(r.headers.get('ETag')?.replace(/\D/g, '')) };
}
