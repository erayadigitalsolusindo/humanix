<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import Icon from '#lib/Icon.svelte';

  type Member = {
    account_id: string;
    name: string;
    email: string;
    role_id: string;
    role: string;
    joined_at: string;
  };
  type Role = { id: string; name: string; is_system: boolean; permissions: string[] };

  let tab = $state<'anggota' | 'peran'>('anggota');
  let members = $state<Member[]>([]);
  let roles = $state<Role[]>([]);
  let loading = $state(true);
  let error = $state('');

  function fmtDate(iso: string): string {
    return new Date(iso).toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'short' });
  }

  function initials(name: string): string {
    return name
      .split(/\s+/)
      .filter(Boolean)
      .slice(0, 2)
      .map((p) => p[0]?.toUpperCase() ?? '')
      .join('');
  }

  onMount(async () => {
    if (!auth.can('members', 'view')) {
      error = 'Anda tidak punya izin melihat anggota dan peran.';
      loading = false;
      return;
    }
    try {
      const [m, r] = await Promise.all([
        api<{ items: Member[] }>('/api/v1/members'),
        api<{ items: Role[] }>('/api/v1/roles')
      ]);
      members = m.items;
      roles = r.items;
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal memuat data.';
    } finally {
      loading = false;
    }
  });
</script>

<div class="flex flex-wrap items-end justify-between gap-4">
  <div>
    <p class="text-xs font-semibold text-muted">Pengaturan / Anggota &amp; Peran</p>
    <h1 class="mt-1 text-2xl font-extrabold tracking-tight">Anggota &amp; Peran</h1>
    <p class="mt-1 text-sm text-muted">
      Anggota perusahaan aktif ({auth.activeCompany?.name ?? '—'}) dan izin tiap peran. Izin final ditentukan server.
    </p>
  </div>
</div>

<div class="mt-6 inline-flex gap-1 rounded-xl border border-line bg-surface-2 p-1.5">
  <button class="tab {tab === 'anggota' ? 'active' : ''}" onclick={() => (tab = 'anggota')}>
    Anggota <span class="badge badge-neutral">{members.length}</span>
  </button>
  <button class="tab {tab === 'peran' ? 'active' : ''}" onclick={() => (tab = 'peran')}>
    Peran <span class="badge badge-neutral">{roles.length}</span>
  </button>
</div>

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else if error}
  <div class="mt-6 flex items-start gap-3 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">
    <Icon name="alert" /> <span>{error}</span>
  </div>
{:else if tab === 'anggota'}
  <div class="table-wrap mt-4">
    <table class="table">
      <thead>
        <tr><th>Nama</th><th>Email</th><th>Peran</th><th>Bergabung</th></tr>
      </thead>
      <tbody>
        {#each members as m (m.account_id)}
          <tr>
            <td>
              <div class="flex items-center gap-3">
                <span class="avatar">{initials(m.name)}</span>
                <span class="font-medium">{m.name}</span>
              </div>
            </td>
            <td>{m.email}</td>
            <td><span class="badge badge-primary">{m.role}</span></td>
            <td>{fmtDate(m.joined_at)}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{:else}
  <div class="mt-4 space-y-3">
    {#each roles as r (r.id)}
      <div class="card card-pad">
        <div class="flex items-center justify-between gap-3">
          <p class="font-bold">{r.name}</p>
          {#if r.is_system}<span class="badge badge-neutral">peran sistem</span>{/if}
        </div>
        <div class="mt-3 flex flex-wrap gap-1.5">
          {#each r.permissions as p (p)}
            <span class="badge badge-primary">{p}</span>
          {:else}
            <span class="text-sm text-muted">Tidak ada izin.</span>
          {/each}
        </div>
      </div>
    {/each}
  </div>
{/if}
