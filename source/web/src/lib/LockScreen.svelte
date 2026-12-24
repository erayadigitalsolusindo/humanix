<script lang="ts">
	// Kunci layar (Ctrl+Alt+L atau sesi habis karena tidak ada aktivitas): menutupi meja kerja sampai PIN benar. Sesi tetap hidup; ini penghalang di layar, bukan logout.
	import { ApiError, api } from '#lib/api';
	import { auth } from '#lib/auth.svelte';
	import Avatar from '#lib/Avatar.svelte';

	let { idle, onunlock, onlogout }: { idle: boolean; onunlock: () => void; onlogout: () => void } = $props();
	let resumed = $state(false); // sesi habis: pilih lanjut kerja dulu, baru PIN
	const choosing = $derived(idle && !resumed);
	let pin = $state(''), error = $state(''), busy = $state(false), now = $state(new Date());
	let input = $state<HTMLInputElement>();
	let shown = $state(-1), hide: ReturnType<typeof setTimeout>; // kotak yang angkanya masih terlihat sebelum berubah jadi bulatan

	$effect(() => {
		(document.activeElement as HTMLElement | null)?.blur(); // fokus jangan tertinggal di jendela (iframe) di belakang
		input?.focus();
		const c = setInterval(() => (now = new Date()), 15000);
		return () => { clearInterval(c); clearTimeout(hide); };
	});

	function typed(e: Event & { currentTarget: HTMLInputElement }) {
		clearTimeout(hide);
		error = '';
		shown = (e as unknown as InputEvent).inputType?.startsWith('insert') ? e.currentTarget.value.slice(0, e.currentTarget.selectionStart ?? 0).replace(/\D/g, '').length - 1 : -1;
		hide = setTimeout(() => (shown = -1), 700);
		pin = pin.replace(/\D/g, '').slice(0, 6);
		submit();
	}
	async function submit() {
		if (busy || !/^\d{6}$/.test(pin)) return;
		busy = true; error = '';
		try {
			await api('/api/v1/auth/pin/verify', { method: 'POST', body: JSON.stringify({ pin }) });
			onunlock();
		} catch (x) {
			if (x instanceof ApiError && x.code === 'HR-AUTH-031') return onunlock(); // PIN dihapus di tempat lain: tidak ada yang bisa dicocokkan
			error = x instanceof ApiError ? x.message : 'Gagal menghubungi server.'; pin = '';
			input?.focus();
		} finally { busy = false; }
	}
	const hhmm = $derived(now.toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' }).replace('.', ':'));
	const day = $derived(now.toLocaleDateString('id-ID', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' }));
</script>

<div role="dialog" aria-modal="true" aria-labelledby="lock-title" class="lock fixed inset-0 z-[100] flex flex-col overflow-y-auto text-[#fff] lg:flex-row">
	<div class="flex flex-1 flex-col items-center justify-end px-6 pb-8 pt-12 text-center lg:items-start lg:p-16 lg:text-left">
		<p class="text-7xl font-extralight leading-none tabular-nums tracking-tight lg:text-[9rem]">{hhmm}</p>
		<p class="mt-3 text-base text-[#fff]/70 lg:mt-5 lg:text-xl">{day}</p>
	</div>
	<div class="flex flex-[2] flex-col items-center gap-8 border-[#fff]/10 px-6 pb-8 lg:w-[28rem] lg:flex-none lg:border-l lg:bg-[#000]/25 lg:px-12 lg:py-12">
		<div class="flex w-full max-w-xs flex-col items-center gap-8 lg:my-auto">
			<div class="flex flex-col items-center text-center">
				<Avatar class="h-24 w-24 text-3xl ring-4 ring-[#fff]/15" />
				<h2 id="lock-title" class="mt-5 text-xl font-semibold text-[#fff]">{auth.me?.account.name}</h2>
				<p class="mt-2 flex items-center gap-1.5 rounded-full bg-[#fff]/10 px-3 py-1 text-xs text-[#fff]/80"><i class="icon-lock" aria-hidden="true"></i>{idle ? 'Sesi habis karena tidak ada aktivitas' : 'Layar terkunci'}</p>
			</div>
			{#if choosing}
				<button type="button" class="flex w-full items-center justify-center gap-2 rounded-xl bg-[#fff] py-3 text-sm font-semibold text-primary-950 hover:opacity-90" onclick={() => (resumed = true)}><i class="icon-play" aria-hidden="true"></i>Lanjut kerja</button>
			{:else}
				<div class="w-full">
					<label class="sr-only" for="lock-pin">PIN</label>
					<div class="group relative {error ? 'shake' : ''}">
						<!-- Satu isian transparan di atas enam kotak. type=text + one-time-code: peramban tidak menawarkan sandi tersimpan (autocomplete=off diabaikan untuk type=password). -->
						<input id="lock-pin" bind:this={input} bind:value={pin} oninput={typed} readonly={busy} aria-describedby="lock-msg" aria-invalid={!!error}
							type="text" inputmode="numeric" autocomplete="one-time-code" data-nofl data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
							class="absolute inset-0 z-10 h-full w-full opacity-0" />
						<div class="grid grid-cols-6 gap-2 {busy ? 'animate-pulse' : ''}" aria-hidden="true">
							{#each Array(6) as _, i (i)}
								<span class="flex h-14 items-center justify-center rounded-xl border text-2xl font-semibold tabular-nums transition-colors {error ? 'border-[#f87171] bg-[#f87171]/10' : i < pin.length ? 'border-[#fff]/50 bg-[#fff]/15' : 'border-[#fff]/20 bg-[#fff]/5'} {i === pin.length ? 'group-focus-within:border-[#fff] group-focus-within:ring-4 group-focus-within:ring-[#fff]/15' : ''}">
									{#if i < pin.length}{#if i === shown}{pin[i]}{:else}<span class="dot h-3 w-3 rounded-full bg-[#fff]"></span>{/if}{/if}
								</span>
							{/each}
						</div>
					</div>
					<div id="lock-msg" class="mt-4 min-h-5 text-center text-sm">
						{#if busy}<i class="icon-loader-circle inline-block animate-spin" aria-hidden="true"></i>
						{:else if error}<p class="text-[#fecaca]" role="alert">{error}</p>
						{:else}<p class="text-[#fff]/60">Masukkan PIN untuk membuka kunci</p>{/if}
					</div>
				</div>
			{/if}
		</div>
		<button type="button" class="flex items-center gap-2 rounded-lg px-4 py-2 text-sm text-[#fff]/70 hover:bg-[#fff]/10 hover:text-[#fff]" onclick={onlogout}><i class="icon-log-out" aria-hidden="true"></i>Keluar</button>
	</div>
</div>

<style>
	/* Selalu gelap di kedua tema: primary-400/500/950 tidak dibalik mode gelap (app.css). */
	.lock { background: radial-gradient(70% 60% at 15% 0%, color-mix(in srgb, var(--color-primary-500) 60%, transparent), transparent 70%), radial-gradient(50% 60% at 60% 110%, color-mix(in srgb, var(--color-primary-400) 35%, transparent), transparent 70%), color-mix(in srgb, var(--color-primary-950) 90%, transparent); backdrop-filter: blur(24px); }
	.dot { animation: pop 0.15s ease-out; }
	.shake { animation: shake 0.35s ease-in-out; }
	@keyframes pop { from { transform: scale(0.3); } }
	@keyframes shake { 20%, 60% { transform: translateX(-6px); } 40%, 80% { transform: translateX(6px); } }
	@media (prefers-reduced-motion: reduce) { .dot, .shake { animation: none; } }
</style>
