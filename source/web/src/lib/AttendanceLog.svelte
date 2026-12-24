<script lang="ts">
  // Catatan presensi mentah per rentang: lokasi, skor wajah, dan sumber data.
  import { errText } from '#lib/act';
  import { api } from '#lib/api';
  import { duration, time } from '#lib/attendance';
  import { fmtDate } from '#lib/employee';

  type RecordItem = {
    id: string; employee_name: string; department_name?: string; date: string; shift_name?: string; check_in_at?: string; check_out_at?: string;
    check_out_status?: string; check_out_auto?: boolean; check_in_status?: string; late_minutes: number; work_minutes: number;
    location_name?: string; source: string; wfh?: boolean; check_in_face_score?: number | null; check_out_face_score?: number | null;
  };
  const LIMIT = 500;
  let { from = $bindable(), to = $bindable(), threshold }: { from: string; to: string; threshold: number } = $props();
  let records = $state<RecordItem[]>([]);
  let loading = $state(true);
  let error = $state('');
  const sources: Record<string, string> = { mobile: 'Mobile', mobile_offline: 'Mobile offline', correction: 'Koreksi', import: 'Impor', device: 'Mesin' };

  let seq = 0;
  async function load() {
    const mine = ++seq;
    loading = true;
    error = '';
    try {
      const r = await api<{ items: RecordItem[] }>(`/api/v1/attendance?${new URLSearchParams({ from, to, limit: String(LIMIT) })}`);
      if (mine === seq) records = r.items;
    } catch (err) {
      if (mine === seq) error = errText(err, 'Gagal memuat catatan presensi.');
    } finally {
      if (mine === seq) loading = false;
    }
  }
  $effect(() => { if (from && to) load(); });
  // Skor di bawah ambang+0,05 ditandai: bahan kalibrasi (pemilik wajah yang nyaris ditolak).
  const faces = (r: RecordItem) => ([['Masuk', r.check_in_face_score], ['Pulang', r.check_out_face_score]] as const).filter((f): f is readonly ['Masuk' | 'Pulang', number] => f[1] != null);
</script>

<div class="mt-4 flex flex-wrap items-end gap-3">
  <div><label class="label" for="al-from">Dari</label><input class="input" id="al-from" type="date" bind:value={from} /></div>
  <div><label class="label" for="al-to">Sampai</label><input class="input" id="al-to" type="date" bind:value={to} /></div>
</div>
{#if error}
  <p class="mt-4 text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>
{:else if loading && !records.length}<p class="mt-4 text-sm text-muted">Memuat…</p>
{:else}
  <div class="table-wrap mt-4 {loading ? 'opacity-50' : ''}">
    <table class="table">
      <thead><tr><th>Tanggal</th><th>Karyawan</th><th>Shift</th><th>Masuk</th><th>Pulang</th><th>Terlambat</th><th>Kerja</th><th>Lokasi</th><th title="Skor kemiripan wajah masuk / pulang">Wajah</th><th>Sumber</th></tr></thead>
      <tbody>
        {#each records as r (r.id)}
          <tr>
            <td>{fmtDate(r.date)}</td>
            <td><p class="font-medium">{r.employee_name}</p><p class="text-xs text-slate-500">{r.department_name || '—'}</p></td>
            <td>{r.shift_name || '—'}</td>
            <td class="tabular-nums">{time(r.check_in_at)}{#if r.check_in_status === 'late'}<span class="badge badge-warning ml-1">Telat</span>{/if}</td>
            <td class="tabular-nums">{time(r.check_out_at)}{#if r.check_out_auto}<span class="badge badge-neutral ml-1" title="Ditutup otomatis: karyawan lupa absen pulang">Otomatis</span>{/if}{#if r.check_out_status === 'early_leave'}<span class="badge badge-warning ml-1">Pulang cepat</span>{/if}</td>
            <td>{r.late_minutes ? `${r.late_minutes} mnt` : '—'}</td>
            <td>{duration(r.work_minutes)}</td>
            <td>{#if r.wfh}<span class="badge badge-info" title="Presensi di luar radius kantor (izin WFH / bebas lokasi)">WFH</span>{:else}{r.location_name || '—'}{/if}</td>
            <td>{#each faces(r) as [k, score] (k)}<span class="badge {score < threshold + 0.05 ? 'badge-warning' : 'badge-success'} mr-1" title={k}>{score.toFixed(2)}</span>{:else}—{/each}</td>
            <td>{sources[r.source] ?? r.source}</td>
          </tr>
        {:else}<tr><td colspan="10" class="!py-10 text-center text-slate-500">Belum ada catatan presensi pada rentang ini.</td></tr>{/each}
      </tbody>
    </table>
  </div>
  {#if records.length >= LIMIT}<p class="mt-2 text-xs text-slate-500">Hanya {LIMIT} catatan terbaru yang tampil. Persempit rentang, atau pakai ekspor di tab Impor & ekspor.</p>{/if}
{/if}
