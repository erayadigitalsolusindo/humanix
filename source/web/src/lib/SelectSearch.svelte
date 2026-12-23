<script lang="ts">
	// Satu popup pencarian untuk semua <select> di halaman. Elemen aslinya tetap dipakai
	// (bind:value, required, onchange), hanya daftar bawaan peramban yang diganti.
	import { onMount, tick, untrack } from 'svelte';
	import { t } from '#lib/i18n/index.svelte.ts';

	let sel = $state<HTMLSelectElement | null>(null);
	let opts = $state<{ i: number; text: string; off: boolean; hdr: boolean; no: boolean; blank: boolean; depth: number; srv: boolean }[]>([]);
	let q = $state(''), hi = $state(0), style = $state('');
	let pop: HTMLDivElement, input: HTMLInputElement, list: HTMLUListElement;
	let home: HTMLElement;
	let armed: HTMLSelectElement | null = null;
	const found = $derived.by(() => {
		const words = q.toLowerCase().split(/\s+/).filter(Boolean);
		return opts.filter((o) => o.srv || words.every((w) => o.text.toLowerCase().includes(w))); // srv: sudah disaring server
	});
	const read = (s: HTMLSelectElement) => [...s.options].filter((o) => !o.hidden).map((o) => ({ i: o.index, text: o.text.trim() || t('bank.choose'), off: o.disabled, hdr: o.classList.contains('hdr'), no: o.classList.contains('no'), blank: !o.value, depth: Number(o.dataset.depth) || 0, srv: 'r' in o.dataset }));

	// Pilihan dari server (MasterSelect): kirim kata kunci ke <select>-nya, lalu baca ulang isinya begitu berubah.
	let more = $state(false), timer = 0;
	const remote = (s: HTMLSelectElement | null) => !!s && 'remote' in s.dataset;
	const ask = (s: HTMLSelectElement, text: string) => s.dispatchEvent(new CustomEvent('optsearch', { detail: text.trim() }));
	function typed() {
		clearTimeout(timer);
		const s = sel;
		if (s && remote(s)) timer = window.setTimeout(() => ask(s, q), 200);
		tick().then(() => { hi = firstOn(found); show(); });
	}
	$effect(() => {
		const s = sel;
		if (!s || !remote(s)) { more = false; return; }
		const sync = () => { opts = read(s); more = 'more' in s.dataset; if (untrack(() => q)) tick().then(() => (hi = firstOn(found))); };
		sync();
		const mo = new MutationObserver(sync);
		mo.observe(s, { childList: true, characterData: true, subtree: true, attributes: true, attributeFilter: ['data-q', 'data-more'] });
		return () => { mo.disconnect(); clearTimeout(timer); ask(s, ''); };
	});

	const firstOn = (l: typeof opts) => Math.max(0, l.findIndex((o) => !o.off && !o.blank));
	const asSelect = (e: Event) => (e.target instanceof HTMLSelectElement && !e.target.multiple && !e.target.disabled ? e.target : null);

	async function open(s: HTMLSelectElement, seed = '') {
		opts = read(s);
		q = seed;
		// Belum ada pilihan: langsung sorot yang pertama bisa dipilih, bukan deretan akun merah.
		hi = seed || (!s.value && opts.some((o) => o.no)) ? firstOn(found) : Math.max(0, opts.findIndex((o) => o.i === s.selectedIndex));
		sel = s;
		if (seed) typed();
		const r = s.getBoundingClientRect(), below = innerHeight - r.bottom, up = below < 260 && r.top > below;
		const w = Math.min(Math.max(r.width, 240), innerWidth - 16);
		style = `left:${Math.max(8, Math.min(r.left, innerWidth - w - 8))}px;width:${w}px;max-height:${Math.min(340, (up ? r.top : below) - 12)}px;${up ? `bottom:${innerHeight - r.top + 4}px` : `top:${r.bottom + 4}px`}`;
		await tick();
		s.focus({ preventScroll: true }); // fokus kembali ke sini saat popup ditutup
		// Di dalam <dialog> modal, semua elemen di luarnya tidak bisa diklik: popup dipindah ke dalam dialog itu.
		(s.closest('dialog') ?? home).append(pop);
		pop.showPopover();
		input.focus({ preventScroll: true });
		show('center');
	}
	const show = (block: ScrollLogicalPosition = 'nearest') => tick().then(() => list.querySelector('[data-hi]')?.scrollIntoView({ block }));

	function choose(o?: { i: number; off: boolean }) {
		const s = sel;
		if (!s || !o || o.off) return;
		pop.hidePopover();
		if (s.selectedIndex === o.i) return;
		s.selectedIndex = o.i;
		s.dispatchEvent(new Event('input', { bubbles: true }));
		s.dispatchEvent(new Event('change', { bubbles: true }));
	}

	function keys(e: KeyboardEvent) {
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			e.preventDefault();
			for (let n = found.length; n--; ) { // lewati yang tidak bisa dipilih
				hi = (hi + (e.key === 'ArrowDown' ? 1 : -1) + found.length) % found.length;
				if (!found[hi].off) break;
			}
			show();
		} else if (e.key === 'Enter') {
			e.preventDefault();
			if (!remote(sel) || sel!.dataset.q === q.trim()) choose(found[hi]); // hasil untuk ketikan ini belum datang: jangan memilih yang lama
		} else if (e.key === 'Tab') pop.hidePopover();
	}

	onMount(() => {
		home = pop.parentElement!;
		// Daftar bawaan dibuka peramban saat mousedown; popup baru dibuka saat click supaya tidak langsung ditutup light-dismiss.
		const down = (e: MouseEvent) => {
			const s = e.button === 0 ? asSelect(e) : null;
			armed = s && s !== sel ? s : null;
			if (s) e.preventDefault();
		};
		const click = (e: MouseEvent) => {
			if (armed && e.target === armed) open(armed);
			armed = null;
		};
		const key = (e: KeyboardEvent) => {
			const s = asSelect(e);
			if (!s || e.ctrlKey || e.metaKey || (s.hasAttribute('data-cell') && ['Enter', 'ArrowDown', 'ArrowUp'].includes(e.key))) return; // data-cell: tombol ini untuk pindah sel
			const typed = e.key.length === 1 && e.key !== ' ';
			if (typed || [' ', 'Enter', 'ArrowDown', 'ArrowUp'].includes(e.key)) {
				e.preventDefault();
				open(s, typed ? e.key : '');
			}
		};
		const away = (e: Event) => {
			if (sel && !(e.target instanceof Node && pop.contains(e.target))) pop.hidePopover();
		};
		document.addEventListener('mousedown', down, true);
		document.addEventListener('click', click, true);
		document.addEventListener('keydown', key, true);
		document.addEventListener('scroll', away, true);
		window.addEventListener('resize', away);
		return () => {
			document.removeEventListener('mousedown', down, true);
			document.removeEventListener('click', click, true);
			document.removeEventListener('keydown', key, true);
			document.removeEventListener('scroll', away, true);
			window.removeEventListener('resize', away);
		};
	});
