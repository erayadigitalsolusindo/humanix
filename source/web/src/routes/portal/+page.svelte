<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { ApiError, api } from '#lib/api';
  import { notify } from '#lib/alerts.svelte.ts';
  import { auth, companyLabel } from '#lib/auth.svelte';
  import Avatar from '#lib/Avatar.svelte';
  import { appName, logo } from '#lib/brand.svelte.ts';
  import BrandName from '#lib/BrandName.svelte';
  import { chat, closeChat } from '#lib/chat.svelte.ts';
  import ChatButton from '#lib/ChatButton.svelte';
  import ChatSlot from '#lib/ChatSlot.svelte';
  import { t } from '#lib/i18n/index.svelte.ts';
  import { visibleMenu } from '#lib/menu.ts';
  import { safeNext } from '#lib/next';
  import ThemeButton from '#lib/ThemeButton.svelte';

  // Beranda setelah login, di luar kerangka jendela (app): pintu ke tiap aplikasi dan ringkasan hari ini. Isinya mengikuti akses akun di perusahaan aktif.
  type Summary = { active_employees: number; present: number; late: number; checked_out: number; not_present: number };
  type Today = { shift?: { name: string; start_time: string; end_time: string }; record?: { check_in_at?: string; check_out_at?: string } };
  type Notice = { id: string; title: string; body: string; link: string; created_at: string };
  type Announcement = { id: string; title: string; body: string; created_at: string };

  let ready = $state(false);
  let now = $state(new Date());
  let chatButton = $state<ReturnType<typeof ChatButton>>();
  let sum = $state<Summary | null>(null);
  let today = $state<Today | null>(null);
  let waiting = $state<number | null>(null); // pengajuan yang menunggu keputusan saya
  let notices = $state<{ items: Notice[]; unread: number } | null>(null);
  let news = $state<Announcement[] | null>(null);
  let failed = $state(false);
  // Akun yang hanya punya IAS: server menolak semua data HR kecuali Chat-nya sendiri, jadi portalnya berisi aplikasi saja.
  const hr = $derived(auth.hr && !!auth.me?.company_id);

  const hour = $derived(now.getHours());
  const greeting = $derived(hour >= 4 && hour < 11 ? 'Selamat pagi' : hour >= 11 && hour < 15 ? 'Selamat siang' : hour >= 15 && hour < 18 ? 'Selamat sore' : 'Selamat malam');
  const clock = (d: Date | string) => new Date(d).toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' }).replace('.', ':');
  const day = (d: string) => new Date(d).toLocaleDateString('id-ID', { day: 'numeric', month: 'short', year: 'numeric' });
  const punch = $derived(today?.record?.check_out_at ? `Pulang ${clock(today.record.check_out_at)}` : today?.record?.check_in_at ? `Masuk ${clock(today.record.check_in_at)}` : 'Belum presensi hari ini');
  const shortcuts = $derived(hr ? visibleMenu().flatMap((g) => g.items).filter((i) => i.href !== '/').slice(0, 8) : []);
  const pct = $derived(sum?.active_employees ? Math.min(100, Math.round((sum.present / sum.active_employees) * 100)) : 0);

  async function load() {
    failed = false;
    if (!hr) return;
    const get = <T,>(path: string, done: (v: T) => void) => api<T>(path).then(done, () => { failed = true; });
    await Promise.all([
      get<{ items: Notice[]; unread: number }>('/api/v1/notifications?unread=true', (v) => (notices = v)),
      get<{ items: Announcement[] }>('/api/mobile/v1/me/announcements', (v) => (news = v.items)),
      get<{ items: unknown[] }>('/api/v1/approvals/inbox', (v) => (waiting = v.items.length)),
      // Angka seluruh perusahaan hanya untuk yang mengurus karyawan.
      auth.can('attendance', 'view') && auth.can('employees', 'view') && get<Summary>('/api/v1/dashboard/summary', (v) => (sum = v)),
      // Akun tanpa data karyawan tidak punya foto dan presensi sendiri: bukan galat.
      auth.loadEmployee().then((linked) => { if (linked && auth.can('attendance', 'view')) return get<Today>('/api/mobile/v1/attendance/today', (v) => (today = v)); }, () => { failed = true; }),
    ]);
  }

  onMount(() => {
    const tick = setInterval(() => (now = new Date()), 15_000);
    void (async () => {
      await auth.init();
      if (!auth.me) return goto('/login', { replaceState: true });
      ready = true;
      void load();
    })();
    return () => clearInterval(tick);
  });

  async function changeCompany(e: Event) {
    const el = e.target as HTMLSelectElement;
    try {
      await auth.switchCompany(el.value);
    } catch (err) {
      el.value = auth.me?.company_id ?? '';
      notify('danger', err instanceof ApiError ? err.message : 'Gagal mengganti perusahaan.');
      return;
    }
    location.reload(); // semua ringkasan, dan chat, harus mengikuti perusahaan baru
  }

  const read = (n: Notice) => void api(`/api/v1/notifications/${n.id}/read`, { method: 'POST' }).catch(() => undefined);

  async function logout() {
    ready = false;
    await auth.logout();
    sessionStorage.removeItem('wins');
    await goto('/login', { replaceState: true });
  }
  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && !e.defaultPrevented && chat.open && !document.querySelector('dialog[open]')) closeChat();
  }
