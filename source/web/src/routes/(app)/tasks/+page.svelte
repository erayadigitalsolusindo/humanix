<script lang="ts">
  import { onMount } from 'svelte';
  import { act, errText } from '#lib/act';
  import { api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import ClientList from '#lib/ClientList.svelte';
  import { activeEmployees, type EmployeeOption } from '#lib/employee';
  import TaskBoard from '#lib/TaskBoard.svelte';
  import type { Client, Task, TimeEntry } from '#lib/tasks';
  import { clock, day, duration } from '#lib/tracking';

  let tab = $state<'tasks' | 'clients' | 'time'>('tasks');
  let clients = $state.raw<Client[]>([]);
  let tasks = $state.raw<Task[]>([]);
  let employees = $state.raw<EmployeeOption[]>([]);
  let entries = $state.raw<TimeEntry[]>([]);
  let loading = $state(true);
  let error = $state('');
  let busy = $state(false);
  let clientFilter = $state('');
  let newTask = $state(false);
  let newClient = $state(false);
  let newTimer = $state(false);
  let timer = $state({ task: '', note: '' });

  const canView = $derived(auth.can('tasks', 'view'));
  const canEdit = $derived(auth.can('tasks', 'edit'));
  const canTimeView = $derived(auth.can('attendance', 'view'));
  // Timer dicatat atas nama karyawan milik akun ini, jadi akun yang belum terhubung tidak bisa memakainya.
  const canTime = $derived(auth.can('attendance', 'create') && !!auth.employee);
  const running = $derived(entries.filter((e) => !e.ended_at && e.employee_id === auth.employee?.id));
  const open = $derived(tasks.filter((t) => t.status !== 'done').length);
  const modal = (el: HTMLDialogElement) => el.showModal();

  async function load() {
    error = '';
    try {
      const [c, t, e] = await Promise.all([
        api<{ items: Client[] }>('/api/v1/clients'), api<{ items: Task[] }>('/api/v1/tasks'),
        canTimeView ? api<{ items: TimeEntry[] }>('/api/v1/time-entries').catch(() => ({ items: [] })) : { items: [] } // akun tanpa data karyawan ditolak server
      ]);
      clients = c.items;
      tasks = t.items;
      entries = e.items;
    } catch (err) {
      error = errText(err, 'Gagal memuat klien dan tugas.');
    } finally {
      loading = false;
    }
  }
  onMount(() => {
    if (!canView) return;
    load();
    auth.loadEmployee().catch(() => undefined);
    if (canEdit && auth.can('employees', 'view')) activeEmployees().then((l) => (employees = l), () => undefined); // tanpa daftar ini penanggung jawab lama tetap tersimpan
  });

  async function start(body: { task: string; note: string; task_id?: string }) {
    busy = true;
    if (await act(() => api('/api/v1/time-entries', { method: 'POST', body: JSON.stringify(body) }), 'Timer dimulai.', 'Gagal memulai timer.')) { newTimer = false; timer = { task: '', note: '' }; await load(); }
    busy = false;
  }
  async function stop(e: TimeEntry) {
    busy = true;
    if (await act(() => api(`/api/v1/time-entries/${e.id}/stop`, { method: 'POST' }), 'Timer dihentikan.', 'Gagal menghentikan timer.')) await load();
    busy = false;
  }
</script>

<div class="flex flex-wrap items-end justify-between gap-3">
  <div>
    <h1 class="text-xl font-semibold">Klien & Tugas</h1>
    <p class="text-sm text-slate-500">Bagi tugas ke karyawan, pantau tenggatnya, dan catat waktu pengerjaannya.</p>
  </div>
  {#if canView && !loading && !error}
    {#if tab === 'tasks' && canEdit}<button class="btn btn-primary" onclick={() => (newTask = true)}>Tambah tugas</button>
    {:else if tab === 'clients' && canEdit}<button class="btn btn-primary" onclick={() => (newClient = true)}>Tambah klien</button>
    {:else if tab === 'time' && canTime}<button class="btn btn-primary" data-noicon onclick={() => (newTimer = true)}>Mulai timer</button>{/if}
  {/if}
</div>

{#if !canView}<p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat klien dan tugas.</p>
{:else if error}<p class="mt-6 text-center text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>
{:else if loading}<p class="mt-6 text-sm text-muted">Memuat…</p>
{:else}
  {#each running as e (e.id)}
    <div class="card mt-4 flex flex-wrap items-center justify-between gap-3 !border-primary-300 px-4 py-3 text-sm">
      <p><i class="icon-timer mr-2 text-primary-700" aria-hidden="true"></i><b>{e.task}</b> sedang dicatat sejak {clock(e.started_at)}</p>
      <button class="btn btn-outline btn-sm" data-noicon disabled={busy} onclick={() => stop(e)}>Hentikan timer</button>
    </div>
  {/each}
  <div class="tabs-bar mt-3">
    <button class="tab {tab === 'tasks' ? 'active' : ''}" onclick={() => (tab = 'tasks')}><span data-noicon>Tugas ({open})</span></button>
    <button class="tab {tab === 'clients' ? 'active' : ''}" onclick={() => (tab = 'clients')}><span data-noicon>Klien ({clients.filter((c) => c.is_active).length})</span></button>
    {#if canTimeView}<button class="tab {tab === 'time' ? 'active' : ''}" onclick={() => (tab = 'time')}><span data-noicon>Waktu kerja</span></button>{/if}
  </div>
  {#if tab === 'tasks'}
    <TaskBoard {tasks} {clients} {employees} {canEdit} {canTime} bind:client={clientFilter} bind:creating={newTask} onchanged={load} ontimer={(t) => start({ task: '', note: '', task_id: t.id })} />
  {:else if tab === 'clients'}
    <ClientList {clients} {canEdit} bind:creating={newClient} onchanged={load} ontasks={(id) => { clientFilter = id; tab = 'tasks'; }} />
  {:else}
    <div class="table-wrap mt-4">
      <table class="table">
        <thead><tr><th>Karyawan</th><th>Pekerjaan</th><th>Tanggal</th><th>Waktu</th><th class="!text-right">Durasi</th></tr></thead>
        <tbody>
          {#each entries as e (e.id)}
            <tr><td class="font-medium">{e.employee_name ?? '—'}</td><td class="!whitespace-normal">{e.task}{#if e.note}<p class="text-xs text-slate-500">{e.note}</p>{/if}</td><td>{day(e.started_at)}</td><td class="tabular-nums">{clock(e.started_at)} – {e.ended_at ? clock(e.ended_at) : 'sekarang'}</td>
              <td class="text-right tabular-nums">{#if e.ended_at}{duration(e.minutes)}{:else}<span class="badge badge-success">Berjalan</span>{/if}</td></tr>
          {:else}<tr><td colspan="5" class="!whitespace-normal !py-12 text-center text-slate-500">Belum ada waktu kerja tercatat. Mulai timer dari kartu tugas atau dari aplikasi mobile.</td></tr>{/each}
        </tbody>
      </table>
    </div>
    <p class="mt-2 text-xs text-slate-500">100 catatan terbaru. Timer hanya bisa dihentikan oleh karyawan yang memulainya.</p>
  {/if}
{/if}

{#if newTimer}
  <dialog {@attach modal} aria-labelledby="tm-title" class="m-auto w-[min(94vw,26rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => (newTimer = false)}>
    <form class="space-y-4 p-5" onsubmit={(e) => { e.preventDefault(); start(timer); }}>
      <div><h2 id="tm-title" class="font-semibold">Mulai timer</h2><p class="text-sm text-slate-500">Untuk pekerjaan di luar daftar tugas. Untuk tugas, mulai timer dari kartunya.</p></div>
      <div><label class="label" for="tm-task">Pekerjaan</label><input class="input" id="tm-task" maxlength="200" bind:value={timer.task} required /></div>
      <div><label class="label" for="tm-note">Catatan</label><input class="input" id="tm-note" bind:value={timer.note} /></div>
      <div class="flex justify-end gap-2"><button type="button" class="btn btn-outline" onclick={() => (newTimer = false)}>Batal</button><button class="btn btn-primary" data-noicon disabled={busy}>Mulai</button></div>
    </form>
  </dialog>
{/if}
