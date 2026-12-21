<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import Icon from '#lib/Icon.svelte';
  import { consumeHashTokens, getAccessToken } from '#lib/tokens';

  let { children } = $props();

  let ready = $state(false);
  let dark = $state(true);
  let sidebarOpen = $state(false);
  let unread = $state(0);
  let path = $derived(page.url.pathname);

  async function loadUnread() {
    try {
      const res = await api<{ unread: number }>('/api/v1/notifications?unread=true');
      unread = res.unread;
    } catch {
      /* abaikan: lonceng tetap tampil tanpa angka */
    }
  }

  // perm = izin yang dibutuhkan agar menu tampil (salah satu cukup); tanpa perm = selalu tampil.
  // Server tetap menolak akses tanpa izin; ini hanya menyembunyikan menu.
  const nav: { href: string; label: string; icon: string; perm?: string[] }[] = [
    { href: '/', label: 'Dashboard', icon: 'dashboard' },
    { href: '/employees', label: 'Karyawan', icon: 'users', perm: ['employees:view'] },
    { href: '/assets', label: 'Inventaris Aset', icon: 'box', perm: ['assets:view'] },
    { href: '/kpi', label: 'KPI', icon: 'target', perm: ['kpi:view'] },
    { href: '/recruitment', label: 'Rekrutmen', icon: 'briefcase', perm: ['recruitment:view'] },
    { href: '/org', label: 'Organisasi', icon: 'building', perm: ['organization:view'] },
    { href: '/attendance', label: 'Rekap Kehadiran', icon: 'clock', perm: ['attendance:view'] },
    { href: '/tracking', label: 'Live Tracking', icon: 'map', perm: ['tracking:view'] },
    { href: '/leave', label: 'Cuti & Izin', icon: 'calendar', perm: ['leave:view'] },
    // Persetujuan selalu tampil: atasan langsung & penerima delegasi bisa menyetujui tanpa izin approve.
    { href: '/approvals', label: 'Persetujuan', icon: 'check' },
    { href: '/payroll', label: 'Payroll', icon: 'wallet', perm: ['payroll:view', 'overtime:view', 'cash_advances:view'] },
    { href: '/petty-cash', label: 'Kas Kecil', icon: 'wallet', perm: ['petty_cash:view'] },
    { href: '/reports', label: 'Laporan Payroll', icon: 'layers', perm: ['reports:view', 'reimbursements:view'] },
    { href: '/tasks', label: 'Klien & Tugas', icon: 'timer', perm: ['tasks:view'] },
    { href: '/announcements', label: 'Pengumuman', icon: 'alert', perm: ['announcements:view'] },
    { href: '/members', label: 'Anggota & Peran', icon: 'shield', perm: ['members:view'] },
    { href: '/settings/fields', label: 'Field Karyawan', icon: 'layers', perm: ['employee_fields:create', 'employee_fields:edit', 'employee_fields:delete'] },
    { href: '/settings/tax', label: 'NPWP Pemotong', icon: 'layers', perm: ['tax_withholders:view'] },
    { href: '/settings/ias', label: 'Integrasi IAS', icon: 'plug', perm: ['ias:view'] },
    { href: '/settings/api', label: 'REST API', icon: 'plug', perm: ['api_clients:view'] }
  ];
  const visibleNav = $derived(nav.filter((i) => !i.perm || i.perm.some((p) => auth.me?.permissions.includes(p))));

  function toggleTheme() {
    dark = !dark;
    document.documentElement.classList.toggle('dark', dark);
    try {
      localStorage.setItem('eraya-theme', dark ? 'dark' : 'light');
    } catch {
      /* abaikan */
    }
  }

  onMount(async () => {
    try {
      if (localStorage.getItem('eraya-theme') === 'light') {
        dark = false;
        document.documentElement.classList.remove('dark');
      }
    } catch {
      /* abaikan */
    }
    consumeHashTokens();
    if (!getAccessToken()) {
      await goto('/login', { replaceState: true });
      return;
    }
    await auth.init();
    if (!auth.me) {
      await goto('/login', { replaceState: true });
      return;
    }
    ready = true;
    await loadUnread();
  });

  async function logout() {
    await auth.logout();
    await goto('/login', { replaceState: true });
  }

  function initials(name: string): string {
    return name
      .split(/\s+/)
      .filter(Boolean)
      .slice(0, 2)
      .map((p) => p[0]?.toUpperCase() ?? '')
      .join('');
  }
