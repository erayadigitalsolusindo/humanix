<script lang="ts">
	import { fly, scale } from 'svelte/transition';
	import { flip } from 'svelte/animate';
	import { t } from '#lib/i18n/index.svelte.ts';
	import AlertIcon from '#lib/AlertIcon.svelte';
	import { alerts, dismiss, type Kind } from '#lib/alerts.svelte.ts';

	let dlg = $state<HTMLDialogElement>();
	const tone: Record<Kind, string> = { info: '#2f7fd1', success: '#17a267', warning: '#e08a00', danger: '#dc3545' };
	$effect(() => { if (alerts.ask && !dlg?.open) dlg?.showModal(); });
	function answer(ok: boolean) {
		const a = alerts.ask;
		alerts.ask = null;
		a?.done(ok, a.input?.value);
		dlg?.close();
	}
</script>

<div class="pointer-events-none fixed right-4 top-20 z-50 grid w-[min(92vw,21rem)] gap-2" aria-live="polite">
	{#each alerts.list as a (a.id)}
		<div role={a.kind === 'danger' ? 'alert' : 'status'} class="toast pointer-events-auto relative flex items-center gap-3 overflow-hidden rounded-xl border border-slate-200 bg-white py-2.5 pl-3 pr-2 text-slate-800 shadow-xl" style="--c:{tone[a.kind]}" in:fly={{ x: 60, duration: 320 }} out:scale={{ start: 0.92, duration: 160 }} animate:flip={{ duration: 220 }}>
			<AlertIcon kind={a.kind} />
			<div class="min-w-0 flex-1">
				<p class="text-[10px] font-bold uppercase tracking-wider" style="color:var(--c)">{t(`alert.${a.kind}`)}</p>
				<p class="text-[13px] leading-snug">{a.text}</p>
			</div>
			{#if a.action}<button class="shrink-0 rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs font-semibold hover:bg-slate-100" onclick={() => { a.action!.run(); dismiss(a.id); }}>{a.action.label}</button>{/if}
			<button class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg text-slate-400 hover:bg-slate-100 hover:text-slate-800" title={t('win.close')} onclick={() => dismiss(a.id)}><i class="icon-x"></i></button>
			<span class="bar" style="animation-duration:{a.ms}ms" onanimationend={() => dismiss(a.id)}></span>
		</div>
	{/each}
</div>

<dialog bind:this={dlg} aria-labelledby="ask-text" class="ask m-auto w-[min(92vw,22rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => { if (!dlg?.open) answer(false); }}>
	{#if alerts.ask}
		{@const a = alerts.ask}
		<form class="p-5 text-center" style="--c:{tone[a.kind]}" onsubmit={(e) => { e.preventDefault(); answer(true); }}>
			<AlertIcon kind={a.kind} size={52} />
			<p class="mt-3 text-[11px] font-bold uppercase tracking-wider" style="color:var(--c)">{t(`alert.${a.kind}`)}</p>
			<p id="ask-text" class="mt-1 whitespace-pre-line break-words text-sm leading-relaxed {a.input ? 'text-left' : ''}">{a.text}</p>
			{#if a.input}
				<div class="mt-4 text-left">
					<label class="label" for="ask-input">{a.input.label}</label>
					<input class="input" id="ask-input" bind:value={a.input.value} autocomplete="off" />
				</div>
			{/if}
			<div class="mt-5 grid grid-cols-2 gap-2">
				<button type="button" class="rounded-lg border border-slate-200 px-3 py-2 text-sm font-medium hover:bg-slate-100" onclick={() => answer(false)}>{t('alert.no')}</button>
				<button class="rounded-lg px-3 py-2 text-sm font-semibold text-[#fff] hover:opacity-90 disabled:opacity-50" style="background:color-mix(in srgb, var(--c) 88%, #000)" disabled={a.input?.required && !a.input.value.trim()}>{t('alert.yes')}</button>
			</div>
		</form>
	{/if}
</dialog>

<style>
	.toast { border-left: 3px solid var(--c); }
	.bar { position: absolute; inset: auto 0 0 0; height: 2px; background: var(--c); transform-origin: left; animation: shrink linear forwards; }
	.toast:hover .bar, .toast:focus-within .bar { animation-play-state: paused; }
	.ask[open] { animation: in 0.28s cubic-bezier(0.2, 1.3, 0.4, 1); }
	@keyframes shrink { to { transform: scaleX(0); } }
	@keyframes in { from { opacity: 0; transform: translateY(14px) scale(0.94); } }
	@media (prefers-reduced-motion: reduce) { .ask[open] { animation: none; } }
</style>
