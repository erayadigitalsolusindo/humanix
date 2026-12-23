<script lang="ts">
  import { ask } from '#lib/alerts.svelte.ts';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';

  type Role = { id: string; name: string; is_system: boolean; permissions: string[] };
  let {
    roles = $bindable(),
    modules,
    actions,
    moduleActions = {}
  }: { roles: Role[]; modules: string[]; actions: string[]; moduleActions?: Record<string, string[]> } = $props();

  // Satu baris = satu menu. Label pendek dipakai di lencana daftar peran.
  const moduleInfo: Record<string, [string, string]> = {
    organization: ['Organisasi (cabang, departemen, jabatan, tim, shift, lokasi)', 'Organisasi'],
    employees: ['Karyawan (data, kontrak, dokumen, keluarga, akun login)', 'Karyawan'],
    employee_fields: ['Field karyawan (definisi field khusus)', 'Field karyawan'],
    assets: ['Inventaris aset', 'Aset'],
    kpi: ['KPI / penilaian kinerja', 'KPI'],
    recruitment: ['Rekrutmen (lowongan & pelamar)', 'Rekrutmen'],
    attendance: ['Rekap kehadiran, koreksi presensi, absen mobile', 'Presensi'],
    tracking: ['Live tracking (peta, rute, laporan, insentif)', 'Tracking'],
    tasks: ['Klien & tugas', 'Tugas'],
    leave: ['Cuti & izin', 'Cuti'],
    payroll: ['Payroll (run, gaji, komponen, BPJS, slip, honorarium)', 'Payroll'],
    overtime: ['Lembur (tab Lembur di Payroll)', 'Lembur'],
    cash_advances: ['Kasbon (tab Kasbon di Payroll)', 'Kasbon'],
    reimbursements: ['Reimbursement (di halaman Laporan Payroll)', 'Reimbursement'],
    petty_cash: ['Kas kecil', 'Kas kecil'],
    reports: ['Laporan payroll & bukti potong 1721-A1', 'Laporan'],
    tax_withholders: ['NPWP pemotong', 'NPWP pemotong'],
    announcements: ['Pengumuman', 'Pengumuman'],
    members: ['Anggota & peran', 'Anggota'],
    app_access: ['Akses aplikasi HR/IAS per anggota, termasuk ganti sandi akun ber-akses IAS', 'Akses aplikasi'],
    settings: ['Alur persetujuan & delegasi', 'Alur persetujuan'],
    ias: ['Integrasi IAS (koneksi & mapping akun jurnal)', 'IAS'],
    api_clients: ['REST API (kredensial klien)', 'REST API'],
    audit: ['Log aktivitas', 'Log'],
    web: ['Akses aplikasi web', 'Web'],
    mobile: ['Akses aplikasi mobile', 'Mobile']
  };
  const actionLabels: Record<string, string> = { view: 'Lihat', create: 'Tambah', edit: 'Ubah', delete: 'Hapus', approve: 'Setujui' };
  const channels = ['web', 'mobile'];
  const actionsOf = (m: string) => moduleActions[m] ?? actions;
  const allowed = (p: string) => {
    const [m, a] = p.split(':');
    return modules.includes(m) && actionsOf(m).includes(a);
  };
  function permLabel(p: string): string {
    const [m, a] = p.split(':');
    const short = moduleInfo[m]?.[1] ?? m;
    if (channels.includes(m)) return `Akses ${short}`;
    return `${short}: ${actionLabels[a] ?? a}`;
  }

  let showForm = $state(false);
  let editing = $state<Role | null>(null);
  let name = $state('');
  let perms = $state<Set<string>>(new Set());
  let busy = $state(false);
  let error = $state('');
  let notice = $state('');

  const canEdit = $derived(auth.can('members', 'edit'));

  function roleLabel(n: string): string {
    return n === 'owner' ? 'Administrator (owner)' : n;
  }

  function open(r: Role | null) {
    editing = r;
    name = r?.name ?? '';
    perms = new Set(r?.permissions ?? ['web:view', 'mobile:view']);
    showForm = true;
    error = '';
    notice = '';
  }

  function toggle(p: string) {
    const next = new Set(perms);
    if (next.has(p)) next.delete(p);
    else next.add(p);
    perms = next;
  }

  async function save() {
    busy = true;
    error = '';
    try {
      // Izin lama di luar katalog (mis. aksi yang tidak berlaku) dibuang agar validasi server lolos.
      const body = JSON.stringify({ name, permissions: [...perms].filter(allowed) });
      if (editing) {
        const res = await api<Role>(`/api/v1/roles/${editing.id}`, { method: 'PUT', body });
        roles = roles.map((r) => (r.id === res.id ? { ...r, permissions: res.permissions } : r));
        notice = `Izin peran ${res.name} disimpan. Berlaku pada permintaan berikutnya anggota tersebut.`;
      } else {
        const res = await api<Role>('/api/v1/roles', { method: 'POST', body });
        roles = [...roles, res];
        notice = `Peran ${res.name} dibuat.`;
      }
      showForm = false;
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal menyimpan peran.';
    } finally {
      busy = false;
    }
  }

  async function remove(r: Role) {
    if (!(await ask(`Hapus peran ${r.name}?`))) return;
    error = '';
    notice = '';
    try {
      await api(`/api/v1/roles/${r.id}`, { method: 'DELETE' });
      roles = roles.filter((x) => x.id !== r.id);
      notice = `Peran ${r.name} dihapus.`;
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal menghapus peran.';
    }
  }

  // Peran sendiri dan owner tidak bisa diubah (aturan server).
  const ownRole = $derived(auth.me?.role ?? '');
