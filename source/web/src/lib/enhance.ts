// Peningkatan UI global tanpa menyentuh tiap halaman:
//  1) tombol/tautan-tombol yang belum punya ikon diberi ikon sesuai kata aksinya;
//  2) tabel data diberi bilah filter (cari + satu pilihan per kolom berisi sedikit nilai).
// Tabel dengan isian (input/select) atau atribut data-nofilter dilewati.
import { t } from '#lib/i18n/index.svelte.ts';

const ICONS: [RegExp, string][] = [
	[/^(tambah|add|new|baru|buat|create)\b|^\+/i, 'plus'],
	[/^(ubah|edit|ganti|rename)\b/i, 'pencil'],
	[/^(hapus|delete|remove|buang)\b/i, 'trash-2'],
	[/^(simpan|save)\b/i, 'save'],
	[/^(batalkan|void|reverse|balik)/i, 'undo-2'],
	[/^(batal|cancel|tutup|close)\b/i, 'x'],
	[/^(ekspor|export|unduh|download)\b/i, 'download'],
	[/^(impor|import|unggah|upload)\b/i, 'upload'],
	[/^(cetak|print)\b/i, 'printer'],
	[/^(kirim|send)\b/i, 'send'],
	[/^(posting|post|setuju|approve|konfirmasi|confirm|bayar|pay|terima|receive|selesai|done)\b/i, 'check'],
	[/^(tampilkan|muat|refresh|segarkan|terapkan|apply|hitung|calculate|jalankan|run|proses|process|generate)\b/i, 'refresh-cw'],
	[/^(lihat|view|detail|buka|open)\b/i, 'eye'],
	[/^(salin|copy|duplikat|duplicate)\b/i, 'copy'],
	[/^(cari|search)\b/i, 'search'],
	[/^(kembali|back)\b/i, 'chevron-left'],
];
const SKIP = '[class*="icon-"], svg, img, .ic, [data-noicon]';

// Aksi baris tabel → tombol ikon saja (teks tetap ada untuk pembaca layar, tampil sebagai title).
const ROW_ACTS: [RegExp, string][] = [
	[/^(ubah|edit)\b/i, 'pencil'],
	[/^keluarkan\b/i, 'user-minus'],
	[/^(hapus|delete|remove|buang)\b/i, 'trash-2'],
	[/^(nonaktifkan|deactivate|disable)/i, 'power'],
	[/^(aktifkan|activate|enable)/i, 'circle-check'],
	[/^(cabut|revoke|batalkan undangan)/i, 'ban'],
	[/^(kirim uji|send test|uji|test)\b/i, 'flask-conical'],
	[/^(lihat|view|detail|buka|open)\b/i, 'eye'],
	[/^(salin|copy|duplikat)/i, 'copy'],
	[/^(cetak|print)\b/i, 'printer'],
	[/^(unduh|download|ekspor|export)\b/i, 'download'],
	[/^(balik|reverse|void)\b/i, 'undo-2'],
];

// Hanya tombol: tautan biasa di tabel HR berisi nama orang (mis. "Uji Coba") yang bisa cocok dengan kata aksi.
function rowActions() {
	for (const b of document.querySelectorAll<HTMLElement>('tbody td button, tbody td a.btn')) {
		if (b.classList.contains('ic-btn')) { const x = (b.textContent ?? '').trim(); if (x && b.title !== x) b.title = x; continue; }
		if (b.closest('[popover]') || b.querySelector('svg, img, [class*="icon-"]')) continue;
		const text = (b.textContent ?? '').trim();
		if (!text || text.length > 24) continue;
		const hit = ROW_ACTS.find(([re]) => re.test(text));
		if (!hit) continue;
		const i = document.createElement('i');
		i.className = `icon-${hit[1]}`;
		i.setAttribute('aria-hidden', 'true');
		b.prepend(i);
		b.classList.add('ic-btn');
		b.setAttribute('data-noicon', '');
		b.title = text;
	}
}

// Label mengambang: label berteks di depan satu kolom isian (input/select/textarea) diletakkan di atas kolom.
const TEXTUAL = 'input:not([type=checkbox]):not([type=radio]):not([type=hidden]):not([type=file]):not([type=range]):not([type=color]):not([type=submit]):not([type=button]), select, textarea';
const ALWAYS_UP = new Set(['date', 'time', 'month', 'week', 'datetime-local']);
function floatLabels() {
	for (const l of document.querySelectorAll<HTMLLabelElement>('label:not([data-fl]):not([data-nofl])')) {
		const ctl = l.querySelectorAll<HTMLInputElement>(TEXTUAL);
		if (ctl.length !== 1 || l.querySelector('input[type=checkbox], input[type=radio]') || l.closest('thead')) continue;
		const c = ctl[0];
		const lead = [...l.childNodes].find((n) => !(n instanceof Element && (n.matches(TEXTUAL) || n.tagName === 'BR')) && (n.textContent ?? '').trim());
		if (!lead || lead.contains(c) || (lead.compareDocumentPosition(c) & Node.DOCUMENT_POSITION_FOLLOWING) === 0) continue;
		// Isi lain di antara label dan kolom (mis. nama yang harus diketik) akan tertimpa label: biarkan label biasa di atas kolom.
		const others = [...l.childNodes].filter((n) => n !== lead && n !== c && n.nodeType !== Node.COMMENT_NODE && (n.textContent ?? '').trim());
		if (others.some((n) => n.compareDocumentPosition(c) & Node.DOCUMENT_POSITION_FOLLOWING && !n.contains(c))) continue;
		let el: HTMLElement;
		if (lead instanceof Element) el = lead as HTMLElement;
		else { el = document.createElement('span'); lead.replaceWith(el); el.append(lead); }
		el.classList.add('fl-t');
		l.classList.add('fl');
		l.setAttribute('data-fl', '');
		if (c.tagName === 'TEXTAREA') l.classList.add('fl-ta');
		else if (others.length) l.classList.add('fl-hint');
		if (c.tagName === 'SELECT' || ALWAYS_UP.has((c as HTMLInputElement).type)) l.classList.add('fl-up');
		else if (!c.placeholder) c.placeholder = ' ';
	}
}

