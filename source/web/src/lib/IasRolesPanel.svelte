<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import PermMatrix from '#lib/PermMatrix.svelte';

  type Role = { key: string; permissions: { module: string; action: string }[] };
  type Leaf = { key: string; acts: string };
  type Group = { module: string; leaves: Leaf[] };
  let { roleLabel, memberCount }: { roleLabel: (k: string) => string; memberCount: (key: string) => number } = $props();

  // Teks sama dengan kamus IAS; kunci baru yang belum ada di sini tampil apa adanya.
  const MODULES: Record<string, string> = {
    company: 'Perusahaan',
    members: 'Anggota',
    audit: 'Log aktivitas',
    coa: 'Bagan akun',
    journal: 'Jurnal',
    banking: 'Kas & bank',
    sales: 'Penjualan',
    purchase: 'Pembelian',
    reports: 'Laporan',
    settings: 'Pengaturan'
  };
  const MENUS: Record<string, string> = {
    'company.profile': 'Profil perusahaan',
    'company.items': 'Barang, kategori & satuan',
    'company.warehouses': 'Gudang',
    'members.users': 'Anggota & undangan',
    'members.roles': 'Peran & hak akses',
    audit: 'Log aktivitas',
    'coa.accounts': 'Bagan akun & impor',
    'coa.costcenters': 'Pusat biaya',
    'journal.entries': 'Jurnal umum & templat',
    'journal.opening': 'Saldo awal',
    'journal.periods': 'Periode & tutup buku',
    'journal.equity': 'Ekuitas & pemegang saham',
    'journal.financing': 'Pinjaman & pembiayaan',
    'banking.transactions': 'Transaksi kas & bank',
    'banking.accounts': 'Rekening kas & bank',
    'sales.customers': 'Pelanggan',
    'sales.quotes': 'Penawaran',
    'sales.invoices': 'Faktur & nota kredit penjualan',
    'sales.receipts': 'Penerimaan',
    'sales.tax': 'Pajak keluaran, SPT & Coretax',
    'sales.settings': 'Pengaturan penjualan',
    'purchase.suppliers': 'Pemasok',
    'purchase.orders': 'Pesanan pembelian',
    'purchase.bills': 'Tagihan & nota debit',
    'purchase.payments': 'Pembayaran pemasok',
    'purchase.expenses': 'Biaya',
    'purchase.tax': 'Pajak masukan & pemotongan',
    'purchase.payroll': 'Penggajian',
    'purchase.assets': 'Aset tetap',
    'purchase.prepayments': 'Biaya dibayar di muka',
    'purchase.stock': 'Dokumen stok & titipan',
    'purchase.settings': 'Pengaturan pembelian',
    'reports.financial': 'Laporan keuangan',
    'reports.subledger': 'Piutang, utang & penjualan/pembelian',
    'reports.inventory': 'Laporan persediaan',
    'reports.group': 'Konsolidasi grup',
    'settings.tax': 'Tarif pajak',
    'settings.currency': 'Mata uang & kurs',
    'settings.numbering': 'Penomoran',
    'settings.billing': 'Langganan & tagihan',
    'settings.api': 'API & Webhook',
    'settings.inventory': 'Pengaturan persediaan'
  };
  const ACT: Record<string, string> = { v: 'view', c: 'create', e: 'edit', d: 'delete', a: 'approve' };

  let roles = $state<Role[]>([]);
  let groups = $state<Group[]>([]);
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');
  const canEdit = $derived(auth.can('app_access', 'edit'));
  const tree = $derived(groups.map((g) => ({
    key: g.module,
    label: MODULES[g.module] ?? g.module,
    leaves: g.leaves.map((l) => ({ key: l.key, label: MENUS[l.key] ?? MODULES[l.key] ?? l.key, acts: [...l.acts].map((c) => ACT[c]).filter(Boolean) }))
  })));
  const rows = $derived(roles.map((r) => ({ id: r.key, label: roleLabel(r.key), members: memberCount(r.key), locked: canEdit ? undefined : 'Hanya lihat', permissions: r.permissions.map((p) => `${p.module}:${p.action}`) })));

  function fail(err: unknown, fallback: string) {
    error = err instanceof ApiError ? err.message : fallback;
    if (err instanceof ApiError && err.code === 'HR-IAS-008') error += ' Scope yang dibutuhkan: roles:write.';
  }

  async function load() {
    loading = true;
    error = '';
    try {
      const res = await api<{ roles: Role[]; tree: Group[] }>('/api/v1/integration/ias/role-permissions');
      roles = res.roles;
      groups = res.tree;
    } catch (err) {
      fail(err, 'Gagal memuat peran IAS.');
    } finally {
      loading = false;
    }
  }
  onMount(load);

  async function save(key: string, keys: string[]) {
    error = notice = '';
    try {
      const permissions = keys.map((k) => { const [module, action] = k.split(':'); return { module, action }; });
      await api(`/api/v1/integration/ias/role-permissions/${encodeURIComponent(key)}`, { method: 'PUT', body: JSON.stringify({ permissions }) });
      roles = roles.map((r) => (r.key === key ? { ...r, permissions } : r));
      notice = `Izin peran ${roleLabel(key)} disimpan di IAS.`;
      return true;
    } catch (err) {
      fail(err, 'Gagal menyimpan izin peran IAS.');
      return false;
    }
  }
</script>

{#if error}
  <p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger" role="alert">
    {error}
    {#if !roles.length}<button class="btn btn-outline btn-sm ml-1" disabled={loading} onclick={load}>Coba lagi</button>{/if}
  </p>
{/if}
{#if notice}<p class="mt-4 text-sm text-primary" role="status">{notice}</p>{/if}
{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else if roles.length}
  <PermMatrix roles={rows} {tree} onsave={save} />
  <p class="mt-3 text-xs text-muted">Berlaku untuk semua anggota IAS dengan peran ini. Pemilik IAS selalu punya semua izin dan hanya diatur di IAS.</p>
{/if}