</script>

{#if ready && auth.me}
  <div class="flex min-h-screen">
    <aside
      class="fixed inset-y-0 left-0 z-40 flex w-64 flex-col border-r border-line bg-sidebar transition-transform duration-200 lg:static lg:translate-x-0 {sidebarOpen
        ? 'translate-x-0'
        : '-translate-x-full'}"
    >
      <div class="flex h-16 items-center gap-3 border-b border-line px-5">
        <div class="grid size-9 place-items-center rounded-xl bg-primary font-black text-white">E</div>
        <div class="min-w-0">
          <p class="text-sm leading-tight font-bold">Eraya HR</p>
          <p class="truncate text-[11px] text-muted">{auth.activeCompany?.name ?? 'Belum ada perusahaan'}</p>
        </div>
      </div>

      <nav class="flex-1 space-y-1 overflow-y-auto px-3 py-5">
        <p class="px-3 pb-2 text-[10px] font-bold tracking-widest text-muted/80 uppercase">Menu</p>
        {#each visibleNav as item (item.href)}
          <a
            href={item.href}
            class="sidebar-link {path === item.href || (item.href !== '/' && path.startsWith(item.href)) ? 'active' : ''}"
            onclick={() => (sidebarOpen = false)}
          >
            <Icon name={item.icon} /> {item.label}
          </a>
        {/each}
      </nav>

      <div class="space-y-0.5 border-t border-line p-3">
        <button class="sidebar-link w-full" onclick={logout}>
          <Icon name="logout" /> Keluar
        </button>
      </div>
    </aside>

    {#if sidebarOpen}
      <button
        class="fixed inset-0 z-30 bg-black/50 lg:hidden"
        aria-label="Tutup menu"
        onclick={() => (sidebarOpen = false)}
      ></button>
    {/if}

    <div class="flex min-w-0 flex-1 flex-col">
      <header
        class="sticky top-0 z-20 flex h-16 items-center gap-3 border-b border-line bg-topbar px-4 backdrop-blur lg:px-8"
      >
        <button class="btn btn-ghost btn-icon lg:hidden" aria-label="Buka menu" onclick={() => (sidebarOpen = true)}>
          <Icon name="menu" />
        </button>
        <div class="ml-auto flex items-center gap-1.5">
          <a href="/notifications" class="btn btn-ghost btn-icon relative" aria-label="Notifikasi" title="Notifikasi">
            <Icon name="bell" />
            {#if unread > 0}
              <span class="absolute -top-1 -right-1 min-w-4 rounded-full bg-danger px-1 text-center text-[10px] leading-4 font-bold text-white">{unread > 99 ? '99+' : unread}</span>
            {/if}
          </a>
          <button class="btn btn-ghost btn-icon" aria-label="Ganti tema" onclick={toggleTheme}>
            <Icon name={dark ? 'sun' : 'moon'} />
          </button>
          <div class="mx-1 h-8 w-px bg-line"></div>
          <a href="/profile" class="flex items-center gap-2 rounded-lg p-1 hover:bg-surface-2" title="Profil saya">
            <span class="avatar">{initials(auth.me.account.name)}</span>
            <div class="hidden leading-tight sm:block">
              <p class="text-sm font-semibold">{auth.me.account.name}</p>
              <p class="text-[11px] text-muted">{auth.me.account.email}</p>
            </div>
          </a>
          <span class="badge badge-primary ml-2">{auth.me.role}</span>
        </div>
      </header>

      <main class="flex-1 px-4 py-6 lg:px-8 lg:py-8">
        {@render children()}
      </main>
    </div>
  </div>
{:else}
  <div class="grid min-h-screen place-items-center text-sm text-muted">Memuat…</div>
{/if}
