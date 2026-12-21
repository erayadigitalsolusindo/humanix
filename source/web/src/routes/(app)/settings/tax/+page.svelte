<script lang="ts">
  // HR-PR-19: multi NPWP pemotong PPh 21 (per cabang).
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';

  type Withholder = {
    id: string;
    name: string;
    npwp: string;
    address: string;
    signer_name: string;
    signer_npwp: string;
    is_default: boolean;
    branch_ids: string[];
  };
  type Branch = { id: string; code: string; name: string };

  const empty = { name: '', npwp: '', address: '', signer_name: '', signer_npwp: '', is_default: false, branch_ids: [] as string[] };
  let items = $state<Withholder[]>([]);
  let branches = $state<Branch[]>([]);
  let form = $state({ ...empty });
  let editing = $state<string | null>(null);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let message = $state('');

  const canView = $derived(auth.can('tax_withholders', 'view'));
  const canEdit = $derived(auth.can('tax_withholders', 'edit'));

  function fail(err: unknown, fallback: string) {
    error = err instanceof ApiError ? err.message + (err.details?.fields ? ' ' + Object.entries(err.details.fields as Record<string, string>).map(([k, v]) => `${k}: ${v}`).join('; ') : '') : fallback;
  }

  async function load() {
    loading = true;
    try {
      const [w, b] = await Promise.all([api<{ items: Withholder[] }>('/api/v1/tax-withholders'), api<{ items: Branch[] }>('/api/v1/branches').catch(() => ({ items: [] as Branch[] }))]); // cabang kosong bila tanpa organization:view
      items = w.items;
      branches = b.items;
    } catch (err) {
      fail(err, 'Gagal memuat pemotong.');
    } finally {
      loading = false;
    }
  }

  async function save() {
    busy = true;
    error = '';
    message = '';
    try {
      const r = await api<{ items: Withholder[] }>(editing ? `/api/v1/tax-withholders/${editing}` : '/api/v1/tax-withholders', {
        method: editing ? 'PUT' : 'POST',
        body: JSON.stringify(form)
      });
      items = r.items;
      form = { ...empty, branch_ids: [] };
      editing = null;
      message = 'Pemotong disimpan.';
    } catch (err) {
      fail(err, 'Gagal menyimpan pemotong.');
    } finally {
      busy = false;
    }
  }

  async function remove(w: Withholder) {
    if (!confirm(`Hapus pemotong ${w.name}? Cabangnya kembali memakai pemotong default.`)) return;
    try {
      await api(`/api/v1/tax-withholders/${w.id}`, { method: 'DELETE' });
      await load();
    } catch (err) {
      fail(err, 'Gagal menghapus.');
    }
  }

  function toggleBranch(id: string) {
    form.branch_ids = form.branch_ids.includes(id) ? form.branch_ids.filter((b) => b !== id) : [...form.branch_ids, id];
  }

  const branchName = (id: string) => branches.find((b) => b.id === id)?.name ?? id;

  onMount(() => {
    if (canView) load();
    else loading = false;
  });
</script>

<div>
  <p class="text-xs font-semibold text-muted">Payroll / Pajak</p>
  <h1 class="mt-1 text-2xl font-extrabold tracking-tight">NPWP Pemotong PPh 21</h1>
  <p class="mt-1 text-sm text-muted">
    Bukti potong 1721-A1 memakai pemotong cabang karyawan; bila cabang tidak diatur, pemotong default; bila belum ada, NPWP perusahaan.
  </p>
</div>

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else if !canView}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat data payroll.</p>
{:else}
  {#if message}<p class="mt-4 text-sm text-success">{message}</p>{/if}
  {#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}
  {#if canEdit}
    <form class="card card-pad mt-5 grid gap-3 md:grid-cols-3" onsubmit={(e) => { e.preventDefault(); save(); }}>
      <p class="card-title md:col-span-3">{editing ? 'Ubah pemotong' : 'Tambah pemotong'}</p>
      <div><label class="label" for="w-name">Nama pemotong</label><input class="input" id="w-name" bind:value={form.name} required /></div>
      <div><label class="label" for="w-npwp">NPWP (15/16 digit)</label><input class="input" id="w-npwp" bind:value={form.npwp} required /></div>
      <div><label class="label" for="w-addr">Alamat</label><input class="input" id="w-addr" bind:value={form.address} /></div>
      <div><label class="label" for="w-sn">Penandatangan</label><input class="input" id="w-sn" bind:value={form.signer_name} /></div>
      <div><label class="label" for="w-snpwp">NPWP penandatangan</label><input class="input" id="w-snpwp" bind:value={form.signer_npwp} /></div>
      <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={form.is_default} /> Pemotong default</label>
      <div class="md:col-span-3">
        <p class="label">Cabang yang memakai pemotong ini</p>
        <div class="flex flex-wrap gap-3">
          {#each branches as b (b.id)}
            <label class="flex items-center gap-1.5 text-sm"><input type="checkbox" checked={form.branch_ids.includes(b.id)} onchange={() => toggleBranch(b.id)} /> {b.name}</label>
          {:else}
            <span class="text-sm text-muted">Belum ada cabang.</span>
          {/each}
        </div>
      </div>
      <div class="flex gap-2 md:col-span-3">
        <button class="btn btn-primary" disabled={busy}>Simpan</button>
        {#if editing}<button type="button" class="btn btn-ghost" onclick={() => { editing = null; form = { ...empty, branch_ids: [] }; }}>Batal</button>{/if}
      </div>
    </form>
  {/if}
  <div class="table-wrap mt-5">
    <table class="table">
      <thead><tr><th>Nama</th><th>NPWP</th><th>Penandatangan</th><th>Cabang</th><th></th></tr></thead>
      <tbody>
        {#each items as w (w.id)}
          <tr>
            <td class="font-medium">{w.name} {#if w.is_default}<span class="badge badge-primary ml-1">Default</span>{/if}</td>
            <td class="font-mono text-xs">{w.npwp}</td>
            <td>{w.signer_name || '—'}</td>
            <td class="text-xs">{w.branch_ids.map(branchName).join(', ') || '—'}</td>
            <td class="whitespace-nowrap">
              {#if canEdit}
                <button class="btn btn-ghost px-2 py-1 text-xs" onclick={() => { editing = w.id; form = { ...w, branch_ids: [...w.branch_ids] }; }}>Ubah</button>
                <button class="btn btn-ghost px-2 py-1 text-xs text-danger" onclick={() => remove(w)}>Hapus</button>
              {/if}
            </td>
          </tr>
        {:else}
          <tr><td colspan="5" class="text-center text-muted">Belum ada pemotong; A1 memakai NPWP perusahaan.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
