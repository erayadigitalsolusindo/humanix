<script lang="ts">
  // Satu laporan: cari, saring bulan, baris total, dan ekspor. Kolomnya dari #lib/reports.ts.
  import { onMount } from 'svelte';
  import { act, errText } from '#lib/act';
  import { api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import { download } from '#lib/download';
  import { periodLabel } from '#lib/payroll';
  import { cell, matches, total, visibleColumns, type Report, type Row } from '#lib/reports';

  const PAGE = 50;
  let { def, year }: { def: Report; year: string } = $props();
  let items = $state.raw<Row[]>([]);
  let loading = $state(true);
  let error = $state('');
  let search = $state('');
  let month = $state('');
  let pageNo = $state(1);
  let busy = $state(false);

  const path = $derived(`/api/v1/payroll-reports/${def.id}?year=${year}`);
  const cols = $derived(visibleColumns(def.columns, items, auth.iasOn));
  const months = $derived(def.months ? [...new Set(items.map((r) => String(r.period)))].sort() : []);
  const rows = $derived(items.filter((r) => (!month || r.period === month) && matches(cols, r, search)));
  const pages = $derived(Math.max(1, Math.ceil(rows.length / PAGE)));
  const current = $derived(Math.min(pageNo, pages));

  async function load() {
    error = '';
    loading = true;
    try {
      items = (await api<{ items: Row[] }>(path)).items;
    } catch (err) {
      error = errText(err, 'Gagal memuat laporan.');
    } finally {
      loading = false;
    }
  }
  onMount(load); // induk memasang ulang komponen ini saat laporan atau tahun berganti

  async function save(format: string) {
    busy = true;
    await act(() => download(`${path}&format=${format}`, `${def.file}-${year}.${format}`), 'Laporan diunduh.', 'Gagal mengunduh laporan.');
    busy = false;
  }
</script>

<div class="flex flex-wrap items-center gap-2 border-b border-slate-200 p-3">
  <div class="relative min-w-52 flex-1"><i class="icon-search absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-400" aria-hidden="true"></i><input type="search" class="input !pl-8" placeholder="Cari di laporan ini…" aria-label="Cari di laporan ini" data-nofl bind:value={search} oninput={() => (pageNo = 1)} /></div>
  {#if months.length > 1}<select class="input !w-auto" aria-label="Bulan" bind:value={month} onchange={() => (pageNo = 1)}><option value="">Semua bulan</option>{#each months as m (m)}<option value={m}>{periodLabel(m)}</option>{/each}</select>{/if}
  <div class="flex items-center gap-1" role="group" aria-label="Unduh laporan setahun">
    <i class="icon-download mr-1 text-slate-500" aria-hidden="true"></i>
    {#each [['xlsx', 'Excel'], ['pdf', 'PDF'], ['csv', 'CSV']] as [f, label] (f)}<button class="btn btn-outline" data-noicon disabled={busy || !items.length} aria-label="Unduh {label}" onclick={() => save(f)}>{label}</button>{/each}
  </div>
</div>
{#if error}<p class="p-8 text-center text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>
{:else if loading}<p class="p-8 text-center text-sm text-slate-500">Memuat…</p>
{:else}
  <div class="overflow-x-auto">
    <table class="table" data-nofilter>
      <thead><tr>{#each cols as c (c.key)}<th class={c.type ? '!text-right' : ''}>{c.label}</th>{/each}</tr></thead>
      <tbody>
        {#each rows.slice((current - 1) * PAGE, current * PAGE) as r, i (i)}
          <tr>{#each cols as c, j (c.key)}{@const sub = c.sub?.(r)}<td class={c.type ? 'text-right tabular-nums' : j ? '' : 'font-medium'}>{cell(c, r)}{#if sub}<span class="block text-xs font-normal text-slate-500">{sub}</span>{/if}</td>{/each}</tr>
        {:else}<tr><td colspan={cols.length} class="!whitespace-normal !py-12 text-center text-slate-500">{items.length ? 'Tidak ada baris yang cocok.' : def.empty}</td></tr>{/each}
      </tbody>
      {#if rows.length > 1}
        <tfoot><tr class="border-t-2 border-slate-300 bg-slate-50 font-semibold">{#each cols as c, j (c.key)}<td class="whitespace-nowrap {c.type ? 'text-right tabular-nums' : ''}">{j ? total(c, rows) : `Total ${rows.length} baris`}</td>{/each}</tr></tfoot>
      {/if}
    </table>
  </div>
  <div class="flex flex-wrap items-center justify-between gap-2 border-t border-slate-200 px-3 py-2 text-xs text-slate-500">
    <span>Nilai dalam rupiah. {def.note ?? ''}</span>
    {#if pages > 1}<span class="flex items-center gap-2">Halaman {current} dari {pages}<button class="btn btn-outline btn-sm" disabled={current <= 1} onclick={() => (pageNo = current - 1)}>Sebelumnya</button><button class="btn btn-outline btn-sm" disabled={current >= pages} onclick={() => (pageNo = current + 1)}>Berikutnya</button></span>{/if}
  </div>
{/if}
