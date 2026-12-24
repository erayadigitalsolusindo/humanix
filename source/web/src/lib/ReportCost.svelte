<script lang="ts">
  // Angka utama setahun dan biaya tenaga kerja 12 bulan.
  import { onMount } from 'svelte';
  import { errText } from '#lib/act';
  import { api } from '#lib/api';
  import { periodLabel, rp, rpShort } from '#lib/payroll';

  type Cost = { period: string; items: number; gross: number; pph: number; pph26: number; net: number; bpjs_company: number };
  let { year }: { year: string } = $props();
  let items = $state.raw<Cost[]>([]);
  let error = $state('');

  const cost = (c: Cost) => c.gross + c.bpjs_company;
  const sum = (f: (c: Cost) => number) => items.reduce((n, c) => n + f(c), 0);
  const max = $derived(Math.max(1, ...items.map(cost)));
  const bars = $derived(Array.from({ length: 12 }, (_, i) => `${year}-${String(i + 1).padStart(2, '0')}`).map((p) => ({ p, c: items.find((x) => x.period === p) })));

  onMount(async () => {
    try { items = (await api<{ items: Cost[] }>(`/api/v1/payroll-reports/cost?year=${year}`)).items; } catch (err) { error = errText(err, 'Gagal memuat ringkasan biaya.'); }
  });
</script>

{#if error}<p class="mt-4 text-sm text-danger" role="alert">{error}</p>
{:else if items.length}
  <div class="mt-4 grid gap-4 lg:grid-cols-[1fr_1.6fr]">
    <div class="card grid grid-cols-2 content-between gap-4 p-5">
      <div class="col-span-2"><p class="text-sm text-slate-500">Biaya tenaga kerja {year}</p><p class="mt-1 text-3xl font-semibold tabular-nums">{rp(sum(cost))}</p><p class="mt-1 text-xs text-slate-500">Bruto ditambah BPJS yang dibayar perusahaan, {items.length} bulan</p></div>
      <div><p class="text-xs text-slate-500">Bruto</p><p class="font-medium tabular-nums">{rp(sum((c) => c.gross))}</p></div>
      <div><p class="text-xs text-slate-500">BPJS perusahaan</p><p class="font-medium tabular-nums">{rp(sum((c) => c.bpjs_company))}</p></div>
      <div><p class="text-xs text-slate-500">PPh dipotong</p><p class="font-medium tabular-nums">{rp(sum((c) => c.pph + c.pph26))}</p></div>
      <div><p class="text-xs text-slate-500">Dibayar ke karyawan</p><p class="font-medium tabular-nums">{rp(sum((c) => c.net))}</p></div>
    </div>
    <div class="card overflow-x-auto p-5">
      <h2 class="text-sm font-semibold">Biaya tenaga kerja per bulan</h2>
      <ul class="mt-3 flex h-44 min-w-[34rem] items-stretch gap-1.5">
        {#each bars as { p, c } (p)}
          <li class="!mb-0 flex min-w-0 flex-1 flex-col items-center gap-1 text-xs" title={c ? `${periodLabel(p)}: ${rp(cost(c))}, ${c.items} slip` : `${periodLabel(p)}: belum ada payroll final`}>
            <span class="flex w-full flex-1 flex-col items-center justify-end gap-1">{#if c}<span class="whitespace-nowrap text-[11px] font-medium tabular-nums">{rpShort(cost(c)).slice(3)}</span><span class="w-full max-w-7 rounded-t bg-primary-600" style="height:{(cost(c) / max) * 80}%"></span>{:else}<span class="h-px w-full max-w-7 bg-slate-300"></span>{/if}</span>
            <span class="text-slate-500">{periodLabel(p, 'short').split(' ')[0]}</span>
          </li>
        {/each}
      </ul>
    </div>
  </div>
{/if}
