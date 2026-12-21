<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import Icon from '#lib/Icon.svelte';

  type Client = { id: string; name: string; contact_name?: string; contact_email?: string; phone?: string; is_active: boolean };
  type Task = { id: string; client_id?: string; client_name?: string; title: string; description?: string; status: string; due_date?: string; assigned_employee_id?: string; assigned_name?: string };
  type Employee = { id: string; name: string };
  type TimeEntry = { id: string; employee_name?: string; task: string; note?: string; started_at: string; ended_at?: string; minutes?: number };

  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let message = $state('');

  let clients = $state<Client[]>([]);
  let tasks = $state<Task[]>([]);
  let employees = $state<Employee[]>([]);
  let timers = $state<TimeEntry[]>([]);

  let clientForm = $state({ name: '', contact_name: '', contact_email: '', phone: '' });
  let taskForm = $state({ client_id: '', title: '', description: '', status: 'todo', due_date: '', assigned_employee_id: '' });
  let timerForm = $state({ task_id: '', task: '', note: '' });

  const canView = $derived(auth.can('attendance', 'view'));
  const canEdit = $derived(auth.can('attendance', 'edit'));
  const statusLabel: Record<string, string> = { todo: 'Belum', in_progress: 'Dikerjakan', done: 'Selesai' };

  function fail(err: unknown, fallback: string): string {
    let msg = err instanceof ApiError ? err.message : fallback;
    if (err instanceof ApiError && err.details?.fields) {
      msg += ' ' + Object.entries(err.details.fields as Record<string, string>).map(([k, v]) => `${k}: ${v}`).join('; ');
    }
    return msg;
  }

  async function load() {
    loading = true;
    error = '';
    try {
      const [c, t, e, te] = await Promise.all([
        api<{ items: Client[] }>('/api/v1/clients'),
        api<{ items: Task[] }>('/api/v1/tasks'),
        api<{ items: Employee[] }>('/api/v1/employees?status=active&limit=200'),
        api<{ items: TimeEntry[] }>('/api/v1/time-entries')
      ]);
      clients = c.items;
      tasks = t.items;
      employees = e.items;
      timers = te.items;
    } catch (err) {
      error = fail(err, 'Gagal memuat data klien & tugas.');
    } finally {
      loading = false;
    }
  }

  async function act(fn: () => Promise<void>, okMsg?: string) {
    busy = true;
    error = '';
    message = '';
    try {
      await fn();
      if (okMsg) message = okMsg;
    } catch (err) {
      error = fail(err, 'Operasi gagal.');
    } finally {
      busy = false;
    }
  }

  function createClient() {
    return act(async () => {
      await api('/api/v1/clients', { method: 'POST', body: JSON.stringify(clientForm) });
      clientForm = { name: '', contact_name: '', contact_email: '', phone: '' };
      await load();
    }, 'Klien ditambahkan.');
  }

  function createTask() {
    return act(async () => {
      await api('/api/v1/tasks', {
        method: 'POST',
        body: JSON.stringify({
          ...taskForm,
          client_id: taskForm.client_id || null,
          assigned_employee_id: taskForm.assigned_employee_id || null,
          due_date: taskForm.due_date || ''
        })
      });
      taskForm = { ...taskForm, title: '', description: '', due_date: '' };
      await load();
    }, 'Tugas ditambahkan.');
  }

  function setTaskStatus(t: Task, status: string) {
    return act(async () => {
      await api(`/api/v1/tasks/${t.id}`, {
        method: 'PUT',
        body: JSON.stringify({
          client_id: t.client_id ?? null,
          title: t.title,
          description: t.description ?? '',
          status,
          due_date: t.due_date ?? '',
          assigned_employee_id: t.assigned_employee_id ?? null
        })
      });
      await load();
    });
  }

  function startTimer() {
    return act(async () => {
      await api('/api/v1/time-entries', {
        method: 'POST',
        body: JSON.stringify({ task: timerForm.task, note: timerForm.note, task_id: timerForm.task_id || null })
      });
      timerForm = { task_id: '', task: '', note: '' };
      await load();
    }, 'Timer dimulai.');
  }

  function stopTimer(id: string) {
    return act(async () => {
      await api(`/api/v1/time-entries/${id}/stop`, { method: 'POST' });
      await load();
    }, 'Timer dihentikan.');
  }

  onMount(() => {
    if (canView) load();
    else loading = false;
  });
</script>

<div class="flex flex-wrap items-end justify-between gap-4">
  <div>
    <p class="text-xs font-semibold text-muted">Organisasi / Time Tracker</p>
    <h1 class="mt-1 text-2xl font-extrabold tracking-tight">Klien & Tugas</h1>
    <p class="mt-1 text-sm text-muted">Kelola klien, tugas dengan status/tenggat, dan catat waktu kerja per tugas.</p>
  </div>
