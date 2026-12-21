<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import Icon from '#lib/Icon.svelte';

  type Announcement = {
    id: string;
    title: string;
    body: string;
    starts_on: string | null;
    ends_on: string | null;
    is_active: boolean;
    updated_at: string;
  };

  const empty = { title: '', body: '', starts_on: '', ends_on: '', is_active: true };

  let items = $state<Announcement[]>([]);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let editing = $state<string | null>(null);
  let f = $state({ ...empty });
  const canEdit = $derived(auth.can('announcements', 'edit'));

  function errMsg(err: unknown, fallback: string): string {
    if (!(err instanceof ApiError)) return fallback;
    const fields = err.details?.fields as Record<string, string> | undefined;
    return fields ? `${err.message} ${Object.entries(fields).map(([k, v]) => `${k}: ${v}`).join('; ')}` : err.message;
  }

  function fmtDate(d: string | null): string {
    return d ? new Date(d + 'T00:00:00').toLocaleDateString('id-ID', { dateStyle: 'medium' }) : '—';
  }

  async function load() {
    try {
      items = (await api<{ items: Announcement[] }>('/api/v1/announcements')).items;
    } catch (err) {
      error = errMsg(err, 'Gagal memuat pengumuman.');
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    if (auth.can('announcements', 'view')) load();
    else {
      error = 'Anda tidak punya izin melihat pengumuman.';
      loading = false;
    }
  });

  function edit(a: Announcement) {
    editing = a.id;
    f = { title: a.title, body: a.body, starts_on: a.starts_on ?? '', ends_on: a.ends_on ?? '', is_active: a.is_active };
  }

  function reset() {
    editing = null;
    f = { ...empty };
  }

  async function save() {
    busy = true;
    error = '';
    try {
      await api(editing ? `/api/v1/announcements/${editing}` : '/api/v1/announcements', {
        method: editing ? 'PUT' : 'POST',
        body: JSON.stringify(f)
      });
      reset();
      await load();
    } catch (err) {
      error = errMsg(err, 'Gagal menyimpan pengumuman.');
    } finally {
      busy = false;
    }
  }

  async function remove(a: Announcement) {
    if (!confirm(`Hapus pengumuman "${a.title}"?`)) return;
    error = '';
    try {
      await api(`/api/v1/announcements/${a.id}`, { method: 'DELETE' });
      if (editing === a.id) reset();
      await load();
    } catch (err) {
      error = errMsg(err, 'Gagal menghapus pengumuman.');
    }
  }
</script>

<div>
  <p class="text-xs font-semibold text-muted">Pengaturan / Pengumuman</p>
  <h1 class="mt-1 text-2xl font-extrabold tracking-tight">Pengumuman</h1>
  <p class="mt-1 text-sm text-muted">
    Tampil di beranda aplikasi mobile karyawan selama aktif dan hari ini berada di antara tanggal mulai dan akhir (kosong = tanpa batas).
  </p>
</div>

{#if error}
  <div class="mt-6 flex items-start gap-3 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">
    <Icon name="alert" /> <span>{error}</span>
  </div>
{/if}

{#if canEdit}
  <form class="card card-pad mt-4 grid gap-3 md:grid-cols-4" onsubmit={(e) => { e.preventDefault(); save(); }}>
    <div class="md:col-span-4"><label class="label" for="a-title">Judul</label><input class="input" id="a-title" maxlength="120" bind:value={f.title} required /></div>
    <div class="md:col-span-4">
      <label class="label" for="a-body">Isi</label>
      <textarea class="input min-h-24" id="a-body" maxlength="2000" bind:value={f.body}></textarea>
    </div>
    <div><label class="label" for="a-start">Tanggal mulai</label><input class="input" id="a-start" type="date" bind:value={f.starts_on} /></div>
    <div><label class="label" for="a-end">Tanggal akhir</label><input class="input" id="a-end" type="date" bind:value={f.ends_on} /></div>
    <label class="flex items-end gap-2 pb-2 text-sm"><input type="checkbox" bind:checked={f.is_active} /> Aktif</label>
    <div class="flex items-end gap-2">
      <button class="btn btn-primary flex-1" disabled={busy}><Icon name={editing ? 'check' : 'plus'} /> {editing ? 'Simpan perubahan' : 'Tambah'}</button>
      {#if editing}<button type="button" class="btn btn-ghost" onclick={reset}>Batal</button>{/if}
    </div>
  </form>
{/if}

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else}
  <div class="table-wrap mt-4">
    <table class="table">
      <thead>
        <tr><th>Judul</th><th>Periode</th><th>Status</th>{#if canEdit}<th></th>{/if}</tr>
      </thead>
      <tbody>
        {#each items as a (a.id)}
          <tr>
            <td>
              <p class="font-medium">{a.title}</p>
              {#if a.body}<p class="mt-0.5 line-clamp-2 text-xs whitespace-pre-line text-muted">{a.body}</p>{/if}
            </td>
            <td class="whitespace-nowrap">{fmtDate(a.starts_on)} – {fmtDate(a.ends_on)}</td>
            <td><span class="badge {a.is_active ? 'badge-primary' : 'badge-neutral'}">{a.is_active ? 'aktif' : 'nonaktif'}</span></td>
            {#if canEdit}
              <td class="whitespace-nowrap text-right">
                <button class="btn btn-ghost" onclick={() => edit(a)}>Ubah</button>
                <button class="btn btn-ghost text-danger" onclick={() => remove(a)}>Hapus</button>
              </td>
            {/if}
          </tr>
        {:else}
          <tr><td colspan="4" class="text-center text-sm text-muted">Belum ada pengumuman.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
