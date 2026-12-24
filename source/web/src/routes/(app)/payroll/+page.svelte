<script lang="ts">
  import { onMount } from 'svelte';
  import { errText } from '#lib/act';
  import { api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import HonorariumCard from '#lib/HonorariumCard.svelte';
  import type { Component } from '#lib/payroll';
  import PayrollBpjs from '#lib/PayrollBpjs.svelte';
  import PayrollComponents from '#lib/PayrollComponents.svelte';
  import PayrollRequests from '#lib/PayrollRequests.svelte';
  import PayrollRuns from '#lib/PayrollRuns.svelte';
  import PayrollSalaries from '#lib/PayrollSalaries.svelte';
  import PayslipLayoutCard from '#lib/PayslipLayoutCard.svelte';

  // Lembur & kasbon punya izin sendiri: peran bisa hanya mengurus tab itu tanpa izin payroll.
  const all = [
    { id: 'runs', label: 'Proses gaji', perm: 'payroll' }, { id: 'salary', label: 'Gaji karyawan', perm: 'payroll' },
    { id: 'overtime', label: 'Lembur', perm: 'overtime' }, { id: 'advances', label: 'Kasbon', perm: 'cash_advances' },
    { id: 'honor', label: 'Honorarium', perm: 'payroll' }, { id: 'settings', label: 'Pengaturan', perm: 'payroll' }
  ];
  const sections = [['components', 'Komponen gaji'], ['bpjs', 'BPJS'], ['slip', 'Tampilan slip']] as const;
  const tabs = $derived(all.filter((t) => auth.can(t.perm, 'view')));
  let picked = $state('');
  const tab = $derived(tabs.some((t) => t.id === picked) ? picked : tabs[0]?.id);
  let section = $state<(typeof sections)[number][0]>('components');
  let components = $state<Component[] | null>(null);
  let error = $state('');

  const canCreate = $derived(auth.can('payroll', 'create'));
  const canEdit = $derived(auth.can('payroll', 'edit'));
  const canApprove = $derived(auth.can('payroll', 'approve'));

  async function load() {
    error = '';
    try { components = (await api<{ items: Component[] }>('/api/v1/payroll-components')).items; } catch (err) { error = errText(err, 'Gagal memuat komponen gaji.'); }
  }
  onMount(() => { if (auth.can('payroll', 'view')) load(); });
</script>

<div>
  <h1 class="text-xl font-semibold">Payroll</h1>
  <p class="text-sm text-slate-500">Hitung gaji dari kehadiran, lembur, kasbon, BPJS, dan pajak, lalu terbitkan slip.{#if auth.iasOn}{' '}Akun jurnal diatur di <a class="text-primary-900 underline" href="/settings/ias#ias-mapping">Integrasi IAS</a>.{/if}</p>
</div>

{#if !tabs.length}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat data payroll, lembur, atau kasbon.</p>
{:else}
  <div class="tabs-bar mt-3">
    {#each tabs as t (t.id)}<button class="tab {tab === t.id ? 'active' : ''}" onclick={() => (picked = t.id)}><span data-noicon>{t.label}</span></button>{/each}
  </div>
  {#if error}<p class="mt-4 text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>{/if}

  {#if tab === 'runs'}<PayrollRuns {canCreate} {canEdit} {canApprove} />
  {:else if tab === 'salary'}{#if components}<PayrollSalaries {components} {canEdit} />{/if}
  {:else if tab === 'overtime'}<PayrollRequests kind="overtime" canCreate={auth.can('overtime', 'create')} canApprove={auth.can('overtime', 'approve')} />
  {:else if tab === 'advances'}<PayrollRequests kind="advance" canCreate={auth.can('cash_advances', 'create')} canApprove={auth.can('cash_advances', 'approve')} />
  {:else if tab === 'honor'}<HonorariumCard {canCreate} {canEdit} {canApprove} />
  {:else}
    <div class="mt-4 grid items-start gap-4 lg:grid-cols-[13rem_1fr]">
      <nav class="card flex gap-1 overflow-x-auto p-2 lg:flex-col" aria-label="Pengaturan payroll">
        {#each sections as [k, label] (k)}<button data-noicon class="whitespace-nowrap rounded-lg px-3 py-2 text-left text-sm {section === k ? 'bg-primary-100 font-medium text-primary-900' : 'hover:bg-slate-100'}" aria-current={section === k ? 'page' : undefined} onclick={() => (section = k)}>{label}</button>{/each}
      </nav>
      <div class="min-w-0">
        {#if section === 'components'}{#if components}<PayrollComponents items={components} {canEdit} onsaved={load} />{/if}
        {:else if section === 'bpjs'}<PayrollBpjs {canEdit} />
        {:else}<PayslipLayoutCard {canEdit} />{/if}
      </div>
    </div>
  {/if}
{/if}