</div>

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else if !canView}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat data ini.</p>
{:else}
  {#if message}<p class="mt-4 text-sm text-success">{message}</p>{/if}
  {#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}

  <div class="card mt-5">
    <div class="card-head"><p class="card-title">Timer kerja</p></div>
    <div class="card-pad">
      {#if canEdit}
        <form class="grid gap-3 md:grid-cols-4" onsubmit={(e) => { e.preventDefault(); startTimer(); }}>
          <div>
            <label class="label" for="tm-task">Tugas</label>
            <select class="input" id="tm-task" bind:value={timerForm.task_id}>
              <option value="">Tanpa Tugas (Tulis Manual)</option>
              {#each tasks.filter((t) => t.status !== 'done') as t (t.id)}<option value={t.id}>{t.title}{t.client_name ? ` · ${t.client_name}` : ''}</option>{/each}
            </select>
          </div>
          <div><label class="label" for="tm-name">Nama pekerjaan</label><input class="input" id="tm-name" bind:value={timerForm.task} placeholder="Wajib bila tanpa tugas" /></div>
          <div><label class="label" for="tm-note">Catatan</label><input class="input" id="tm-note" bind:value={timerForm.note} /></div>
          <div class="flex items-end"><button class="btn btn-primary" disabled={busy}>Mulai timer</button></div>
        </form>
      {/if}
      <div class="table-wrap mt-4">
        <table class="table">
          <thead><tr><th>Karyawan</th><th>Pekerjaan</th><th>Mulai</th><th>Selesai</th><th>Menit</th><th>Aksi</th></tr></thead>
          <tbody>
            {#each timers.slice(0, 15) as te (te.id)}
              <tr>
                <td>{te.employee_name ?? '—'}</td>
                <td>{te.task}{te.note ? ` · ${te.note}` : ''}</td>
                <td class="text-xs">{new Date(te.started_at).toLocaleString('id-ID')}</td>
                <td class="text-xs">{te.ended_at ? new Date(te.ended_at).toLocaleString('id-ID') : 'Berjalan'}</td>
                <td>{te.minutes ?? '—'}</td>
                <td>{#if !te.ended_at}<button class="btn btn-outline" onclick={() => stopTimer(te.id)} disabled={busy}>Stop</button>{/if}</td>
              </tr>
            {:else}
              <tr><td colspan="6" class="text-center text-muted">Belum ada entri waktu.</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  </div>

  <div class="card mt-4">
    <div class="card-head"><p class="card-title">Tugas</p></div>
    {#if canEdit}
      <form class="card-pad grid gap-3 border-b border-line md:grid-cols-6" onsubmit={(e) => { e.preventDefault(); createTask(); }}>
        <div class="md:col-span-2"><label class="label" for="tk-title">Judul tugas</label><input class="input" id="tk-title" bind:value={taskForm.title} required /></div>
        <div><label class="label" for="tk-client">Klien</label><select class="input" id="tk-client" bind:value={taskForm.client_id}><option value="">Pilih…</option>{#each clients as c (c.id)}<option value={c.id}>{c.name}</option>{/each}</select></div>
        <div><label class="label" for="tk-due">Tenggat</label><input class="input" id="tk-due" type="date" bind:value={taskForm.due_date} /></div>
        <div><label class="label" for="tk-emp">Ditugaskan ke</label><select class="input" id="tk-emp" bind:value={taskForm.assigned_employee_id}><option value="">Pilih…</option>{#each employees as e (e.id)}<option value={e.id}>{e.name}</option>{/each}</select></div>
        <div><label class="label" for="tk-status">Status</label><select class="input" id="tk-status" bind:value={taskForm.status}><option value="todo">Belum</option><option value="in_progress">Dikerjakan</option><option value="done">Selesai</option></select></div>
        <div class="md:col-span-6"><button class="btn btn-primary" disabled={busy}><Icon name="plus" /> Tambah tugas</button></div>
      </form>
    {/if}
    <div class="table-wrap">
      <table class="table">
        <thead><tr><th>Tugas</th><th>Klien</th><th>Penanggung jawab</th><th>Tenggat</th><th>Status</th><th>Aksi</th></tr></thead>
        <tbody>
          {#each tasks as t (t.id)}
            <tr>
              <td><p class="font-medium">{t.title}</p>{#if t.description}<p class="text-xs text-muted">{t.description}</p>{/if}</td>
              <td>{t.client_name || '—'}</td>
              <td>{t.assigned_name || '—'}</td>
              <td class="text-xs">{t.due_date || '—'}</td>
              <td><span class="badge {t.status === 'done' ? 'badge-success' : t.status === 'in_progress' ? 'badge-primary' : 'badge-neutral'}">{statusLabel[t.status] ?? t.status}</span></td>
              <td>
                {#if canEdit && t.status !== 'done'}
                  <button class="btn btn-ghost" onclick={() => setTaskStatus(t, t.status === 'todo' ? 'in_progress' : 'done')} disabled={busy}>
                    {t.status === 'todo' ? 'Mulai' : 'Selesaikan'}
                  </button>
                {/if}
              </td>
            </tr>
          {:else}
            <tr><td colspan="6" class="text-center text-muted">Belum ada tugas.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>

  <div class="card mt-4">
    <div class="card-head"><p class="card-title">Klien</p></div>
    {#if canEdit}
      <form class="card-pad grid gap-3 border-b border-line md:grid-cols-5" onsubmit={(e) => { e.preventDefault(); createClient(); }}>
        <div><label class="label" for="cl-name">Nama klien</label><input class="input" id="cl-name" bind:value={clientForm.name} required /></div>
        <div><label class="label" for="cl-contact">Kontak</label><input class="input" id="cl-contact" bind:value={clientForm.contact_name} /></div>
        <div><label class="label" for="cl-email">Email</label><input class="input" id="cl-email" type="email" bind:value={clientForm.contact_email} /></div>
        <div><label class="label" for="cl-phone">Telepon</label><input class="input" id="cl-phone" bind:value={clientForm.phone} /></div>
        <div class="flex items-end"><button class="btn btn-primary" disabled={busy}><Icon name="plus" /> Tambah klien</button></div>
      </form>
    {/if}
    <div class="table-wrap">
      <table class="table">
        <thead><tr><th>Nama</th><th>Kontak</th><th>Email</th><th>Telepon</th></tr></thead>
        <tbody>
          {#each clients as c (c.id)}
            <tr><td class="font-medium">{c.name}</td><td>{c.contact_name || '—'}</td><td>{c.contact_email || '—'}</td><td>{c.phone || '—'}</td></tr>
          {:else}
            <tr><td colspan="4" class="text-center text-muted">Belum ada klien.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>
{/if}