// Pola isian HR: <div><label class="label" for="x">…</label><input id="x"></div> → label mengambang yang sama.
function floatSiblings() {
	for (const l of document.querySelectorAll<HTMLLabelElement>('label.label[for]:not([data-fl])')) {
		const c = l.nextElementSibling, box = l.parentElement;
		if (!box || !(c instanceof HTMLElement) || !c.matches(TEXTUAL) || c.id !== l.htmlFor || box.firstElementChild !== l || box.querySelectorAll(TEXTUAL).length !== 1) continue;
		l.setAttribute('data-fl', '');
		l.classList.add('fl-t');
		box.classList.add('fl');
		if (c.tagName === 'TEXTAREA') box.classList.add('fl-ta');
		else if (c.nextElementSibling) box.classList.add('fl-hint');
		if (c.tagName === 'SELECT' || ALWAYS_UP.has((c as HTMLInputElement).type)) box.classList.add('fl-up');
		else if (!(c as HTMLInputElement).placeholder) (c as HTMLInputElement).placeholder = ' ';
	}
}

function iconize() {
	for (const b of document.querySelectorAll<HTMLElement>('button, a.btn, a[class*="rounded"][class*="px-"]')) {
		if (b.querySelector(SKIP) || b.closest('[popover], thead')) continue;
		const text = (b.textContent ?? '').trim();
		if (!text || text.length > 32) continue;
		const hit = ICONS.find(([re]) => re.test(text));
		if (!hit) continue;
		const i = document.createElement('i');
		i.className = `icon-${hit[1]} mr-1.5 align-[-1px]`;
		i.setAttribute('aria-hidden', 'true');
		b.prepend(i);
		if (getComputedStyle(b).display === 'inline') b.style.display = 'inline-flex', b.style.alignItems = 'center';
	}
}

// Kolom isian tanpa <label> tetapi ber-placeholder: placeholder dijadikan label mengambang (span saudara tepat setelah kolom).
const fps = new Map<HTMLInputElement | HTMLTextAreaElement, HTMLElement>();
const FP_TYPES = new Set(['text', 'email', 'tel', 'url', 'number', 'password']);
function floatPlaceholders() {
	for (const c of document.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>('input[placeholder]:not([data-fp]):not([data-nofl]), textarea[placeholder]:not([data-fp]):not([data-nofl])')) {
		if (c.closest('label.fl, .tf, table, [data-nofl], [data-nofilter] thead') || !c.placeholder.trim() || [...(c.labels ?? [])].some((l) => l.matches('.label'))) continue;
		if (c instanceof HTMLInputElement && !FP_TYPES.has(c.type)) continue;
		const sp = document.createElement('span');
		sp.className = 'fl-ph';
		c.after(sp);
		c.setAttribute('data-fp', '');
		fps.set(c, sp);
	}
	for (const [c, sp] of fps) {
		if (!c.isConnected) { sp.remove(); fps.delete(c); continue; }
		if (sp.textContent !== c.placeholder) sp.textContent = c.placeholder;
		const visible = c.offsetParent !== null && c.offsetHeight > 0;
		sp.style.display = visible ? '' : 'none';
		if (!visible) continue;
		const pad = Math.max(10, parseFloat(getComputedStyle(c).paddingLeft)); // kolom berikon punya padding kiri lebih lebar
		sp.style.left = `${c.offsetLeft + pad}px`;
		sp.style.top = `${c.offsetTop + (c.tagName === 'TEXTAREA' ? 16 : c.offsetHeight / 2)}px`;
		sp.style.maxWidth = `${Math.max(20, c.offsetWidth - pad - 10)}px`;
		sp.style.setProperty('--h', `${c.tagName === 'TEXTAREA' ? 16 : c.offsetHeight / 2}px`);
	}
}

type Bar = HTMLElement & { _t?: HTMLTableElement };
const cellText = (c: Element) => (c.textContent ?? '').replace(/\s+/g, ' ').trim();
const numeric = /^[\d.,\-\s()%+/:Rp]*$/;

