<script lang="ts">
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { ApiError } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import { notify } from '#lib/alerts.svelte.ts';
  import { brand } from '#lib/brand.svelte.ts';
  import { enterFull } from '#lib/fullscreen.ts';
  import { menu } from '#lib/menu.ts';
  import { safeNext } from '#lib/next';
  import ThemeButton from '#lib/ThemeButton.svelte';
  import { API_BASE, consumeHashTokens, getAccessToken } from '#lib/tokens';

  let email = $state('');
  let password = $state('');
  let totp = $state('');
  let needTotp = $state(false);
  let showPass = $state(false);
  let error = $state('');
  let busy = $state(false);
  let ssoError = $derived(page.url.searchParams.get('sso_error'));
  const next = safeNext(page.url.searchParams.get('next'));
  const ssoBack = encodeURIComponent('/auth/callback' + (next && `?next=${encodeURIComponent(next)}`));

  const SSO_MESSAGES: Record<string, string> = {
    state: 'Sesi masuk Eraya SSO kedaluwarsa. Coba lagi.',
    denied: 'Masuk dengan Eraya SSO dibatalkan.',
    exchange: 'Gagal menukar kode Eraya SSO. Coba lagi.',
    token: 'Identitas dari Eraya SSO tidak valid.',
    email: 'Akun Eraya Anda tidak memiliki email.',
    disabled: 'Akun Anda dinonaktifkan. Hubungi admin HR.',
    unverified: 'Email akun HR Anda belum diverifikasi. Masuk dengan email + sandi, lalu verifikasi email di Profil sebelum memakai Eraya SSO.',
    no_app: 'Akun Anda tidak punya akses ke aplikasi apa pun. Hubungi admin HR.',
    server: 'Terjadi kesalahan saat masuk dengan Eraya SSO.'
  };

  $effect(() => {
    // Bila token sudah ada (mis. baru kembali dari SSO), langsung ke dasbor atau portal.
    if (consumeHashTokens() || getAccessToken()) {
      auth
        .init()
        .then(() => {
          if (auth.me) goto(next || auth.home, { replaceState: true });
        })
        .catch(() => undefined);
    }
  });

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    busy = true;
    try {
      await auth.login(email, password, totp);
      enterFull();
      notify('success', `Selamat datang, ${auth.me?.account.name ?? ''}`);
      await goto(next || auth.home, { replaceState: true });
    } catch (err) {
      if (err instanceof ApiError && err.code === 'HR-AUTH-015') {
        needTotp = true; // akun ber-MFA: minta kode autentikator lalu kirim ulang
      }
      error = err instanceof ApiError ? err.message : 'Gagal masuk. Coba lagi.';
    } finally {
      busy = false;
    }
  }

  const points = ['Presensi wajah dan GPS dari ponsel karyawan', 'Payroll, PPh 21, dan BPJS dihitung otomatis', 'Cuti, lembur, dan kasbon dengan persetujuan bertingkat', 'Jurnal gaji terkirim langsung ke IAS'];
  // [ikon, kiri%, atas%, ukuran px, jeda s, durasi s]
  const floats = [['users', 8, 12, 42, 0, 9], ['receipt', 84, 9, 36, -2, 7], ['banknote', 88, 46, 40, -4, 10], ['fingerprint', 5, 52, 44, -1, 8], ['chart-column', 74, 88, 36, -3, 9], ['wallet', 16, 90, 34, -5, 7], ['calendar-days', 91, 28, 34, -2.5, 11], ['clock', 42, 93, 34, -6, 8]] as const;
  // Angka menu diambil dari menu yang ada; 9 = jumlah laporan payroll di /reports.
  const stats = [[menu.flatMap((g) => g.items).length, 'Menu kerja'], [9, 'Laporan payroll'], [menu.length, 'Kelompok fitur']] as const;
  const input = 'h-12 w-full rounded-lg bg-sunken-bordered ps-10 text-[13px] outline-none transition focus:ring-2 focus:ring-primary-400/40';
  const trend = 'M0 58C40 54 60 60 95 46S150 50 185 36S240 44 275 26S335 30 400 8';
</script>

<svelte:head><title>{brand.name}</title></svelte:head>

