<script lang="ts">
	// Pemilih tanggal/bulan/jam satu tema untuk semua <input type=date|month|time|datetime-local>.
	// Elemen aslinya tetap dipakai (bind:value, min/max, required); hanya panel bawaan peramban diganti.
	import { onMount, tick } from 'svelte';
	import { i18n, t } from '#lib/i18n/index.svelte.ts';

	const KINDS = ['date', 'month', 'time', 'datetime-local'];
	let el = $state<HTMLInputElement | null>(null);
	let pop: HTMLDivElement, home: HTMLElement;
	let style = $state('');
	let y = $state(2000), m = $state(0); // bulan yang sedang ditampilkan (0-11)
	let val = $state(''); // nilai input saat ini
	const kind = $derived(el?.type ?? 'date');
	const bcp = $derived(({ id: 'id-ID', en: 'en-GB', ja: 'ja-JP', ko: 'ko-KR', zh: 'zh-CN' } as Record<string, string>)[i18n.locale]);
	const pad = (n: number) => String(n).padStart(2, '0');
	const datePart = $derived(val.slice(0, kind === 'month' ? 7 : 10));
	const timePart = $derived(kind === 'time' ? val : val.slice(11, 16));
	const hh = $derived(timePart ? Number(timePart.slice(0, 2)) : -1), mm = $derived(timePart ? Number(timePart.slice(3, 5)) : -1);
	const monthName = (i: number, style: 'long' | 'short' = 'long') => new Intl.DateTimeFormat(bcp, { month: style }).format(new Date(2024, i, 1));
	const weekdays = $derived(Array.from({ length: 7 }, (_, i) => new Intl.DateTimeFormat(bcp, { weekday: 'short' }).format(new Date(2024, 0, 1 + i))));
	const cells = $derived.by(() => {
		const lead = (new Date(y, m, 1).getDay() + 6) % 7; // minggu mulai Senin
		return Array.from({ length: 42 }, (_, i) => new Date(y, m, 1 - lead + i));
	});
	const iso = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
	const bound = (d: string) => (el?.min && d < el.min.slice(0, d.length)) || (el?.max && d > el.max.slice(0, d.length));

	function commit(v: string) {
		if (!el) return;
		el.value = v; val = el.value;
		el.dispatchEvent(new Event('input', { bubbles: true }));
		el.dispatchEvent(new Event('change', { bubbles: true }));
	}
	const close = () => pop.hidePopover();
	function setDate(d: string) {
		if (kind === 'datetime-local') { commit(`${d}T${timePart || '00:00'}`); return; }
		commit(d); close();
	}
	function setTime(h: number, mi: number) {
		const tt = `${pad(h < 0 ? 0 : h)}:${pad(mi < 0 ? 0 : mi)}`;
		commit(kind === 'time' ? tt : `${datePart || iso(new Date())}T${tt}`);
	}
	function now() {
		const d = new Date();
		if (kind === 'time') { commit(`${pad(d.getHours())}:${pad(d.getMinutes())}`); close(); }
		else if (kind === 'month') { commit(iso(d).slice(0, 7)); close(); }
		else if (kind === 'date') { commit(iso(d)); close(); }
		else commit(`${iso(d)}T${pad(d.getHours())}:${pad(d.getMinutes())}`);
	}
	const clear = () => { if (!el?.required) { commit(''); close(); } };

	async function open(input: HTMLInputElement) {
		el = input; val = input.value;
		const base = /^\d{4}-\d{2}/.test(val) ? new Date(Number(val.slice(0, 4)), Number(val.slice(5, 7)) - 1, 1) : new Date();
		y = base.getFullYear(); m = base.getMonth();
		const r = input.getBoundingClientRect(), below = innerHeight - r.bottom, up = below < 360 && r.top > below;
		const w = Math.min(kind === 'time' ? 220 : kind === 'datetime-local' ? 420 : 290, innerWidth - 16);
		style = `left:${Math.max(8, Math.min(r.left, innerWidth - w - 8))}px;width:${w}px;${up ? `bottom:${innerHeight - r.top + 4}px` : `top:${r.bottom + 4}px`}`;
		await tick();
		// Di dalam <dialog> modal, semua elemen di luarnya tidak bisa diklik: popup dipindah ke dalam dialog itu.
		(input.closest('dialog') ?? home).append(pop);
		pop.showPopover();
		input.focus({ preventScroll: true });
		tick().then(() => pop.querySelectorAll('[data-sel]').forEach((n) => n.scrollIntoView({ block: 'center' })));
	}

	const pick = (e: Event) => {
		const i = e.target instanceof HTMLInputElement && KINDS.includes(e.target.type) && !e.target.readOnly && !e.target.disabled ? e.target : null;
		return i;
	};
	onMount(() => {
		home = pop.parentElement!;
		const click = (e: MouseEvent) => { const i = pick(e); if (i) open(i); };
		const away = (e: Event) => { if (el && !(e.target instanceof Node && pop.contains(e.target))) pop.hidePopover(); };
		document.addEventListener('click', click, true);
		document.addEventListener('scroll', away, true);
		window.addEventListener('resize', away);
		return () => { document.removeEventListener('click', click, true); document.removeEventListener('scroll', away, true); window.removeEventListener('resize', away); };
	});
	const step = (n: number) => { const d = new Date(y, m + n, 1); y = d.getFullYear(); m = d.getMonth(); };
