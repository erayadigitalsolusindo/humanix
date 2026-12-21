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
  type IasAccount = { code: string; name: string; class: string };

  const mappingLabels: Record<string, string> = {
    expense_salary: 'Beban gaji (debit)',
    expense_bpjs: 'Beban iuran BPJS perusahaan (debit)',
    payable_tax: 'Utang PPh 21 (kredit)',
    payable_bpjs: 'Utang iuran BPJS karyawan + perusahaan (kredit)',
    payable_other: 'Utang potongan lain (kredit)',
    receivable_loan: 'Piutang kasbon karyawan (kredit)',
    payable_net: 'Bank / kas pembayar gaji bersih (kredit)',
    expense_honorarium: 'Beban honorarium bukan pegawai (debit)',
    petty_cash: 'Kas kecil (debit saat top up, kredit saat pengeluaran)',
    petty_cash_source: 'Bank / kas sumber top up kas kecil (kredit)',
    expense_petty_cash: 'Beban pengeluaran kas kecil (debit)'
  };
  const classLabels: Record<string, string> = {
    asset: 'Aset', liability: 'Kewajiban', equity: 'Ekuitas', revenue: 'Pendapatan', income: 'Pendapatan', expense: 'Beban'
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

  let accounts = $state<IasAccount[]>([]);
  let mapping = $state<Record<string, string>>({});
  let mapState = $state<'idle' | 'loading' | 'ok' | 'error'>('idle');
  let mapError = $state<{ code: string; message: string } | null>(null);
  let mapSaving = $state(false);
  let mapNotice = $state('');
  let mapSaveError = $state('');

  let canView = $derived(auth.can('settings', 'view'));
  let canEdit = $derived(auth.can('settings', 'edit'));
  let canMapView = $derived(auth.can('payroll', 'view'));
  let canMapEdit = $derived(auth.can('payroll', 'edit'));
  let accountGroups = $derived(
    Object.entries(
      accounts.reduce<Record<string, IasAccount[]>>((g, a) => ((g[a.class] ??= []).push(a), g), {})
    )
  );
  let knownCodes = $derived(new Set(accounts.map((a) => a.code)));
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
      void loadMapping();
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
      void loadMapping();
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
      void loadMapping();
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

  async function loadMapping() {
    if (!canMapView) return;
    mapNotice = '';
    mapSaveError = '';
    if (!status?.configured) {
      mapState = 'error';
      mapError = { code: 'HR-IAS-001', message: 'Kredensial IAS belum diatur. Isi Base URL, Key ID, dan API Secret di atas.' };
      return;
    }
    mapState = 'loading';
    mapError = null;
    try {
      const [a, m] = await Promise.all([
        api<{ items: IasAccount[] }>('/api/v1/integration/ias/accounts'),
        api<Record<string, string>>('/api/v1/integration/ias/mapping')
      ]);
      accounts = a.items;
      mapping = m;
      mapState = 'ok';
    } catch (err) {
      mapState = 'error';
      mapError = err instanceof ApiError ? { code: err.code, message: err.message } : { code: '', message: 'Gagal memuat bagan akun IAS.' };
    }
  }

  async function saveMapping() {
    mapSaving = true;
    mapNotice = '';
    mapSaveError = '';
    try {
      mapping = await api<Record<string, string>>('/api/v1/integration/ias/mapping', { method: 'PUT', body: JSON.stringify(mapping) });
      mapNotice = 'Mapping akun IAS disimpan.';
    } catch (err) {
      mapSaveError = err instanceof ApiError ? err.message : 'Gagal menyimpan mapping.';
    } finally {
      mapSaving = false;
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
    <h1 class="mt-1 text-2xl font-extrabold tracking-tight">Integrasi IAS (Intelligent Accounting System)</h1>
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
    <div class="flex flex-wrap items-center justify-between gap-3">
      <p class="text-xs font-semibold tracking-wide text-muted uppercase">Kredensial aktif</p>
      <div class="flex flex-wrap items-center gap-2">
        {#if result}
          <span class="badge badge-success"><Icon name="check" class="size-3.5" /> Terhubung</span>
        {:else if error}
          <span class="badge badge-danger">Gagal</span>
        {:else}
          <span class="badge badge-neutral">Belum diuji</span>
        {/if}
        {#if status?.configured}
          <span class="badge badge-success"><Icon name="check" class="size-3.5" /> {sourceLabel}</span>
        {:else}
          <span class="badge badge-neutral">{loading ? 'Memuat…' : sourceLabel}</span>
        {/if}
      </div>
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
    <div class="mt-3 border-t border-line pt-3">
      {#if result}
        <p class="text-sm text-muted">Profil perusahaan dari IAS (<code class="kbd">GET /api/v1/company</code>):</p>
        <pre class="mt-3 max-h-64 overflow-auto rounded-xl bg-surface-2 p-4 text-xs">{JSON.stringify(result.company, null, 2)}</pre>
      {:else if error}
        <p class="text-sm text-danger">{error}</p>
      {:else}
        <p class="text-sm text-muted">Tekan tombol "Tes koneksi" untuk memanggil <code class="kbd">GET /api/v1/company</code> di IAS.</p>
      {/if}
    </div>
  </div>

  <div class="card card-pad" id="ias-cred">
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

{#if canView && canMapView}
  <div class="card mt-4" id="ias-mapping">
    <div class="card-head">
      <div>
        <p class="card-title">Mapping akun jurnal IAS</p>
        <p class="text-xs text-muted">
          Payroll: debit beban gaji + beban BPJS perusahaan = kredit utang PPh 21 + utang BPJS + potongan lain + piutang kasbon + gaji bersih.
          Kas kecil: top up = debit kas kecil / kredit sumber dana; pengeluaran = debit beban kas kecil / kredit kas kecil.
        </p>
      </div>
      {#if mapState === 'ok'}
        <span class="badge badge-success"><Icon name="check" class="size-3.5" /> {accounts.length} akun dari IAS</span>
      {/if}
    </div>
    <div class="card-pad">
      {#if mapState === 'loading' || mapState === 'idle'}
        <div class="grid gap-3 md:grid-cols-2">
          {#each Object.keys(mappingLabels) as k (k)}
            <div class="h-16 animate-pulse rounded-xl bg-surface-2"></div>
          {/each}
        </div>
      {:else if mapState === 'error' && mapError}
        <div class="relative overflow-hidden rounded-2xl border border-danger/40 bg-gradient-to-br from-danger-soft via-surface to-warning-soft p-6">
          <div class="pointer-events-none absolute -top-10 -right-10 size-40 rounded-full bg-danger/10 blur-2xl"></div>
          <div class="relative flex flex-col gap-5 sm:flex-row sm:items-start">
            <div class="relative grid size-14 shrink-0 place-items-center">
              <span class="absolute inset-0 animate-ping rounded-2xl bg-danger/20"></span>
              <span class="relative grid size-14 place-items-center rounded-2xl bg-danger text-white shadow-lg shadow-danger/30">
                <Icon name="plug" class="size-7" />
              </span>
            </div>
            <div class="min-w-0 flex-1">
              <p class="text-xs font-semibold tracking-wide text-danger uppercase">
                {mapError.code === 'HR-IAS-001' ? 'Belum terhubung' : 'Koneksi IAS gagal'}{mapError.code ? ` · ${mapError.code}` : ''}
              </p>
              <h2 class="mt-1 text-lg font-extrabold tracking-tight">
                {mapError.code === 'HR-IAS-001' ? 'Hubungkan IAS dulu untuk memetakan akun' : 'Bagan akun IAS tidak bisa diambil'}
              </h2>
              <p class="mt-1 text-sm text-muted">{mapError.message}</p>
              {#if mapError.code !== 'HR-IAS-001'}
                <ul class="mt-3 grid gap-1.5 text-sm">
                  <li class="flex items-start gap-2"><Icon name="alert" class="mt-0.5 size-4 shrink-0 text-danger" /> Key ID / API Secret salah atau sudah dicabut di IAS.</li>
                  <li class="flex items-start gap-2"><Icon name="alert" class="mt-0.5 size-4 shrink-0 text-danger" /> Kunci API belum punya scope <code class="kbd">master:read</code>.</li>
                  <li class="flex items-start gap-2"><Icon name="alert" class="mt-0.5 size-4 shrink-0 text-danger" /> IP server Eraya HR belum masuk whitelist, atau Base URL tidak bisa dijangkau.</li>
                </ul>
              {/if}
              <div class="mt-4 flex flex-wrap gap-2">
                <button class="btn" onclick={loadMapping}><Icon name="refresh" /> Coba lagi</button>
                {#if canEdit}
                  <button class="btn btn-outline" onclick={() => document.getElementById('ias-cred')?.scrollIntoView({ behavior: 'smooth', block: 'center' })}>Periksa kredensial</button>
                {/if}
              </div>
            </div>
          </div>
        </div>
      {:else}
        <div class="overflow-x-auto">
          <table class="table">
            <thead>
              <tr><th class="w-1/2">Kebutuhan jurnal</th><th>Akun IAS</th></tr>
            </thead>
            <tbody>
              {#each Object.keys(mappingLabels) as k (k)}
                <tr>
                  <td class="align-top">
                    <label class="mb-0 text-sm font-medium" for={`map-${k}`}>{mappingLabels[k]}</label>
                  </td>
                  <td>
                    <select class="input" id={`map-${k}`} bind:value={() => mapping[k] ?? '', (v) => (mapping = { ...mapping, [k]: v })} disabled={!canMapEdit}>
                      <option value="">Pilih Akun…</option>
                      {#if mapping[k] && !knownCodes.has(mapping[k])}
                        <option value={mapping[k]}>{mapping[k]} · tidak ditemukan / nonaktif di IAS</option>
                      {/if}
                      {#each accountGroups as [cls, list] (cls)}
                        <optgroup label={classLabels[cls] ?? cls}>
                          {#each list as a (a.code)}<option value={a.code}>{a.code} · {a.name}</option>{/each}
                        </optgroup>
                      {/each}
                    </select>
                    {#if mapping[k] && !knownCodes.has(mapping[k])}
                      <p class="mt-1 text-xs text-danger">Kode {mapping[k]} tidak ada di bagan akun IAS aktif; pilih ulang.</p>
                    {/if}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
        {#if canMapEdit}
          <div class="mt-4 flex flex-wrap items-center gap-3">
            <button class="btn btn-primary" onclick={saveMapping} disabled={mapSaving}>
              <Icon name="check" /> {mapSaving ? 'Menyimpan…' : 'Simpan mapping'}
            </button>
            <button class="btn btn-ghost" onclick={loadMapping} disabled={mapSaving}><Icon name="refresh" /> Muat ulang akun</button>
            {#if mapNotice}<span class="text-sm text-success">{mapNotice}</span>{/if}
            {#if mapSaveError}<span class="text-sm text-danger">{mapSaveError}</span>{/if}
          </div>
        {:else}
          <p class="mt-3 text-sm text-muted">Peran Anda tidak memiliki izin <code class="kbd">payroll:edit</code> untuk mengubah mapping.</p>
        {/if}
      {/if}
    </div>
  </div>
{/if}
