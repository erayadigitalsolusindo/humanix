<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import Icon from '#lib/Icon.svelte';

  type Client = {
    id: string;
    name: string;
    key_id: string;
    scopes: string[];
    allowed_ips: string[];
    rate_limit: number;
    created_at: string;
    last_used_at: string | null;
    revoked_at: string | null;
  };
  type Issued = { client: Client; secret: string };

  const scopeLabel: Record<string, string> = {
    'auth.login': 'Login (verifikasi akun)',
    'employees.read': 'Baca data karyawan',
    'attendance.read': 'Baca rekap kehadiran',
    'org.read': 'Baca cabang, departemen, jabatan, shift, hari libur',
    'leave.read': 'Baca jenis, pengajuan & saldo cuti'
  };

  let items = $state<Client[]>([]);
  let scopes = $state<string[]>(Object.keys(scopeLabel));
  let loading = $state(true);
  let error = $state('');
  let issued = $state<Issued | null>(null);
  let editing = $state<Client | null>(null);
  let saving = $state(false);
  let form = $state({ name: '', scopes: ['auth.login'] as string[], ips: '', rate_limit: 120 });

  let canView = $derived(auth.can('api_clients', 'view'));
  let canEdit = $derived(auth.can('api_clients', 'edit'));

  function msg(err: unknown, fallback: string) {
    if (err instanceof ApiError && err.details?.fields) {
      return Object.entries(err.details.fields as Record<string, string>)
        .map(([k, v]) => `${k}: ${v}`)
        .join('; ');
    }
    return err instanceof ApiError ? err.message : fallback;
  }

  async function load() {
    loading = true;
    try {
      const res = await api<{ items: Client[]; scopes: string[] }>('/api/v1/api-clients');
      items = res.items;
      scopes = res.scopes;
    } catch (err) {
      error = msg(err, 'Gagal memuat kredensial.');
    } finally {
      loading = false;
    }
  }

  function resetForm() {
    editing = null;
    form = { name: '', scopes: ['auth.login'], ips: '', rate_limit: 120 };
  }

  function edit(c: Client) {
    editing = c;
    form = { name: c.name, scopes: [...c.scopes], ips: c.allowed_ips.join('\n'), rate_limit: c.rate_limit };
  }

  async function save() {
    saving = true;
    error = '';
    const body = JSON.stringify({
      name: form.name,
      scopes: form.scopes,
      allowed_ips: form.ips.split(/[\s,]+/).filter(Boolean),
      rate_limit: Number(form.rate_limit)
    });
    try {
      if (editing) {
        await api<Client>(`/api/v1/api-clients/${editing.id}`, { method: 'PUT', body });
      } else {
        issued = await api<Issued>('/api/v1/api-clients', { method: 'POST', body });
      }
      resetForm();
      await load();
    } catch (err) {
      error = msg(err, 'Gagal menyimpan kredensial.');
    } finally {
      saving = false;
    }
  }

  async function rotate(c: Client) {
    if (!confirm(`Ganti secret "${c.name}"? Secret lama langsung tidak berlaku.`)) return;
    try {
      issued = await api<Issued>(`/api/v1/api-clients/${c.id}/rotate`, { method: 'POST' });
    } catch (err) {
      error = msg(err, 'Gagal mengganti secret.');
    }
  }

  async function revoke(c: Client) {
    if (!confirm(`Cabut kredensial "${c.name}"? Aplikasi yang memakainya langsung ditolak.`)) return;
    try {
      await api(`/api/v1/api-clients/${c.id}`, { method: 'DELETE' });
      await load();
    } catch (err) {
      error = msg(err, 'Gagal mencabut kredensial.');
    }
  }

  function fmt(d: string | null) {
    return d ? new Date(d).toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'short' }) : '-';
  }

  onMount(() => {
    if (canView) void load();
    else loading = false;
  });
</script>

<div class="flex flex-wrap items-end justify-between gap-4">
  <div>
    <p class="text-xs font-semibold text-muted">Pengaturan / REST API</p>
    <h1 class="mt-1 text-2xl font-extrabold tracking-tight">Kredensial REST API (HMAC)</h1>
    <p class="mt-1 text-sm text-muted">
      Kunci untuk aplikasi lain yang memanggil <code class="kbd">/api/ext/v1</code>: login memakai akun Eraya HR, baca karyawan, organisasi, kehadiran & cuti.
    </p>
  </div>
  <a class="btn btn-outline" href="/developers" target="_blank" rel="noopener"><Icon name="layers" /> Dokumentasi API</a>
</div>

