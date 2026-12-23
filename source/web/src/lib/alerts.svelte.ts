export type Kind = 'info' | 'warning' | 'danger' | 'success';
export type Toast = { id: number; kind: Kind; text: string; action?: { label: string; run: () => void }; ms: number };
type Ask = { kind: Kind; text: string; input?: { label: string; value: string; required: boolean }; done: (ok: boolean, value?: string) => void };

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

/** Pengganti prompt(): selesai dengan isian pengguna, atau null bila dibatalkan. */
export const askText = (text: string, label: string, { kind = 'warning' as Kind, value = '', required = true } = {}) =>
	new Promise<string | null>((done) => {
		alerts.ask?.done(false);
		alerts.ask = { kind, text, input: { label, value, required }, done: (ok, v = '') => done(ok ? v : null) };
	});
