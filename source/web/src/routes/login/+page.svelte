<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import { notify } from '#lib/alerts.svelte.ts';
  import { appName, brand, logo } from '#lib/brand.svelte.ts';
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
  // Akun terkunci: angka menit di pesan server dihitung mundur sampai kunci terbuka.
  let lockedUntil = $state(0);
  $effect(() => {
    if (!lockedUntil) return;
    const timer = setInterval(() => {
      const minutes = Math.ceil((lockedUntil - Date.now()) / 60_000);
      error = minutes > 0 ? error.replace(/\d+ menit/, `${minutes} menit`) : '';
      if (minutes <= 0) lockedUntil = 0;
    }, 1000);
    return () => clearInterval(timer);
  });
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
    lockedUntil = 0;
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
      const wait = err instanceof ApiError ? Number(err.details?.retry_after) : 0;
      if (wait) lockedUntil = Date.now() + wait * 1000;
    } finally {
      busy = false;
    }
  }

  // Tombol Eraya SSO hanya tampil bila servernya sudah diatur.
  let sso = $state(false);
  onMount(async () => { sso = await api<{ eraya_sso: boolean }>('/api/v1/auth/config', {}, { auth: false }).then((c) => c.eraya_sso, () => false); });
  const showSso = $derived(sso && !brand.hide_sso);

  // Panel kiri: umum, atau gaya rumah sakit yang disalin dari login SIMRS (eraya_simrs, kelas au-*).
  const hospital = $derived(brand.login_style === 'hospital');
  // [ikon, kiri%, atas%, ukuran rem, jeda s, durasi s]
type Float = [string, number, number, number, number, number];
  const FLOATS: Record<'general' | 'hospital', Float[]> = {
    general: [['users', 8, 12, 2.6, 0, 9], ['receipt', 84, 9, 2.2, -2, 7], ['banknote', 88, 46, 2.5, -4, 10], ['fingerprint', 5, 52, 2.7, -1, 8], ['chart-column', 74, 88, 2.2, -3, 9], ['wallet', 16, 90, 2.1, -5, 7], ['calendar-days', 91, 28, 2.1, -2.5, 11], ['clock', 42, 93, 2.1, -6, 8]],
    hospital: [['heart-pulse', 8, 14, 2.6, 0, 9], ['pill', 82, 10, 2.2, -2, 7], ['thermometer', 90, 48, 2.4, -4, 10], ['hospital', 6, 58, 2.8, -1, 8], ['bandage', 70, 84, 2.2, -3, 9], ['droplet', 18, 88, 2, -5, 7], ['clipboard-plus', 52, 6, 2, -2.5, 11], ['activity', 40, 92, 2.2, -6, 8]]
  };
  const floats = $derived(FLOATS[hospital ? 'hospital' : 'general']);
  // shortcut: angka contoh, sama seperti di SIMRS; ganti bila SIMRS punya endpoint statistik publik.
  type Stat = [number, string, string];
  const HOSPITAL_STATS: Stat[] = [[34, '', 'Pasien di poli'], [128, '', 'Kunjungan hari ini'], [14, 'mnt', 'Rata-rata tunggu']];
  // Angka menu diambil dari menu yang ada; 9 = jumlah laporan payroll di /reports.
  const GENERAL_STATS: Stat[] = [[menu.flatMap((g) => g.items).filter((x) => !x.ias).length, '', 'Menu kerja'], [9, '', 'Laporan payroll'], [menu.length, '', 'Kelompok fitur']];
  const stats = $derived(hospital ? HOSPITAL_STATS : GENERAL_STATS);
  const points = ['Presensi wajah dan GPS dari ponsel karyawan', 'Payroll, PPh 21, dan BPJS dihitung otomatis', 'Cuti, lembur, dan kasbon dengan persetujuan bertingkat', 'Slip gaji, laporan, dan bukti potong siap unduh'];
  let progress = $state(0);
  onMount(() => {
    const start = performance.now();
    let frame = requestAnimationFrame(function tick(now) {
      const p = Math.min(Math.max(now - start, 0) / 1400, 1);
      progress = 1 - (1 - p) ** 3;
      if (p < 1) frame = requestAnimationFrame(tick);
    });
    return () => cancelAnimationFrame(frame);
  });
  const input = 'h-12 w-full rounded-lg bg-sunken-bordered ps-10 text-[13px] outline-none transition focus:ring-2 focus:ring-primary-400/40';
  const org = $derived(appName() || 'Rumah sakit kami');
  const initials = $derived(org.split(' ').slice(0, 2).map((w) => w[0].toUpperCase()).join(''));
  // Foto latar ditutup warna panel supaya tulisan putih tetap terbaca.
  const photo = $derived(brand.login_bg && `linear-gradient(color-mix(in srgb, var(--base) 60%, transparent), color-mix(in srgb, var(--base) 85%, transparent)), url("${brand.login_bg}") center / cover`);
  const ecg = 'M0 40h70l8-12 7 26 9-46 8 46 7-14h60l6-8 6 8h70l8-12 7 26 9-46 8 46 7-14h55';
  const trend = 'M0 58C40 54 60 60 95 46S150 50 185 36S240 44 275 26S335 30 400 8';