</script>

<svelte:window {onkeydown} />
<svelte:head><title>{['Portal', appName()].filter(Boolean).join(' · ')}</title></svelte:head>

{#snippet app(icon: string, name: string, desc: string, note: string)}
  <span class="flex w-full items-start justify-between">
    <span class="tile flex h-14 w-14 items-center justify-center rounded-2xl text-2xl text-[#fff]"><i class="icon-{icon}" aria-hidden="true"></i></span>
    {#if note}<span class="count">{note}</span>{:else}<i class="icon-arrow-right go text-xl text-slate-400" aria-hidden="true"></i>{/if}
  </span>
  <span class="mt-4 block text-base font-bold text-slate-800">{name}</span>
  <span class="mt-1 block text-sm normal-case leading-snug text-slate-500">{desc}</span>
{/snippet}

{#snippet stat(icon: string, label: string, value: number, note: string, tone: string)}
  <div class="card card-pad flex items-center gap-3">
    <span class="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl text-xl tone" style="--tone:{tone}"><i class="icon-{icon}" aria-hidden="true"></i></span>
    <span class="min-w-0"><span class="block text-2xl font-bold leading-7 tabular-nums text-slate-800">{value}</span><span class="block text-sm font-medium text-slate-600">{label}</span><span class="block text-xs text-slate-500">{note}</span></span>
  </div>
{/snippet}

{#snippet notice(n: Notice)}
  <span class="block text-sm font-semibold text-slate-800">{n.title}</span>{#if n.body}<span class="mt-0.5 block text-sm text-slate-600">{n.body}</span>{/if}<time class="mt-1 block text-xs text-slate-500" datetime={n.created_at}>{day(n.created_at)} {clock(n.created_at)}</time>
{/snippet}

{#if ready && auth.me}
  <div class="flex h-dvh flex-col">
    <header class="relative z-30 flex items-center gap-2 border-b border-slate-200 bg-white px-3 py-2 sm:gap-3 sm:px-6">
      <span class="flex shrink-0 items-center gap-2"><img src={logo()} alt="" class="logo h-9 w-auto max-w-24 object-contain sm:max-w-40" /><BrandName class="hidden md:block" /></span>
      {#if auth.companies.length > 1}
        <select class="input min-w-0 max-w-64 flex-1" aria-label="Perusahaan aktif" value={auth.me.company_id} onchange={changeCompany}>
          {#each auth.companies as c (c.id)}<option value={c.id}>{companyLabel(c)}</option>{/each}
        </select>
      {/if}
      <span class="ml-auto flex shrink-0 items-center gap-2">
        <ThemeButton />
        {#if auth.me.company_id}<ChatButton bind:this={chatButton} onlink={() => void goto(auth.hr ? '/profile' : '/chat')} />{/if}
        <button class="flex h-10 items-center gap-2 rounded-full bg-slate-100 px-3 text-sm font-semibold text-slate-700 hover:opacity-80" title="Keluar" aria-label="Keluar" onclick={logout}><i class="icon-log-out text-lg" aria-hidden="true"></i><span class="hidden sm:inline">Keluar</span></button>
      </span>
    </header>

    <div class="relative min-h-0 flex-1 overflow-hidden">
      <main class="h-full overflow-y-auto">
        <div class="wrap space-y-6 px-4 py-6 sm:px-6">
          <section class="hero relative overflow-hidden rounded-2xl px-5 py-6 text-[#fff]/80 sm:px-8 sm:py-8" aria-label="Ringkasan saya">
            <div class="dots absolute inset-0" aria-hidden="true"></div>
            <div class="relative flex flex-wrap items-center gap-x-6 gap-y-5">
              <Avatar class="h-16 w-16 text-xl ring-4 ring-[#fff]/15" />
              <div class="min-w-0 flex-1 basis-60">
                <h1 class="text-2xl font-extrabold leading-tight text-[#fff] sm:text-3xl">{greeting}, {auth.me.account.name}</h1>
                <p class="mt-1 text-sm">{[auth.employee?.position_name || auth.me.role_label, auth.employee?.department_name, auth.activeCompany?.name].filter(Boolean).join(' · ')}</p>
                {#if today}
                  <p class="mt-3 flex flex-wrap gap-2 text-xs font-semibold text-[#fff]">
                    <span class="chip"><i class="icon-calendar-check" aria-hidden="true"></i>{punch}</span>
                    {#if today.shift}<span class="chip"><i class="icon-clock" aria-hidden="true"></i>{today.shift.name} {today.shift.start_time.slice(0, 5)}–{today.shift.end_time.slice(0, 5)}</span>{/if}
                  </p>
                {/if}
              </div>
              <div class="sm:text-right"><p class="text-4xl font-bold leading-none tabular-nums text-[#fff]">{clock(now)}</p><p class="mt-2 text-sm">{now.toLocaleDateString('id-ID', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })}</p></div>
            </div>
          </section>

          {#if failed}<p class="flex flex-wrap items-center gap-3 rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert"><span class="flex-1">Sebagian ringkasan gagal dimuat.</span><button class="btn btn-outline btn-sm" onclick={load}>Coba lagi</button></p>{/if}

          <section aria-labelledby="apps">
            <h2 id="apps" class="mb-3 text-base font-bold text-slate-800">Aplikasi</h2>
            <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {#if auth.hr}<a href="/" class="app">{@render app('users', t('app.hr'), t('app.hr.desc'), waiting ? `${waiting} menunggu Anda` : '')}</a>{/if}
              {#if auth.ias}
                {#if auth.me.ias_web_url}
                  <a href={auth.me.ias_web_url + (auth.me.ias_sso ? '/auth/eraya/start' : '')} target="_blank" rel="noopener" class="app" style="--tile:#0e7c86">{@render app('calculator', t('app.ias'), t('app.ias.desc') + (auth.me.ias_sso ? '' : ' Masuk dengan akun IAS Anda.'), '')}</a>
                {:else}
                  <div class="app off" style="--tile:#0e7c86">{@render app('calculator', t('app.ias'), 'Alamat IAS belum diatur di server. Hubungi admin (IAS_WEB_URL).', '')}</div>
                {/if}
              {/if}
              {#if chat.status?.enabled}<button class="app" style="--tile:#7c4dcc" onclick={() => chatButton?.toggle()}>{@render app('message-circle', 'Chat', 'Pesan, channel, dan panggilan dengan rekan kerja.', chat.unread ? `${chat.unread > 99 ? '99+' : chat.unread} belum dibaca` : '')}</button>{/if}
            </div>
            {#if !auth.hr && !auth.ias}<p class="card card-pad mt-4 text-sm text-muted">Akun Anda belum punya akses ke aplikasi web di perusahaan ini. Hubungi admin HR.</p>{/if}
          </section>

          {#if sum}
            <section aria-labelledby="stats">
              <h2 id="stats" class="mb-3 text-base font-bold text-slate-800">Kehadiran hari ini</h2>
              <div class="grid gap-4 sm:grid-cols-3">
                {@render stat('users', 'Karyawan aktif', sum.active_employees, 'Di perusahaan ini', '#2f7fd1')}
                {@render stat('user-check', 'Hadir', sum.present, `${pct}% · ${sum.late} terlambat · ${sum.checked_out} sudah pulang`, '#17a267')}
                {@render stat('user-x', 'Belum presensi', sum.not_present, 'Termasuk yang libur atau cuti', '#e08a00')}
              </div>
            </section>
          {/if}

          {#if hr}<div class="grid items-start gap-4 lg:grid-cols-2">
            <section class="card" aria-labelledby="news">
              <div class="card-head"><h2 id="news" class="card-title"><i class="icon-megaphone mr-2 text-primary-900" aria-hidden="true"></i>Pengumuman</h2></div>
              <ul class="max-h-96 divide-y divide-slate-200 overflow-y-auto">
                {#each news ?? [] as a (a.id)}
                  <li class="px-4 py-3"><p class="text-sm font-semibold text-slate-800">{a.title}</p><p class="mt-1 whitespace-pre-line break-words text-sm text-slate-600">{a.body}</p><time class="mt-1 block text-xs text-slate-500" datetime={a.created_at}>{day(a.created_at)}</time></li>
                {:else}<li class="px-4 py-8 text-center text-sm text-slate-500">{news ? 'Belum ada pengumuman.' : failed ? 'Belum bisa dimuat.' : 'Memuat…'}</li>{/each}
              </ul>
            </section>
            <section class="card" aria-labelledby="notif">
              <div class="card-head"><h2 id="notif" class="card-title"><i class="icon-bell mr-2 text-primary-900" aria-hidden="true"></i>Notifikasi</h2>{#if notices?.unread}<span class="count">{notices.unread} belum dibaca</span>{/if}</div>
              <ul class="max-h-96 divide-y divide-slate-200 overflow-y-auto">
                {#each notices?.items.slice(0, 6) ?? [] as n (n.id)}
                  {@const to = safeNext(n.link)}
                  <li>{#if to}<a href={to} class="block px-4 py-3 hover:bg-primary-50" onclick={() => read(n)}>{@render notice(n)}</a>{:else}<div class="px-4 py-3">{@render notice(n)}</div>{/if}</li>
                {:else}<li class="px-4 py-8 text-center text-sm text-slate-500">{notices ? 'Semua sudah dibaca.' : failed ? 'Belum bisa dimuat.' : 'Memuat…'}</li>{/each}
              </ul>
              <a href="/notifications" class="block border-t border-slate-200 px-4 py-2.5 text-center text-sm font-semibold text-primary-900 hover:bg-primary-50">Lihat semua notifikasi</a>
            </section>
          </div>{/if}

          {#if shortcuts.length}
            <section aria-labelledby="quick">
              <h2 id="quick" class="mb-3 text-base font-bold text-slate-800">Akses cepat HR</h2>
              <div class="grid grid-cols-2 gap-3 md:grid-cols-4">
                {#each shortcuts as i (i.href)}
                  <a href={i.href} title={i.desc} class="flex items-center gap-3 rounded-xl border border-slate-200 bg-white p-3 text-sm font-semibold text-slate-700 transition hover:border-primary-400 hover:shadow-md"><span class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-primary-100 text-lg text-primary-900"><i class="icon-{i.icon}" aria-hidden="true"></i></span><span class="min-w-0">{i.label}</span></a>
                {/each}
              </div>
            </section>
          {/if}
        </div>
      </main>
      <ChatSlot />
    </div>
  </div>
{:else}
  <p class="p-8 text-sm text-muted">Memuat…</p>
{/if}

<style>
  /* Bukan .mx-auto.max-w-*: app.css memberi judul di sana garis dan warna halaman HR. */
  .wrap { max-width: 72rem; margin-inline: auto; }
  /* Selalu gelap di kedua tema, sama dengan panel merek di halaman login. */
  .hero { background: radial-gradient(70% 120% at 100% 0%, color-mix(in srgb, var(--color-primary-400) 45%, transparent), transparent 65%), radial-gradient(60% 100% at 0% 100%, color-mix(in srgb, var(--color-primary-500) 50%, transparent), transparent 70%), var(--color-primary-950); }
  .dots { background: radial-gradient(rgb(255 255 255 / 0.14) 1.2px, transparent 1.6px) 0 0 / 22px 22px; mask-image: linear-gradient(90deg, transparent, #000); }
  .chip { display: inline-flex; align-items: center; gap: 0.4rem; border-radius: 99px; background: rgb(255 255 255 / 0.14); padding: 0.35rem 0.75rem; }
  .app { --tile: var(--color-primary-600); display: block; width: 100%; border: 1px solid var(--color-slate-200); border-radius: 1rem; background: radial-gradient(90% 90% at 100% 0%, color-mix(in srgb, var(--tile) 10%, transparent), transparent 70%), var(--color-white); padding: 1.25rem; text-align: left; box-shadow: var(--card-shadow); transition: transform 0.15s, border-color 0.15s, box-shadow 0.15s; }
  .app:not(.off):hover { transform: translateY(-3px); border-color: var(--tile); box-shadow: 0 14px 28px -14px var(--tile); }
  .app:focus-visible { outline: 2px solid var(--tile); outline-offset: 2px; }
  .app .tile { background: linear-gradient(140deg, color-mix(in srgb, var(--tile) 80%, #fff), var(--tile)); }
  .app .go { transition: transform 0.15s; }
  .app:hover .go { transform: translateX(4px); }
  .count { border-radius: 99px; background: #dc2626; padding: 0.3rem 0.6rem; font-size: 0.75rem; line-height: 1; font-weight: 600; text-transform: none; color: #fff; }
  .tone { background: color-mix(in srgb, var(--tone) 15%, transparent); color: color-mix(in srgb, var(--tone) 75%, var(--color-slate-900)); } /* slate-900 terang di mode gelap */
  .off { opacity: 0.7; }
  .off .go { display: none; }
  @media (prefers-reduced-motion: reduce) { .app, .app .go { transition: none; } }
</style>
