<script lang="ts">
  import { auth } from '#lib/auth.svelte';
  import ReimbursementList from '#lib/ReimbursementList.svelte';
  import ReportA1 from '#lib/ReportA1.svelte';
  import ReportCost from '#lib/ReportCost.svelte';
  import ReportTable from '#lib/ReportTable.svelte';
  import { reports } from '#lib/reports';

  // Reimbursement punya izin sendiri: peran bisa hanya mengurus tab itu tanpa izin laporan.
  const canReports = $derived(auth.can('reports', 'view'));
  const canReimb = $derived(auth.can('reimbursements', 'view'));
  const tabs = $derived([
    ...(canReports ? [
      { id: 'cost', label: 'Ringkasan', views: ['cost', 'summary', 'departments'] }, { id: 'tax', label: 'Pajak penghasilan', views: ['pph21', 'pph21-withholders'] },
      { id: 'a1', label: 'Bukti potong 1721-A1', views: [] }, { id: 'bpjs', label: 'BPJS', views: ['bpjs'] }, { id: 'extra', label: 'Lembur & kasbon', views: ['overtime', 'cash-advances'] }
    ] : []),
    ...(canReports || canReimb ? [{ id: 'reimb', label: 'Reimbursement', views: [...(canReimb ? ['requests'] : []), ...(canReports ? ['reimbursements'] : [])] }] : [])
  ]);
  const thisYear = Number(new Date().toLocaleDateString('sv-SE', { timeZone: 'Asia/Jakarta' }).slice(0, 4));
  let year = $state(String(thisYear));
  let picked = $state('');
  let pickedView = $state('');
  const tab = $derived(tabs.find((t) => t.id === picked) ?? tabs[0]);
  const view = $derived(tab?.views.includes(pickedView) ? pickedView : tab?.views[0]);
</script>

<div class="flex flex-wrap items-end justify-between gap-3">
  <div>
    <h1 class="text-xl font-semibold">Laporan Payroll & 1721-A1</h1>
    <p class="text-sm text-slate-500">Dihitung dari payroll yang sudah final. Draft dan payroll batal tidak ikut.</p>
  </div>
  {#if tab}<div class="w-32"><label class="label" for="rp-year">Tahun pajak</label><select class="input" id="rp-year" bind:value={year}>{#each Array.from({ length: 6 }, (_, i) => String(thisYear - i)) as y (y)}<option value={y}>{y}</option>{/each}</select></div>{/if}
</div>

{#if !tab}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat laporan payroll atau reimbursement.</p>
{:else}
  <div class="tabs-bar mt-3">
    {#each tabs as t (t.id)}<button class="tab {tab.id === t.id ? 'active' : ''}" onclick={() => (picked = t.id)}><span data-noicon>{t.label}</span></button>{/each}
  </div>
  {#key year}
    {#if tab.id === 'a1'}<ReportA1 {year} canIssue={auth.can('reports', 'approve')} />
    {:else}
      {#if tab.id === 'cost'}<ReportCost {year} />{/if}
      <section class="card mt-4 overflow-hidden">
        {#if tab.views.length > 1}
          <div class="flex gap-1 overflow-x-auto border-b border-slate-200 p-2" role="group" aria-label="Pilih laporan">
            {#each tab.views as v (v)}<button data-noicon class="whitespace-nowrap rounded-lg px-3 py-1.5 text-sm !normal-case {view === v ? 'bg-primary-100 font-medium text-primary-900' : 'hover:bg-slate-100'}" aria-pressed={view === v} onclick={() => (pickedView = v)}>{v === 'requests' ? 'Pengajuan' : reports[v].label}</button>{/each}
          </div>
        {/if}
        {#if view === 'requests'}<ReimbursementList canCreate={auth.can('reimbursements', 'create')} canApprove={auth.can('reimbursements', 'approve')} />
        {:else if view}{#key view}<ReportTable def={reports[view]} {year} />{/key}{/if}
      </section>
    {/if}
  {/key}
{/if}
