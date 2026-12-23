<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';

  // HR-ORG-05: undang anggota lewat email + daftar undangan aktif.
  type Invitation = { id: string; email: string; role: string; expires_at: string };
  let { roles, canCreate, count = $bindable(0) }: { roles: { name: string; label: string }[]; canCreate: boolean; count?: number } = $props();
  let items = $state<Invitation[]>([]);
  let f = $state({ email: '', role: 'employee' });
  let busy = $state(false);
  let error = $state('');
  let notice = $state('');
  const roleLabel = (n: string) => roles.find((r) => r.name === n)?.label ?? n;

  async function load() {
    items = (await api<{ items: Invitation[] }>('/api/v1/members/invitations')).items;
    count = items.length;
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

{#if canCreate}
  <form class="space-y-3 rounded-xl border border-slate-200 bg-white p-4" onsubmit={(e) => { e.preventDefault(); run(async () => { await api('/api/v1/members/invitations', { method: 'POST', body: JSON.stringify(f) }); f.email = ''; }, 'Undangan terkirim (berlaku 7 hari).'); }}>
    <h2 class="flex items-center gap-2 font-medium"><i class="icon-user-plus" aria-hidden="true"></i>Undang lewat email</h2>
    <div><label class="label" for="inv-email">Email</label><input class="input" id="inv-email" type="email" bind:value={f.email} required /></div>
    <div>
      <label class="label" for="inv-role">Peran</label>
      <select class="input" id="inv-role" bind:value={f.role}>
        {#each roles.filter((r) => r.name !== 'owner') as r (r.name)}<option value={r.name}>{r.label}</option>{/each}
      </select>
    </div>
    <button class="btn btn-primary w-full" disabled={busy}>Kirim undangan</button>
  </form>
{/if}
<div class="rounded-xl border border-slate-200 bg-white p-4">
  <h2 class="flex items-center gap-2 text-sm font-medium"><i class="icon-clock" aria-hidden="true"></i>Undangan menunggu</h2>
  {#if error}<p class="mt-2 text-sm text-danger" role="alert">{error}</p>{/if}
  {#if notice}<p class="mt-2 text-sm text-primary" role="status">{notice}</p>{/if}
  <ul class="mt-2 divide-y divide-slate-200 text-sm">
    {#each items as i (i.id)}
      <li class="flex items-center justify-between gap-2 py-2">
        <div class="min-w-0">
          <p class="truncate">{i.email}</p>
          <p class="text-xs text-slate-500">{roleLabel(i.role)} · s.d. {new Date(i.expires_at).toLocaleDateString('id-ID')}</p>
        </div>
        {#if canCreate}<button class="ic-btn text-red-600" title="Batalkan undangan" aria-label="Batalkan undangan {i.email}" disabled={busy} onclick={() => run(() => api(`/api/v1/members/invitations/${i.id}`, { method: 'DELETE' }), 'Undangan dibatalkan.')}><i class="icon-x" aria-hidden="true"></i></button>{/if}
      </li>
    {:else}
      <li class="py-3 text-center text-xs text-slate-400">Tidak ada undangan aktif.</li>
    {/each}
  </ul>
</div>
