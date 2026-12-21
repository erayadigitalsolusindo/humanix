<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import ApprovalSteps from '#lib/ApprovalSteps.svelte';
  import Icon from '#lib/Icon.svelte';
  import MoneyInput from '#lib/MoneyInput.svelte';
  import AttendanceImportExport from '#lib/AttendanceImportExport.svelte';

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
    check_out_auto?: boolean;
    check_in_status?: string;
    late_minutes: number;
    early_leave_minutes: number;
    work_minutes: number;
    location_name?: string;
    source: string;
    wfh?: boolean;
    check_in_face_score?: number | null;
    check_out_face_score?: number | null;
  };
  type Settings = {
    face_required: boolean;
    face_threshold: number;
    late_fine_per_event: number;
    late_fine_per_minute: number;
    auto_checkout: boolean;
    auto_checkout_grace_minutes: number;
    max_work_hours: number;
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
  let settings = $state<Settings>({
    face_required: false,
    face_threshold: 0.363,
    late_fine_per_event: 0,
    late_fine_per_minute: 0,
    auto_checkout: false,
    auto_checkout_grace_minutes: 60,
    max_work_hours: 12
  });
  let savingSettings = $state(false);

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
      const [a, c, st] = await Promise.all([
        api<{ items: RecordItem[] }>(`/api/v1/attendance${q}`),
        api<{ items: Correction[] }>('/api/v1/attendance-corrections'),
        api<Settings>('/api/v1/attendance-settings')
      ]);
      records = a.items;
      corrections = c.items;
      settings = st;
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

  async function saveSettings() {
    savingSettings = true;
    error = '';
    message = '';
    try {
      settings = await api<Settings>('/api/v1/attendance-settings', {
        method: 'PUT',
        body: JSON.stringify({
          ...settings,
          face_threshold: Number(settings.face_threshold),
          late_fine_per_event: Number(settings.late_fine_per_event) || 0,
          late_fine_per_minute: Number(settings.late_fine_per_minute) || 0,
          auto_checkout_grace_minutes: Number(settings.auto_checkout_grace_minutes) || 0,
          max_work_hours: Number(settings.max_work_hours) || 12
        })
      });
      message = 'Pengaturan presensi disimpan.';
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal menyimpan pengaturan presensi.';
    } finally {
      savingSettings = false;
    }
  }

  // Skor di bawah ambang+0,05 ditandai: bahan kalibrasi (pemilik wajah yang nyaris ditolak).
  function faceBadge(score?: number | null): { text: string; cls: string } | null {
    if (score == null) return null;
    const near = score < Number(settings.face_threshold) + 0.05;
    return { text: score.toFixed(2), cls: near ? 'badge-warning' : 'badge-success' };
  }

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
      const res = await api<{ status: string }>(`/api/v1/attendance-corrections/${id}/${approve ? 'approve' : 'reject'}`, {
        method: 'POST',
        body: JSON.stringify({ note: '' })
      });
      message = res.status === 'pending' ? 'Tahap disetujui; menunggu persetujuan tahap berikutnya.' : approve ? 'Koreksi disetujui dan diterapkan.' : 'Koreksi ditolak.';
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

<AttendanceImportExport {from} {to} onImported={load} />

{#if canEdit}
  <div class="card card-pad mt-5">
    <p class="card-title">Pengaturan presensi</p>
    <form class="mt-4 grid items-end gap-4 md:grid-cols-6" onsubmit={(e) => { e.preventDefault(); saveSettings(); }}>
      <label class="flex items-start gap-2 text-sm md:col-span-3">
        <input type="checkbox" class="mt-1" bind:checked={settings.face_required} />
        <span>
          <span class="font-semibold">Wajib verifikasi wajah</span>
          <span class="block text-xs text-muted">Karyawan yang belum mendaftarkan wajah di aplikasi tidak bisa absen.</span>
        </span>
      </label>
      <div class="md:col-span-2">
        <label class="label" for="s-thr">Ambang kecocokan wajah (0,20–0,90)</label>
        <input class="input" id="s-thr" type="number" min="0.2" max="0.9" step="0.01" bind:value={settings.face_threshold} required />
        <p class="mt-1 text-xs text-muted">Naikkan bila wajah orang lain lolos; turunkan bila pemilik wajah sering ditolak. Awal: 0,363.</p>
      </div>
      <div class="md:col-span-2">
        <label class="label" for="s-fine-ev">Denda telat per kejadian</label>
        <MoneyInput class="input" id="s-fine-ev" bind:value={settings.late_fine_per_event} />
      </div>
      <div class="md:col-span-2">
        <label class="label" for="s-fine-min">Denda telat per menit</label>
        <MoneyInput class="input" id="s-fine-min" bind:value={settings.late_fine_per_minute} />
      </div>
      <p class="text-xs text-muted md:col-span-2">Dipotong di payroll bulanan (TELAT). Isi 0 bila tanpa denda. Toleransi telat diatur per shift di Organisasi.</p>
      <label class="flex items-start gap-2 text-sm md:col-span-2">
        <input type="checkbox" class="mt-1" bind:checked={settings.auto_checkout} />
        <span>
          <span class="font-semibold">Presensi pulang otomatis</span>
          <span class="block text-xs text-muted">Presensi yang lupa pulang ditutup pada jam akhir shift.</span>
        </span>
      </label>
      <div>
        <label class="label" for="s-grace">Tunggu setelah shift (menit)</label>
        <input class="input" id="s-grace" type="number" min="0" max="720" bind:value={settings.auto_checkout_grace_minutes} />
      </div>
      <div>
        <label class="label" for="s-max">Batas jam kerja (jam)</label>
        <input class="input" id="s-max" type="number" min="1" max="24" bind:value={settings.max_work_hours} />
      </div>
      <div><button class="btn btn-primary w-full" disabled={savingSettings}>Simpan</button></div>
    </form>
  </div>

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
        <tr><th>Tanggal</th><th>Karyawan</th><th>Shift</th><th>Masuk</th><th>Pulang</th><th>Terlambat</th><th>Kerja</th><th>Lokasi</th><th title="Skor kemiripan wajah masuk / pulang">Wajah</th><th>Sumber</th></tr>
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
              {#if r.check_out_auto}<span class="badge badge-neutral ml-1" title="Ditutup otomatis: karyawan lupa absen pulang">Otomatis</span>{/if}
              {#if r.check_out_status === 'early_leave'}<span class="badge badge-warning ml-1">Pulang cepat</span>{/if}
            </td>
            <td>{r.late_minutes ? `${r.late_minutes} mnt` : '—'}</td>
            <td>{fmtDuration(r.work_minutes)}</td>
            <td>
              {#if r.wfh}<span class="badge badge-info" title="Presensi di luar radius kantor (izin WFH / bebas lokasi)">WFH</span>{:else}{r.location_name || '—'}{/if}
            </td>
            <td>
              {#each [faceBadge(r.check_in_face_score), faceBadge(r.check_out_face_score)] as b, i (i)}
                {#if b}<span class="badge {b.cls} mr-1" title={i === 0 ? 'Masuk' : 'Pulang'}>{b.text}</span>{/if}
              {/each}
              {#if r.check_in_face_score == null && r.check_out_face_score == null}—{/if}
            </td>
            <td><span class="badge badge-neutral">{r.source}</span></td>
          </tr>
        {:else}
          <tr><td colspan="10" class="text-center text-muted">Belum ada catatan kehadiran pada rentang ini.</td></tr>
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
            <ApprovalSteps type="attendance_correction" id={c.id} />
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
