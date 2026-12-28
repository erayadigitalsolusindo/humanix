<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { SvelteSet } from 'svelte/reactivity';
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { ApiError, api } from '#lib/api';
  import { auth, companyLabel } from '#lib/auth.svelte';
  import { ask, notify } from '#lib/alerts.svelte.ts';
  import Avatar from '#lib/Avatar.svelte';
  import BrandName from '#lib/BrandName.svelte';
  import { appName, brand, IDLE_TITLE, logo } from '#lib/brand.svelte.ts';
  import { chat, loadChat, resumeChat, startChat } from '#lib/chat.svelte.ts';
  import EmptyBg from '#lib/EmptyBg.svelte';
  import { enterFull } from '#lib/fullscreen.ts';
  import { mmss } from '#lib/idle.ts';
  import { t } from '#lib/i18n/index.svelte.ts';
  import { menu } from '#lib/menu.ts';
  import { theme, toggleTheme } from '#lib/theme.svelte.ts';
  import ThemeButton from '#lib/ThemeButton.svelte';
  import { embedded } from '#lib/tokens';
  import { restoreWins, type Mode, type Win } from '#lib/wins.ts';

  // Kerangka sama dengan IAS: tiap menu dibuka sebagai jendela (iframe halaman yang sama) + tab di bawah.
  let { children } = $props();

  type HostWindow = Window & { __hrEsc?: () => void; __hrMe?: () => void; __hrLock?: () => void; __hrPath?: (win: string | undefined, path: string) => void; __hrGoto?: (href: string) => void };
  let ready = $state(false);
  let unread = $state(0);

  const PROFILE = { href: '/profile', icon: 'circle-user', label: 'Profil Saya' };
  const NOTIF = { href: '/notifications', icon: 'bell', label: 'Notifikasi' };
  const COMPANIES = menu.flatMap((g) => g.items).find((i) => i.href === '/companies')!;
  const winItems = [...menu.flatMap((g) => g.items), PROFILE, NOTIF];
  // Jendela tersemat diingat di peramban ini (hanya alamatnya) dan dibuka lagi saat halaman dimuat ulang.
  const pinned: string[] = (() => { try { const v = JSON.parse(localStorage.getItem('pinnedWins') ?? '[]'); return Array.isArray(v) ? v : []; } catch { return []; } })();
  // Muat ulang di tab peramban yang sama: semua jendela, tata letak, dan halaman di dalamnya kembali seperti semula.
  const saved = embedded ? null : restoreWins(sessionStorage.getItem('wins'), winItems);
  function saveWins() {
    if (embedded || !ready || !auth.me) return;
    const list = wins.map((w) => {
      let src = w.src;
      try {
        const l = document.querySelector<HTMLIFrameElement>(`iframe[data-win="${w.id}"]`)!.contentWindow!.location;
        if (l.pathname.startsWith('/')) src = l.pathname + l.search;
      } catch { /* jendela sedang di situs lain: pakai alamat terakhir */ }
      return { ...w, src };
    });
    sessionStorage.setItem('wins', JSON.stringify({ cid: auth.me.company_id, activeId, mode, wins: list }));
  }
  let wins = $state<Win[]>(saved?.wins ?? winItems.filter((i) => i.href === '/' || pinned.includes(i.href))
    .map((i, id) => ({ id, href: i.href, label: i.label, icon: i.icon, min: false, max: true, pin: pinned.includes(i.href), x: 0.015 * (id % 4), y: 0.035 * (id % 4), z: i.href === '/' ? 1 : 0 })));
  $effect(() => { if (!embedded) localStorage.setItem('pinnedWins', JSON.stringify(wins.filter((w) => w.pin).map((w) => w.href))); });
  const tabs = $derived([...wins].sort((a, b) => +b.pin - +a.pin));
  let activeId = $state(saved?.activeId ?? 0);
  let mode = $state<Mode>(saved?.mode ?? 'free');
  let layoutOpen = $state(false);
  let menuOpen = $state(false);
  let meOpen = $state(false); // panel akun di header
  let q = $state('');
  let searchEl = $state<HTMLInputElement>();
  $effect(() => { if (menuOpen) searchEl?.focus(); else q = ''; });
  let cat = $state('');
  // Menu yang boleh dilihat; pencarian mencakup judul dan keterangan di semua kelompok.
  const allowed = $derived(menu.map((g) => ({ ...g, items: g.items.filter((i) => (!i.owner || auth.canCreateCompany) && (!i.ias || auth.iasOn) && (!i.perm || i.perm.some((p) => auth.me?.permissions.includes(p)))) })).filter((g) => g.items.length));
  const shown = $derived.by(() => {
    const s = q.trim().toLowerCase();
    if (!s) return allowed.filter((g) => !cat || g.label === cat);
    return allowed.map((g) => ({ ...g, items: g.items.filter((i) => `${i.label} ${i.desc}`.toLowerCase().includes(s)) })).filter((g) => g.items.length);
  });
  let seq = Math.max(winItems.length, ...(saved?.wins ?? []).map((w) => w.id));
  const modes: { k: Mode; n: number; cells: string[] }[] = [
    { k: 'free', n: 1, cells: ['inset-0'] },
    { k: 'one', n: 1, cells: ['inset-0'] },
    { k: 'two', n: 2, cells: ['left-0 top-0 h-full w-1/2', 'right-0 top-0 h-full w-1/2'] },
    { k: 'oneTwo', n: 3, cells: ['left-0 top-0 h-full w-1/2', 'right-0 top-0 h-1/2 w-1/2', 'right-0 bottom-0 h-1/2 w-1/2'] },
    { k: 'four', n: 4, cells: ['left-0 top-0 h-1/2 w-1/2', 'right-0 top-0 h-1/2 w-1/2', 'left-0 bottom-0 h-1/2 w-1/2', 'right-0 bottom-0 h-1/2 w-1/2'] }
  ];
  let top = Math.max(1, ...(saved?.wins ?? []).map((w) => w.z));
  function focusWin(w: Win) { w.min = false; activeId = w.id; if (w.z !== top) w.z = ++top; }
  const focusFront = () => { const w = wins.filter((x) => !x.min).sort((a, b) => b.z - a.z)[0]; if (w) focusWin(w); else activeId = -1; };
  function openWin(i: { href: string; label: string; icon: string }, src?: string) {
    menuOpen = meOpen = false;
    let w = wins.find((x) => x.href === i.href);
    if (!w) {
      const n = wins.length % 4; // bertingkat, supaya jendela di belakangnya tetap kelihatan
      wins.push({ id: ++seq, href: i.href, src, label: i.label, icon: i.icon, min: false, max: true, pin: false, x: 0.015 * n, y: 0.035 * n, z: 0 });
      w = wins[wins.length - 1];
    } else if (src) w.src = src;
    focusWin(w);
  }
  // Jendela yang sedang membuka halaman turunan (mis. detail karyawan) mendapat tombol kembali di bilah judulnya.
  const paths = $state<Record<string, string>>({});
  if (embedded) $effect(() => (window.parent as HostWindow).__hrPath?.((window.frameElement as HTMLElement | null)?.dataset.win, page.url.pathname));
  const goBack = (e: MouseEvent, w: Win) => ((e.currentTarget as Element).closest('section')?.querySelector('iframe')?.contentWindow as HostWindow | null)?.__hrGoto?.(w.href);
  function closeWin(id: number) {
    wins = wins.filter((w) => w.id !== id);
    if (activeId === id) focusFront();
  }
  $effect(() => { if (activeId >= 0) tick().then(() => document.querySelector('.tabs [data-on]')?.scrollIntoView({ inline: 'nearest', block: 'nearest' })); });
  // Klik kanan pada tab: tutup beberapa sekaligus. Tab tersemat tidak ikut tertutup.
  let tabMenu = $state<{ id: number; x: number; y: number } | null>(null);
  const tabActions = $derived.by(() => {
    const at = tabs.findIndex((w) => w.id === tabMenu?.id), me = tabs[at];
    if (!me) return [];
    const free = (l: Win[]) => l.filter((w) => !w.pin);
    return [
      { key: 'tab.close', icon: 'x', list: [me] },
      { key: 'tab.others', icon: 'copy-x', list: free(tabs.filter((w) => w !== me)) },
      { key: 'tab.right', icon: 'arrow-right-to-line', list: free(tabs.slice(at + 1)) },
      { key: 'tab.left', icon: 'arrow-left-to-line', list: free(tabs.slice(0, at)) },
      { key: 'tab.all', icon: 'trash-2', list: free(tabs) }
    ];
  });
  function openTabMenu(e: MouseEvent, w: Win) {
    e.preventDefault();
    const r = (e.currentTarget as Element).getBoundingClientRect();
    tabMenu = { id: w.id, x: Math.min(e.clientX || r.left, innerWidth - 270), y: innerHeight - (e.clientY || r.top) + 6 };
  }
  function closeTabs(list: Win[]) {
    const ids = new Set(list.map((w) => w.id));
    wins = wins.filter((w) => !ids.has(w.id));
    if (ids.has(activeId)) focusFront();
    tabMenu = null;
  }
  // Geser jendela lewat bilah judul (mode bebas). x/y = pecahan ukuran meja, jadi posisinya ikut saat layar berubah.
  function drag(e: PointerEvent, w: Win) {
    if (mode !== 'free' || w.max || e.button !== 0 || (e.target as Element).closest('button')) return;
    const bar = e.currentTarget as HTMLElement, win = bar.parentElement!.getBoundingClientRect(), desk = bar.parentElement!.parentElement!.getBoundingClientRect();
    const sx = e.clientX, sy = e.clientY, ox = w.x, oy = w.y;
    const clamp = (v: number, lo: number, hi: number) => Math.min(Math.max(v, lo), hi);
    const move = (m: PointerEvent) => {
      // Bilah judul selalu tersisa di layar supaya jendela bisa ditarik kembali.
      w.x = ox + clamp(m.clientX - sx, desk.left - win.right + 140, desk.right - win.left - 140) / desk.width;
      w.y = oy + clamp(m.clientY - sy, desk.top - win.top, desk.bottom - win.top - bar.offsetHeight) / desk.height;
    };
    bar.setPointerCapture(e.pointerId); // tanpa ini iframe menelan gerakan pointer
    bar.addEventListener('pointermove', move);
    bar.addEventListener('lostpointercapture', () => bar.removeEventListener('pointermove', move), { once: true });
  }
  // Mode tata letak: jendela aktif lebih dulu, lalu urutan buka, sebanyak sel yang tersedia.
  const slots = $derived.by(() => {
    const m = modes.find((x) => x.k === mode)!;
    const vis = wins.filter((w) => !w.min).sort((a, b) => +(b.id === activeId) - +(a.id === activeId)).slice(0, m.n);
    return new Map(wins.filter((w) => vis.includes(w)).map((w, i) => [w.id, m.cells[i]]));
  });

  // Isi jendela baru dimuat saat pertama kali terlihat, supaya memulihkan banyak tab tidak memuat semuanya sekaligus.
  const seen = new SvelteSet<number>();
  $effect(() => {
    const tiled = mode !== 'free' && mode !== 'one';
    for (const w of wins) if (w.id === activeId || (tiled ? slots.has(w.id) : mode === 'free' && !w.max && !w.min)) seen.add(w.id);
  });

  let now = $state(new Date());
  let full = $state(false);
  let leaving = false; // keluar lewat konfirmasi, jadi tidak perlu diberi tahu lagi
  const offerFull = () => notify('info', 'Mode layar penuh tidak aktif.', { label: 'Layar penuh', run: enterFull }, 8000);
  async function exitFull() {
    if (!(await ask('Keluar dari mode layar penuh? Area kerja akan menjadi lebih kecil.')) || !document.fullscreenElement) return;
    leaving = true;
    document.exitFullscreen();
  }
  const toggleFull = () => (document.fullscreenElement ? exitFull() : enterFull());
  // Esc menutup lapisan teratas dulu; bila tidak ada, baru menawarkan keluar dari layar penuh. Jendela (iframe) meneruskannya ke induk.
  function onEsc(e: KeyboardEvent) {
    if (e.key !== 'Escape' || e.defaultPrevented || document.querySelector('dialog[open], :popover-open')) return;
    if (embedded) (window.parent as HostWindow).__hrEsc?.();
    else if (tabMenu) tabMenu = null;
    else if (layoutOpen) layoutOpen = false;
    else if (meOpen) meOpen = false;
    else if (menuOpen) menuOpen = false;
    else if (chat.open) closeChat();
    else if (document.fullscreenElement) exitFull();
  }
  // Kunci layar Ctrl+Alt+L; jendela (iframe) meneruskannya ke induk.
  function lockScreen() {
    if (!ready) return;
    if (!auth.me?.security.has_pin) return notify('warning', 'Buat PIN dulu di Profil sebelum mengunci layar.', { label: 'Buat PIN', run: () => openWin(PROFILE) }, 8000);
    menuOpen = layoutOpen = meOpen = false;
    tabMenu = null;
    auth.lock('1');
  }
  function onLockKey(e: KeyboardEvent) {
    if (!e.ctrlKey || !e.altKey || e.code !== 'KeyL') return;
    e.preventDefault();
    if (embedded) (window.parent as HostWindow).__hrLock?.();
    else lockScreen();
  }
  // Fokus pindah ke jendela (iframe) atau aplikasi lain: latar 3D berhenti supaya ketikan tidak tersendat.
  let away = $state(false);
  const hhmm = $derived(now.toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' }).replace('.', ':'));
  const tgl = $derived(now.toLocaleDateString('id-ID', { day: 'numeric', month: 'short', year: 'numeric' }));

  async function loadUnread() {
    try {
      unread = (await api<{ unread: number }>('/api/v1/notifications?unread=true')).unread;
    } catch {
      /* abaikan: lonceng tetap tampil tanpa angka */
    }
  }

  // Panel Chat (EraChat). Akun tanpa data karyawan ditolak server: tombolnya tidak tampil.
  let chatBtn = $state<HTMLButtonElement>();
  // Sudah tertaut = Chat langsung hidup (panel tertutup) selama masuk di HR.
  async function syncChat() {
    try {
      await loadChat();
      if (chat.status?.linked && chat.status.url && !chat.session && auth.me) startChat(chat.status.url, auth.me.account.id);
    } catch (err) { if (err instanceof ApiError && err.status === 403) chat.status = { enabled: false, linked: false }; }
  }
  async function openChat() {
    if (chat.open) return closeChat();
    if (!chat.status?.linked) await syncChat(); // mungkin baru saja dihubungkan
    if (!chat.status?.linked || !chat.status.url) {
      openWin(PROFILE);
      return notify('info', 'Hubungkan dulu akun EraChat Anda di Profil Saya, bagian EraChat.', undefined, 8000);
    }
    menuOpen = meOpen = false;
    chat.open = true;
  }
  function closeChat() {
    chat.open = false;
    chatBtn?.focus();
  }

  function toLogin() {
    if (embedded) window.top!.location.assign('/login'); // sesi habis: jangan tampilkan halaman masuk di dalam jendela
    else goto('/login' + (page.url.pathname === '/' ? '' : `?next=${encodeURIComponent(page.url.pathname + page.url.search)}`), { replaceState: true });
  }

  onMount(() => {
    document.addEventListener('keydown', onEsc);
    document.addEventListener('keydown', onLockKey);
    const offKeys = () => { document.removeEventListener('keydown', onEsc); document.removeEventListener('keydown', onLockKey); };
    if (embedded) {
      (window as HostWindow).__hrGoto = (href) => goto(href);
      start();
      return offKeys;
    }
    const host = window as HostWindow;
    host.__hrEsc = () => { if (document.fullscreenElement) exitFull(); };
    host.__hrLock = lockScreen;
    host.__hrPath = (win, path) => { if (win) paths[win] = path; };
    host.__hrMe = () => { auth.load().catch(() => undefined); auth.loadEmployee().catch(() => undefined); }; // dipanggil jendela profil setelah nama, email, atau foto berubah
    const clock = setInterval(() => (now = new Date()), 15_000);
    const bell = setInterval(() => { if (ready) { loadUnread(); if (!chat.status) syncChat(); } }, 60_000);
    const fs = () => {
      full = !!document.fullscreenElement;
      if (!full && !leaving && auth.me) offerFull();
      leaving = false;
    };
    const off = () => notify('danger', 'Koneksi internet terputus. Perubahan belum bisa disimpan.', undefined, 9000);
    const on = () => notify('success', 'Koneksi internet kembali normal.');
    document.addEventListener('fullscreenchange', fs);
    window.addEventListener('offline', off);
    window.addEventListener('online', on);
    start();
    return () => {
      offKeys();
      document.removeEventListener('fullscreenchange', fs);
      window.removeEventListener('offline', off);
      window.removeEventListener('online', on);
      clearInterval(clock);
      clearInterval(bell);
    };
  });

  async function start() {
    await auth.init();
    if (!auth.me) return toLogin();
    if (!auth.hr) return embedded ? window.top!.location.assign('/portal') : goto('/portal', { replaceState: true });
    if (!embedded) {
      if (saved && saved.cid !== auth.me.company_id) for (const w of wins) w.src = undefined; // detail milik perusahaan lain
      // Alamat langsung (bookmark, tautan email) dibuka sebagai jendela.
      const { pathname, search } = page.url;
      const item = winItems.find((i) => i.href !== '/' && (pathname === i.href || pathname.startsWith(`${i.href}/`)));
      if (item) openWin(item, pathname + search);
      if (pathname !== '/') await goto('/', { replaceState: true });
      loadUnread();
      void resumeChat(auth.me.account.id).then(syncChat); // sisa akun lain diakhiri dulu
      auth.loadEmployee().catch(() => undefined); // foto di bilah atas; gagal = inisial
    }
    ready = true;
  }

  async function changeCompany(e: Event) {
    const el = e.target as HTMLSelectElement;
    try {
      await auth.switchCompany(el.value);
    } catch (err) {
      el.value = auth.me?.company_id ?? '';
      notify('danger', err instanceof ApiError ? err.message : 'Gagal mengganti perusahaan.');
      return;
    }
    location.reload(); // semua jendela harus memuat data perusahaan baru
  }

  async function logout() {
    ready = false;
    await auth.logout();
    sessionStorage.removeItem('wins');
    await goto('/login', { replaceState: true });
  }

  const opened = $derived(wins.find((x) => x.id === activeId && !x.min)?.label);
  const title = $derived(opened ? [opened, appName()].filter(Boolean).join(' · ') : IDLE_TITLE);
</script>

<svelte:window onpagehide={saveWins} onblur={() => (away = true)} onfocus={() => (away = false)} />
<svelte:head>{#if !embedded}<title>{title}</title>{/if}</svelte:head>

{#snippet tab(w: Win)}
  {@const on = w.id === activeId && !w.min}
  <div role="group" data-on={on || undefined} class="flex shrink-0 items-center rounded-lg border {on ? 'border-primary-200 bg-primary-100 font-semibold text-primary-900' : 'border-slate-200 bg-white text-slate-600 hover:bg-primary-50'}" oncontextmenu={(e) => openTabMenu(e, w)}>
    <button class="flex max-w-48 items-center gap-2 py-1.5 pl-1.5 pr-3 text-sm" onclick={() => focusWin(w)}>
      <span class="flex h-6 w-6 items-center justify-center rounded-md bg-primary-800 text-sm text-white"><i class="icon-{w.icon}"></i></span><span class="truncate">{w.label}</span>
    </button>
    {#if w.pin}<button class="pr-2.5 text-primary-900" title="Lepas sematan" aria-label="Lepas sematan" onclick={() => (w.pin = false)}><i class="icon-pin"></i></button>{:else}<button class="pr-2.5 text-slate-400 hover:text-slate-800" title="Tutup" aria-label="Tutup" onclick={() => closeWin(w.id)}><i class="icon-x"></i></button>{/if}
  </div>
{/snippet}

{#if embedded}
  <main>{#if ready}<div class="mx-auto max-w-7xl">{@render children()}</div>{:else}<p class="p-8">Memuat…</p>{/if}</main>
{:else if ready && auth.me}
  <div class="flex h-screen flex-col bg-primary-50">
    <header class="relative z-30 flex items-center gap-2 border-b border-slate-200 bg-white px-3 py-1.5 lg:gap-4 lg:px-4">
      <a href="/" aria-label={appName() || 'Beranda'} class="flex shrink-0 items-center gap-2"><img src={logo()} alt="" class="logo h-10 w-auto max-w-20 object-contain lg:max-w-40" /><BrandName class="hidden max-w-36 text-[15px] lg:line-clamp-2 xl:max-w-60" /></a>
      <div class="flex min-w-0 max-w-sm flex-1 items-center gap-2 lg:max-w-none lg:flex-initial lg:rounded-xl lg:border lg:border-slate-200 lg:bg-slate-50 lg:py-1 lg:pl-2 lg:pr-1.5">
        <span class="hidden h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-primary-800 text-base text-white lg:flex"><i class="icon-building-2"></i></span>
        <select class="h-10 w-full min-w-0 truncate lg:h-8 lg:w-48 border border-slate-200 pl-2 text-sm font-semibold text-slate-800" aria-label="Perusahaan aktif" value={auth.me.company_id} onchange={changeCompany}>
          {#each auth.companies as c (c.id)}<option class="bg-white" value={c.id}>{companyLabel(c)}</option>{/each}
        </select>
        {#if auth.canCreateCompany}<button type="button" aria-label="Tambah Perusahaan" onclick={() => openWin(COMPANIES, `/companies?new=${Date.now()}`)} class="hidden h-8 shrink-0 items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-2.5 text-sm font-medium text-primary-900 hover:bg-primary-50 lg:flex"><i class="icon-plus"></i><span class="hidden xl:inline">Tambah Perusahaan</span></button>{/if}
      </div>
      <div class="ml-auto flex shrink-0 items-center gap-2 text-sm">
        <div class="hidden lg:block"><ThemeButton /></div>
        <div class="flex items-center gap-2 lg:gap-1 lg:rounded-full lg:border lg:border-slate-200 lg:bg-slate-50 lg:p-1 lg:shadow-sm">
          <button class="flex h-10 w-10 items-center justify-center rounded-full text-lg {menuOpen ? 'bg-primary-800 text-white' : 'bg-primary-100 text-primary-900'} hover:opacity-80" title="Menu" aria-label="Menu" aria-expanded={menuOpen} onclick={() => (menuOpen = !menuOpen)}><i class="icon-{menuOpen ? 'x' : 'layout-grid'}"></i></button>
          {#if auth.ias}<a href="/portal" class="hidden h-10 w-10 items-center justify-center rounded-full bg-primary-100 text-lg text-primary-900 hover:opacity-80 lg:flex" title="Portal: pindah aplikasi" aria-label="Portal: pindah aplikasi"><i class="icon-app-window"></i></a>{/if}
          <button class="relative flex h-10 w-10 items-center justify-center rounded-full bg-primary-100 text-lg text-primary-900 hover:opacity-80" title="Notifikasi" aria-label="Notifikasi{unread > 0 ? `, ${unread} belum dibaca` : ''}" onclick={() => openWin(NOTIF)}><i class="icon-bell"></i>{#if unread > 0}<span class="absolute -right-1 -top-1 min-w-4 rounded-full bg-red-600 px-1 text-center text-[10px] font-bold leading-4 text-[#fff]">{unread > 99 ? '99+' : unread}</span>{/if}</button>
          {#if chat.status?.enabled}<button bind:this={chatBtn} class="relative flex h-10 w-10 items-center justify-center rounded-full text-lg {chat.open ? 'bg-primary-800 text-white' : 'bg-primary-100 text-primary-900'} hover:opacity-80" title="Chat" aria-label="Chat{chat.unread > 0 ? `, ${chat.unread} belum dibaca` : ''}" aria-expanded={chat.open} aria-controls="chat-panel" onclick={openChat}><i class="icon-message-circle"></i>{#if chat.unread > 0}<span class="absolute -right-1 -top-1 min-w-4 rounded-full bg-red-600 px-1 text-center text-[10px] font-bold leading-4 text-[#fff]">{chat.unread > 99 ? '99+' : chat.unread}</span>{/if}</button>{/if}
          <button class="hidden h-10 w-10 items-center justify-center rounded-full bg-slate-100 text-lg text-slate-600 hover:opacity-80 lg:flex" title="Layar penuh" aria-label="Layar penuh" onclick={toggleFull}><i class={full ? 'icon-minimize' : 'icon-maximize'}></i></button>
        </div>
        {#if meOpen}<div class="fixed inset-0" aria-hidden="true" onpointerdown={() => (meOpen = false)}></div>{/if}
        <details class="relative" bind:open={meOpen}>
          <summary aria-label={auth.me.account.name} class="flex cursor-pointer list-none items-center gap-2 rounded-full hover:opacity-90 lg:bg-slate-100 lg:py-1 lg:pl-1 lg:pr-3">
            <Avatar class="h-10 w-10 text-sm" />
            <span class="hidden max-w-48 text-left leading-tight lg:block"><span class="block truncate text-sm font-semibold">{auth.me.account.name}</span><span class="block truncate text-xs capitalize text-slate-500">{auth.me.role_label}</span></span>
            <i class="icon-chevron-down hidden text-slate-500 lg:inline"></i>
          </summary>
          <div class="absolute right-0 z-50 mt-2 max-h-[calc(100dvh-5rem)] w-60 overflow-y-auto rounded-xl border border-slate-200 bg-white p-1 shadow-xl lg:w-52">
            <!-- Layar sempit: header satu baris, tombol yang jarang dipakai pindah ke sini. -->
            <div class="mb-1 border-b border-slate-200 pb-1 lg:hidden">
              <div class="px-3 py-2 leading-tight"><span class="block truncate text-sm font-semibold">{auth.me.account.name}</span><span class="block truncate text-xs capitalize text-slate-500">{auth.me.role_label}</span></div>
              {#if auth.canCreateCompany}<button class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left hover:bg-primary-50" onclick={() => openWin(COMPANIES, `/companies?new=${Date.now()}`)}><i class="icon-plus text-base text-primary-900"></i>Tambah Perusahaan</button>{/if}
              {#if auth.ias}<a href="/portal" class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left hover:bg-primary-50"><i class="icon-app-window text-base text-primary-900"></i>Portal: pindah aplikasi</a>{/if}
              <button class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left hover:bg-primary-50" onclick={() => { meOpen = false; toggleTheme(); }}><i class="{theme.dark ? 'icon-sun' : 'icon-moon'} text-base text-primary-900"></i>{theme.dark ? 'Mode terang' : 'Mode gelap'}</button>
              <button class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left hover:bg-primary-50" onclick={() => { meOpen = false; toggleFull(); }}><i class="{full ? 'icon-minimize' : 'icon-maximize'} text-base text-primary-900"></i>Layar penuh</button>
            </div>
            <button class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left hover:bg-primary-50" onclick={() => openWin(PROFILE)}><i class="icon-circle-user text-base text-primary-900"></i>Profil Saya</button>
            <button class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left hover:bg-primary-50" onclick={lockScreen}><i class="icon-lock text-base text-primary-900"></i><span class="flex-1">Kunci layar</span><kbd class="text-[10px] text-slate-400">Ctrl+Alt+L</kbd></button>
            {#if brand.whatsapp}<a href="https://wa.me/{brand.whatsapp}" target="_blank" rel="noopener" class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 hover:bg-primary-50"><i class="icon-message-circle text-base text-primary-900"></i>Bantuan WhatsApp</a>{/if}
            {#if brand.email}<a href="mailto:{brand.email}" class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 hover:bg-primary-50"><i class="icon-mail text-base text-primary-900"></i>Bantuan email</a>{/if}
            <button class="mt-1 flex w-full items-center gap-2.5 border-t border-slate-200 px-3 pb-1.5 pt-2.5 text-left text-red-600 hover:opacity-80" onclick={logout}><i class="icon-log-out text-base"></i>Keluar</button>
          </div>
        </details>
      </div>
    </header>

    <div class="relative min-h-0 flex-1 overflow-hidden">
      <EmptyBg paused={away || menuOpen || mode !== 'free' || wins.some((w) => w.id === activeId && w.max && !w.min)} />
      <div class="absolute inset-0 isolate [container-type:size]">
        {#each wins as w (w.id)}
          {@const tiled = mode !== 'free' && mode !== 'one'}
          {@const cell = tiled ? (slots.get(w.id) ?? '') : !w.min && (mode === 'free' || w.id === activeId) ? (mode === 'one' || w.max ? 'inset-0' : 'inset-3 md:inset-x-[8%] md:bottom-[12%] md:top-4 xl:inset-x-[15%]') : ''}
          <section role="group" aria-label={w.label} class="absolute {cell ? 'flex' : 'hidden'} flex-col overflow-hidden border border-slate-200 bg-white {mode === 'free' && !w.max ? 'rounded-xl shadow-2xl' : ''} {cell}" style="z-index:{w.z};{mode === 'free' && !w.max ? `translate:${w.x * 100}cqw ${w.y * 100}cqh` : ''}" onpointerdown={() => focusWin(w)}>
            <!-- svelte-ignore a11y_no_static_element_interactions -->
            <div class="flex items-center gap-2 border-b border-slate-200 bg-white px-3 py-2 {mode === 'free' && !w.max ? 'cursor-move touch-none select-none' : ''}" onpointerdown={(e) => drag(e, w)} ondblclick={(e) => { if (mode === 'free' && !(e.target as Element).closest('button')) w.max = !w.max; }}>
              <span class="flex h-6 w-6 items-center justify-center rounded-md bg-primary-800 text-sm text-white"><i class="icon-{w.icon}"></i></span>
              {#if (paths[w.id] ?? w.href) !== w.href}<button class="flex h-6 w-6 items-center justify-center rounded-md border border-slate-200 text-sm text-primary-900 hover:bg-primary-50" title="Kembali ke {w.label}" aria-label="Kembali ke {w.label}" onclick={(e) => goBack(e, w)}><i class="icon-arrow-left"></i></button>{/if}
              <span class="flex-1 truncate text-sm font-semibold {w.id === activeId ? '' : 'opacity-50'}">{w.label}</span>
              <button class="rounded px-1 {w.pin ? 'bg-primary-100 text-primary-800' : 'text-slate-500 hover:text-slate-900'}" title={w.pin ? 'Lepas sematan' : 'Sematkan jendela'} aria-label="Sematkan jendela" aria-pressed={w.pin} onclick={() => (w.pin = !w.pin)}><i class="icon-pin"></i></button>
              <button class="px-1 text-slate-500 hover:text-slate-900" title="Muat ulang jendela" aria-label="Muat ulang jendela" onclick={(e) => e.currentTarget.closest('section')?.querySelector('iframe')?.contentWindow?.location.reload()}><i class="icon-refresh-cw"></i></button>
              <button class="px-1 text-slate-500 hover:text-slate-900" title="Kecilkan ke bilah bawah" aria-label="Kecilkan ke bilah bawah" onpointerdown={(e) => e.stopPropagation()} onclick={() => { w.min = true; focusFront(); }}><i class="icon-minus"></i></button>
              {#if mode === 'free'}<button class="px-1 text-slate-500 hover:text-slate-900" title="Perbesar / kecilkan" aria-label="Perbesar / kecilkan" onclick={() => (w.max = !w.max)}><i class={w.max ? 'icon-minimize-2' : 'icon-maximize-2'}></i></button>{/if}
              <button class="px-1 text-slate-500 hover:text-slate-900" title="Tutup" aria-label="Tutup" onclick={() => closeWin(w.id)}><i class="icon-x"></i></button>
            </div>
            {#if seen.has(w.id)}<iframe data-win={w.id} title={w.label} src={w.src || w.href} class="min-h-0 w-full flex-1 border-0 bg-slate-50" allow="clipboard-write; fullscreen"></iframe>{/if}
            <!-- Klik di dalam iframe tidak sampai ke induk; lapisan ini menangkap klik pertama untuk membawa jendela ke depan. -->
            {#if mode === 'free' && w.id !== activeId}<div class="absolute inset-x-0 bottom-0 top-10"></div>{/if}
          </section>
        {/each}
      </div>
      {#if menuOpen}
        <div class="absolute inset-0 z-20 flex flex-col bg-slate-50">
          <div class="flex flex-wrap items-center gap-3 border-b border-slate-200 bg-white px-4 py-3 md:px-6">
            <div class="relative min-w-56 flex-1">
              <i class="icon-search pointer-events-none absolute left-4 top-1/2 -translate-y-1/2 text-slate-400"></i>
              <input bind:this={searchEl} bind:value={q} placeholder="Cari menu…" aria-label="Cari menu…" class="w-full rounded-xl border border-slate-200 bg-white py-3 pl-11 pr-4 text-sm outline-none focus:border-primary-500" />
            </div>
            <button class="flex h-10 w-10 items-center justify-center rounded-lg text-lg text-slate-500 hover:bg-slate-100" title="Tutup" aria-label="Tutup" onclick={() => (menuOpen = false)}><i class="icon-x"></i></button>
          </div>
          <div class="flex min-h-0 flex-1 flex-col md:flex-row">
            <nav class="flex shrink-0 gap-1 overflow-auto border-b border-slate-200 bg-white p-3 md:w-60 md:flex-col md:border-b-0 md:border-r" aria-label="Menu">
              {#each [{ label: '', icon: 'layout-grid', n: allowed.reduce((n, g) => n + g.items.length, 0) }, ...allowed.map((g) => ({ label: g.label, icon: g.icon, n: g.items.length }))] as g (g.label)}
                {@const on = !q.trim() && cat === g.label}
                <button class="flex shrink-0 items-center gap-3 rounded-lg px-3 py-2.5 text-left text-sm font-medium {on ? 'bg-primary-100 text-primary-900' : 'text-slate-600 hover:bg-primary-50'}" aria-pressed={on} onclick={() => { cat = g.label; q = ''; }}>
                  <i class="icon-{g.icon} text-lg"></i><span class="flex-1 whitespace-nowrap">{g.label || 'Semua menu'}</span><span class="text-xs tabular-nums text-slate-400">{g.n}</span>
                </button>
              {/each}
            </nav>
            <div class="min-h-0 flex-1 overflow-y-auto p-4 md:p-6">
              {#each shown as g (g.label)}
                <section class="mb-8">
                  <h2 class="text-base font-bold text-primary-900">{g.label}</h2>
                  <p class="mb-3 text-sm text-slate-500">{g.desc}</p>
                  <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
                    {#each g.items as i (i.href)}
                      <button class="group flex items-start gap-3 rounded-xl border border-slate-200 bg-white p-3.5 text-left transition hover:border-primary-400 hover:shadow-md" onclick={() => openWin(i)}>
                        <span class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-primary-100 text-xl text-primary-900 transition group-hover:bg-primary-800 group-hover:text-white"><i class="icon-{i.icon}"></i></span>
                        <span class="min-w-0 flex-1"><span class="block text-sm font-semibold text-slate-800">{i.label}</span><span class="mt-0.5 block text-xs normal-case leading-snug text-slate-500">{i.desc}</span></span>
                        {#if wins.some((w) => w.href === i.href)}<span class="shrink-0 rounded-full bg-primary-100 px-2 py-0.5 text-[11px] font-medium text-primary-900">Terbuka</span>{/if}
                      </button>
                    {/each}
                  </div>
                </section>
              {:else}<p class="py-16 text-center text-sm text-slate-500">Menu tidak ditemukan. Coba kata kunci lain.</p>{/each}
            </div>
          </div>
        </div>
      {/if}
      <!-- Dimuat terpisah: halaman tanpa chat tidak ikut mengunduhnya. -->
      {#if chat.session}{#key chat.session}{#await import('#lib/ChatPanel.svelte') then { default: ChatPanel }}<ChatPanel session={chat.session} onclose={closeChat} />{:catch}{#if chat.open}<p id="chat-panel" class="absolute inset-x-0 bottom-0 z-30 bg-white p-4 text-center text-sm text-slate-700 shadow-2xl" role="alert">Chat gagal dimuat. Muat ulang halaman HR.</p>{/if}{/await}{/key}{/if}
    </div>

    <footer class="relative z-30 flex items-center gap-2 border-t border-slate-200 bg-slate-50 px-4 py-2">
      <!-- Tab tersemat punya wadah sendiri, jadi diam saat tab lain digulir. -->
      {#if tabs.some((w) => w.pin)}<div class="flex max-w-[50%] shrink-0 items-center gap-1.5 overflow-x-auto border-r border-slate-200 pr-2">{#each tabs.filter((w) => w.pin) as w (w.id)}{@render tab(w)}{/each}</div>{/if}
      <div class="tabs flex min-w-0 flex-1 items-center gap-1.5 overflow-x-auto [scrollbar-width:none]" onwheel={(e) => (e.currentTarget.scrollLeft += e.deltaY)}>{#each tabs.filter((w) => !w.pin) as w (w.id)}{@render tab(w)}{/each}</div>
      <div class="relative">
        <button class="flex h-9 w-9 items-center justify-center rounded-lg border text-lg text-primary-900 hover:bg-primary-50 {layoutOpen ? 'border-primary-200 bg-primary-100' : 'border-slate-200 bg-white'}" title="Tata letak jendela" aria-label="Tata letak jendela" aria-expanded={layoutOpen} onclick={() => (layoutOpen = !layoutOpen)}><i class="icon-panels-top-left"></i></button>
        {#if layoutOpen}
          <ul class="absolute bottom-full right-0 mb-3 w-60 rounded-xl border border-slate-200 bg-white p-2 shadow-2xl">
            {#each modes as m (m.k)}
              <li><button class="flex w-full items-center gap-3 rounded-lg px-3 py-2 text-left text-sm font-medium text-slate-700 hover:bg-primary-50 {mode === m.k ? 'bg-primary-100 text-primary-900' : ''}" onclick={() => { mode = m.k; layoutOpen = false; }}>
                <span class="relative inline-block h-7 w-10 shrink-0 rounded border border-primary-200 bg-primary-50">
                  {#each m.cells as c (c)}<i class="absolute {m.k === 'free' ? 'inset-x-2 inset-y-1 rounded-[2px] border border-primary-300 bg-primary-100' : `rounded border-[1.5px] border-transparent bg-primary-300 bg-clip-padding ${c}`}"></i>{/each}
                </span>{t(`win.${m.k}`)}{#if mode === m.k}<i class="icon-check ml-auto text-base"></i>{/if}</button></li>
            {/each}
          </ul>
        {/if}
      </div>
      <div role="timer" class="flex h-9 shrink-0 items-center gap-1.5 rounded-lg border px-2.5 text-sm font-semibold tabular-nums {auth.left <= 60 ? 'border-red-200 bg-red-100 text-red-700' : 'border-slate-200 bg-white text-slate-600'}" title="Sisa waktu sebelum sesi habis karena tidak ada aktivitas" aria-label="Sisa waktu sebelum sesi habis karena tidak ada aktivitas: {mmss(auth.left)}"><i class="icon-timer" aria-hidden="true"></i>{mmss(auth.left)}</div>
      <div class="px-2 text-right text-xs leading-tight text-slate-600"><div class="text-sm font-semibold text-slate-800">{hhmm}</div><div>{tgl}</div></div>
    </footer>
  </div>
  {#if tabMenu}
    {@const w = wins.find((x) => x.id === tabMenu!.id)}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="fixed inset-0 z-40" onpointerdown={() => (tabMenu = null)} oncontextmenu={(e) => { e.preventDefault(); tabMenu = null; }}></div>
    <div role="menu" class="fixed z-50 w-64 rounded-xl border border-slate-200 bg-white p-1.5 text-sm text-slate-700 shadow-2xl" style="left:{tabMenu.x}px;bottom:{tabMenu.y}px">
      {#if w}<button role="menuitem" class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left hover:bg-primary-50" onclick={() => { w.pin = !w.pin; tabMenu = null; }}><i class="icon-{w.pin ? 'pin-off' : 'pin'} text-base"></i>{w.pin ? 'Lepas sematan' : 'Sematkan jendela'}</button>
        <div class="my-1 border-t border-slate-200"></div>{/if}
      {#each tabActions as a (a.key)}
        <button role="menuitem" disabled={!a.list.length} class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left enabled:hover:bg-primary-50 disabled:opacity-40 {a.key === 'tab.all' ? 'text-red-600' : ''}" onclick={() => closeTabs(a.list)}><i class="icon-{a.icon} text-base"></i>{t(a.key)}</button>
      {/each}
    </div>
  {/if}
{:else}
  <p class="p-8">Memuat…</p>
{/if}
