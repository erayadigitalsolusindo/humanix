<script lang="ts">
  // Field khusus karyawan per perusahaan (gelar, STR, dll).
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';

  type FieldDef = {
    id: string;
    key: string;
    label: string;
    field_type: string;
    options: string[];
    required: boolean;
    sort_order: number;
    active: boolean;
  };

  const typeLabels: Record<string, string> = {
    text: 'Teks',
    number: 'Angka',
    date: 'Tanggal',
    select: 'Pilihan',
    file: 'Dokumen'
  };

  const empty = { key: '', label: '', field_type: 'text', optionsText: '', required: false, sort_order: 0, active: true };
  let items = $state<FieldDef[]>([]);
  let form = $state({ ...empty });
  let editing = $state<string | null>(null);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let message = $state('');

  const canView = $derived(auth.can('employees', 'view'));
  const canCreate = $derived(auth.can('employee_fields', 'create'));
  const canEdit = $derived(auth.can('employee_fields', 'edit'));
  const canDelete = $derived(auth.can('employee_fields', 'delete'));

  function fail(err: unknown, fallback: string) {
    error =
      err instanceof ApiError
        ? err.message +
          (err.details?.fields ? ' ' + Object.entries(err.details.fields as Record<string, string>).map(([k, v]) => `${k}: ${v}`).join('; ') : '')
        : fallback;
  }

  async function load() {
    loading = true;
    try {
      items = (await api<{ items: FieldDef[] }>('/api/v1/employee-fields')).items;
    } catch (err) {
      fail(err, 'Gagal memuat field.');
    } finally {
      loading = false;
    }
  }

  async function save() {
    busy = true;
    error = '';
    message = '';
    try {
      const body = {
        key: form.key,
        label: form.label,
        field_type: form.field_type,
        options: form.field_type === 'select' ? form.optionsText.split(',').map((s) => s.trim()).filter(Boolean) : [],
        required: form.required,
        sort_order: Number(form.sort_order) || 0,
        active: form.active
      };
      await api(editing ? `/api/v1/employee-fields/${editing}` : '/api/v1/employee-fields', {
        method: editing ? 'PUT' : 'POST',
        body: JSON.stringify(body)
      });
      form = { ...empty };
      editing = null;
      message = 'Field disimpan.';
      await load();
    } catch (err) {
      fail(err, 'Gagal menyimpan field.');
    } finally {
      busy = false;
    }
  }

  function edit(f: FieldDef) {
    editing = f.id;
    form = { key: f.key, label: f.label, field_type: f.field_type, optionsText: f.options.join(', '), required: f.required, sort_order: f.sort_order, active: f.active };
  }

  function cancel() {
    editing = null;
    form = { ...empty };
  }

  async function remove(f: FieldDef) {
    if (!confirm(`Hapus field "${f.label}"? Semua nilai field ini di data karyawan ikut terhapus.`)) return;
    try {
      await api(`/api/v1/employee-fields/${f.id}`, { method: 'DELETE' });
      await load();
      message = 'Field dihapus.';
    } catch (err) {
      fail(err, 'Gagal menghapus field.');
    }
  }

  onMount(() => {
    if (canView) load();
    else loading = false;
  });
</script>

<div>
  <p class="text-xs font-semibold text-muted">Karyawan / Pengaturan</p>
  <h1 class="mt-1 text-2xl font-extrabold tracking-tight">Field Khusus Karyawan</h1>
  <p class="mt-1 text-sm text-muted">
    Tambah data di luar field bawaan HR, misalnya gelar, nomor STR, atau spesialisasi. Field aktif tampil sebagai form dinamis di halaman detail karyawan (tab Data khusus).
  </p>
</div>

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else if !canView}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat data karyawan.</p>
{:else}
  {#if message}<p class="mt-4 text-sm text-success">{message}</p>{/if}
  {#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}
  {#if editing ? canEdit : canCreate}
    <form class="card card-pad mt-5 grid gap-3 md:grid-cols-3" onsubmit={(e) => { e.preventDefault(); save(); }}>
      <p class="card-title md:col-span-3">{editing ? 'Ubah field' : 'Tambah field'}</p>
      <div>
        <label class="label" for="f-key">Key (huruf kecil, angka, _)</label>
        <input class="input" id="f-key" bind:value={form.key} disabled={!!editing} required />
      </div>
      <div><label class="label" for="f-label">Label</label><input class="input" id="f-label" bind:value={form.label} required /></div>
      <div>
        <label class="label" for="f-type">Tipe</label>
        <select class="input" id="f-type" bind:value={form.field_type} disabled={!!editing}>
          {#each Object.entries(typeLabels) as [k, v] (k)}<option value={k}>{v}</option>{/each}
        </select>
      </div>
      {#if form.field_type === 'select'}
        <div class="md:col-span-2">
          <label class="label" for="f-opts">Pilihan (pisahkan dengan koma)</label>
          <input class="input" id="f-opts" bind:value={form.optionsText} placeholder="Umum, Anak, Bedah" required />
        </div>
      {/if}
      <div>
        <label class="label" for="f-sort">Urutan</label>
        <input class="input" id="f-sort" type="number" bind:value={form.sort_order} />
      </div>
      <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={form.required} /> Wajib diisi</label>
      {#if editing}
        <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={form.active} /> Aktif</label>
      {/if}
      <div class="flex gap-2 md:col-span-3">
        <button class="btn btn-primary" disabled={busy}>Simpan</button>
        {#if editing}<button type="button" class="btn btn-ghost" onclick={cancel}>Batal</button>{/if}
      </div>
    </form>
  {/if}
  <div class="table-wrap mt-5">
    <table class="table">
      <thead><tr><th>Urutan</th><th>Label</th><th>Key</th><th>Tipe</th><th>Pilihan</th><th>Wajib</th><th>Status</th><th></th></tr></thead>
      <tbody>
        {#each items as f (f.id)}
          <tr>
            <td>{f.sort_order}</td>
            <td class="font-medium">{f.label}</td>
            <td class="font-mono text-xs">{f.key}</td>
            <td>{typeLabels[f.field_type] ?? f.field_type}</td>
            <td class="text-xs">{f.options.join(', ') || '—'}</td>
            <td>{f.required ? 'Ya' : '—'}</td>
            <td>{#if f.active}<span class="badge badge-primary">Aktif</span>{:else}<span class="badge">Nonaktif</span>{/if}</td>
            <td class="whitespace-nowrap">
              {#if canEdit}<button class="btn btn-ghost px-2 py-1 text-xs" onclick={() => edit(f)}>Ubah</button>{/if}
              {#if canDelete}<button class="btn btn-ghost px-2 py-1 text-xs text-danger" onclick={() => remove(f)}>Hapus</button>{/if}
            </td>
          </tr>
        {:else}
          <tr><td colspan="8" class="text-center text-muted">Belum ada field khusus. Semua karyawan memakai field bawaan HR.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
