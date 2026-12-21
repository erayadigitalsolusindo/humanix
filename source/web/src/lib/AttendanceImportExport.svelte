<script lang="ts">
  // HR-ATT-19 / HR-ATT-12: ekspor rekap presensi, impor CSV/Excel, dan impor log mesin fingerprint.
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import { API_BASE, getAccessToken } from '#lib/tokens';

  let { from, to, onImported }: { from: string; to: string; onImported?: () => void } = $props();

  type Report = { total: number; valid: number; imported: number; dry_run: boolean; errors: { row: number; message: string }[] };

  let kind = $state<'table' | 'device'>('table');
  let file = $state<File | null>(null);
  let overwrite = $state(false);
  let busy = $state(false);
  let error = $state('');
  let report = $state<Report | null>(null);

  const canEdit = $derived(auth.can('attendance', 'edit'));

  async function download(format: 'csv' | 'xlsx') {
    error = '';
    try {
      const res = await fetch(`${API_BASE}/api/v1/attendance/export?from=${from}&to=${to}&format=${format}`, {
        headers: { Authorization: `Bearer ${getAccessToken() ?? ''}` }
      });
      if (!res.ok) throw new Error('Gagal mengunduh (rentang maksimal 93 hari).');
      const url = URL.createObjectURL(await res.blob());
      const el = document.createElement('a');
      el.href = url;
      el.download = `presensi-${from}-${to}.${format}`;
      el.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Gagal mengunduh.';
    }
  }

  function readFile(f: File, asDataURL: boolean): Promise<string> {
    return new Promise((resolve, reject) => {
      const r = new FileReader();
      r.onload = () => resolve(String(r.result));
      r.onerror = () => reject(r.error);
      if (asDataURL) r.readAsDataURL(f);
      else r.readAsText(f);
    });
  }

  async function submit(dryRun: boolean) {
    if (!file) return;
    busy = true;
    error = '';
    report = null;
    try {
      const xlsx = kind === 'table' && /\.xlsx$/i.test(file.name);
      const content = await readFile(file, xlsx);
      report = await api<Report>(kind === 'device' ? '/api/v1/attendance/import-device' : '/api/v1/attendance/import', {
        method: 'POST',
        body: JSON.stringify({ format: xlsx ? 'xlsx' : 'csv', content, dry_run: dryRun, overwrite })
      });
      if (!dryRun) onImported?.();
    } catch (err) {
      error = err instanceof ApiError ? err.message + (err.details?.fields ? ' ' + Object.values(err.details.fields as Record<string, string>).join('; ') : '') : 'Gagal mengimpor.';
    } finally {
      busy = false;
    }
  }
</script>

<div class="card card-pad mt-5">
  <div class="flex flex-wrap items-center justify-between gap-2">
    <p class="card-title">Impor & ekspor presensi</p>
    <div class="flex gap-2">
      <button class="btn btn-outline" onclick={() => download('csv')}>Ekspor CSV</button>
      <button class="btn btn-outline" onclick={() => download('xlsx')}>Ekspor Excel</button>
    </div>
  </div>
  {#if canEdit}
    <div class="mt-4 grid items-end gap-3 md:grid-cols-6">
      <div class="md:col-span-2">
        <label class="label" for="imp-kind">Jenis berkas</label>
        <select class="input" id="imp-kind" bind:value={kind}>
          <option value="table">Tabel CSV / Excel (employee_no, date, check_in, check_out, note)</option>
          <option value="device">Log mesin fingerprint (attlog ZKTeco / CSV PIN, waktu)</option>
        </select>
      </div>
      <div class="md:col-span-2">
        <label class="label" for="imp-file">Berkas</label>
        <input class="input" id="imp-file" type="file" accept={kind === 'device' ? '.dat,.txt,.csv' : '.csv,.xlsx'} onchange={(e) => (file = (e.currentTarget as HTMLInputElement).files?.[0] ?? null)} />
      </div>
      <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={overwrite} /> Timpa jam yang sudah ada</label>
      <div class="flex gap-2">
        <button class="btn btn-outline" disabled={busy || !file} onclick={() => submit(true)}>Cek</button>
        <button class="btn btn-primary" disabled={busy || !file} onclick={() => submit(false)}>Impor</button>
      </div>
    </div>
    <p class="mt-2 text-xs text-muted">
      Jam dalam WIB (HH:MM). Log mesin: PIN dicocokkan ke nomor karyawan (nol di depan diabaikan); pindaian pertama per hari = masuk, terakhir = pulang.
      Tanpa "timpa", jam yang sudah tercatat tidak diubah.
    </p>
  {/if}
  {#if error}<p class="mt-3 text-sm text-danger">{error}</p>{/if}
  {#if report}
    <p class="mt-3 text-sm">
      {report.dry_run ? 'Hasil cek' : 'Hasil impor'}: {report.total} baris, {report.valid} valid{report.dry_run ? '' : `, ${report.imported} disimpan`}, {report.errors.length} galat.
    </p>
    {#if report.errors.length}
      <ul class="mt-1 max-h-40 overflow-y-auto text-xs text-danger">
        {#each report.errors as e (e.row + e.message)}<li>Baris {e.row}: {e.message}</li>{/each}
      </ul>
    {/if}
  {/if}
</div>
