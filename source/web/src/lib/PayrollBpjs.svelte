<script lang="ts">
  // Parameter iuran BPJS perusahaan.
  import { onMount } from 'svelte';
  import { act, errText } from '#lib/act';
  import { api } from '#lib/api';
  import MoneyInput from '#lib/MoneyInput.svelte';

  let { canEdit }: { canEdit: boolean } = $props();
  type Settings = { jkk_rate: number; kes_wage_cap: number; jp_wage_cap: number; min_wage: number; jp_max_age: number };
  let form = $state<Settings | null>(null);
  let error = $state('');
  let busy = $state(false);

  async function load() {
    error = '';
    try { form = await api<Settings>('/api/v1/payroll/bpjs-settings'); } catch (err) { error = errText(err, 'Gagal memuat parameter BPJS.'); }
  }
  onMount(load);
  async function save() {
    busy = true;
    await act(async () => { form = await api<Settings>('/api/v1/payroll/bpjs-settings', { method: 'PUT', body: JSON.stringify(form) }); }, 'Parameter BPJS disimpan. Hitung ulang draft payroll agar terpakai.', 'Gagal menyimpan parameter BPJS.');
    busy = false;
  }
</script>

{#if error}<p class="text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>
{:else if !form}<p class="text-sm text-muted">Memuat…</p>
{:else}
  <form class="card" onsubmit={(e) => { e.preventDefault(); save(); }}>
    <div class="border-b border-slate-200 p-4"><h2 class="font-semibold">Iuran BPJS</h2><p class="text-sm text-slate-500">Dihitung dari gaji pokok dan tunjangan tetap, untuk karyawan yang nomor BPJS-nya terisi.</p></div>
    <fieldset class="grid items-start gap-4 p-4 sm:grid-cols-2 lg:grid-cols-3" disabled={!canEdit}>
      <div><label class="label" for="bpjs-jkk">Tarif JKK</label><select class="input" id="bpjs-jkk" bind:value={form.jkk_rate}>{#each [0.24, 0.54, 0.89, 1.27, 1.74] as r (r)}<option value={r}>{r.toLocaleString('id-ID')}%</option>{/each}</select></div>
      <div><label class="label" for="bpjs-kes">Batas upah Kesehatan</label><MoneyInput class="input" id="bpjs-kes" bind:value={form.kes_wage_cap} /></div>
      <div><label class="label" for="bpjs-jp">Batas upah Jaminan Pensiun</label><MoneyInput class="input" id="bpjs-jp" bind:value={form.jp_wage_cap} /><p class="mt-1 text-xs text-slate-500">Berubah setiap Maret.</p></div>
      <div><label class="label" for="bpjs-umk">UMK</label><MoneyInput class="input" id="bpjs-umk" bind:value={form.min_wage} /><p class="mt-1 text-xs text-slate-500">Dasar upah terendah. 0 = tidak diatur.</p></div>
      <div><label class="label" for="bpjs-age">Usia pensiun JP</label><input class="input" id="bpjs-age" type="number" min="56" max="65" bind:value={form.jp_max_age} required /><p class="mt-1 text-xs text-slate-500">JP berhenti diiur mulai usia ini.</p></div>
    </fieldset>
    <table class="w-full border-t border-slate-200 text-sm" data-nofilter>
      <thead><tr><th class="text-left">Program</th><th class="!text-right">Karyawan</th><th class="!text-right">Perusahaan</th></tr></thead>
      <tbody>{#each [['Kesehatan', '1%', '4%'], ['Jaminan Hari Tua (JHT)', '2%', '3,7%'], ['Jaminan Pensiun (JP)', '1%', '2%'], ['Jaminan Kematian (JKM)', '—', '0,3%'], ['Jaminan Kecelakaan Kerja (JKK)', '—', `${form.jkk_rate.toLocaleString('id-ID')}%`]] as [a, b, c] (a)}<tr><td>{a}</td><td class="text-right tabular-nums">{b}</td><td class="text-right tabular-nums">{c}</td></tr>{/each}</tbody>
    </table>
    <div class="flex flex-wrap items-center justify-between gap-3 border-t border-slate-200 p-4"><p class="text-xs text-slate-500">JKP dibiayai pemerintah dan rekomposisi JKK/JKM, jadi tidak memotong gaji.</p>{#if canEdit}<button class="btn btn-primary" disabled={busy}>Simpan parameter</button>{/if}</div>
  </form>
{/if}