{#if !canView}
  <div class="mt-6 flex items-start gap-3 rounded-xl border border-warning/40 bg-warning-soft px-4 py-3 text-sm">
    <Icon name="alert" />
    <span>Peran Anda tidak memiliki izin <code class="kbd">settings:view</code>.</span>
  </div>
{/if}

{#if error}
  <div class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm">{error}</div>
{/if}

{#if issued}
  <div class="card card-pad mt-6 border border-success/50">
    <div class="flex items-start justify-between gap-3">
      <div>
        <p class="font-bold">Secret untuk "{issued.client.name}" — salin sekarang</p>
        <p class="mt-1 text-sm text-muted">Secret hanya ditampilkan sekali. Simpan di konfigurasi server aplikasi, jangan di kode sumber.</p>
      </div>
      <button class="btn btn-ghost btn-sm" onclick={() => (issued = null)}>Tutup</button>
    </div>
    <div class="mt-3 grid gap-2 text-sm">
      {#each [['Key ID (X-Api-Key)', issued.client.key_id], ['Secret', issued.secret]] as [label, value] (label)}
        <div class="flex flex-wrap items-center gap-2">
          <span class="w-40 text-muted">{label}</span>
          <code class="kbd break-all">{value}</code>
          <button class="btn btn-outline btn-sm" onclick={() => navigator.clipboard.writeText(value)}>Salin</button>
        </div>
      {/each}
    </div>
  </div>
{/if}

<div class="mt-6 grid gap-4 xl:grid-cols-[1fr_380px]">
  <div class="card">
    <div class="card-head">
      <p class="card-title">Kredensial</p>
      <span class="badge badge-neutral">{loading ? 'Memuat…' : `${items.length} kredensial`}</span>
    </div>
    <div class="table-wrap">
      <table class="table">
        <thead>
          <tr><th>Nama</th><th>Key ID</th><th>Scope</th><th>IP</th><th>Terakhir dipakai</th><th></th></tr>
        </thead>
        <tbody>
          {#each items as c (c.id)}
            <tr class={c.revoked_at ? 'opacity-50' : ''}>
              <td class="font-semibold">{c.name}{#if c.revoked_at}<span class="badge badge-danger ml-2">Dicabut</span>{/if}</td>
              <td><code class="kbd">{c.key_id}</code></td>
              <td class="text-xs">{c.scopes.join(', ')}</td>
              <td class="text-xs">{c.allowed_ips.length ? c.allowed_ips.join(', ') : 'Semua IP'}<br /><span class="text-muted">{c.rate_limit}/menit</span></td>
              <td class="text-xs">{fmt(c.last_used_at)}</td>
              <td class="whitespace-nowrap text-right">
                {#if canEdit && !c.revoked_at}
                  <button class="btn btn-ghost btn-sm" onclick={() => edit(c)}>Ubah</button>
                  <button class="btn btn-ghost btn-sm" onclick={() => rotate(c)}>Ganti secret</button>
                  <button class="btn btn-ghost btn-sm text-danger" onclick={() => revoke(c)}>Cabut</button>
                {/if}
              </td>
            </tr>
          {:else}
            <tr><td colspan="6" class="py-8 text-center text-muted">{loading ? 'Memuat…' : 'Belum ada kredensial.'}</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>

  {#if canEdit}
    <form class="card card-pad grid content-start gap-3" onsubmit={(e) => { e.preventDefault(); void save(); }}>
      <p class="card-title">{editing ? `Ubah "${editing.name}"` : 'Buat kredensial baru'}</p>
      <label class="grid gap-1 text-sm">
        <span class="text-muted">Nama aplikasi</span>
        <input class="input" bind:value={form.name} placeholder="Nama aplikasi Anda" required maxlength="100" />
      </label>
      <fieldset class="grid gap-1.5 text-sm">
        <legend class="mb-1 text-muted">Scope</legend>
        {#each scopes as s (s)}
          <label class="flex items-center gap-2">
            <input type="checkbox" value={s} bind:group={form.scopes} />
            <code class="kbd">{s}</code> <span class="text-muted">{scopeLabel[s] ?? ''}</span>
          </label>
        {/each}
      </fieldset>
      <label class="grid gap-1 text-sm">
        <span class="text-muted">IP / CIDR yang diizinkan (satu per baris; kosong = semua IP)</span>
        <textarea class="input min-h-20 font-mono" bind:value={form.ips} placeholder="203.0.113.10&#10;10.10.0.0/16"></textarea>
      </label>
      <label class="grid gap-1 text-sm">
        <span class="text-muted">Batas permintaan per menit</span>
        <input class="input" type="number" min="1" max="10000" bind:value={form.rate_limit} />
      </label>
      <div class="flex gap-2">
        <button class="btn" type="submit" disabled={saving}><Icon name="check" /> {saving ? 'Menyimpan…' : editing ? 'Simpan' : 'Buat kredensial'}</button>
        {#if editing}<button class="btn btn-outline" type="button" onclick={resetForm}>Batal</button>{/if}
      </div>
    </form>
  {/if}
</div>