</script>

<div bind:this={pop} popover="auto" {style} class="pop rounded-xl border border-slate-200 bg-white text-sm text-slate-800 shadow-2xl" ontoggle={(e) => { if (e.newState === 'closed') sel = null; }}>
	<div class="relative border-b border-slate-200 p-1">
		<i class="icon-search pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-slate-400"></i>
		<input bind:this={input} data-nofl bind:value={q} oninput={typed} onkeydown={keys} placeholder={t('sel.search')} aria-label={t('sel.search')} role="combobox" aria-expanded={!!sel} aria-controls="sel-list" aria-activedescendant={found[hi] ? `sel-${found[hi].i}` : undefined} autocomplete="off" class="w-full rounded-lg border border-slate-200 py-1 pl-8 pr-2 text-[13px] outline-none focus:border-primary-400" />
	</div>
	<ul bind:this={list} id="sel-list" role="listbox" aria-label={t('sel.search')} class="min-h-0 flex-1 overflow-y-auto p-0.5">
		{#each found as o, n (o.i)}
			<!-- svelte-ignore a11y_click_events_have_key_events -->
			<li id="sel-{o.i}" role="option" aria-selected={sel?.selectedIndex === o.i} aria-disabled={o.off} data-hi={n === hi && !o.off ? '' : undefined} style={o.depth && !q ? `padding-left:${0.5 + o.depth * 0.9}rem` : undefined} class="!mb-0 flex items-center gap-1.5 rounded px-2 py-px text-[13px] leading-5 {o.hdr || o.no ? `cursor-not-allowed text-red-600 ${o.hdr ? 'font-semibold' : ''}` : o.off ? 'opacity-40' : 'cursor-pointer'} {n === hi && !o.off ? 'bg-primary-100 text-primary-900' : ''}" onmousemove={() => (hi = n)} onmousedown={(e) => e.preventDefault()} onclick={() => choose(o)}>
				<span class="min-w-0 flex-1 break-words">{o.text}</span>{#if sel?.selectedIndex === o.i}<i class="icon-check shrink-0"></i>{/if}
			</li>
		{:else}<li class="px-3 py-4 text-center text-slate-500">{t('sel.none')}</li>{/each}
		{#if more}<li role="presentation" class="!mb-0 px-3 py-1.5 text-xs text-slate-500">{t('sel.more')}</li>{/if}
	</ul>
</div>

<style>
	.pop { position: fixed; inset: auto; margin: 0; padding: 0; overflow: hidden; }
	.pop:popover-open { display: flex; flex-direction: column; }
</style>
