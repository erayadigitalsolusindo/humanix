<script lang="ts">
  import { ApiError, api } from '#lib/api';

  // HR-LV-02 (leave:edit): aturan carry-over per jenis cuti, proses carry-over, saldo karyawan, penyesuaian manual.
  type LeaveType = { id: string; code: string; name: string; annual_quota_days: number; carry_over_max_days: number; carry_over_expiry_months: number };
  type Employee = { id: string; name: string; employee_no: string };
  type Balance = {
    leave_type_id: string;
    name: string;
    entitlement_days: number;
    adjustment_days: number;
    carry_over_days: number;
    carry_over_expires_on: string | null;
    used_days: number;
    remaining_days: number;
  };
  type Adjustment = { id: string; leave_type_name: string; year: number; kind: string; days: number; expires_on: string | null; note: string };
  let { types, employees, onchange }: { types: LeaveType[]; employees: Employee[]; onchange: () => void } = $props();

  const thisYear = new Date().getFullYear();
  let busy = $state(false);
  let error = $state('');
  let message = $state('');
  let carryYear = $state(thisYear - 1);
  let empID = $state('');
  let year = $state(thisYear);
  let balances = $state<Balance[]>([]);
  let adjustments = $state<Adjustment[]>([]);
  let adj = $state({ leave_type_id: '', days: 1, note: '' });

  async function run(fn: () => Promise<void>) {
    busy = true;
    error = '';
    message = '';
    try {
      await fn();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal menghubungi server.';
    } finally {
      busy = false;
    }
  }

  const saveRule = (t: LeaveType) =>
    run(async () => {
      await api(`/api/v1/leave-types/${t.id}/carry-over`, {
        method: 'PUT',
        body: JSON.stringify({ carry_over_max_days: Number(t.carry_over_max_days) || 0, carry_over_expiry_months: Number(t.carry_over_expiry_months) || 0 })
      });
      message = `Aturan carry-over ${t.name} disimpan.`;
      onchange();
    });

  const processCarry = () =>
    run(async () => {
      const res = await api<{ rows: number; to_year: number }>('/api/v1/leave-carry-over', { method: 'POST', body: JSON.stringify({ year: Number(carryYear) }) });
      message = `${res.rows} saldo dibawa ke ${res.to_year}.`;
      if (empID) await loadEmployee();
    });

  async function loadEmployee() {
    if (!empID) return;
    const [b, a] = await Promise.all([
      api<{ items: Balance[] }>(`/api/v1/leave-balances?employee_id=${empID}&year=${year}`),
      api<{ items: Adjustment[] }>(`/api/v1/leave-adjustments?employee_id=${empID}&year=${year}`)
    ]);
    balances = b.items;
    adjustments = a.items;
  }

  const addAdjustment = () =>
    run(async () => {
      await api('/api/v1/leave-adjustments', {
        method: 'POST',
        body: JSON.stringify({ employee_id: empID, leave_type_id: adj.leave_type_id, year: Number(year), days: Number(adj.days), note: adj.note })
      });
      adj.note = '';
      message = 'Penyesuaian saldo disimpan.';
      await loadEmployee();
    });

  const fmt = (n: number) => n.toLocaleString('id-ID', { maximumFractionDigits: 2 });
</script>

