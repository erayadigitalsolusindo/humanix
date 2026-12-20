<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import Icon from '#lib/Icon.svelte';

  type RecordItem = {
    id: string;
    employee_id: string;
    employee_name: string;
    department_name?: string;
    date: string;
    shift_name?: string;
    check_in_at?: string;
    check_out_at?: string;
    check_out_status?: string;
    check_in_status?: string;
    late_minutes: number;
    early_leave_minutes: number;
    work_minutes: number;
    location_name?: string;
    source: string;
  };
  type Correction = {
    id: string;
    employee_id: string;
    employee_name: string;
    date: string;
    check_in_at?: string;
    check_out_at?: string;
    reason: string;
    status: string;
    review_note?: string;
  };
  type Employee = { id: string; name: string; employee_no: string };

  let records = $state<RecordItem[]>([]);
  let corrections = $state<Correction[]>([]);
  let employees = $state<Employee[]>([]);
  let from = $state(new Date().toISOString().slice(0, 10));
  let to = $state(new Date().toISOString().slice(0, 10));
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let message = $state('');

  let corr = $state({ employee_id: '', date: new Date().toISOString().slice(0, 10), check_in: '08:00', check_out: '16:00', reason: '' });

  const canEdit = $derived(auth.can('attendance', 'edit'));
  const canApprove = $derived(auth.can('attendance', 'approve'));

  function fmtTime(iso?: string): string {
    if (!iso) return '—';
    return new Date(iso).toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' });
  }
  function fmtDuration(min: number): string {
    if (!min) return '—';
    return `${Math.floor(min / 60)}j ${min % 60}m`;
  }

  async function load() {
    loading = true;
    error = '';
    try {
      const q = `?from=${from}&to=${to}`;
      const [a, c] = await Promise.all([
        api<{ items: RecordItem[] }>(`/api/v1/attendance${q}`),
        api<{ items: Correction[] }>('/api/v1/attendance-corrections')
      ]);
      records = a.items;
      corrections = c.items;
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal memuat kehadiran.';
    } finally {
      loading = false;
    }
  }

  onMount(async () => {
    await load();
    if (canEdit) {
      try {
        const res = await api<{ items: Employee[] }>('/api/v1/employees?limit=200');
        employees = res.items;
      } catch {
        /* opsional */
      }
    }
  });

  function toIso(date: string, time: string): string | null {
    if (!date || !time) return null;
    const d = new Date(`${date}T${time}:00`);
    return isNaN(d.getTime()) ? null : d.toISOString();
  }

  async function createCorrection() {
    busy = true;
    error = '';
    message = '';
    try {
      await api('/api/v1/attendance-corrections', {
        method: 'POST',
        body: JSON.stringify({
          employee_id: corr.employee_id,
          date: corr.date,
          check_in_at: toIso(corr.date, corr.check_in),
          check_out_at: toIso(corr.date, corr.check_out),
          reason: corr.reason
        })
      });
      message = 'Koreksi dibuat dan menunggu persetujuan.';
      corr = { ...corr, reason: '' };
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal membuat koreksi.';
    } finally {
      busy = false;
    }
  }

  async function review(id: string, approve: boolean) {
    busy = true;
    error = '';
    try {
      await api(`/api/v1/attendance-corrections/${id}/${approve ? 'approve' : 'reject'}`, {
        method: 'POST',
        body: JSON.stringify({ note: '' })
      });
      message = approve ? 'Koreksi disetujui dan diterapkan.' : 'Koreksi ditolak.';
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal memproses koreksi.';
    } finally {
      busy = false;
    }
  }
</script>

<div class="flex flex-wrap items-end justify-between gap-4">
  <div>
    <p class="text-xs font-semibold text-muted">Absensi / Rekap Kehadiran</p>
    <h1 class="mt-1 text-2xl font-extrabold tracking-tight">Rekap Kehadiran</h1>
    <p class="mt-1 text-sm text-muted">Catatan presensi dari aplikasi mobile dan koreksi oleh HR/atasan.</p>
  </div>
  <form class="flex flex-wrap items-end gap-2" onsubmit={(e) => { e.preventDefault(); load(); }}>
    <div><label class="label" for="a-from">Dari</label><input class="input py-2" id="a-from" type="date" bind:value={from} /></div>
    <div><label class="label" for="a-to">Sampai</label><input class="input py-2" id="a-to" type="date" bind:value={to} /></div>
    <button class="btn btn-outline" type="submit"><Icon name="refresh" /> Muat</button>
  </form>