</script>

<svelte:head><title>{appName() || 'Masuk'}</title></svelte:head>

<div class="fixed right-4 top-4 z-20"><ThemeButton /></div>
<div class="grid min-h-dvh lg:grid-cols-[minmax(0,1.05fr)_minmax(0,1fr)]">
	<!-- Kiri: panel merek -->
	<section class="brand {hospital ? 'hospital justify-between' : 'justify-center'} relative hidden flex-col gap-8 overflow-hidden px-12 py-10 text-[#fff]/80 lg:flex" aria-label="Tentang aplikasi" style:background={photo || undefined}>
		<div class="dots absolute inset-0" aria-hidden="true"></div>
		<div class="blob -left-24 -top-24 size-96 bg-[color-mix(in_srgb,var(--main)_40%,transparent)]" aria-hidden="true"></div>
		<div class="blob -bottom-24 -right-24 size-96 bg-[color-mix(in_srgb,var(--lite)_25%,transparent)]" style="animation-delay:-6s" aria-hidden="true"></div>
		{#each floats as [n, l, tp, size, d, dur] (n)}<i class="icon-{n} float" style="left:{l}%;top:{tp}%;font-size:{size}rem;animation-delay:{d}s;animation-duration:{dur}s" aria-hidden="true"></i>{/each}

		{#if hospital}<img src={logo()} alt={appName()} class="biglogo relative mx-auto block max-h-40 w-full max-w-[520px] object-contain" />{/if}

		<div class="rise relative" style="animation-delay:.2s">
			<h2 class="mb-3 text-[clamp(1.7rem,2.8vw,2.6rem)] font-extrabold leading-[1.15] text-[#fff]">{brand.headline || (hospital ? 'Kesembuhan Anda, Harapan Kami' : 'Kelola karyawan, kehadiran, dan gaji dalam satu tempat.')}</h2>
			<p class="mb-7 text-[15px]">{brand.tagline || (hospital ? 'Pelayanan pasien, kepegawaian, dan keuangan rumah sakit, terhubung dalam satu sistem kerja.' : 'Presensi wajah berjalan di perangkat karyawan, dan datanya tetap di kendali perusahaan Anda.')}</p>
			<div class="rounded-lg border border-[#fff]/10 bg-[#fff]/[0.06] px-5 py-4">
				<div class="flex items-center gap-2 text-[13px] font-semibold text-[#fff]"><span class="dot"></span>{hospital ? 'Rumah sakit saat ini' : 'HRIS · Absensi · Penggajian'}</div>
				<svg class="my-2.5 block h-[70px] w-full" viewBox="0 0 400 70" preserveAspectRatio="none" fill="none" stroke="var(--lite)" stroke-width="2" stroke-linejoin="round" aria-hidden="true">{#if hospital}<path d={ecg} stroke-opacity="0.25" /><path class="run" d={ecg} />{:else}<path d={trend} stroke-opacity="0.3" /><path class="run" d={trend} />{/if}</svg>
				<div class="grid grid-cols-3 gap-3">
					{#each stats as [n, unit, label] (label)}<div><b class="block text-2xl tabular-nums text-[#fff]">{Math.round(n * progress)}{#if unit}<small class="ml-1 text-[13px] font-medium text-[#fff]/60">{unit}</small>{/if}</b><span class="text-xs">{label}</span></div>{/each}
				</div>
			</div>
		</div>

		{#if hospital}<figure class="rise relative m-0" style="animation-delay:.4s">
			<blockquote class="mb-3.5 text-base italic leading-[1.55] text-[#fff]">“{org} berkomitmen untuk terus meningkatkan kualitas layanan kesehatan melalui teknologi modern dan pendekatan yang berfokus pada pasien. Setiap perkembangan dalam dunia kedokteran kami adaptasi untuk memberikan yang terbaik bagi masyarakat.”</blockquote>
			<figcaption class="flex items-center gap-2.5 text-[13px] font-bold text-[#fff]"><span class="grid size-[30px] place-items-center rounded-full bg-[#e7f6ec] text-[11px] font-semibold text-[#147a3a]" aria-hidden="true">{initials}</span>Keluarga Besar {org}</figcaption>
		</figure>
		{:else}<ul class="rise relative grid gap-x-6 gap-y-2.5 text-[13px] text-[#fff] xl:grid-cols-2" style="animation-delay:.4s">
			{#each points as text (text)}<li class="flex items-start gap-2"><i class="icon-circle-check mt-0.5 shrink-0 text-[15px] text-[var(--lite)]" aria-hidden="true"></i>{text}</li>{/each}
		</ul>{/if}
	</section>

	<!-- Kanan: form -->
	<div class="side relative flex flex-col items-center justify-center overflow-hidden px-6 pb-6 pt-20">
		<div class="blob -right-20 -top-20 size-72 bg-primary-400/15" aria-hidden="true"></div>
		<div class="blob -bottom-24 -left-24 size-80 bg-primary-400/20" style="animation-delay:-7s" aria-hidden="true"></div>
		<div class="rise relative w-full max-w-[400px]">
			<h1 class={brand.name ? 'whitespace-pre-line text-center text-[26px] font-bold leading-tight text-slate-900' : 'sr-only'}>{brand.name || 'Masuk'}</h1>
			<img src={logo()} alt="" class="logo mx-auto my-4 h-20 w-64 object-contain" />
			<p class="text-center text-sm text-slate-500">{showSso ? 'Gunakan akun HR atau Eraya SSO.' : 'Gunakan akun HR Anda.'}</p>

			{#if showSso}<a href={`${API_BASE}/api/v1/auth/sso/start?redirect=${ssoBack}`} data-sveltekit-reload class="btn btn-outline mt-6 h-10 w-full justify-center gap-2 !px-2 !text-[12.5px]">
				<svg viewBox="0 0 440 510" class="h-4 w-auto" aria-hidden="true"><path fill="currentColor" d="M223 0 306 52 88 180v99l302-177 49 28v52L45 406 0 380V130Z" /><path fill="#FF6900" d="m132 456 307-177v101L217 508Z" /></svg>Masuk dengan Eraya SSO
			</a>
			<div class="flex items-center gap-3 my-6">
				<span class="flex-1 h-px bg-border-subtle"></span>
				<span class="text-[11px] font-medium text-tertiary">atau</span>
				<span class="flex-1 h-px bg-border-subtle"></span>
			</div>{/if}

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
			{#if !brand.hide_docs}<p class="text-center text-[12px] mt-2"><a href="/developers" class="text-slate-500 hover:underline">Dokumentasi API</a></p>{/if}
			{#if brand.whatsapp || brand.email || brand.terms_url || brand.privacy_url}
				<div class="mt-4 flex flex-wrap justify-center gap-x-4 gap-y-1 text-[12px] text-slate-500">
					{#if brand.whatsapp}<a href="https://wa.me/{brand.whatsapp}" target="_blank" rel="noopener" class="hover:underline"><i class="icon-message-circle mr-1"></i>WhatsApp</a>{/if}
					{#if brand.email}<a href="mailto:{brand.email}" class="hover:underline"><i class="icon-mail mr-1"></i>{brand.email}</a>{/if}
					{#if brand.terms_url}<a href={brand.terms_url} target="_blank" rel="noopener" class="hover:underline">Syarat layanan</a>{/if}
					{#if brand.privacy_url}<a href={brand.privacy_url} target="_blank" rel="noopener" class="hover:underline">Kebijakan privasi</a>{/if}
				</div>
			{/if}
		</div>
	</div>
</div>

<style>
	/* Panel selalu gelap di kedua tema. Gaya umum memakai skala merek; gaya rumah sakit memakai warna SIMRS (clinova.css) kecuali warna merek diisi. */
	.brand { --main: var(--color-primary-500); --lite: color-mix(in srgb, var(--color-primary-400) 70%, #fff); --base: var(--color-primary-950); --glow: 30%; --glow-main: 45%; background: radial-gradient(80% 60% at 100% 0%, color-mix(in srgb, var(--lite) var(--glow), transparent), transparent 65%), radial-gradient(60% 50% at 0% 100%, color-mix(in srgb, var(--main) var(--glow-main), transparent), transparent 70%), var(--base); }
	:global(:root:not([data-brand])) .hospital { --main: #0e7c86; --lite: #5fd3bc; --base: #0f2a37; }
	:global(:root:not([data-brand])[data-theme='dark']) .hospital { --main: color-mix(in srgb, #0e7c86 64%, #fff); --glow: 16%; --glow-main: 22%; --base: color-mix(in srgb, #0f2a37 74%, #0b1418); }
	.biglogo { --edge: drop-shadow(2px 0 0 #fff) drop-shadow(-2px 0 0 #fff) drop-shadow(0 2px 0 #fff) drop-shadow(0 -2px 0 #fff); filter: var(--edge) drop-shadow(0 8px 22px rgb(0 0 0 / 0.35)); animation: rise 0.8s both, glow 5s ease-in-out 1s infinite; }
	.dots { background: radial-gradient(rgb(255 255 255 / 0.14) 1.2px, transparent 1.6px) 0 0 / 22px 22px; mask-image: radial-gradient(90% 80% at 50% 50%, #000 30%, transparent 100%); }
	.side { background: radial-gradient(circle at 1px 1px, color-mix(in srgb, var(--color-primary-400) 22%, transparent) 1px, transparent 1.4px) 0 0 / 22px 22px, linear-gradient(160deg, var(--color-primary-50), var(--color-white) 55%); }
	.blob { position: absolute; pointer-events: none; border-radius: 999px; filter: blur(64px); animation: drift 14s ease-in-out infinite alternate; }
	.float { position: absolute; pointer-events: none; color: rgb(255 255 255 / 0.1); animation: float ease-in-out infinite alternate; }
	.dot { width: 8px; height: 8px; border-radius: 99px; background: var(--lite); animation: pulse 1.8s infinite; }
	.run { stroke-dasharray: 90 700; animation: run 3s linear infinite; }
	.rise { animation: rise 0.7s cubic-bezier(0.2, 0.7, 0.2, 1) both; }
	@keyframes drift { to { transform: translate(50px, 40px) scale(1.15); } }
	@keyframes float { from { transform: rotate(-6deg); } to { transform: translate(10px, -22px) rotate(8deg); } }
	@keyframes pulse { 0% { box-shadow: 0 0 0 0 color-mix(in srgb, var(--lite) 55%, transparent); } 70% { box-shadow: 0 0 0 9px transparent; } 100% { box-shadow: 0 0 0 0 transparent; } }
	@keyframes run { from { stroke-dashoffset: 790; } to { stroke-dashoffset: 0; } }
	@keyframes glow { 50% { filter: var(--edge) drop-shadow(0 0 28px color-mix(in srgb, var(--lite) 70%, transparent)); } }
	@keyframes rise { from { opacity: 0; transform: translateY(18px); } }
	@media (prefers-reduced-motion: reduce) { .blob, .float, .dot, .run, .rise, .biglogo { animation: none; } }
</style>
