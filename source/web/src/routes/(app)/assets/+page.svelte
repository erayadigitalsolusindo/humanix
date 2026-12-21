<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import MoneyInput from '#lib/MoneyInput.svelte';
  import { auth } from '#lib/auth.svelte';

  type Asset = {
    id: string;
    code: string;
    name: string;
    category: string;
    serial_no: string | null;
    purchase_date: string | null;
    purchase_price: number;
    condition: string;
    notes: string;
    employee_id: string | null;
    employee_name: string | null;
    assigned_at: string | null;
  };
  type Assignment = {
    id: string;
    asset_id: string;
    asset_code: string;
    asset_name: string;
    employee_id: string;
    employee_name: string;
    assigned_at: string;
    returned_at: string | null;
    note: string;
  };
  type Employee = { id: string; name: string; employee_no: string };

  const empty = {
    code: '',
    name: '',
    category: 'lainnya',
    serial_no: '',
    purchase_date: '',
    purchase_price: 0,
    condition: 'good',
    notes: ''
  };
  const categoryLabels: Record<string, string> = {
    laptop: 'Laptop',
    kendaraan: 'Kendaraan',
    elektronik: 'Elektronik',
    perlengkapan: 'Perlengkapan',
    lainnya: 'Lainnya'
  };
  const conditionLabels: Record<string, string> = { good: 'Baik', fair: 'Cukup', damaged: 'Rusak' };

  let items = $state<Asset[]>([]);
  let history = $state<Assignment[]>([]);
  let employees = $state<Employee[]>([]);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let message = $state('');
  let editing = $state<string | null>(null);
  let f = $state({ ...empty });
  let filter = $state({ search: '', status: '', category: '' });
  let assigning = $state<Asset | null>(null);
  let assignForm = $state({ employee_id: '', note: '' });

  const canView = $derived(auth.can('employees', 'view'));
  const canCreate = $derived(auth.can('employees', 'create'));
  const canEdit = $derived(auth.can('employees', 'edit'));
  const canDelete = $derived(auth.can('employees', 'delete'));

  function rp(n: number | null | undefined): string {
    return 'Rp ' + (n ?? 0).toLocaleString('id-ID');
  }

  function fmtDateTime(d: string | null): string {
    return d ? new Date(d).toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'short' }) : '—';
  }

  function fail(err: unknown, fallback: string): string {
    let msg = err instanceof ApiError ? err.message : fallback;
    if (err instanceof ApiError && err.details?.fields) {
      msg += ' ' + Object.entries(err.details.fields as Record<string, string>).map(([k, v]) => `${k}: ${v}`).join('; ');
    }
    return msg;
  }

  async function load() {
    loading = true;
    error = '';
    try {
      const q = new URLSearchParams();
      if (filter.search.trim()) q.set('search', filter.search.trim());
      if (filter.status) q.set('status', filter.status);
      if (filter.category) q.set('category', filter.category);
      const qs = q.toString();
      const [a, h, e] = await Promise.all([
        api<{ items: Asset[] }>(`/api/v1/assets${qs ? `?${qs}` : ''}`),
        api<{ items: Assignment[] }>('/api/v1/assets/assignments'),
        api<{ items: Employee[] }>('/api/v1/employees?status=active&limit=200')
      ]);
      items = a.items;
      history = h.items.slice(0, 30);
      employees = e.items;
      if (!assignForm.employee_id && employees.length > 0) assignForm.employee_id = employees[0].id;
    } catch (err) {
      error = fail(err, 'Gagal memuat inventaris aset.');
    } finally {
      loading = false;
    }
  }

  function edit(a: Asset) {
    editing = a.id;
    assigning = null;
    error = '';
    message = '';
    f = {
      code: a.code,
      name: a.name,
      category: a.category,
      serial_no: a.serial_no ?? '',
      purchase_date: a.purchase_date ?? '',
      purchase_price: a.purchase_price,
      condition: a.condition,
      notes: a.notes ?? ''
    };
  }

  function reset() {
    editing = null;
    f = { ...empty };
  }

  async function save() {
    busy = true;
    error = '';
    message = '';
    try {
      await api(editing ? `/api/v1/assets/${editing}` : '/api/v1/assets', {
        method: editing ? 'PUT' : 'POST',
        body: JSON.stringify({ ...f, purchase_price: Number(f.purchase_price) || 0 })
      });
      message = editing ? 'Aset diperbarui.' : 'Aset ditambahkan.';
      reset();
      await load();
    } catch (err) {
      error = fail(err, 'Gagal menyimpan aset.');
    } finally {
      busy = false;
    }
  }

  function startAssign(a: Asset) {
    assigning = a;
    assignForm = { employee_id: employees[0]?.id ?? '', note: '' };
    error = '';
    message = '';
  }

  async function assign() {
    if (!assigning) return;
    busy = true;
    error = '';
    message = '';
    try {
      await api(`/api/v1/assets/${assigning.id}/assign`, {
        method: 'POST',
        body: JSON.stringify({ employee_id: assignForm.employee_id, note: assignForm.note })
      });
      message = `${assigning.code} diserahkan.`;
      assigning = null;
      await load();
    } catch (err) {
      error = fail(err, 'Gagal menyerahkan aset.');
    } finally {
      busy = false;
    }
  }

  async function returnAsset(a: Asset) {
    if (!confirm(`Tarik aset ${a.code} — ${a.name} dari ${a.employee_name ?? 'karyawan'}?`)) return;
    busy = true;
    error = '';
    message = '';
    try {
      await api(`/api/v1/assets/${a.id}/return`, { method: 'POST' });
      message = `${a.code} ditarik dari karyawan.`;
      if (assigning?.id === a.id) assigning = null;
      await load();
    } catch (err) {
      error = fail(err, 'Gagal menarik aset.');
    } finally {
      busy = false;
    }
  }

  async function remove(a: Asset) {
    if (!confirm(`Hapus aset ${a.code} — ${a.name}?`)) return;
    busy = true;
    error = '';
    message = '';
    try {
      await api(`/api/v1/assets/${a.id}`, { method: 'DELETE' });
      message = `${a.code} dihapus.`;
      if (editing === a.id) reset();
      if (assigning?.id === a.id) assigning = null;
      await load();
    } catch (err) {
      error = fail(err, 'Gagal menghapus aset.');
    } finally {
      busy = false;
    }
  }

  onMount(() => {
    if (canView) load();
    else loading = false;
  });
