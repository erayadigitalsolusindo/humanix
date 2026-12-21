<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import ApprovalSteps from '#lib/ApprovalSteps.svelte';
  import LeaveBalanceAdmin from '#lib/LeaveBalanceAdmin.svelte';

  type LeaveType = {
    id: string;
    code: string;
    name: string;
    annual_quota_days: number;
    requires_attachment: boolean;
    carry_over_max_days: number;
    carry_over_expiry_months: number;
  };
  type RequestItem = {
    id: string;
    employee_id: string;
    employee_name: string;
    leave_type_id: string;
    leave_type_name: string;
    start_date: string;
    end_date: string;
    days: number;
    duration?: string;
    permit_time?: string | null;
    charge_days?: number;
    reason: string;
    status: string;
    review_note?: string;
  };
  type Employee = { id: string; name: string; employee_no: string };

  let types = $state<LeaveType[]>([]);
  let requests = $state<RequestItem[]>([]);
  let employees = $state<Employee[]>([]);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let message = $state('');
  let statusFilter = $state('');

  let form = $state({ employee_id: '', leave_type_id: '', start_date: '', end_date: '', reason: '', duration: 'full', permit_time: '' });
  const durations: Record<string, string> = {
    full: 'Sehari penuh',
    half_am: 'Setengah hari (pagi)',
    half_pm: 'Setengah hari (siang)',
    late_arrival: 'Datang terlambat',
    early_leave: 'Pulang cepat'
  };

  const canApprove = $derived(auth.can('leave', 'approve'));
  const canCreate = $derived(auth.can('leave', 'create'));
  const canEdit = $derived(auth.can('leave', 'edit'));

  async function load() {
    loading = true;
    error = '';
    try {
      const q = statusFilter ? `?status=${statusFilter}` : '';
      const [t, r] = await Promise.all([
        api<{ items: LeaveType[] }>('/api/v1/leave-types'),
        api<{ items: RequestItem[] }>(`/api/v1/leave-requests${q}`)
      ]);
      types = t.items;
      requests = r.items;
      if (!form.leave_type_id && types.length > 0) form.leave_type_id = types[0].id;
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal memuat data cuti.';
    } finally {
      loading = false;
    }
  }

  onMount(async () => {
    await load();
    if (canApprove || canEdit) {
      try {
        const res = await api<{ items: Employee[] }>('/api/v1/employees?limit=200');
        employees = res.items;
      } catch {
        /* opsional */
      }
    }
  });

  async function createRequest() {
    busy = true;
    error = '';
    message = '';
    try {
      await api('/api/v1/leave-requests', {
        method: 'POST',
        body: JSON.stringify({
          employee_id: form.employee_id || null,
          leave_type_id: form.leave_type_id,
          start_date: form.start_date,
          end_date: form.duration === 'full' ? form.end_date : form.start_date,
          reason: form.reason,
          duration: form.duration,
          permit_time: form.permit_time
        })
      });
      message = 'Pengajuan cuti dikirim dan menunggu persetujuan.';
      form = { ...form, start_date: '', end_date: '', reason: '' };
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal mengirim pengajuan cuti.';
      if (err instanceof ApiError && err.details?.fields) {
        error += ' ' + Object.entries(err.details.fields as Record<string, string>).map(([k, v]) => `${k}: ${v}`).join('; ');
      }
    } finally {
      busy = false;
    }
  }

  async function review(id: string, approve: boolean) {
    busy = true;
    error = '';
    try {
      const res = await api<{ status: string }>(`/api/v1/leave-requests/${id}/${approve ? 'approve' : 'reject'}`, { method: 'POST', body: JSON.stringify({ note: '' }) });
      message = res.status === 'pending' ? 'Tahap disetujui; menunggu persetujuan tahap berikutnya.' : approve ? 'Pengajuan cuti disetujui.' : 'Pengajuan cuti ditolak.';
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal memproses pengajuan.';
    } finally {
      busy = false;
    }
  }
</script>

<div class="flex flex-wrap items-end justify-between gap-4">
  <div>
    <p class="text-xs font-semibold text-muted">Absensi / Cuti &amp; Izin</p>
    <h1 class="mt-1 text-2xl font-extrabold tracking-tight">Cuti &amp; Izin</h1>
    <p class="mt-1 text-sm text-muted">Pengajuan cuti/izin dari karyawan dan persetujuan atasan/HR.</p>
  </div>
</div>

