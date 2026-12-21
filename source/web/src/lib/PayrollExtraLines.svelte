<script lang="ts">
  // HR-PR-17 slip tambahan di luar periode + HR-PR-21 tunjangan sisa cuti (baris run payroll jenis extra).
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';

  let { runId, draft, onChanged }: { runId: string; draft: boolean; onChanged?: () => void } = $props();

  type Line = { employee_id: string; employee_name?: string; code: string; name: string; amount: number; note: string };
  type Emp = { id: string; employee_no: string; name: string };

  let lines = $state<Line[]>([]);
  let emps = $state<Emp[]>([]);
  let form = $state<Line>({ employee_id: '', code: 'BONUS', name: 'Bonus', amount: 0, note: '' });
  let enc = $state({ year: new Date().getFullYear(), divisor: 30 });
  let busy = $state(false);
  let error = $state('');
  const total = $derived(lines.reduce((a, l) => a + Number(l.amount), 0));

  function fail(err: unknown, fallback: string) {
    error = err instanceof ApiError ? err.message + (err.details?.fields ? ' ' + Object.values(err.details.fields as Record<string, string>).join('; ') : '') : fallback;
  }

  async function load() {
    const r = await api<{ items: Line[] }>(`/api/v1/payroll-runs/${runId}/extra-lines`);
    lines = r.items;
  }

  async function save(next: Line[]) {
    busy = true;
    error = '';
    try {
      const r = await api<{ items: Line[] }>(`/api/v1/payroll-runs/${runId}/extra-lines`, {
        method: 'PUT',
        body: JSON.stringify({ items: next.map((l) => ({ ...l, amount: Number(l.amount) })) })
      });
      lines = r.items;
      onChanged?.();
    } catch (err) {
      fail(err, 'Gagal menyimpan baris.');
    } finally {
      busy = false;
    }
  }

  async function encash() {
    busy = true;
    error = '';
    try {
      const r = await api<{ items: Line[] }>(`/api/v1/payroll-runs/${runId}/leave-encashment`, {
        method: 'POST',
        body: JSON.stringify({ year: Number(enc.year), divisor: Number(enc.divisor) })
      });
      lines = r.items;
      onChanged?.();
    } catch (err) {
      fail(err, 'Gagal menghitung tunjangan cuti.');
    } finally {
      busy = false;
    }
  }

  onMount(async () => {
    try {
      // shortcut: maks 200 karyawan di pemilih; pakai pencarian bila perusahaan lebih besar.
      const [, e] = await Promise.all([load(), api<{ items: Emp[] }>('/api/v1/employees?limit=200')]);
      emps = e.items;
    } catch (err) {
      fail(err, 'Gagal memuat baris slip tambahan.');
    }
  });

  const rp = (n: number) => 'Rp ' + Number(n || 0).toLocaleString('id-ID');
</script>

<div class="mt-4 rounded-xl border border-line p-4">
  <p class="text-sm font-bold">Baris slip tambahan · total {rp(total)}</p>
  <p class="text-xs text-muted">Bonus, rapel, insentif, atau tunjangan sisa cuti. PPh 21 TER dihitung atas total slip ini dan direkonsiliasi di masa Desember. Klik Hitung setelah mengubah baris.</p>
  {#if error}<p class="mt-2 text-sm text-danger">{error}</p>{/if}
  <div class="table-wrap mt-3">
    <table class="table">
      <thead><tr><th>Karyawan</th><th>Kode</th><th>Uraian</th><th>Jumlah</th><th></th></tr></thead>
      <tbody>
        {#each lines as l, i (i)}
          <tr>
            <td>{l.employee_name}</td>
            <td class="font-mono text-xs">{l.code}</td>
            <td>{l.name}{#if l.note}<p class="text-xs text-muted">{l.note}</p>{/if}</td>
            <td>{rp(l.amount)}</td>
            <td>{#if draft}<button class="btn btn-ghost px-2 py-1 text-xs text-danger" disabled={busy} onclick={() => save(lines.filter((_, j) => j !== i))}>Hapus</button>{/if}</td>
          </tr>
        {:else}
          <tr><td colspan="5" class="text-center text-muted">Belum ada baris.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
  {#if draft}
    <form class="mt-3 grid items-end gap-2 md:grid-cols-6" onsubmit={(e) => { e.preventDefault(); save([...lines, { ...form }]); form = { ...form, amount: 0, note: '' }; }}>
      <div class="md:col-span-2">
        <label class="label" for="ex-emp">Karyawan</label>
        <select class="input" id="ex-emp" bind:value={form.employee_id} required>
          <option value="">— pilih —</option>
          {#each emps as e (e.id)}<option value={e.id}>{e.employee_no} · {e.name}</option>{/each}
        </select>
      </div>
      <div><label class="label" for="ex-code">Kode</label><input class="input" id="ex-code" bind:value={form.code} maxlength="20" required /></div>
      <div><label class="label" for="ex-name">Uraian</label><input class="input" id="ex-name" bind:value={form.name} required /></div>
      <div><label class="label" for="ex-amt">Jumlah</label><input class="input" id="ex-amt" type="number" min="1" step="1000" bind:value={form.amount} required /></div>
      <button class="btn btn-outline" disabled={busy}>Tambah baris</button>
    </form>
    <form class="mt-3 flex flex-wrap items-end gap-2" onsubmit={(e) => { e.preventDefault(); encash(); }}>
      <div><label class="label" for="ex-year">Tahun cuti</label><input class="input w-28" id="ex-year" type="number" min="2000" max="2100" bind:value={enc.year} /></div>
      <div><label class="label" for="ex-div">Pembagi upah harian</label><input class="input w-28" id="ex-div" type="number" min="20" max="31" bind:value={enc.divisor} /></div>
      <button class="btn btn-outline" disabled={busy} title="Sisa Cuti Tahunan × upah tetap / pembagi, untuk semua karyawan yang masih punya sisa">Hitung tunjangan sisa cuti</button>
    </form>
  {/if}
</div>
