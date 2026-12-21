<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { ApiError, api } from '#lib/api';
  import Icon from '#lib/Icon.svelte';

  type Notification = { id: string; kind: string; title: string; body: string; link: string; read_at?: string; created_at: string };

  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let items = $state<Notification[]>([]);
  let unread = $state(0);

  function fail(err: unknown, fallback: string): string {
    return err instanceof ApiError ? err.message : fallback;
  }

  async function load() {
    loading = true;
    error = '';
    try {
      const res = await api<{ items: Notification[]; unread: number }>('/api/v1/notifications');
      items = res.items;
      unread = res.unread;
    } catch (err) {
      error = fail(err, 'Gagal memuat notifikasi.');
    } finally {
      loading = false;
    }
  }

  async function open(n: Notification) {
    if (busy) return;
    busy = true;
    try {
      if (!n.read_at) {
        await api(`/api/v1/notifications/${n.id}/read`, { method: 'POST' });
        n.read_at = new Date().toISOString();
        unread = Math.max(0, unread - 1);
      }
      if (n.link) await goto(n.link);
    } catch (err) {
      error = fail(err, 'Gagal membuka notifikasi.');
    } finally {
      busy = false;
    }
  }

  async function readAll() {
    busy = true;
    error = '';
    try {
      await api('/api/v1/notifications/read-all', { method: 'POST' });
      await load();
    } catch (err) {
      error = fail(err, 'Gagal menandai notifikasi.');
    } finally {
      busy = false;
    }
  }

  onMount(load);
</script>

<div class="flex flex-wrap items-end justify-between gap-4">
  <div>
    <p class="text-xs font-semibold text-muted">Akun / Notifikasi</p>
    <h1 class="mt-1 text-2xl font-extrabold tracking-tight">Notifikasi</h1>
    <p class="mt-1 text-sm text-muted">Persetujuan yang menunggu Anda dan keputusan atas pengajuan Anda.</p>
  </div>
  <div class="flex items-center gap-2">
    <button class="btn btn-outline" onclick={load} disabled={busy || loading}><Icon name="refresh" /> Muat</button>
    <button class="btn btn-primary" onclick={readAll} disabled={busy || unread === 0}>Tandai semua terbaca</button>
  </div>
</div>

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else}
  {#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}

  <div class="card mt-5">
    <div class="card-head">
      <p class="card-title">Notifikasi saya</p>
      <span class="text-xs text-muted">{unread} belum dibaca</span>
    </div>
    <ul class="divide-y divide-line">
      {#each items as n (n.id)}
        <li>
          <button class="card-pad flex w-full items-start gap-3 text-left hover:bg-surface-2" onclick={() => open(n)} disabled={busy}>
            <span class="mt-1 size-2 shrink-0 rounded-full {n.read_at ? 'bg-line' : 'bg-primary'}" aria-hidden="true"></span>
            <span class="min-w-0 flex-1">
              <span class="flex flex-wrap items-center gap-2">
                <span class="font-medium {n.read_at ? '' : 'font-semibold'}">{n.title}</span>
                <span class="text-xs text-muted">{new Date(n.created_at).toLocaleString('id-ID')}</span>
              </span>
              {#if n.body}<span class="mt-1 block text-sm text-muted">{n.body}</span>{/if}
            </span>
            {#if n.link}<Icon name="check" class="mt-1" />{/if}
          </button>
        </li>
      {:else}
        <li class="card-pad text-center text-sm text-muted">Belum ada notifikasi.</li>
      {/each}
    </ul>
  </div>
{/if}
