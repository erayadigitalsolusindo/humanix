// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
import { api } from './api';

/** Me as a person in an outside app, at one company. */
export interface BotLink { bot: string; bot_name: string; company_id: string; company_name: string; name: string; unread: number; community_id: string; signs_in: boolean }
/** What a link says about its person before anybody signed in. */
export interface Invitation { bot_name: string; company_name: string; name: string; email: string; signs_in: boolean }
/** A notice from the app. url: where to deal with it, '' = nowhere. */
export interface BotMessage { id: number; title: string; url: string; created_at: string; read: boolean }
/** user_id is null until that person linked an account. */
export interface Coworker { name: string; position: string; department: string; user_id: string | null; username: string | null }

/** The one-time code in a link from an outside app, '' in any other address. It is behind the # so that it never reaches a server log. */
export const linkCode = (href: string) => /^#hubungkan=([\w-]{43})$/.exec(URL.parse(href)?.hash ?? '')?.[1] ?? '';

const path = (l: BotLink) => `/bot-links/${encodeURIComponent(l.bot)}/${encodeURIComponent(l.company_id)}`;

export const bots = {
  load: async () => {
    const { links } = await api<{ links: BotLink[] }>('GET', '/bot-links');
    box.links = links;
    if (!box.only) return;
    const now = new Set(links.map(path));
    for (const k of Object.keys(box.mates)) if (!now.has(k)) delete box.mates[k];
    await Promise.all(links.map((l) => bots.coworkers(l)));
  },
  invitation: (code: string) => api<Invitation>('POST', '/bot-invites', { code }),
  preview: (code: string) => api<BotLink>('POST', '/bot-links/preview', { code }),
  accept: (code: string) => api<void>('POST', '/bot-links', { code }),
  coworkers: async (l: BotLink) => {
    const { coworkers } = await api<{ coworkers: Coworker[] }>('GET', `${path(l)}/coworkers`);
    box.mates[path(l)] = coworkers.flatMap((p) => p.user_id ?? []);
    return coworkers;
  },
  messages: async (l: BotLink) => (await api<{ messages: BotMessage[] }>('GET', `${path(l)}/messages`)).messages,
  read: (l: BotLink, id: number) => api<void>('POST', `${path(l)}/read`, { id }),
  unlink: (l: BotLink) => api<void>('DELETE', path(l)),
};

/** links: the bots I am linked to, null until loaded; the store keeps it up to date. only: we are in the panel of an outside app, which
 *  shows nothing but the bots, the communities of their companies and the chats with the coworkers in them. mates: the accounts of those coworkers, for each link. */
export const box = $state({ links: null as BotLink[] | null, only: false, mates: {} as Record<string, string[]> });
/** Whether it is the community of a company I am linked to. Who is in it is up to the outside app alone. */
export const isCompany = (id?: string) => !!id && !!box.links?.some((l) => l.community_id === id);
export const isMate = (userId?: string) => !!userId && Object.values(box.mates).some((ids) => ids.includes(userId));
/** The same, but asks the server before it says no: the coworker may have linked an account just now. */
export async function findMate(userId?: string) {
  if (userId && !isMate(userId)) await bots.load().catch(() => {});
  return isMate(userId);
}
/** A username to start from: the first part of the email address, or else the name. '' when neither gives enough letters. */
export function suggestUsername(name: string, email: string): string {
  const clean = (s: string) => s.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase().replace(/[^a-z0-9]+/g, '_').replace(/^_+|_+$/g, '').slice(0, 32);
  return [clean(email.split('@')[0]), clean(name)].find((s) => s.length >= 3) ?? '';
}
export const botUnread = () => (box.links ?? []).reduce((n, l) => n + l.unread, 0);

/** code: the link that waits for my answer. agreed: I signed up to be that person, so there is nothing left to ask. linked: just accepted or picked from a notice, for the bot tab to open. */
export const linking = $state({ code: '', agreed: false, linked: null as BotLink | null });
