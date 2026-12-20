<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import Icon from '#lib/Icon.svelte';

  type IasCompany = Record<string, unknown>;
  type TestResult = { status: string; company: IasCompany };
  type CredentialStatus = {
    configured: boolean;
    source: 'db' | 'env' | 'none';
    base_url: string;
    key_id: string;
    has_secret: boolean;
    env_configured: boolean;
    updated_at?: string;
  };

  let busy = $state(false);
  let loading = $state(true);
  let saving = $state(false);
  let result = $state<TestResult | null>(null);
  let error = $state('');
  let status = $state<CredentialStatus | null>(null);
  let baseUrl = $state('');
  let keyId = $state('');
  let secret = $state('');
  let notice = $state('');

  let canView = $derived(auth.can('settings', 'view'));
  let canEdit = $derived(auth.can('settings', 'edit'));
  let sourceLabel = $derived(
    status?.source === 'db'
      ? 'Tersimpan di database perusahaan'
      : status?.source === 'env'
        ? 'Dari environment server'
        : 'Belum diatur'
  );

  async function loadStatus() {
    loading = true;
    error = '';
    try {
      status = await api<CredentialStatus>('/api/v1/integration/ias');
      baseUrl = status.base_url ?? '';
      keyId = status.key_id ?? '';
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal memuat status kredensial.';
    } finally {
      loading = false;
    }
  }

  async function saveCredentials() {
    saving = true;
    error = '';
    notice = '';
    result = null;
    try {
      status = await api<CredentialStatus>('/api/v1/integration/ias', {
        method: 'PUT',
        body: JSON.stringify({ base_url: baseUrl, key_id: keyId, secret })
      });
      secret = '';
      notice = 'Kredensial IAS disimpan.';
    } catch (err) {
      if (err instanceof ApiError && err.details?.fields) {
        const fields = err.details.fields as Record<string, string>;
        error = Object.entries(fields)
          .map(([k, v]) => `${k}: ${v}`)
          .join('; ');
      } else {
        error = err instanceof ApiError ? err.message : 'Gagal menyimpan kredensial.';
      }
    } finally {
      saving = false;
    }
  }

  async function deleteCredentials() {
    if (!confirm('Hapus kredensial IAS yang tersimpan di database perusahaan?')) return;
    saving = true;
    error = '';
    notice = '';
    result = null;
    try {
      status = await api<CredentialStatus>('/api/v1/integration/ias', { method: 'DELETE' });
      baseUrl = status.base_url ?? '';
      keyId = status.key_id ?? '';
      notice = status.source === 'env' ? 'Kredensial DB dihapus; kredensial environment dipakai.' : 'Kredensial DB dihapus.';
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal menghapus kredensial.';
    } finally {
      saving = false;
    }
  }

  async function testConnection() {
    busy = true;
    error = '';
    notice = '';
    result = null;
    try {
      result = await api<TestResult>('/api/v1/integration/ias/test');
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal menguji koneksi.';
    } finally {
      busy = false;
    }
  }

  onMount(() => {
    if (canView) void loadStatus();
    else loading = false;
  });
</script>

<div class="flex flex-wrap items-end justify-between gap-4">
  <div>
    <p class="text-xs font-semibold text-muted">Pengaturan / Integrasi IAS</p>
    <h1 class="mt-1 text-2xl font-extrabold tracking-tight">Integrasi IAS (SIAK Accounting)</h1>
    <p class="mt-1 text-sm text-muted">
      Eraya HR mengirim jurnal payroll sebagai draf ke IAS. Secret disimpan terenkripsi di server, tidak pernah ditampilkan lagi ke browser.
    </p>
  </div>
  <button class="btn btn-outline" onclick={testConnection} disabled={busy || !canView}>
    <Icon name="refresh" /> {busy ? 'Menguji…' : 'Tes koneksi'}
  </button>
</div>

