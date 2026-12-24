<script lang="ts">
  import { ask } from '#lib/alerts.svelte.ts';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import MoneyInput from '#lib/MoneyInput.svelte';
  import { API_BASE, getAccessToken } from '#lib/tokens';

  // HR-PR-05: honorarium bukan pegawai, PPh 21 = Pasal 17 × 50% bruto (kumulatif per NIK setahun).
  type Honor = {
    id: string; payee_name: string; payee_nik: string; payment_date: string; description: string;
    gross: number; dpp: number; pph21: number; net: number; bp_no: string; ias_status: string; ias_error: string | null;
  };
  let { canCreate, canEdit, canApprove = false }: { canCreate: boolean; canEdit: boolean; canApprove?: boolean } = $props();
  const iasLabel: Record<string, string> = { none: 'Belum', draft: 'Draf IAS', posted: 'Posted', reversed: 'Dibalik', failed: 'Gagal' };
  let year = $state(String(new Date().getFullYear()));
  let items = $state<Honor[]>([]);
  let f = $state({ payee_name: '', payee_nik: '', payee_npwp: '', payment_date: new Date().toISOString().slice(0, 10), description: '', gross: 0 });
  let busy = $state(false);
  let error = $state('');
  const rp = (n: number) => 'Rp ' + n.toLocaleString('id-ID');

  async function load() {
    items = (await api<{ items: Honor[] }>(`/api/v1/honorarium?year=${year}`)).items;
  }
  $effect(() => {
    void year;
    load().catch((err) => (error = err instanceof ApiError ? err.message : 'Gagal memuat.'));
  });

  async function run(fn: () => Promise<unknown>) {
    busy = true;
    error = '';
    try {
      await fn();
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal menghubungi server.';
    } finally {
      busy = false;
    }
  }

  async function download(path: string, filename: string) {
    const res = await fetch(`${API_BASE}${path}`, { headers: { Authorization: `Bearer ${getAccessToken() ?? ''}` } });
    if (!res.ok) return (error = 'Gagal mengunduh berkas.');
    const url = URL.createObjectURL(await res.blob());
    const a = document.createElement('a');
    a.href = url;
    a.download = filename;
    a.click();
    URL.revokeObjectURL(url);
  }
</script>

<div class="card card-pad mt-4">
  <div class="flex flex-wrap items-center justify-between gap-2">
    <p class="card-title">Honorarium bukan pegawai</p>
    <span class="flex items-center gap-2">
      <input class="input max-w-24 py-1" type="number" min="2000" max="2100" aria-label="Tahun" bind:value={year} />
      <button class="btn btn-ghost" onclick={() => download(`/api/v1/honorarium?year=${year}&format=csv`, `honorarium-${year}.csv`)}>CSV</button>
      <button class="btn btn-ghost" onclick={() => download(`/api/v1/honorarium?year=${year}&format=xlsx`, `honorarium-${year}.xlsx`)}>Excel</button>
    </span>
  </div>
  <p class="mt-1 text-xs text-muted">PPh 21 = tarif Pasal 17 × 50% bruto, dihitung kumulatif per NIK dalam setahun. Catat pembayaran berurutan sesuai tanggal.</p>
  {#if error}<p class="mt-2 text-sm text-danger">{error}</p>{/if}
  {#if canCreate}
    <form class="mt-4 grid gap-3 md:grid-cols-6" onsubmit={(e) => { e.preventDefault(); run(async () => { await api('/api/v1/honorarium', { method: 'POST', body: JSON.stringify(f) }); f.description = ''; f.gross = 0; }); }}>
      <div class="md:col-span-2"><label class="label" for="hn-name">Nama penerima</label><input class="input" id="hn-name" maxlength="200" bind:value={f.payee_name} required /></div>
      <div><label class="label" for="hn-nik">NIK</label><input class="input" id="hn-nik" inputmode="numeric" pattern="[0-9]{16}" maxlength="16" bind:value={f.payee_nik} required /></div>
      <div><label class="label" for="hn-npwp">NPWP</label><input class="input" id="hn-npwp" maxlength="30" bind:value={f.payee_npwp} /></div>
      <div><label class="label" for="hn-date">Tanggal bayar</label><input class="input" id="hn-date" type="date" bind:value={f.payment_date} required /></div>
      <div><label class="label" for="hn-gross">Bruto</label><MoneyInput class="input" id="hn-gross" bind:value={f.gross} /></div>
      <div class="md:col-span-5"><label class="label" for="hn-desc">Keterangan</label><input class="input" id="hn-desc" maxlength="300" bind:value={f.description} required /></div>
      <div class="flex items-end"><button class="btn btn-primary w-full" disabled={busy}>Catat</button></div>
    </form>
  {/if}
  <div class="table-wrap mt-4">
    <table class="table">
      <thead><tr><th>Tanggal</th><th>Penerima</th><th>Keterangan</th><th>Bruto</th><th>DPP</th><th>PPh 21</th><th>Dibayar</th>{#if auth.iasOn}<th>IAS</th>{/if}<th></th></tr></thead>
      <tbody>
        {#each items as h (h.id)}
          <tr>
            <td class="whitespace-nowrap">{h.payment_date}<p class="font-mono text-xs text-muted">{h.bp_no}</p></td>
            <td><p class="font-medium">{h.payee_name}</p><p class="font-mono text-xs text-muted">{h.payee_nik}</p></td>
            <td>{h.description}</td>
            <td>{rp(h.gross)}</td><td>{rp(h.dpp)}</td><td>{rp(h.pph21)}</td><td class="font-semibold">{rp(h.net)}</td>
            {#if auth.iasOn}<td>
              <span class="badge {h.ias_status === 'failed' ? 'badge-danger' : h.ias_status === 'none' ? 'badge-neutral' : 'badge-success'}">{iasLabel[h.ias_status] ?? h.ias_status}</span>
              {#if h.ias_error}<p class="text-xs text-danger">{h.ias_error}</p>{/if}
            </td>{/if}
            <td class="whitespace-nowrap">
              <button class="btn btn-ghost btn-sm" onclick={() => download(`/api/v1/honorarium/${h.id}/pdf`, `bukti-potong-${h.bp_no.replaceAll('/', '-')}.pdf`)}>Bukti potong</button>
              {#if auth.iasOn && canApprove && (h.ias_status === 'none' || h.ias_status === 'failed')}<button class="btn btn-outline btn-sm" onclick={() => run(() => api(`/api/v1/honorarium/${h.id}/post-to-ias`, { method: 'POST' }))} disabled={busy}>Kirim ke IAS</button>{/if}
              {#if canEdit && (h.ias_status === 'none' || h.ias_status === 'failed' || h.ias_status === 'reversed')}<button class="btn btn-ghost btn-sm text-danger" onclick={async () => (await ask('Hapus pembayaran ini?')) && run(() => api(`/api/v1/honorarium/${h.id}`, { method: 'DELETE' }))} disabled={busy}>Hapus</button>{/if}
            </td>
          </tr>
        {:else}
          <tr><td colspan={auth.iasOn ? 9 : 8} class="text-center text-muted">Belum ada honorarium di tahun ini.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
</div>
