<script lang="ts">
  // Daftar proses gaji: tren, proses yang belum selesai, dan riwayat periode.
  import { onMount } from 'svelte';
  import { errText } from '#lib/act';
  import { notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import { iasLabels, periodLabel, rp, rpShort, runStatuses, runStep, runTypes, trend, type Run } from '#lib/payroll';
  import PayrollRun from '#lib/PayrollRun.svelte';

  let { canCreate, canEdit, canApprove }: { canCreate: boolean; canEdit: boolean; canApprove: boolean } = $props();
  let runs = $state<Run[]>([]);
  let loading = $state(true);
  let error = $state('');
  let openId = $state<string | null>(null);
  let year = $state('');
  let creating = $state(false);
  let form = $state({ period: new Date().toLocaleDateString('sv-SE', { timeZone: 'Asia/Jakarta' }).slice(0, 7), run_type: 'monthly' });
  let formError = $state('');
  let busy = $state(false);

  const modal = (el: HTMLDialogElement) => el.showModal();
  const bars = $derived(trend(runs));
  const last = $derived(bars.at(-1));
  const before = $derived(bars.at(-2));
  const max = $derived(Math.max(1, ...bars.map((r) => r.net_total)));
  const drafts = $derived(runs.filter((r) => r.status === 'draft'));
  const years = $derived([...new Set(runs.map((r) => r.period.slice(0, 4)))]);
  const rows = $derived(runs.filter((r) => !year || r.period.startsWith(year)));

  async function load() {
    error = '';
    try {
      runs = (await api<{ items: Run[] }>('/api/v1/payroll-runs')).items;
    } catch (err) {
      error = errText(err, 'Gagal memuat periode payroll.');
    } finally {
      loading = false;
    }
  }
  onMount(load);

  async function create() {
    busy = true;
    formError = '';
    try {
      const r = await api<Run>('/api/v1/payroll-runs', { method: 'POST', body: JSON.stringify(form) });
      notify('success', `${runTypes[r.run_type]} ${periodLabel(r.period)} dibuat.`);
      creating = false;
      openId = r.id;
      load();
    } catch (err) {
      formError = errText(err, 'Gagal membuat periode payroll.');
    } finally {
      busy = false;
    }
  }
</script>

{#if openId}
  {#key openId}
    <PayrollRun id={openId} {canEdit} {canApprove} onback={() => { openId = null; load(); }} onopen={(id) => (openId = id)} />
  {/key}
{:else if error}
  <p class="mt-6 text-center text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>
{:else if loading}<p class="mt-6 text-sm text-muted">Memuat…</p>
{:else}
  {#each drafts as r (r.id)}
    <div class="card mt-4 flex flex-wrap items-center justify-between gap-3 !border-primary-300 p-4">
      <div class="flex items-center gap-3"><span class="grid h-10 w-10 place-items-center rounded-xl bg-primary-100 text-lg text-primary-900"><i class="icon-calculator" aria-hidden="true"></i></span>
        <div><p class="font-semibold">{runTypes[r.run_type]} {periodLabel(r.period)}</p><p class="text-sm text-slate-500">{runStep(r) ? `Sudah dihitung untuk ${r.item_count ?? 0} karyawan, bersih ${rp(r.net_total)}. Belum final.` : 'Belum dihitung.'}</p></div></div>
      <button class="btn btn-primary" data-noicon onclick={() => (openId = r.id)}>Lanjutkan</button>
    </div>
  {/each}

  {#if last}
    <div class="mt-4 grid gap-4 {bars.length > 1 ? 'lg:grid-cols-[1fr_1.4fr]' : ''}">
      <div class="card grid grid-cols-2 content-between gap-4 p-5">
        <div class="col-span-2"><p class="text-sm text-slate-500">Gaji bersih {periodLabel(last.period)}</p><p class="mt-1 text-3xl font-semibold tabular-nums">{rp(last.net_total)}</p>
          {#if before}{@const d = last.net_total - before.net_total}<p class="mt-1 text-sm text-slate-500">{d === 0 ? 'Sama dengan' : `${d > 0 ? 'Naik' : 'Turun'} ${rp(Math.abs(d))} dari`} {periodLabel(before.period)}</p>{/if}</div>
        <div><p class="text-xs text-slate-500">Bruto</p><p class="font-medium tabular-nums">{rp(last.gross_total)}</p></div>
        <div><p class="text-xs text-slate-500">Karyawan</p><p class="font-medium tabular-nums">{last.item_count ?? 0}</p></div>
        <div><p class="text-xs text-slate-500">PPh dipotong</p><p class="font-medium tabular-nums">{rp(last.pph_total)}</p></div>
        <div><p class="text-xs text-slate-500">Potongan lain</p><p class="font-medium tabular-nums">{rp(last.deduction_total)}</p></div>
      </div>
      {#if bars.length > 1}<div class="card p-5">
        <h2 class="text-sm font-semibold">Gaji bersih per bulan</h2>
        <ul class="mt-3 flex h-40 items-stretch gap-3">
          {#each bars as r (r.id)}
            <li class="!mb-0 flex min-w-0 max-w-28 flex-1"><button data-noicon class="flex w-full flex-col items-center gap-1 rounded-lg text-xs !normal-case hover:bg-slate-50" title="{periodLabel(r.period)}: bersih {rp(r.net_total)}, bruto {rp(r.gross_total)}, {r.item_count} karyawan" onclick={() => (openId = r.id)}>
              <span class="flex w-full flex-1 flex-col items-center justify-end gap-1"><span class="font-medium tabular-nums">{rpShort(r.net_total)}</span><span class="w-full max-w-6 rounded-t bg-primary-600" style="height:{(r.net_total / max) * 78}%"></span></span>
              <span class="text-slate-500">{periodLabel(r.period, 'short')}</span></button></li>
          {/each}
        </ul>
      </div>{/if}
    </div>
  {/if}

  <section class="card mt-4 overflow-hidden">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 p-3">
      <h2 class="pl-1 font-semibold">Riwayat proses gaji</h2>
      <div class="flex gap-2">
        <select class="input !w-auto" aria-label="Tahun" bind:value={year}><option value="">Semua tahun</option>{#each years as y (y)}<option value={y}>{y}</option>{/each}</select>
        {#if canCreate}<button class="btn btn-primary" onclick={() => { formError = ''; creating = true; }}>Buat proses gaji</button>{/if}
      </div>
    </div>
    <div class="overflow-x-auto">
      <table class="table" data-nofilter>
        <thead><tr><th>Periode</th><th>Status</th><th class="!text-right">Karyawan</th><th class="!text-right">Bruto</th><th class="!text-right">Potongan</th><th class="!text-right">PPh</th><th class="!text-right">Bersih</th>{#if auth.iasOn}<th>Jurnal IAS</th>{/if}<th><span class="sr-only">Aksi</span></th></tr></thead>
        <tbody>
          {#each rows as r (r.id)}
            <tr class={r.status === 'cancelled' ? 'text-slate-500' : ''}>
              <td><p class="py-0.5 font-medium">{periodLabel(r.period)}</p><p class="text-xs text-slate-500">{runTypes[r.run_type]}, {r.run_no}{r.corrects_run_id ? ' (koreksi)' : ''}</p></td>
              <td><span class="badge {runStatuses[r.status][1]}">{runStatuses[r.status][0]}</span>{#if r.cancel_reason}<p class="max-w-48 truncate text-xs text-slate-500" title={r.cancel_reason}>{r.cancel_reason}</p>{/if}</td>
              <td class="text-right tabular-nums">{r.item_count ?? 0}</td>
              {#each [r.gross_total, r.deduction_total, r.pph_total] as n, i (i)}<td class="text-right tabular-nums">{rp(n)}</td>{/each}
              <td class="text-right font-semibold tabular-nums">{rp(r.net_total)}</td>
              {#if auth.iasOn}<td>{#if r.status === 'cancelled' && r.reversal_ias_status !== 'none'}<span class="badge {r.reversal_ias_status === 'failed' ? 'badge-danger' : 'badge-neutral'}">Jurnal balik: {iasLabels[r.reversal_ias_status]?.toLowerCase()}</span>
                {:else if r.status !== 'draft'}<span class="badge {r.ias_status === 'posted' ? 'badge-success' : r.ias_status === 'failed' ? 'badge-danger' : 'badge-neutral'}">{iasLabels[r.ias_status] ?? r.ias_status}</span>{/if}</td>{/if}
              <td class="w-px text-right"><button class="btn btn-outline btn-sm" data-noicon aria-label="Rincian {runTypes[r.run_type]} {periodLabel(r.period)} {r.run_no}" onclick={() => (openId = r.id)}>Rincian</button></td>
            </tr>
          {:else}<tr><td colspan="9" class="!py-12 text-center text-slate-500">Belum ada proses gaji. Isi gaji di tab Gaji Karyawan, lalu buat proses gaji pertama.</td></tr>{/each}
        </tbody>
      </table>
    </div>
  </section>
{/if}

{#if creating}
  <dialog {@attach modal} aria-labelledby="pn-title" class="m-auto w-[min(94vw,26rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => (creating = false)}>
    <form class="space-y-4 p-5" onsubmit={(e) => { e.preventDefault(); create(); }}>
      <h2 id="pn-title" class="font-semibold">Buat proses gaji</h2>
      {#if formError}<p class="rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert">{formError}</p>{/if}
      <div><label class="label" for="pn-type">Jenis</label><select class="input" id="pn-type" bind:value={form.run_type}><option value="monthly">Gaji bulanan</option><option value="thr">THR</option><option value="extra">Slip tambahan (bonus, rapel, sisa cuti)</option></select></div>
      <div><label class="label" for="pn-period">Periode</label><input class="input" id="pn-period" type="month" bind:value={form.period} required /></div>
      <div class="flex justify-end gap-2"><button type="button" class="btn btn-outline" onclick={() => (creating = false)}>Batal</button><button class="btn btn-primary" data-noicon disabled={busy}>Buat</button></div>
    </form>
  </dialog>
{/if}
