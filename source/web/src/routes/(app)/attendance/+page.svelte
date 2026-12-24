<script lang="ts">
  import { onMount } from 'svelte';
  import { errText } from '#lib/act';
  import { api } from '#lib/api';
  import { wibToday, type CorrectionSeed } from '#lib/attendance';
  import AttendanceCorrections, { type Correction } from '#lib/AttendanceCorrections.svelte';
  import AttendanceDaily from '#lib/AttendanceDaily.svelte';
  import AttendanceImportExport from '#lib/AttendanceImportExport.svelte';
  import AttendanceLog from '#lib/AttendanceLog.svelte';
  import AttendanceMonthly from '#lib/AttendanceMonthly.svelte';
  import AttendanceSettings, { type Settings } from '#lib/AttendanceSettings.svelte';
  import { auth } from '#lib/auth.svelte';
  import RemoteWork from '#lib/RemoteWork.svelte';

  type Tab = 'daily' | 'monthly' | 'corrections' | 'remote' | 'log' | 'transfer' | 'settings';
  const today = wibToday();
  let tab = $state<Tab>('daily');
  let date = $state(today);
  let month = $state(today.slice(0, 7));
  let department = $state('');
  let from = $state(`${today.slice(0, 8)}01`);
  let to = $state(today);
  let corrections = $state<Correction[]>([]);
  let settings = $state<Settings | null>(null);
  let seed = $state<CorrectionSeed | null>(null);
  let version = $state(0); // naik = laporan dimuat ulang setelah presensi berubah
  let error = $state('');

  const canView = $derived(auth.can('attendance', 'view'));
  const canEdit = $derived(auth.can('attendance', 'edit'));
  const canApprove = $derived(auth.can('attendance', 'approve'));
  const pending = $derived(corrections.filter((c) => c.status === 'pending').length);
  const tabs = $derived([
    { id: 'daily', label: 'Harian' }, { id: 'monthly', label: 'Bulanan' }, { id: 'corrections', label: 'Koreksi' }, { id: 'remote', label: 'WFH / WFA' },
    { id: 'log', label: 'Catatan presensi' }, { id: 'transfer', label: canEdit ? 'Impor & ekspor' : 'Ekspor' }, ...(canEdit ? [{ id: 'settings', label: 'Pengaturan' }] : [])
  ] as { id: Tab; label: string }[]);

  async function load() {
    error = '';
    try {
      const [c, s] = await Promise.all([api<{ items: Correction[] }>('/api/v1/attendance-corrections'), api<Settings>('/api/v1/attendance-settings')]);
      corrections = c.items;
      settings = s;
    } catch (err) {
      error = errText(err, 'Gagal memuat koreksi dan pengaturan presensi.');
    }
  }
  const reload = async () => { version++; await load(); };
  onMount(() => { if (canView) load(); });
</script>

<div>
  <h1 class="text-xl font-semibold">Rekap Kehadiran</h1>
  <p class="text-sm text-slate-500">Laporan harian dan bulanan, koreksi, serta aturan presensi.</p>
</div>

{#if !canView}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat kehadiran.</p>
{:else}
  <div class="tabs-bar mt-3">
    {#each tabs as t (t.id)}
      <button class="tab {tab === t.id ? 'active' : ''}" onclick={() => (tab = t.id)}><span data-noicon>{t.label}</span>{#if t.id === 'corrections' && pending}<span class="badge badge-warning" title="Menunggu persetujuan">{pending}</span>{/if}</button>
    {/each}
  </div>
  {#if error}<p class="mt-4 text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>{/if}

  {#key version}
    {#if tab === 'daily'}
      <AttendanceDaily bind:date bind:department {canEdit} oncorrect={(c) => (seed = c)} />
    {:else if tab === 'monthly'}
      <AttendanceMonthly bind:month bind:department {canEdit} onday={(d) => { date = d; tab = 'daily'; }} oncorrect={(c) => (seed = c)} />
    {:else if tab === 'log'}
      <AttendanceLog bind:from bind:to threshold={settings?.face_threshold ?? 0.363} />
    {/if}
  {/key}
  <AttendanceCorrections visible={tab === 'corrections'} items={corrections} bind:seed {canEdit} {canApprove} onchanged={reload} />
  {#if tab === 'remote'}
    <RemoteWork {canEdit} {canApprove} />
  {:else if tab === 'transfer'}
    <div class="mt-4 flex flex-wrap items-end gap-3">
      <div><label class="label" for="at-from">Ekspor dari</label><input class="input" id="at-from" type="date" bind:value={from} /></div>
      <div><label class="label" for="at-to">Sampai</label><input class="input" id="at-to" type="date" bind:value={to} /></div>
      <p class="pb-2 text-xs text-slate-500">Maksimal 93 hari. Rekap bulanan per karyawan ada di tab Bulanan.</p>
    </div>
    <AttendanceImportExport {from} {to} onImported={reload} />
  {:else if tab === 'settings' && settings}
    <AttendanceSettings bind:settings />
  {/if}
{/if}