<div class="fixed right-4 top-4 z-20"><ThemeButton /></div>
<div class="grid min-h-dvh lg:grid-cols-[minmax(0,1.05fr)_minmax(0,1fr)]">
	<!-- Kiri: panel merek -->
	<section class="brand relative hidden flex-col justify-center gap-8 overflow-hidden px-12 py-10 text-[#fff]/80 lg:flex">
		<div class="dots absolute inset-0" aria-hidden="true"></div>
		<div class="blob -left-24 -top-24 size-96 bg-primary-500/40" aria-hidden="true"></div>
		<div class="blob -bottom-24 -right-24 size-96 bg-primary-400/25" style="animation-delay:-6s" aria-hidden="true"></div>
		{#each floats as [n, l, tp, size, d, dur] (n)}<i class="icon-{n} float" style="left:{l}%;top:{tp}%;font-size:{size}px;animation-delay:{d}s;animation-duration:{dur}s" aria-hidden="true"></i>{/each}

		<div class="rise relative" style="animation-delay:.2s">
			<h2 class="mb-3 text-[clamp(1.7rem,2.8vw,2.6rem)] font-extrabold leading-[1.15] text-[#fff]">Kelola karyawan, kehadiran, dan gaji dalam satu tempat.</h2>
			<p class="mb-7 text-[15px] leading-relaxed">Terhubung ke Intelligent Accounting System (IAS). Presensi wajah berjalan lokal di perangkat, data tetap di kendali rumah sakit.</p>
			<div class="rounded-lg border border-[#fff]/10 bg-[#fff]/[0.06] px-5 py-4">
				<div class="flex items-center gap-2 text-[13px] font-semibold text-[#fff]"><span class="dot"></span>HRIS · Absensi · Penggajian</div>
				<svg class="my-2.5 block h-[66px] w-full" viewBox="0 0 400 66" preserveAspectRatio="none" fill="none" stroke="var(--lite)" stroke-width="2" aria-hidden="true"><path d={trend} stroke-opacity="0.3" /><path class="run" d={trend} pathLength="100" /></svg>
				<div class="grid grid-cols-3 gap-3">
					{#each stats as [n, label] (label)}<div><b class="block text-2xl tabular-nums text-[#fff]">{n}</b><span class="text-xs">{label}</span></div>{/each}
				</div>
			</div>
		</div>

		<ul class="rise relative grid gap-x-6 gap-y-2.5 text-[13px] text-[#fff] xl:grid-cols-2" style="animation-delay:.4s">
			{#each points as text (text)}<li class="flex items-start gap-2"><i class="icon-circle-check mt-0.5 shrink-0 text-[15px] text-[var(--lite)]"></i>{text}</li>{/each}
		</ul>
	</section>

	<!-- Kanan: form -->
	<div class="side relative flex flex-col items-center justify-center overflow-hidden px-6 pb-6 pt-20">
		<div class="blob -right-20 -top-20 size-72 bg-primary-400/15" aria-hidden="true"></div>
		<div class="blob -bottom-24 -left-24 size-80 bg-primary-400/20" style="animation-delay:-7s" aria-hidden="true"></div>
		<div class="rise relative w-full max-w-[400px]">
			<h1 class="text-center text-[26px] font-bold text-slate-900">{brand.name}</h1>
			<img src={brand.logo || '/logo.webp'} alt="" class="logo mx-auto -mb-1 w-44 lg:-mb-2 lg:-mt-1 lg:w-64" />
			<p class="text-center text-sm text-slate-500">Gunakan akun HR atau Eraya SSO rumah sakit.</p>

			<a href={`${API_BASE}/api/v1/auth/sso/start?redirect=${ssoBack}`} data-sveltekit-reload class="btn btn-outline mt-6 h-10 w-full justify-center gap-2 !px-2 !text-[12.5px]">
				<svg viewBox="0 0 440 510" class="h-4 w-auto" aria-hidden="true"><path fill="currentColor" d="M223 0 306 52 88 180v99l302-177 49 28v52L45 406 0 380V130Z" /><path fill="#FF6900" d="m132 456 307-177v101L217 508Z" /></svg>Masuk dengan Eraya SSO
			</a>
			<div class="flex items-center gap-3 my-6">
				<span class="flex-1 h-px bg-border-subtle"></span>
				<span class="text-[11px] font-medium text-tertiary">atau</span>
				<span class="flex-1 h-px bg-border-subtle"></span>
			</div>

			<form class="space-y-4 mt-6" onsubmit={submit}>
				{#if error || ssoError}<p role="alert" class="text-[12.5px] rounded-lg px-3 py-2 text-[var(--color-danger-600)] bg-[color-mix(in_oklab,var(--color-danger-500)_10%,transparent)]">{error || (SSO_MESSAGES[ssoError ?? ''] ?? 'Gagal masuk dengan Eraya SSO. Coba lagi.')}</p>{/if}

				<!-- Label mengambang memakai mekanisme global (enhance.ts floatPlaceholders): placeholder jadi label yang naik saat diisi. -->
				<div class="relative">
					<label for="email" class="sr-only">Email atau username</label>
					<i class="icon-mail pointer-events-none absolute start-3 top-1/2 -translate-y-1/2 text-[15px] text-tertiary"></i>
					<input id="email" type="text" bind:value={email} placeholder="Email atau username" autocomplete="username" autocapitalize="none" spellcheck="false" required class="{input} pe-3" />
				</div>
				<div class="relative">
					<label for="password" class="sr-only">Kata sandi</label>
					<i class="icon-lock pointer-events-none absolute start-3 top-1/2 -translate-y-1/2 text-[15px] text-tertiary"></i>
					<input id="password" type={showPass ? 'text' : 'password'} bind:value={password} placeholder="Kata sandi" autocomplete="current-password" required class="{input} pe-10" />
					<button type="button" class="absolute end-3 top-1/2 -translate-y-1/2 text-tertiary" aria-label={showPass ? 'Sembunyikan sandi' : 'Lihat sandi'} onclick={() => (showPass = !showPass)}>
						<i class={showPass ? 'icon-eye-off text-[15px]' : 'icon-eye text-[15px]'}></i>
					</button>
				</div>
				{#if needTotp}
					<div class="relative">
						<label for="totp" class="sr-only">Kode autentikator (6 digit)</label>
						<i class="icon-shield-check pointer-events-none absolute start-3 top-1/2 -translate-y-1/2 text-[15px] text-tertiary"></i>
						<input id="totp" bind:value={totp} placeholder="Kode autentikator (6 digit)" autocomplete="one-time-code" inputmode="numeric" maxlength="6" pattern={'[0-9]{6}'} required class="{input} pe-3" />
					</div>
				{/if}

				<button type="submit" disabled={busy} class="btn btn-primary w-full justify-center !text-[13px] disabled:opacity-60">
					Masuk<i class={busy ? 'icon-loader-circle animate-spin text-[13px]' : 'icon-arrow-right text-[13px]'}></i>
				</button>
			</form>

			<p class="text-center text-[12.5px] mt-6 text-slate-500">Belum punya akun? Minta undangan email ke admin HR.</p>
			<p class="text-center text-[12px] mt-2"><a href="/developers" class="text-slate-500 hover:underline">Dokumentasi API</a></p>
		</div>
	</div>
</div>

<style>
	/* Panel ini selalu gelap di kedua tema: primary-400/500/950 tidak dibalik mode gelap (app.css). */
	.brand { --lite: color-mix(in srgb, var(--color-primary-400) 70%, #fff); background: radial-gradient(80% 60% at 100% 0%, color-mix(in srgb, var(--color-primary-400) 30%, transparent), transparent 65%), radial-gradient(60% 50% at 0% 100%, color-mix(in srgb, var(--color-primary-500) 45%, transparent), transparent 70%), var(--color-primary-950); }
	.dots { background: radial-gradient(rgb(255 255 255 / 0.14) 1.2px, transparent 1.6px) 0 0 / 22px 22px; mask-image: radial-gradient(90% 80% at 50% 50%, #000 30%, transparent 100%); }
	.side { background: radial-gradient(circle at 1px 1px, color-mix(in srgb, var(--color-primary-400) 22%, transparent) 1px, transparent 1.4px) 0 0 / 22px 22px, linear-gradient(160deg, var(--color-primary-50), var(--color-white) 55%); }
	.blob { position: absolute; pointer-events: none; border-radius: 999px; filter: blur(64px); animation: drift 14s ease-in-out infinite alternate; }
	.float { position: absolute; pointer-events: none; color: rgb(255 255 255 / 0.1); animation: float ease-in-out infinite alternate; }
	.dot { width: 8px; height: 8px; border-radius: 99px; background: var(--lite); animation: pulse 1.8s infinite; }
	.run { stroke-dasharray: 14 86; stroke-linecap: round; animation: run 5s linear infinite; }
	.rise { animation: rise 0.7s cubic-bezier(0.2, 0.7, 0.2, 1) both; }
	@keyframes drift { to { transform: translate(50px, 40px) scale(1.15); } }
	@keyframes float { from { transform: rotate(-6deg); } to { transform: translate(10px, -22px) rotate(8deg); } }
	@keyframes pulse { 50% { opacity: 0.35; } }
	@keyframes run { from { stroke-dashoffset: 100; } to { stroke-dashoffset: 0; } }
	@keyframes rise { from { opacity: 0; transform: translateY(18px); } }
	@media (prefers-reduced-motion: reduce) { .blob, .float, .dot, .run, .rise { animation: none; } }
</style>
