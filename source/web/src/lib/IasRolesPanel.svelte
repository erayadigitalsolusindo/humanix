<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';

  type Role = { key: string; permissions: { module: string; action: string }[] };
  type Leaf = { key: string; acts: string };
  type Group = { module: string; leaves: Leaf[] };
  let { roleLabel }: { roleLabel: (k: string) => string } = $props();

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
  const ACTIONS: [string, string, string][] = [['v', 'view', 'Lihat'], ['c', 'create', 'Buat'], ['e', 'edit', 'Ubah'], ['d', 'delete', 'Hapus'], ['a', 'approve', 'Setujui']];

  let roles = $state<Role[]>([]);
  let tree = $state<Group[]>([]);
  let current = $state('');
  let perms = $state<Set<string>>(new Set());
  let dirty = $state(false);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let notice = $state('');
  const canEdit = $derived(auth.can('app_access', 'edit'));
  // Izin turunan (modul induk) tidak ikut dikirim: menyimpannya berarti memberi semua submenu.
  const valid = $derived(new Set(tree.flatMap((g) => g.leaves.flatMap((l) => ACTIONS.filter(([c]) => l.acts.includes(c)).map(([, a]) => `${l.key}:${a}`)))));

  function select(key: string) {
    current = key;
    perms = new Set((roles.find((r) => r.key === key)?.permissions ?? []).map((p) => `${p.module}:${p.action}`).filter((k) => valid.has(k)));
    dirty = false;
    notice = '';
  }

  function toggle(k: string) {
    const next = new Set(perms);
    if (!next.delete(k)) next.add(k);
    perms = next;
    dirty = true;
  }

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
      tree = res.tree;
      select(roles.some((r) => r.key === current) ? current : (roles[0]?.key ?? ''));
    } catch (err) {
      fail(err, 'Gagal memuat peran IAS.');
    } finally {
      loading = false;
    }
  }
  onMount(load);

  async function save() {
    busy = true;
    error = '';
    notice = '';
    try {
      const permissions = [...perms].map((k) => { const [module, action] = k.split(':'); return { module, action }; });
      await api(`/api/v1/integration/ias/role-permissions/${encodeURIComponent(current)}`, { method: 'PUT', body: JSON.stringify({ permissions }) });
      roles = roles.map((r) => (r.key === current ? { ...r, permissions } : r));
      dirty = false;
      notice = `Izin peran ${roleLabel(current)} disimpan di IAS.`;
    } catch (err) {
      fail(err, 'Gagal menyimpan izin peran IAS.');
    } finally {
      busy = false;
    }
  }
</script>

{#if error}
  <p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger" role="alert">
    {error}
    {#if !roles.length}<button class="btn btn-outline btn-sm ml-1" disabled={loading} onclick={load}>Coba lagi</button>{/if}
  </p>
{/if}
{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else if roles.length}
  <form class="card card-pad mt-4" onsubmit={(e) => { e.preventDefault(); save(); }}>
    <p class="card-title">Izin peran di IAS</p>
    <p class="mt-1 text-xs text-muted">
      Berlaku untuk semua anggota IAS dengan peran ini. Peran pemilik (owner) selalu punya semua izin dan hanya diatur di IAS.
    </p>
    <div class="mt-4 max-w-xs">
      <label class="label" for="ias-role">Peran IAS</label>
      <!-- Ganti peran dikunci selama ada perubahan supaya centang yang belum disimpan tidak hilang. -->
      <select class="input" id="ias-role" value={current} disabled={dirty || busy} onchange={(e) => select(e.currentTarget.value)}>
        {#each roles as r (r.key)}<option value={r.key}>{roleLabel(r.key)}</option>{/each}
      </select>
    </div>
    <div class="table-wrap mt-4">
      <table class="table">
        <thead>
          <tr><th>Menu IAS</th>{#each ACTIONS as [c, , label] (c)}<th class="!px-2 text-center">{label}</th>{/each}</tr>
        </thead>
        <tbody>
          {#each tree as g (g.module)}
            {#each g.leaves as l (l.key)}
              {@const name = `${MODULES[g.module] ?? g.module}: ${MENUS[l.key] ?? l.key}`}
              <tr>
                <td class="font-medium !whitespace-normal">{l.key === g.module ? (MODULES[g.module] ?? g.module) : name}</td>
                {#each ACTIONS as [c, a, label] (c)}
                  <td class="!px-2 text-center">
                    {#if l.acts.includes(c)}
                      <input type="checkbox" aria-label="{name} {label}" checked={perms.has(`${l.key}:${a}`)} disabled={!canEdit || busy} onchange={() => toggle(`${l.key}:${a}`)} />
                    {/if}
                  </td>
                {/each}
              </tr>
            {/each}
          {/each}
        </tbody>
      </table>
    </div>
    {#if canEdit}
      <div class="mt-4 flex items-center gap-2">
        <button class="btn btn-primary" disabled={!dirty || busy}>{busy ? 'Menyimpan…' : 'Simpan ke IAS'}</button>
        <button type="button" class="btn btn-ghost" disabled={!dirty || busy} onclick={() => select(current)}>Batal</button>
      </div>
    {/if}
    {#if notice}<p class="mt-3 text-sm text-primary" role="status">{notice}</p>{/if}
  </form>
{/if}
