<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';

  // HR-ORG-05: undang anggota lewat email + daftar undangan aktif.
  type Invitation = { id: string; email: string; role: string; expires_at: string };
  let { roles, canCreate }: { roles: { name: string }[]; canCreate: boolean } = $props();
  let items = $state<Invitation[]>([]);
  let f = $state({ email: '', role: 'employee' });
  let busy = $state(false);
  let error = $state('');
  let notice = $state('');

  async function load() {
    items = (await api<{ items: Invitation[] }>('/api/v1/members/invitations')).items;
  }
  onMount(() => load().catch(() => undefined));

  async function run(fn: () => Promise<void>, ok: string) {
    busy = true;
    error = '';
    notice = '';
    try {
      await fn();
      notice = ok;
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal menghubungi server.';
    } finally {
      busy = false;
    }
  }
</script>

<div class="card card-pad mt-5">
  <p class="card-title">Undang lewat email</p>
  {#if error}<p class="mt-2 text-sm text-danger">{error}</p>{/if}
  {#if notice}<p class="mt-2 text-sm text-primary">{notice}</p>{/if}
  {#if canCreate}
    <form class="mt-3 grid gap-3 md:grid-cols-4" onsubmit={(e) => { e.preventDefault(); run(async () => { await api('/api/v1/members/invitations', { method: 'POST', body: JSON.stringify(f) }); f.email = ''; }, 'Undangan terkirim (berlaku 7 hari).'); }}>
      <div class="md:col-span-2"><label class="label" for="inv-email">Email</label><input class="input" id="inv-email" type="email" bind:value={f.email} required /></div>
      <div>
        <label class="label" for="inv-role">Peran</label>
        <select class="input" id="inv-role" bind:value={f.role}>
          {#each roles.filter((r) => r.name !== 'owner') as r (r.name)}<option value={r.name}>{r.name}</option>{/each}
        </select>
      </div>
      <div class="flex items-end"><button class="btn btn-primary w-full" disabled={busy}>Kirim undangan</button></div>
    </form>
  {/if}
  {#if items.length}
    <ul class="mt-4 space-y-1 text-sm">
      {#each items as i (i.id)}
        <li class="flex flex-wrap items-center gap-2">
          <span class="font-medium">{i.email}</span><span class="badge badge-neutral">{i.role}</span>
          <span class="text-xs text-muted">berlaku s.d. {new Date(i.expires_at).toLocaleDateString('id-ID')}</span>
          {#if canCreate}<button class="btn btn-ghost btn-sm text-danger" onclick={() => run(() => api(`/api/v1/members/invitations/${i.id}`, { method: 'DELETE' }), 'Undangan dibatalkan.')} disabled={busy}>Batalkan</button>{/if}
        </li>
      {/each}
    </ul>
  {:else}
    <p class="mt-3 text-xs text-muted">Tidak ada undangan aktif.</p>
  {/if}
</div>