</script>

<div class="flex flex-wrap items-end justify-between gap-4">
  <div>
    <p class="text-xs font-semibold text-muted">HRIS / Inventaris Aset</p>
    <h1 class="mt-1 text-2xl font-extrabold tracking-tight">Inventaris Aset</h1>
    <p class="mt-1 text-sm text-muted">Catat aset perusahaan dan siapa karyawan yang memegangnya. Riwayat serah terima tersimpan otomatis.</p>
  </div>
  {#if canView && !loading}
    <div class="flex gap-6 text-right">
      <div>
        <p class="text-xs font-semibold text-muted">Total aset</p>
        <p class="text-xl font-extrabold">{items.length}</p>
      </div>
      <div>
        <p class="text-xs font-semibold text-muted">Sedang dipegang</p>
        <p class="text-xl font-extrabold">{items.filter((a) => a.employee_id).length}</p>
      </div>
    </div>
  {/if}
</div>

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else if !canView}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat data karyawan / aset.</p>
{:else}
  {#if message}<p class="mt-4 text-sm text-success">{message}</p>{/if}
  {#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}

  {#if assigning}
    <form class="card card-pad mt-5 grid gap-3 md:grid-cols-4" onsubmit={(e) => { e.preventDefault(); assign(); }}>
      <p class="card-title md:col-span-4">Serahkan {assigning.code} — {assigning.name}</p>
      <div class="md:col-span-2">
        <label class="label" for="as-emp">Karyawan</label>
        <select class="input" id="as-emp" bind:value={assignForm.employee_id} required>
          <option value="">— pilih karyawan —</option>
          {#each employees as e (e.id)}<option value={e.id}>{e.name} ({e.employee_no})</option>{/each}
        </select>
      </div>
      <div class="md:col-span-2"><label class="label" for="as-note">Catatan</label><input class="input" id="as-note" maxlength="200" bind:value={assignForm.note} placeholder="Opsional" /></div>
      <div class="flex gap-2 md:col-span-4">
        <button class="btn btn-primary" disabled={busy || !assignForm.employee_id}>Serahkan</button>
        <button type="button" class="btn btn-ghost" onclick={() => (assigning = null)}>Batal</button>
      </div>
    </form>
  {/if}

  {#if canCreate || (canEdit && editing)}
    <form class="card card-pad mt-5 grid gap-3 md:grid-cols-4" onsubmit={(e) => { e.preventDefault(); save(); }}>
      <p class="card-title md:col-span-4">{editing ? 'Ubah aset' : 'Tambah aset'}</p>
      <div><label class="label" for="ast-code">Kode</label><input class="input" id="ast-code" maxlength="40" bind:value={f.code} placeholder="LP-001" required /></div>
      <div class="md:col-span-2"><label class="label" for="ast-name">Nama</label><input class="input" id="ast-name" maxlength="120" bind:value={f.name} placeholder="Laptop Lenovo ThinkPad" required /></div>
      <div>
        <label class="label" for="ast-cat">Kategori</label>
        <select class="input" id="ast-cat" bind:value={f.category}>
          {#each Object.entries(categoryLabels) as [k, v] (k)}<option value={k}>{v}</option>{/each}
        </select>
      </div>
      <div><label class="label" for="ast-serial">Nomor seri</label><input class="input" id="ast-serial" maxlength="100" bind:value={f.serial_no} /></div>
      <div><label class="label" for="ast-date">Tanggal beli</label><input class="input" id="ast-date" type="date" bind:value={f.purchase_date} /></div>
      <div><label class="label" for="ast-price">Harga beli</label><MoneyInput class="input" id="ast-price" bind:value={f.purchase_price} /></div>
      <div>
        <label class="label" for="ast-cond">Kondisi</label>
        <select class="input" id="ast-cond" bind:value={f.condition}>
          {#each Object.entries(conditionLabels) as [k, v] (k)}<option value={k}>{v}</option>{/each}
        </select>
      </div>
      <div class="md:col-span-3"><label class="label" for="ast-notes">Catatan</label><input class="input" id="ast-notes" maxlength="500" bind:value={f.notes} /></div>
      <div class="flex items-end gap-2 md:col-span-4">
        <button class="btn btn-primary" disabled={busy}>{editing ? 'Simpan perubahan' : 'Tambah aset'}</button>
        {#if editing}<button type="button" class="btn btn-ghost" onclick={reset}>Batal</button>{/if}
      </div>
    </form>
  {/if}

  <form class="mt-5 flex flex-wrap items-end gap-3" onsubmit={(e) => { e.preventDefault(); load(); }}>
    <div class="min-w-56 flex-1">
      <label class="label" for="ast-search">Cari</label>
      <input class="input" id="ast-search" bind:value={filter.search} placeholder="Kode, nama, atau nomor seri" />
    </div>
    <div>
      <label class="label" for="ast-status">Status</label>
      <select class="input" id="ast-status" bind:value={filter.status} onchange={load}>
        <option value="">Semua</option>
        <option value="assigned">Dipegang karyawan</option>
        <option value="available">Tersedia</option>
      </select>
    </div>
    <div>
      <label class="label" for="ast-filter-cat">Kategori</label>
      <select class="input" id="ast-filter-cat" bind:value={filter.category} onchange={load}>
        <option value="">Semua</option>
        {#each Object.entries(categoryLabels) as [k, v] (k)}<option value={k}>{v}</option>{/each}
      </select>
    </div>
    <button class="btn btn-primary">Terapkan</button>
  </form>

  <div class="table-wrap mt-3">
    <table class="table">
      <thead>
        <tr><th>Kode</th><th>Nama</th><th>Kategori</th><th>Seri</th><th>Pembelian</th><th>Kondisi</th><th>Pemegang</th>{#if canEdit || canDelete}<th></th>{/if}</tr>
      </thead>
      <tbody>
        {#each items as a (a.id)}
          <tr>
            <td class="font-medium">{a.code}</td>
            <td>
              <p>{a.name}</p>
              {#if a.notes}<p class="mt-0.5 text-xs text-muted">{a.notes}</p>{/if}
            </td>
            <td>{categoryLabels[a.category] ?? a.category}</td>
            <td>{a.serial_no || '—'}</td>
            <td class="whitespace-nowrap">{a.purchase_date ?? '—'}<p class="text-xs text-muted">{rp(a.purchase_price)}</p></td>
            <td><span class="badge {a.condition === 'good' ? 'badge-success' : a.condition === 'fair' ? 'badge-warning' : 'badge-danger'}">{conditionLabels[a.condition] ?? a.condition}</span></td>
            <td>
              {#if a.employee_id}
                <p class="font-medium">{a.employee_name ?? 'Karyawan'}</p>
                <p class="text-xs text-muted">sejak {fmtDateTime(a.assigned_at)}</p>
              {:else}
                <span class="badge badge-neutral">Tersedia</span>
              {/if}
            </td>
            {#if canEdit || canDelete}
              <td class="whitespace-nowrap text-right">
                {#if canEdit}
                  <button class="btn btn-ghost" onclick={() => edit(a)}>Ubah</button>
                  {#if a.employee_id}
                    <button class="btn btn-ghost" disabled={busy} onclick={() => returnAsset(a)}>Kembalikan</button>
                  {:else}
                    <button class="btn btn-ghost" disabled={busy} onclick={() => startAssign(a)}>Serahkan</button>
                  {/if}
                {/if}
                {#if canDelete}
                  <button class="btn btn-ghost text-danger" disabled={busy || !!a.employee_id} onclick={() => remove(a)}>Hapus</button>
                {/if}
              </td>
            {/if}
          </tr>
        {:else}
          <tr><td colspan="8" class="text-center text-sm text-muted">Belum ada aset.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>

  <h2 class="mt-7 text-sm font-bold tracking-tight">Riwayat serah terima</h2>
  <div class="table-wrap mt-3">
    <table class="table">
      <thead><tr><th>Diserahkan</th><th>Aset</th><th>Karyawan</th><th>Dikembalikan</th><th>Catatan</th></tr></thead>
      <tbody>
        {#each history as h (h.id)}
          <tr>
            <td class="whitespace-nowrap">{fmtDateTime(h.assigned_at)}</td>
            <td>{h.asset_code} — {h.asset_name}</td>
            <td>{h.employee_name}</td>
            <td class="whitespace-nowrap">{h.returned_at ? fmtDateTime(h.returned_at) : 'masih dipegang'}</td>
            <td>{h.note || '—'}</td>
          </tr>
        {:else}
          <tr><td colspan="5" class="text-center text-sm text-muted">Belum ada riwayat serah terima.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
