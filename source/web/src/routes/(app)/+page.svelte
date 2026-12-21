<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import Icon from '#lib/Icon.svelte';
  import EmployeeStats from '#lib/EmployeeStats.svelte';

  type Summary = {
    date: string;
    active_employees: number;
    present: number;
    late: number;
    checked_out: number;
    not_present: number;
    pending_leave_requests: number;
    pending_attendance_corrections: number;
    pending_total: number;
    expiring_contracts: { id: string; employee_name: string; employee_no: string; contract_no: string; end_date: string; days_left: number }[];
  };

  let me = $derived(auth.me);
  let sum = $state<Summary | null>(null);
  let error = $state('');

  onMount(async () => {
    if (!auth.can('attendance', 'view')) return;
    try {
      sum = await api<Summary>('/api/v1/dashboard/summary');
    } catch {
      error = 'Ringkasan belum dapat dimuat.';
    }
  });

  const cards = [
    { href: '/employees', title: 'Karyawan', desc: 'Data karyawan, kontrak, dan impor CSV.', icon: 'users' },
    { href: '/org', title: 'Organisasi', desc: 'Cabang, departemen, jabatan, shift, libur, lokasi presensi.', icon: 'building' },
    { href: '/attendance', title: 'Rekap Kehadiran', desc: 'Kehadiran harian dan koreksi presensi.', icon: 'clock' },
    { href: '/leave', title: 'Cuti & Izin', desc: 'Pengajuan cuti, saldo, dan persetujuan.', icon: 'calendar' }
  ];
</script>

<div class="flex flex-wrap items-end justify-between gap-4">
  <div>
    <p class="text-xs font-semibold text-muted">HR Inti · F1</p>
    <h1 class="mt-1 text-2xl font-extrabold tracking-tight">Dasbor</h1>
    <p class="mt-1 text-sm text-muted">Ringkasan karyawan, kehadiran hari ini, dan pengajuan yang menunggu.</p>
  </div>
  {#if sum}
    <span class="badge badge-neutral">Per {sum.date}</span>
  {/if}
</div>

{#if error}
  <p class="mt-4 text-sm text-danger">{error}</p>
{/if}

{#if sum}
  <div class="mt-6 grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
    <div class="card card-pad">
      <p class="text-xs font-semibold tracking-wide text-muted uppercase">Karyawan aktif</p>
      <p class="mt-2 text-2xl font-extrabold">{sum.active_employees}</p>
      <p class="text-sm text-muted">Total karyawan berstatus aktif</p>
    </div>
    <div class="card card-pad">
      <p class="text-xs font-semibold tracking-wide text-muted uppercase">Hadir hari ini</p>
      <p class="mt-2 text-2xl font-extrabold">{sum.present}</p>
      <p class="text-sm text-muted">{sum.late} terlambat · {sum.checked_out} sudah pulang</p>
    </div>
    <div class="card card-pad">
      <p class="text-xs font-semibold tracking-wide text-muted uppercase">Belum presensi</p>
      <p class="mt-2 text-2xl font-extrabold">{sum.not_present}</p>
      <p class="text-sm text-muted">Dari karyawan aktif</p>
    </div>
    <div class="card card-pad">
      <p class="text-xs font-semibold tracking-wide text-muted uppercase">Menunggu persetujuan</p>
      <p class="mt-2 text-2xl font-extrabold">{sum.pending_total}</p>
      <p class="text-sm text-muted">{sum.pending_leave_requests} cuti · {sum.pending_attendance_corrections} koreksi</p>
    </div>
  </div>
  {#if sum.expiring_contracts?.length}
    <div class="card card-pad mt-4">
      <p class="card-title">Kontrak berakhir dalam 30 hari</p>
      <div class="table-wrap mt-3">
        <table class="table">
          <thead><tr><th>Karyawan</th><th>Kontrak</th><th>Berakhir</th><th>Sisa</th></tr></thead>
          <tbody>
            {#each sum.expiring_contracts as c (c.id)}
              <tr>
                <td><a class="font-medium hover:text-primary" href="/employees">{c.employee_name}</a> <span class="text-xs text-muted">{c.employee_no}</span></td>
                <td>{c.contract_no}</td>
                <td class="whitespace-nowrap">{c.end_date}</td>
                <td><span class="badge {c.days_left <= 7 ? 'badge-danger' : 'badge-warning'}">{c.days_left} hari</span></td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {/if}
{:else if !error}
  <p class="mt-6 text-sm text-muted">Memuat ringkasan…</p>
{/if}

{#if auth.can('employees', 'view')}
  <EmployeeStats />
{/if}

{#if me}
  <div class="mt-6 grid gap-4 md:grid-cols-2 xl:grid-cols-4">
    {#each cards as c (c.href)}
      <a href={c.href} class="card card-pad group transition hover:border-primary/60">
        <div class="flex items-center justify-between">
          <span class="stat-icon bg-primary-soft text-primary"><Icon name={c.icon} /></span>
        </div>
        <p class="mt-4 font-bold group-hover:text-primary">{c.title}</p>
        <p class="mt-1 text-sm text-muted">{c.desc}</p>
      </a>
    {/each}
  </div>
{/if}