{#if message}<p class="mt-4 text-sm text-success">{message}</p>{/if}
{#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}

<div class="mt-5 flex flex-wrap gap-1.5">
  {#each types as t (t.id)}
    <span class="badge badge-neutral">{t.name}{#if t.annual_quota_days > 0} · {t.annual_quota_days} hari/tahun{/if}</span>
  {/each}
</div>

{#if canCreate}
  <div class="card card-pad mt-5">
    <p class="card-title">Ajukan cuti / izin</p>
    <form class="mt-4 grid gap-3 md:grid-cols-6" onsubmit={(e) => { e.preventDefault(); createRequest(); }}>
      {#if canApprove}
        <div class="md:col-span-2">
          <label class="label" for="l-emp">Karyawan (kosong = diri sendiri)</label>
          <select class="input" id="l-emp" bind:value={form.employee_id}>
            <option value="">— diri sendiri —</option>
            {#each employees as e (e.id)}<option value={e.id}>{e.name} ({e.employee_no})</option>{/each}
          </select>
        </div>
      {/if}
      <div class="md:col-span-2">
        <label class="label" for="l-type">Jenis</label>
        <select class="input" id="l-type" bind:value={form.leave_type_id} required>
          {#each types as t (t.id)}<option value={t.id}>{t.name}</option>{/each}
        </select>
      </div>
      <div><label class="label" for="l-start">Mulai</label><input class="input" id="l-start" type="date" bind:value={form.start_date} required /></div>
      <div>
        <label class="label" for="l-dur">Durasi</label>
        <select class="input" id="l-dur" bind:value={form.duration}>
          {#each Object.entries(durations) as [k, v] (k)}<option value={k}>{v}</option>{/each}
        </select>
      </div>
      {#if form.duration === 'full'}
        <div><label class="label" for="l-end">Selesai</label><input class="input" id="l-end" type="date" bind:value={form.end_date} required /></div>
      {:else if form.duration === 'late_arrival' || form.duration === 'early_leave'}
        <div>
          <label class="label" for="l-time">{form.duration === 'late_arrival' ? 'Jam datang' : 'Jam pulang'}</label>
          <input class="input" id="l-time" type="time" bind:value={form.permit_time} required />
        </div>
      {/if}
      <div class="md:col-span-3"><label class="label" for="l-reason">Alasan</label><input class="input" id="l-reason" bind:value={form.reason} required /></div>
      <div class="flex items-end md:col-span-2"><button class="btn btn-primary w-full" disabled={busy}>Kirim pengajuan</button></div>
    </form>
  </div>
{/if}

{#if canEdit}
  <LeaveBalanceAdmin {types} {employees} onchange={load} />
{/if}

<div class="mt-6 flex items-center justify-between gap-3">
  <h2 class="text-sm font-bold tracking-tight">Daftar pengajuan</h2>
  <select class="input max-w-44 py-1.5" aria-label="Filter status" bind:value={statusFilter} onchange={load}>
    <option value="">Semua status</option>
    <option value="pending">Menunggu</option>
    <option value="approved">Disetujui</option>
    <option value="rejected">Ditolak</option>
  </select>
</div>

{#if loading}
  <p class="mt-4 text-sm text-muted">Memuat…</p>
{:else}
  <div class="table-wrap mt-3">
    <table class="table">
      <thead><tr><th>Karyawan</th><th>Jenis</th><th>Tanggal</th><th>Hari</th><th>Alasan</th><th>Status</th><th></th></tr></thead>
      <tbody>
        {#each requests as r (r.id)}
          <tr>
            <td class="font-medium">{r.employee_name}</td>
            <td>{r.leave_type_name}</td>
            <td>{r.start_date} s/d {r.end_date}</td>
            <td>
              {r.charge_days ?? r.days}
              {#if r.duration && r.duration !== 'full'}<p class="text-xs text-muted">{durations[r.duration]}{r.permit_time ? ` ${r.permit_time}` : ''}</p>{/if}
            </td>
            <td class="max-w-xs truncate">{r.reason}</td>
            <td>
              <span class="badge {r.status === 'approved' ? 'badge-success' : r.status === 'rejected' ? 'badge-danger' : 'badge-warning'}">{r.status}</span>
              <ApprovalSteps type="leave" id={r.id} />
            </td>
            <td>
              {#if r.status === 'pending' && canApprove}
                <div class="flex gap-1">
                  <button class="btn btn-success btn-sm" onclick={() => review(r.id, true)} disabled={busy}>Setujui</button>
                  <button class="btn btn-danger btn-sm" onclick={() => review(r.id, false)} disabled={busy}>Tolak</button>
                </div>
              {/if}
            </td>
          </tr>
        {:else}
          <tr><td colspan="7" class="text-center text-muted">Belum ada pengajuan cuti.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
