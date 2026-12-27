// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
// How the channels and threads of a community are named, typed and grouped, for the sidebar and the search.
import type { IconName } from './icons';
import type { Conversation } from './types';

export type ChannelType = 'text' | 'voice' | 'stage';
type Kind = { is_channel?: boolean; channel_type?: ChannelType };

export const channelTypes: { id: ChannelType; label: string; icon: IconName; note: string }[] = [
  { id: 'text', label: 'Text', icon: 'hash', note: 'Kirim pesan, gambar, file, dan voice note.' },
  { id: 'voice', label: 'Voice', icon: 'speaker', note: 'Ruang suara dan video. Semua anggota bisa masuk dan langsung bicara.' },
  { id: 'stage', label: 'Stage', icon: 'stage', note: 'Panggung untuk acara, maksimal 25 orang. Owner dan moderator bicara, yang lain mendengarkan dan bisa angkat tangan.' },
];
const typeOf = (c: Kind) => channelTypes.find((t) => t.id === c.channel_type) ?? channelTypes[0];
export const channelIcon = (c: Kind): IconName => (c.is_channel ? typeOf(c).icon : 'thread');
export const channelLabel = (c: Kind) => (c.is_channel ? typeOf(c).label : 'Thread');

/** Private groups have a room, and so do voice and stage channels. Text channels, the main chat of a community included, do not. */
export const hasRoom = (c: Conversation) => c.type === 'group' && (c.parent_id ? (c.channel_type ?? 'text') !== 'text' : !!c.personal);
export const roomLabel = (c?: Conversation) => (c?.channel_type === 'stage' ? 'Panggung' : c?.channel_type === 'voice' ? 'Ruang suara' : 'Ruang nongkrong');

/** In lists the main chat of a community is a channel like the others. */
export const MAIN = 'umum';
/** New communities start without channels. The main chat, which every community has underneath, shows only where it was used, in older ones. */
export const hasMain = (c: Conversation) => c.last_seq > 0;

export interface Section { id: string; title: string; items: Conversation[] }

/** What is in group home, under its headings: the main chat (hasMain) and channels without a category, then the categories. Each channel is
 *  followed by its threads. Without channels there is nothing to tell apart: just the threads. empty: also categories without
 *  channels. q filters by name. */
export function sections(home: Conversation, children: Conversation[], { empty = false, q = '' } = {}): Section[] {
  const has = (name = '') => name.toLowerCase().includes(q.trim().toLowerCase());
  const channels = children.filter((c) => c.is_channel).sort((a, b) => (a.position ?? 0) - (b.position ?? 0) || (a.title ?? '').localeCompare(b.title ?? '', 'id'));
  const threads = children.filter((c) => !c.is_channel && has(c.title));
  const ids = new Set(channels.map((c) => c.id));
  const withThreads = (c: Conversation) => [
    ...((c === home ? hasMain(home) && has(MAIN) : has(c.title)) ? [c] : []),
    ...threads.filter((t) => (c === home ? !ids.has(t.channel_id ?? '') : t.channel_id === c.id)),
  ];
  const cats = (home.categories ?? []).map((k) => ({ ...k, items: channels.filter((c) => c.category_id === k.id).flatMap(withThreads) }));
  const known = new Set(cats.map((k) => k.id));
  if (!channels.length && !(empty && cats.length)) return [{ id: '', title: '', items: threads }];
  return [
    { id: '', title: '', items: [home, ...channels.filter((c) => !known.has(c.category_id ?? ''))].flatMap(withThreads) },
    ...cats.filter((k) => empty || k.items.length),
  ];
}

/** Where a channel goes: into this category ('' = none), just before that channel ('' = last). */
export interface Place { category_id: string; before: string }

/** Only the channels of sections(), to put them in order. */
export const channelLists = (home: Conversation, children: Conversation[]): Section[] =>
  sections(home, children, { empty: true }).map((s) => ({ ...s, items: s.items.filter((c) => c.is_channel) }));

/** One step up or down; at the edge of a category into the next one. null = it is already first or last. */
export function step(lists: Section[], id: string, dir: -1 | 1): Place | null {
  const s = lists.findIndex((l) => l.items.some((c) => c.id === id));
  if (s < 0) return null;
  const { id: category_id, items } = lists[s], i = items.findIndex((c) => c.id === id), next = lists[s + dir];
  if (items[i + dir]) return { category_id, before: items[dir < 0 ? i - 1 : i + 2]?.id ?? '' };
  return next ? { category_id: next.id, before: dir < 0 ? '' : (next.items[0]?.id ?? '') } : null;
}
