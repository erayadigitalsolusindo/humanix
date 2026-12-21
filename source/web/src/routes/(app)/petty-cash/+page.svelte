<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import MoneyInput from '#lib/MoneyInput.svelte';
  import { auth } from '#lib/auth.svelte';

  type Account = {
    id: string;
    name: string;
    custodian: string;
    opening_balance: number;
    balance: number;
    is_active: boolean;
  };
  type Txn = {
    id: string;
    account_id: string;
    account_name: string;
    type: string;
    date: string;
    category: string;
    description: string;
    amount: number;
    ias_status: string;
    ias_error?: string;
  };
  const iasLabels: Record<string, string> = { none: '—', draft: 'Draf IAS', posted: 'Diposting', reversed: 'Dibalik', failed: 'Gagal' };

  function localDate(): string {
    const d = new Date();
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  }

  let accounts = $state<Account[]>([]);
  let txns = $state<Txn[]>([]);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let message = $state('');
  let acctForm = $state({ name: '', custodian: '', opening_balance: 0 });
  let txnForm = $state({ account_id: '', type: 'expense', date: localDate(), category: '', description: '', amount: 0 });
  let filterAccount = $state('');

  const canView = $derived(auth.can('petty_cash', 'view'));
  const canCreate = $derived(auth.can('petty_cash', 'create'));
  const canPost = $derived(auth.can('petty_cash', 'approve'));

  async function postToIAS(t: Txn) {
    busy = true;
    error = '';
    message = '';
    try {
      await api(`/api/v1/petty-cash/transactions/${t.id}/post-to-ias`, { method: 'POST' });
      message = 'Jurnal kas kecil dikirim ke IAS sebagai draf.';
      await load();
    } catch (err) {
      error = fail(err, 'Gagal mengirim jurnal ke IAS.');
      await load();
    } finally {
      busy = false;
    }
  }
  const filteredTxns = $derived(filterAccount ? txns.filter((t) => t.account_id === filterAccount) : txns);
  const totalBalance = $derived(accounts.reduce((sum, a) => sum + a.balance, 0));

  function rp(n: number | null | undefined): string {
    return 'Rp ' + (n ?? 0).toLocaleString('id-ID');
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
      const [a, t] = await Promise.all([
        api<{ items: Account[] }>('/api/v1/petty-cash/accounts'),
        api<{ items: Txn[] }>('/api/v1/petty-cash/transactions')
      ]);
      accounts = a.items;
      txns = t.items;
      if (!txnForm.account_id && accounts.length > 0) txnForm.account_id = accounts[0].id;
    } catch (err) {
      error = fail(err, 'Gagal memuat kas kecil.');
    } finally {
      loading = false;
    }
  }

  async function createAccount() {
    busy = true;
    error = '';
    message = '';
    try {
      await api('/api/v1/petty-cash/accounts', {
        method: 'POST',
        body: JSON.stringify({ ...acctForm, opening_balance: Number(acctForm.opening_balance) || 0 })
      });
      acctForm = { name: '', custodian: '', opening_balance: 0 };
      message = 'Akun kas kecil dibuat.';
      await load();
    } catch (err) {
      error = fail(err, 'Gagal membuat akun kas kecil.');
    } finally {
      busy = false;
    }
  }

  async function createTxn() {
    busy = true;
    error = '';
    message = '';
    try {
      await api(`/api/v1/petty-cash/accounts/${txnForm.account_id}/transactions`, {
        method: 'POST',
        body: JSON.stringify({
          type: txnForm.type,
          date: txnForm.date,
          category: txnForm.category,
          description: txnForm.description,
          amount: Number(txnForm.amount) || 0
        })
      });
      txnForm = { ...txnForm, category: '', description: '', amount: 0 };
      message = txnForm.type === 'topup' ? 'Top up kas kecil dicatat.' : 'Pengeluaran kas kecil dicatat.';
      await load();
    } catch (err) {
      error = fail(err, 'Gagal mencatat transaksi kas kecil.');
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
    <p class="text-xs font-semibold text-muted">Payroll / Kas Kecil</p>
    <h1 class="mt-1 text-2xl font-extrabold tracking-tight">Kas Kecil</h1>
    <p class="mt-1 text-sm text-muted">
      Catat saldo awal, top up, dan pengeluaran kas kecil per dompet atau pemegang kas. Jurnal ke IAS memakai mapping akun di
      <a class="font-semibold hover:underline" href="/settings/ias#ias-mapping">Integrasi IAS</a>.
    </p>
  </div>
  {#if canView}
    <div class="text-right">
      <p class="text-xs font-semibold text-muted">Total saldo</p>
      <p class="text-xl font-extrabold">{rp(totalBalance)}</p>
    </div>
  {/if}
</div>

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else if !canView}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat data payroll / kas kecil.</p>
{:else}
  {#if message}<p class="mt-4 text-sm text-success">{message}</p>{/if}
  {#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}

  {#if canCreate}
    <div class="mt-5 grid gap-4 lg:grid-cols-2">
      <form class="card card-pad grid gap-3 md:grid-cols-3" onsubmit={(e) => { e.preventDefault(); createAccount(); }}>
        <p class="card-title md:col-span-3">Tambah akun kas kecil</p>
        <div><label class="label" for="pc-name">Nama</label><input class="input" id="pc-name" bind:value={acctForm.name} placeholder="Kas Kecil Operasional" required /></div>
        <div><label class="label" for="pc-cust">Pemegang kas</label><input class="input" id="pc-cust" bind:value={acctForm.custodian} placeholder="Nama petugas" /></div>
        <div><label class="label" for="pc-open">Saldo awal</label><MoneyInput class="input" id="pc-open" bind:value={acctForm.opening_balance} /></div>
        <div class="md:col-span-3"><button class="btn btn-primary" disabled={busy}>Simpan akun</button></div>
      </form>

      <form class="card card-pad grid gap-3 md:grid-cols-3" onsubmit={(e) => { e.preventDefault(); createTxn(); }}>
        <p class="card-title md:col-span-3">Catat mutasi</p>
        <div>
          <label class="label" for="pc-acct">Akun</label>
          <select class="input" id="pc-acct" bind:value={txnForm.account_id} required>
            <option value="">Pilih…</option>
            {#each accounts.filter((a) => a.is_active) as a (a.id)}<option value={a.id}>{a.name} ({rp(a.balance)})</option>{/each}
          </select>
        </div>
        <div>
          <label class="label" for="pc-type">Jenis</label>
          <select class="input" id="pc-type" bind:value={txnForm.type}>
            <option value="expense">Pengeluaran</option>
            <option value="topup">Top up</option>
          </select>
        </div>
        <div><label class="label" for="pc-date">Tanggal</label><input class="input" id="pc-date" type="date" bind:value={txnForm.date} required /></div>
        <div><label class="label" for="pc-cat">Kategori</label><input class="input" id="pc-cat" bind:value={txnForm.category} placeholder="ATK / konsumsi" /></div>
        <div class="md:col-span-2"><label class="label" for="pc-desc">Keterangan</label><input class="input" id="pc-desc" bind:value={txnForm.description} required /></div>
        <div><label class="label" for="pc-amt">Jumlah</label><MoneyInput class="input" id="pc-amt" bind:value={txnForm.amount} required /></div>
        <div class="md:col-span-3"><button class="btn btn-primary" disabled={busy || !txnForm.account_id}>Catat mutasi</button></div>
      </form>
    </div>
  {/if}

  <h2 class="mt-7 text-sm font-bold tracking-tight">Akun kas kecil</h2>
  <div class="table-wrap mt-3">
    <table class="table">
      <thead><tr><th>Nama</th><th>Pemegang kas</th><th>Saldo awal</th><th>Saldo saat ini</th><th>Status</th></tr></thead>
      <tbody>
        {#each accounts as a (a.id)}
          <tr>
            <td class="font-medium">{a.name}</td>
            <td>{a.custodian || '—'}</td>
            <td>{rp(a.opening_balance)}</td>
            <td class="font-semibold">{rp(a.balance)}</td>
            <td><span class="badge {a.is_active ? 'badge-success' : 'badge-neutral'}">{a.is_active ? 'Aktif' : 'Nonaktif'}</span></td>
          </tr>
        {:else}
          <tr><td colspan="5" class="text-center text-muted">Belum ada akun kas kecil.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>

  <div class="mt-7 flex flex-wrap items-end justify-between gap-3">
    <h2 class="text-sm font-bold tracking-tight">Mutasi kas kecil</h2>
    <div class="w-64">
      <label class="label" for="pc-filter">Saring akun</label>
      <select class="input py-2" id="pc-filter" bind:value={filterAccount}>
        <option value="">Semua Akun</option>
        {#each accounts as a (a.id)}<option value={a.id}>{a.name}</option>{/each}
      </select>
    </div>
  </div>
  <div class="table-wrap mt-3">
    <table class="table">
      <thead><tr><th>Tanggal</th><th>Akun</th><th>Jenis</th><th>Kategori</th><th>Keterangan</th><th>Jumlah</th><th>Jurnal IAS</th></tr></thead>
      <tbody>
        {#each filteredTxns as t (t.id)}
          <tr>
            <td>{t.date}</td>
            <td>{t.account_name}</td>
            <td><span class="badge {t.type === 'topup' ? 'badge-success' : 'badge-warning'}">{t.type === 'topup' ? 'Top up' : 'Pengeluaran'}</span></td>
            <td>{t.category || '—'}</td>
            <td>{t.description}</td>
            <td class="font-semibold">{t.type === 'topup' ? '+' : '−'} {rp(t.amount)}</td>
            <td class="whitespace-nowrap">
              {#if t.ias_status !== 'none'}
                <span class="badge {t.ias_status === 'failed' ? 'badge-danger' : t.ias_status === 'posted' ? 'badge-success' : 'badge-neutral'}" title={t.ias_error ?? ''}>
                  {iasLabels[t.ias_status] ?? t.ias_status}
                </span>
              {/if}
              {#if canPost && (t.ias_status === 'none' || t.ias_status === 'failed' || t.ias_status === 'reversed')}
                <button class="btn btn-ghost px-2 py-1 text-xs" disabled={busy} onclick={() => postToIAS(t)}>Kirim ke IAS</button>
              {/if}
            </td>
          </tr>
        {:else}
          <tr><td colspan="7" class="text-center text-muted">Belum ada mutasi kas kecil.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