function filterable(tb: HTMLTableElement) {
	if (tb.hasAttribute('data-nofilter') || tb.closest('[popover], [data-nofilter]') || tb.querySelector('table')) return null;
	const body = tb.tBodies[0];
	if (!body || body.rows.length < 6 || body.querySelector('input, select, textarea')) return null;
	return body;
}

function bar(tb: HTMLTableElement): Bar {
	let el = tb.previousElementSibling as Bar | null;
	if (el?._t === tb) return el;
	el = document.createElement('div') as Bar;
	el._t = tb;
	el.className = 'tf';
	el.innerHTML = '<div class="tf-s"><i class="icon-search"></i><input type="search" /></div><span class="tf-sel"></span><button type="button" class="tf-x" data-noicon></button><span class="tf-n"></span>';
	const input = el.querySelector('input')!;
	input.addEventListener('input', () => apply(tb));
	el.querySelector('.tf-x')!.addEventListener('click', () => { input.value = ''; el!.querySelectorAll('select').forEach((s) => (s.value = '')); apply(tb); });
	tb.before(el);
	return el;
}

function apply(tb: HTMLTableElement) {
	const body = tb.tBodies[0], el = tb.previousElementSibling as Bar;
	const words = el.querySelector('input')!.value.toLowerCase().split(/\s+/).filter(Boolean);
	const sels = [...el.querySelectorAll('select')].map((s) => [Number(s.dataset.col), s.value] as const).filter(([, v]) => v);
	let shown = 0;
	for (const r of body.rows) {
		const txt = r.textContent!.toLowerCase();
		const ok = words.every((w) => txt.includes(w)) && sels.every(([c, v]) => r.cells[c] && cellText(r.cells[c]) === v);
		const d = ok ? '' : 'none';
		if (r.style.display !== d) r.style.display = d;
		if (ok) shown++;
	}
	const n = `${shown} ${t('tf.of')} ${body.rows.length} ${t('tf.rows')}`;
	const span = el.querySelector<HTMLElement>('.tf-n')!;
	if (span.textContent !== n) span.textContent = n;
}

function filters() {
	const live = new Set<Element>();
	for (const tb of document.querySelectorAll<HTMLTableElement>('main table')) {
		const body = filterable(tb);
		if (!body) continue;
		const el = bar(tb);
		live.add(el);
		const head = tb.tHead?.rows[tb.tHead.rows.length - 1];
		const input = el.querySelector('input')!;
		if (input.placeholder !== t('tf.search')) input.placeholder = t('tf.search');
		const x = el.querySelector<HTMLElement>('.tf-x')!;
		if (x.textContent !== t('tf.reset')) x.textContent = t('tf.reset');
		// satu <select> per kolom yang isinya 2–8 nilai pendek non-angka
		const box = el.querySelector('.tf-sel')!;
		const want: { col: number; label: string; vals: string[] }[] = [];
		if (head && head.cells.length === body.rows[0]?.cells.length) {
			for (let c = 0; c < head.cells.length; c++) {
				const label = cellText(head.cells[c]);
				if (!label) continue;
				const vals = new Set<string>();
				for (const r of body.rows) { const v = r.cells[c] ? cellText(r.cells[c]) : ''; if (v) vals.add(v); if (vals.size > 8) break; }
				const arr = [...vals];
				if (arr.length >= 2 && arr.length <= 8 && arr.every((v) => v.length <= 28 && !numeric.test(v))) want.push({ col: c, label, vals: arr.sort() });
			}
		}
		const sig = want.map((w) => `${w.col}:${w.vals.join('|')}`).join(';') + t('tf.all');
		if (box.getAttribute('data-sig') !== sig) {
			const prev = new Map([...box.querySelectorAll('select')].map((s) => [s.dataset.col, s.value]));
			box.replaceChildren(...want.map((w) => {
				const s = document.createElement('select');
				s.dataset.col = String(w.col);
				s.title = w.label;
				s.append(new Option(`${w.label}: ${t('tf.all')}`, ''), ...w.vals.map((v) => new Option(v, v)));
				s.value = w.vals.includes(prev.get(String(w.col)) ?? '') ? prev.get(String(w.col))! : '';
				s.addEventListener('change', () => apply(tb));
				return s;
			}));
			box.setAttribute('data-sig', sig);
		}
		apply(tb);
	}
	for (const el of document.querySelectorAll<Bar>('.tf')) if (!live.has(el)) el.remove();
}

export function startEnhance() {
	let raf = 0;
	const run = () => { cancelAnimationFrame(raf); raf = requestAnimationFrame(() => { rowActions(); iconize(); floatLabels(); floatSiblings(); floatPlaceholders(); filters(); }); };
	window.addEventListener('resize', run);
	const mo = new MutationObserver((muts) => {
		// abaikan perubahan yang berasal dari bilah filter sendiri
		if (muts.every((m) => (m.target as Element).closest?.('.tf'))) return;
		run();
	});
	mo.observe(document.body, { childList: true, subtree: true, characterData: true });
	run();
	return () => { mo.disconnect(); window.removeEventListener('resize', run); cancelAnimationFrame(raf); };
}