</script>

{#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}
{#if notice}<p class="mt-4 text-sm text-primary">{notice}</p>{/if}

{#if canEdit && !showForm}
  <div class="mt-4"><button class="btn btn-primary" onclick={() => open(null)}>Buat peran baru</button></div>
{/if}

{#if canEdit && showForm}
  <form class="card card-pad mt-4" onsubmit={(e) => { e.preventDefault(); save(); }}>
    <p class="card-title">{editing ? `Ubah izin peran ${roleLabel(editing.name)}` : 'Peran baru'}</p>
    {#if !editing}
      <div class="mt-3 max-w-sm">
        <label class="label" for="role-name">Nama peran</label>
        <input class="input" id="role-name" bind:value={name} maxlength="50" placeholder="mis. Ketua Ruangan" required />
      </div>
    {/if}
    <div class="table-wrap mt-4">
      <table class="table">
        <thead>
          <tr><th>Modul</th>{#each actions as a (a)}<th class="!px-2 text-center">{actionLabels[a] ?? a}</th>{/each}</tr>
        </thead>
        <tbody>
          {#each modules as m (m)}
            <tr>
              <td class="font-medium !whitespace-normal">{moduleInfo[m]?.[0] ?? m}</td>
              {#each actions as a (a)}
                <td class="!px-2 text-center">
                  {#if actionsOf(m).includes(a)}
                    <input
                      type="checkbox"
                      aria-label="{moduleInfo[m]?.[0] ?? m} {actionLabels[a] ?? a}"
                      checked={perms.has(`${m}:${a}`)}
                      onchange={() => toggle(`${m}:${a}`)}
                    />
                  {/if}
                </td>
              {/each}
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <p class="mt-2 text-xs text-muted">
      "Akses aplikasi web/mobile" menentukan apakah anggota boleh masuk ke aplikasi itu. Anda hanya bisa memberi izin yang Anda miliki sendiri.
    </p>
    <div class="mt-4 flex gap-2">
      <button class="btn btn-primary" disabled={busy}>{busy ? 'Menyimpan…' : 'Simpan peran'}</button>
      <button type="button" class="btn btn-ghost" onclick={() => (showForm = false)}>Batal</button>
    </div>
  </form>
{/if}

<div class="mt-4 space-y-3">
  {#each roles as r (r.id)}
    <div class="card card-pad">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <p class="font-bold">{roleLabel(r.name)}</p>
        <div class="flex items-center gap-2">
          {#if r.name === 'owner'}<span class="badge badge-success">semua akses</span>{:else if r.is_system}<span class="badge badge-neutral">peran sistem</span>{/if}
          {#if canEdit && r.name !== 'owner' && r.name !== ownRole}
            <button class="btn btn-outline btn-sm" onclick={() => open(r)}>Ubah izin</button>
            {#if !r.is_system}<button class="btn btn-ghost btn-sm text-danger" onclick={() => remove(r)}>Hapus</button>{/if}
          {/if}
        </div>
      </div>
      <div class="mt-3 flex flex-wrap gap-1.5">
        {#if r.name === 'owner'}
          <span class="text-sm text-muted">Administrator selalu punya semua izin, termasuk akses web dan mobile.</span>
        {:else}
          {#each r.permissions.filter(allowed) as p (p)}
            <span class="badge badge-primary" title={p}>{permLabel(p)}</span>
          {:else}
            <span class="text-sm text-muted">Tidak ada izin.</span>
          {/each}
        {/if}
      </div>
    </div>
  {/each}
</div>
