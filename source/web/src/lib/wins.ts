import type { Key } from '#lib/i18n/index.svelte.ts';

export type Win = { id: number; href: string; src?: string; label: Key; icon: string; min: boolean; max: boolean; pin: boolean; x: number; y: number; z: number };
export type Mode = 'free' | 'one' | 'two' | 'oneTwo' | 'four';
export type Saved = { cid: string; activeId: number; mode: Mode; wins: Win[] };

// Jendela dari sebelum muat ulang. Judul/ikon diambil dari menu terkini; menu yang sudah tidak ada dibuang.
export function restoreWins(raw: string | null, items: { href: string; label: Key; icon: string }[]): Saved | null {
	try {
		const s = JSON.parse(raw ?? 'null') as Saved | null;
		if (!s) return null;
		const wins = s.wins.flatMap((w) => { const i = items.find((x) => x.href === w.href); return i ? [{ ...w, label: i.label, icon: i.icon }] : []; });
		return { ...s, wins };
	} catch { return null; }
}
