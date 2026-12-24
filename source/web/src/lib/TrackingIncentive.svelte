<script lang="ts">
  import { onMount } from 'svelte';
  import { act, errText } from '#lib/act';
  import { api } from '#lib/api';
  import MoneyInput from '#lib/MoneyInput.svelte';
  import { rp } from '#lib/payroll';

  let { canEdit }: { canEdit: boolean } = $props();
  let form = $state<{ incentive_per_km: number; incentive_per_visit: number } | null>(null);
  let error = $state('');
  let busy = $state(false);

  async function load() {
    error = '';
    try { form = await api('/api/v1/tracking/settings'); } catch (err) { error = errText(err, 'Gagal memuat tarif insentif.'); }
  }
  onMount(load);
  async function save() {
    busy = true;
    await act(() => api('/api/v1/tracking/settings', { method: 'PUT', body: JSON.stringify(form) }), 'Tarif insentif disimpan. Hitung ulang payroll draft supaya tarif baru dipakai.', 'Gagal menyimpan tarif insentif.');
    busy = false;
  }
</script>

{#if error}<p class="mt-6 text-center text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>
{:else if !form}<p class="mt-6 text-sm text-muted">Memuat…</p>
{:else}
  <form class="card mt-4 max-w-2xl space-y-4 p-5" onsubmit={(e) => { e.preventDefault(); save(); }}>
    <div><h2 class="font-semibold">Insentif lapangan</h2><p class="text-sm text-slate-500">Masuk payroll bulanan sebagai pendapatan INS, dari jarak tempuh dan jumlah kunjungan di bulan itu. Isi 0 bila tidak dipakai.</p></div>
    <div class="grid gap-3 sm:grid-cols-2">
      <div><label class="label" for="ts-km">Tarif per km (Rp)</label><MoneyInput class="input" id="ts-km" bind:value={form.incentive_per_km} disabled={!canEdit} /></div>
      <div><label class="label" for="ts-visit">Tarif per kunjungan (Rp)</label><MoneyInput class="input" id="ts-visit" bind:value={form.incentive_per_visit} disabled={!canEdit} /></div>
    </div>
    <p class="rounded-lg bg-slate-50 px-3 py-2 text-sm text-slate-600">Contoh: 10 km dan 3 kunjungan = <b class="tabular-nums">{rp(10 * (form.incentive_per_km || 0) + 3 * (form.incentive_per_visit || 0))}</b></p>
    {#if canEdit}<div class="flex justify-end"><button class="btn btn-primary" disabled={busy}>Simpan</button></div>{/if}
  </form>
{/if}