{#if !canView}
  <div class="mt-6 flex items-start gap-3 rounded-xl border border-warning/40 bg-warning-soft px-4 py-3 text-sm">
    <Icon name="alert" />
    <span>Peran Anda tidak memiliki izin <code class="kbd">settings:view</code> untuk menguji koneksi.</span>
  </div>
{/if}

<div class="mt-6 grid gap-4 lg:grid-cols-2">
  <div class="card card-pad">
    <div class="flex items-center justify-between gap-3">
      <p class="text-xs font-semibold tracking-wide text-muted uppercase">Kredensial aktif</p>
      {#if status?.configured}
        <span class="badge badge-success"><Icon name="check" class="size-3.5" /> {sourceLabel}</span>
      {:else}
        <span class="badge badge-neutral">{loading ? 'Memuat…' : sourceLabel}</span>
      {/if}
    </div>
    {#if status}
      <p class="mt-2 text-sm text-muted">
        Base URL: <code class="kbd">{status.base_url || '-'}</code> · Key ID: <code class="kbd">{status.key_id || '-'}</code>
      </p>
      {#if status.source === 'env' && status.env_configured}
        <p class="mt-2 text-sm text-muted">Kredensial berasal dari environment server. Simpan form di samping untuk memakai kredensial perusahaan.</p>
      {/if}
    {:else}
      <p class="mt-2 text-sm text-muted">Muat status kredensial untuk melihat konfigurasi aktif.</p>
    {/if}
  </div>

  <div class="card card-pad">
    <p class="text-xs font-semibold tracking-wide text-muted uppercase">Kredensial perusahaan</p>
    {#if !canEdit}
      <p class="mt-2 text-sm text-muted">Peran Anda tidak memiliki izin <code class="kbd">settings:edit</code> untuk mengubah kredensial.</p>
    {:else}
      <form class="mt-3 grid gap-3" onsubmit={(e) => { e.preventDefault(); void saveCredentials(); }}>
        <label class="grid gap-1 text-sm">
          <span class="text-muted">Base URL IAS</span>
          <input class="input" bind:value={baseUrl} placeholder="https://akuntansi.erayadigital.co.id" required />
        </label>
        <label class="grid gap-1 text-sm">
          <span class="text-muted">Key ID</span>
          <input class="input" bind:value={keyId} placeholder="sk_..." required />
        </label>
        <label class="grid gap-1 text-sm">
          <span class="text-muted">API Secret {status?.has_secret ? '(kosongkan untuk mempertahankan secret lama)' : ''}</span>
          <input class="input" type="password" bind:value={secret} placeholder={status?.has_secret ? '••••••••' : 'ss_...'} autocomplete="off" />
        </label>
        <div class="flex flex-wrap gap-2">
          <button class="btn" type="submit" disabled={saving}>
            <Icon name="check" /> {saving ? 'Menyimpan…' : 'Simpan kredensial'}
          </button>
          {#if status?.source === 'db'}
            <button class="btn btn-outline" type="button" onclick={deleteCredentials} disabled={saving}>Hapus kredensial DB</button>
          {/if}
        </div>
        {#if notice}<p class="text-sm text-success">{notice}</p>{/if}
      </form>
    {/if}
  </div>
</div>

<div class="card mt-4">
  <div class="card-head">
    <p class="card-title">Hasil tes koneksi</p>
    {#if result}
      <span class="badge badge-success"><Icon name="check" class="size-3.5" /> Terhubung</span>
    {:else if error}
      <span class="badge badge-danger">Gagal</span>
    {:else}
      <span class="badge badge-neutral">Belum diuji</span>
    {/if}
  </div>
  <div class="card-pad">
    {#if result}
      <p class="text-sm text-muted">Profil perusahaan dari IAS (<code class="kbd">GET /api/v1/company</code>):</p>
      <pre class="mt-3 overflow-x-auto rounded-xl bg-surface-2 p-4 text-xs">{JSON.stringify(result.company, null, 2)}</pre>
    {:else if error}
      <p class="text-sm text-danger">{error}</p>
    {:else}
      <p class="text-sm text-muted">Tekan tombol "Tes koneksi" untuk memanggil <code class="kbd">GET /api/v1/company</code> di IAS.</p>
    {/if}
  </div>
</div>