</div>

{#if message}<p class="mt-4 text-sm text-success">{message}</p>{/if}
{#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}

{#if canEdit}
  <div class="card card-pad mt-5">
    <p class="card-title">Ajukan koreksi presensi</p>
    <form class="mt-4 grid gap-3 md:grid-cols-6" onsubmit={(e) => { e.preventDefault(); createCorrection(); }}>
      <div class="md:col-span-2">
        <label class="label" for="c-emp">Karyawan</label>
        <select class="input" id="c-emp" bind:value={corr.employee_id} required>
          <option value="">Pilih karyawan…</option>
          {#each employees as e (e.id)}<option value={e.id}>{e.name} ({e.employee_no})</option>{/each}
        </select>
      </div>
      <div><label class="label" for="c-date">Tanggal</label><input class="input" id="c-date" type="date" bind:value={corr.date} required /></div>
      <div><label class="label" for="c-in">Jam masuk</label><input class="input" id="c-in" type="time" bind:value={corr.check_in} /></div>
      <div><label class="label" for="c-out">Jam pulang</label><input class="input" id="c-out" type="time" bind:value={corr.check_out} /></div>
      <div><label class="label" for="c-reason">Alasan</label><input class="input" id="c-reason" bind:value={corr.reason} placeholder="Lupa presensi" required /></div>
      <div class="md:col-span-6"><button class="btn btn-primary" disabled={busy}>Kirim koreksi</button></div>
    </form>
  </div>
{/if}

<h2 class="mt-7 text-sm font-bold tracking-tight">Catatan kehadiran</h2>
{#if loading}
  <p class="mt-3 text-sm text-muted">Memuat…</p>
{:else}
  <div class="table-wrap mt-3">
    <table class="table">
      <thead>
        <tr><th>Tanggal</th><th>Karyawan</th><th>Shift</th><th>Masuk</th><th>Pulang</th><th>Terlambat</th><th>Kerja</th><th>Lokasi</th><th>Sumber</th></tr>
      </thead>
      <tbody>
        {#each records as r (r.id)}
          <tr>
            <td>{r.date}</td>
            <td><p class="font-medium">{r.employee_name}</p><p class="text-xs text-muted">{r.department_name ?? '—'}</p></td>
            <td>{r.shift_name || '—'}</td>
            <td>
              {fmtTime(r.check_in_at)}
              {#if r.check_in_status === 'late'}<span class="badge badge-warning ml-1">Telat</span>{/if}
            </td>
            <td>
              {fmtTime(r.check_out_at)}
              {#if r.check_out_status === 'early_leave'}<span class="badge badge-warning ml-1">Pulang cepat</span>{/if}
            </td>
            <td>{r.late_minutes ? `${r.late_minutes} mnt` : '—'}</td>
            <td>{fmtDuration(r.work_minutes)}</td>
            <td>{r.location_name || '—'}</td>
            <td><span class="badge badge-neutral">{r.source}</span></td>
          </tr>
        {:else}
          <tr><td colspan="9" class="text-center text-muted">Belum ada catatan kehadiran pada rentang ini.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}

<h2 class="mt-7 text-sm font-bold tracking-tight">Koreksi presensi</h2>
<div class="table-wrap mt-3">
  <table class="table">
    <thead><tr><th>Tanggal</th><th>Karyawan</th><th>Usulan jam</th><th>Alasan</th><th>Status</th><th></th></tr></thead>
    <tbody>
      {#each corrections as c (c.id)}
        <tr>
          <td>{c.date}</td>
          <td>{c.employee_name}</td>
          <td>{fmtTime(c.check_in_at)} – {fmtTime(c.check_out_at)}</td>
          <td class="max-w-xs truncate">{c.reason}</td>
          <td>
            <span class="badge {c.status === 'approved' ? 'badge-success' : c.status === 'rejected' ? 'badge-danger' : 'badge-warning'}">{c.status}</span>
          </td>
          <td>
            {#if c.status === 'pending' && canApprove}
              <div class="flex gap-1">
                <button class="btn btn-success btn-sm" onclick={() => review(c.id, true)} disabled={busy}>Setujui</button>
                <button class="btn btn-danger btn-sm" onclick={() => review(c.id, false)} disabled={busy}>Tolak</button>
              </div>
            {/if}
          </td>
        </tr>
      {:else}
        <tr><td colspan="6" class="text-center text-muted">Belum ada pengajuan koreksi.</td></tr>
      {/each}
    </tbody>
  </table>
</div>
