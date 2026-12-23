export type Kind = 'info' | 'warning' | 'danger' | 'success';
export type Toast = { id: number; kind: Kind; text: string; action?: { label: string; run: () => void }; ms: number };
type Ask = { kind: Kind; text: string; done: (ok: boolean) => void };

export const alerts = $state<{ list: Toast[]; ask: Ask | null }>({ list: [], ask: null });
let seq = 0;

/** Pemberitahuan singkat di kanan atas; hilang sendiri. */
export function notify(kind: Kind, text: string, action?: Toast['action'], ms = 5000) {
	alerts.list = [...alerts.list.filter((x) => x.text !== text), { id: ++seq, kind, text, action, ms }].slice(-4);
}
export const dismiss = (id: number) => (alerts.list = alerts.list.filter((x) => x.id !== id));

/** Pengganti confirm(): selesai dengan true bila pengguna setuju. */
export const ask = (text: string, kind: Kind = 'warning') =>
	new Promise<boolean>((done) => {
		alerts.ask?.done(false);
		alerts.ask = { kind, text, done };
	});
