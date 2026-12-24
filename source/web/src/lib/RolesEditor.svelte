<script lang="ts">
  import { ask } from '#lib/alerts.svelte.ts';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import PermMatrix, { type MatrixGroup } from '#lib/PermMatrix.svelte';

  // name = kunci tetap (dirujuk alur persetujuan), label = nama tampilan yang boleh diganti.
  type Role = { id: string; name: string; label: string; is_system: boolean; permissions: string[] };
  let {
    roles = $bindable(),
    modules,
    actions,
    moduleActions = {},
    memberCount
  }: { roles: Role[]; modules: string[]; actions: string[]; moduleActions?: Record<string, string[]>; memberCount: (roleId: string) => number } = $props();

  const GROUPS: { key: string; label: string; items: Record<string, string> }[] = [
    { key: 'g-people', label: 'Karyawan & organisasi', items: {
      organization: 'Organisasi (cabang, departemen, jabatan, tim, shift, lokasi)',
      employees: 'Karyawan (data, kontrak, dokumen, keluarga, akun login)',
      employee_fields: 'Field karyawan (definisi field khusus)',
      assets: 'Inventaris aset',
      kpi: 'KPI / penilaian kinerja',
      recruitment: 'Rekrutmen (lowongan & pelamar)'
    } },
    { key: 'g-time', label: 'Kehadiran & cuti', items: {
      attendance: 'Rekap kehadiran, koreksi presensi, absen mobile',
      tracking: 'Live tracking (peta, rute, laporan, insentif)',
      tasks: 'Klien & tugas',
      leave: 'Cuti & izin'
    } },
    { key: 'g-pay', label: 'Payroll & keuangan', items: {
      payroll: 'Payroll (run, gaji, komponen, BPJS, slip, honorarium)',
      overtime: 'Lembur (tab Lembur di Payroll)',
      cash_advances: 'Kasbon (tab Kasbon di Payroll)',
      reimbursements: 'Reimbursement (di halaman Laporan Payroll)',
      petty_cash: 'Kas kecil',
      reports: 'Laporan payroll & bukti potong 1721-A1',
      tax_withholders: 'NPWP pemotong'
    } },
    { key: 'g-admin', label: 'Administrasi & integrasi', items: {
      announcements: 'Pengumuman',
      members: 'Anggota & peran',
      app_access: 'Akses aplikasi HR/IAS per anggota, termasuk ganti sandi akun ber-akses IAS',
      settings: 'Alur persetujuan & delegasi',
      ias: 'Integrasi IAS (koneksi & mapping akun jurnal)',
      api_clients: 'REST API (kredensial klien)',
      audit: 'Log aktivitas'
    } },
    { key: 'g-channel', label: 'Boleh masuk lewat', items: { web: 'Aplikasi web', mobile: 'Aplikasi mobile' } }
  ];
  const DESC: Record<string, string> = {
    owner: 'Akses penuh ke semua menu; tidak dapat diubah.',
    admin_hr: 'Mengelola karyawan, kehadiran, cuti, payroll, dan anggota.',
    payroll_staff: 'Menyiapkan payroll, lembur, kasbon, dan laporan.',
    manager: 'Memantau tim dan menyetujui presensi serta cuti.',
    employee: 'Presensi dan pengajuan sendiri lewat aplikasi mobile.',
    auditor: 'Hanya melihat data dan laporan.'
  };

  const leaf = (key: string, label: string) => ({ key, label, acts: moduleActions[key] ?? actions });
  const hidden = $derived(auth.iasOn ? [] : ['app_access', 'ias']); // tidak berarti tanpa IAS
  const tree = $derived.by<MatrixGroup[]>(() => {
    const mods = modules.filter((m) => !hidden.includes(m));
    const known = GROUPS.map((g) => ({ key: g.key, label: g.label, leaves: Object.entries(g.items).filter(([k]) => mods.includes(k)).map(([k, v]) => leaf(k, v)) }));
    // Modul baru di server yang belum diberi label di sini tetap bisa diatur.
    const rest = mods.filter((m) => !GROUPS.some((g) => m in g.items)).map((m) => leaf(m, m));
    return [...known, { key: 'g-other', label: 'Lainnya', leaves: rest }].filter((g) => g.leaves.length);
  });

  const canEdit = $derived(auth.can('members', 'edit'));
  // Aturan server: pemilik dan peran sendiri tidak bisa diubah.
  const lockReason = (r: Role) => (r.name === 'owner' ? 'Akses penuh' : r.name === auth.me?.role ? 'Peran Anda sendiri' : canEdit ? undefined : 'Hanya lihat');
  const rows = $derived(
    roles.map((r) => ({
      id: r.id,
      label: r.label,
      desc: DESC[r.name],
      members: memberCount(r.id),
      locked: lockReason(r),
      permissions: r.name === 'owner' ? tree.flatMap((g) => g.leaves.flatMap((l) => l.acts.map((a) => `${l.key}:${a}`))) : r.permissions
    }))
  );

  let selected = $state('');
  let name = $state('');
  let busy = $state(false);
  let error = $state('');
  let notice = $state('');

  function fail(err: unknown, fallback: string) {
    error = fallback;
    if (!(err instanceof ApiError)) return;
    const fields = err.details?.fields as Record<string, string> | undefined;
    error = fields ? `${err.message} ${Object.values(fields).join('; ')}` : err.message;
  }

  async function save(id: string, permissions: string[], label: string) {
    error = notice = '';
    // Matriks hanya mengirim izin yang tampil; yang disembunyikan dipertahankan.
    permissions = [...permissions, ...(roles.find((r) => r.id === id)?.permissions ?? []).filter((p) => hidden.includes(p.split(':')[0]))];
    try {
      const res = await api<Role>(`/api/v1/roles/${id}`, { method: 'PUT', body: JSON.stringify({ label, permissions }) });
      roles = roles.map((r) => (r.id === id ? { ...r, label: res.label, permissions: res.permissions } : r));
      notice = `Peran ${res.label} disimpan. Izinnya berlaku pada permintaan berikutnya anggota tersebut.`;
      return true;
    } catch (err) {
      fail(err, 'Gagal menyimpan peran.');
      return false;
    }
  }

  async function create() {
    busy = true;
    error = notice = '';
    try {
      const permissions = ['web:view', 'mobile:view'].filter((p) => auth.me?.permissions.includes(p));
      const res = await api<Role>('/api/v1/roles', { method: 'POST', body: JSON.stringify({ name, permissions }) });
      roles = [...roles, res];
      selected = res.id;
      name = '';
      notice = `Peran ${res.label} dibuat. Centang izinnya, lalu simpan.`;
    } catch (err) {
      fail(err, 'Gagal membuat peran.');
    } finally {
      busy = false;
    }
  }

  async function remove(id: string, label: string) {
    if (!(await ask(`Hapus peran ${label}?`))) return;
    error = notice = '';
    try {
      await api(`/api/v1/roles/${id}`, { method: 'DELETE' });
      roles = roles.filter((x) => x.id !== id);
      notice = `Peran ${label} dihapus.`;
    } catch (err) {
      fail(err, 'Gagal menghapus peran.');
    }
  }
</script>

{#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger" role="alert">{error}</p>{/if}
{#if notice}<p class="mt-4 text-sm text-primary" role="status">{notice}</p>{/if}

{#snippet newRole()}
  {#if canEdit}
    <form class="space-y-2 rounded-xl border border-dashed border-slate-300 bg-white p-3" onsubmit={(e) => { e.preventDefault(); create(); }}>
      <input class="input" aria-label="Nama peran baru" placeholder="Nama peran baru" minlength="2" maxlength="50" required data-nofl bind:value={name} />
      <button class="btn btn-outline w-full" disabled={busy}>Tambah peran</button>
    </form>
  {/if}
{/snippet}

<PermMatrix roles={rows} {tree} rename onsave={save} nav={newRole} bind:selected>
  {#snippet tools(r)}
    {#if !roles.find((x) => x.id === r.id)?.is_system}<button type="button" class="btn btn-ghost !text-danger" onclick={() => remove(r.id, r.label)}>Hapus</button>{/if}
  {/snippet}
</PermMatrix>
<p class="mt-3 text-xs text-muted">Anda hanya bisa memberi izin yang Anda miliki sendiri.</p>