</script>

<div bind:this={pop} popover="auto" {style} class="dp rounded-xl border border-slate-200 bg-white p-3 text-sm text-slate-800 shadow-2xl" ontoggle={(e) => { if (e.newState === 'closed') el = null; }}>
	<div class="flex gap-3">
		{#if kind !== 'time'}
			<div class="min-w-0 flex-1">
				<div class="mb-2 flex items-center justify-between">
					<button type="button" class="nav" aria-label="‹" onclick={() => step(kind === 'month' ? -12 : -1)}><i class="icon-chevron-left"></i></button>
					<span class="font-semibold capitalize">{kind === 'month' ? y : `${monthName(m)} ${y}`}</span>
					<button type="button" class="nav" aria-label="›" onclick={() => step(kind === 'month' ? 12 : 1)}><i class="icon-chevron-right"></i></button>
				</div>
				{#if kind === 'month'}
					<div class="grid grid-cols-3 gap-1">
						{#each Array.from({ length: 12 }, (_, i) => i) as i}
							{@const v = `${y}-${pad(i + 1)}`}
							<button type="button" disabled={!!bound(v)} data-sel={datePart === v ? '' : undefined} class="cell h-9 capitalize {datePart === v ? 'on' : ''}" onclick={() => setDate(v)}>{monthName(i, 'short')}</button>
						{/each}
					</div>
				{:else}
					<div class="grid grid-cols-7 text-center text-[11px] font-semibold uppercase text-slate-400">{#each weekdays as w}<span class="py-1">{w.slice(0, 3)}</span>{/each}</div>
					<div class="grid grid-cols-7 gap-0.5">
						{#each cells as d (d.getTime())}
							{@const v = iso(d)}
							<button type="button" disabled={!!bound(v)} class="cell h-8 {d.getMonth() !== m ? 'text-slate-300' : ''} {v === iso(new Date()) ? 'today' : ''} {datePart === v ? 'on' : ''}" onclick={() => setDate(v)}>{d.getDate()}</button>
						{/each}
					</div>
				{/if}
			</div>
		{/if}
		{#if kind === 'time' || kind === 'datetime-local'}
			<div class="flex gap-1 {kind === 'time' ? 'w-full' : ''}">
				{#each [[t('dp.hour'), 24, hh], [t('dp.min'), 12, mm]] as [label, n, cur] (label)}
					<div class="flex min-w-0 flex-1 flex-col">
						<span class="mb-1 text-center text-[11px] font-semibold uppercase text-slate-400">{label}</span>
						<div class="max-h-52 flex-1 overflow-y-auto rounded-lg border border-slate-200 p-0.5">
							{#each Array.from({ length: n as number }, (_, i) => (n === 12 ? i * 5 : i)) as v}
								<button type="button" data-sel={cur === v ? '' : undefined} class="cell block h-8 w-full {cur === v ? 'on' : ''}" onclick={() => (n === 24 ? setTime(v, mm) : setTime(hh, v))}>{pad(v)}</button>
							{/each}
						</div>
					</div>
				{/each}
			</div>
		{/if}
	</div>
	<div class="mt-3 flex items-center justify-between border-t border-slate-200 pt-2 text-xs">
		<button type="button" class="act" onclick={clear} disabled={el?.required}><i class="icon-x"></i>{t('dp.clear')}</button>
		<button type="button" class="act text-primary-700" onclick={now}><i class="icon-{kind === 'time' ? 'clock' : 'calendar'}"></i>{t(kind === 'date' || kind === 'month' ? 'dp.today' : 'dp.now')}</button>
	</div>
</div>

<style>
	.dp { position: fixed; inset: auto; margin: 0; }
	.nav { display: inline-flex; height: 1.9rem; width: 1.9rem; align-items: center; justify-content: center; border-radius: 0.5rem; text-transform: none; }
	.nav:hover { background: var(--color-slate-100); }
	.cell { border-radius: 0.5rem; text-transform: none; font-variant-numeric: tabular-nums; }
	.cell:hover:not(:disabled) { background: var(--color-primary-100); }
	.cell:disabled { opacity: 0.3; cursor: not-allowed; }
	.cell.today { box-shadow: inset 0 0 0 1px var(--color-primary-400); }
	.cell.on { background: var(--color-primary-600); color: #fff; font-weight: 600; }
	.act { display: inline-flex; align-items: center; gap: 0.3rem; border-radius: 0.5rem; padding: 0.3rem 0.5rem; font-weight: 500; text-transform: none; }
	.act:hover:not(:disabled) { background: var(--color-slate-100); }
	.act:disabled { opacity: 0.4; }
</style>