<div class="card card-pad mt-5">
  <p class="card-title">Saldo & carry-over cuti</p>
  {#if message}<p class="mt-2 text-sm text-success">{message}</p>{/if}
  {#if error}<p class="mt-2 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}

  <div class="table-wrap mt-4">
    <table class="table">
      <thead><tr><th>Jenis cuti</th><th>Jatah/tahun</th><th>Maks dibawa (hari)</th><th>Berlaku (bulan, 0 = s.d. Des)</th><th></th></tr></thead>
      <tbody>
        {#each types.filter((t) => t.annual_quota_days > 0) as t (t.id)}
          <tr>
            <td class="font-medium">{t.name}</td>
            <td>{t.annual_quota_days}</td>
            <td><input class="input max-w-28 py-1" type="number" min="0" max="366" step="0.5" aria-label="Maks hari dibawa" bind:value={t.carry_over_max_days} /></td>
            <td><input class="input max-w-28 py-1" type="number" min="0" max="12" aria-label="Masa berlaku bulan" bind:value={t.carry_over_expiry_months} /></td>
            <td><button class="btn btn-outline btn-sm" onclick={() => saveRule(t)} disabled={busy}>Simpan</button></td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
  <form class="mt-3 flex flex-wrap items-end gap-3" onsubmit={(e) => { e.preventDefault(); processCarry(); }}>
    <div><label class="label" for="co-year">Bawa sisa cuti tahun</label><input class="input max-w-32" id="co-year" type="number" min="2000" max="2100" bind:value={carryYear} /></div>
    <button class="btn btn-primary" disabled={busy}>Proses carry-over</button>
    <p class="text-xs text-muted">Otomatis dijalankan worker setiap hari di bulan Januari; menjalankan ulang mengganti hasil sebelumnya.</p>
  </form>

  <div class="mt-6 grid gap-3 md:grid-cols-4">
    <div class="md:col-span-2">
      <label class="label" for="bal-emp">Karyawan</label>
      <select class="input" id="bal-emp" bind:value={empID} onchange={() => run(loadEmployee)}>
        <option value="">Pilih karyawan…</option>
        {#each employees as e (e.id)}<option value={e.id}>{e.name} ({e.employee_no})</option>{/each}
      </select>
    </div>
    <div><label class="label" for="bal-year">Tahun</label><input class="input" id="bal-year" type="number" min="2000" max="2100" bind:value={year} onchange={() => run(loadEmployee)} /></div>
  </div>
  {#if empID}
    <div class="table-wrap mt-3">
      <table class="table">
        <thead><tr><th>Jenis</th><th>Jatah</th><th>Penyesuaian</th><th>Carry-over</th><th>Terpakai</th><th>Sisa</th></tr></thead>
        <tbody>
          {#each balances as b (b.leave_type_id)}
            <tr>
              <td>{b.name}</td>
              <td>{fmt(b.entitlement_days)}</td>
              <td>{fmt(b.adjustment_days)}</td>
              <td>{fmt(b.carry_over_days)}{#if b.carry_over_expires_on}<span class="text-xs text-muted"> s.d. {b.carry_over_expires_on}</span>{/if}</td>
              <td>{fmt(b.used_days)}</td>
              <td class="font-semibold">{fmt(b.remaining_days)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <form class="mt-3 grid gap-3 md:grid-cols-6" onsubmit={(e) => { e.preventDefault(); addAdjustment(); }}>
      <div class="md:col-span-2">
        <label class="label" for="adj-type">Jenis cuti</label>
        <select class="input" id="adj-type" bind:value={adj.leave_type_id} required>
          <option value="">Pilih…</option>
          {#each types as t (t.id)}<option value={t.id}>{t.name}</option>{/each}
        </select>
      </div>
      <div><label class="label" for="adj-days">Hari (+/−)</label><input class="input" id="adj-days" type="number" step="0.5" min="-366" max="366" bind:value={adj.days} required /></div>
      <div class="md:col-span-2"><label class="label" for="adj-note">Alasan</label><input class="input" id="adj-note" maxlength="300" bind:value={adj.note} required /></div>
      <div class="flex items-end"><button class="btn btn-primary w-full" disabled={busy}>Sesuaikan</button></div>
    </form>
    {#if adjustments.length}
      <ul class="mt-3 space-y-1 text-sm">
        {#each adjustments as a (a.id)}
          <li>
            <span class="badge badge-neutral">{a.kind === 'carry_over' ? 'Carry-over' : 'Manual'}</span>
            {a.leave_type_name}: {a.days > 0 ? '+' : ''}{fmt(a.days)} hari · {a.note}{#if a.expires_on} (hangus {a.expires_on}){/if}
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
</div>
