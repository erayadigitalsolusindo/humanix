<script lang="ts">
  // Papan tugas tiga kolom: saring, pindahkan status, ubah, hapus.
  import { act, errText } from '#lib/act';
  import { ask, notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { initials, type EmployeeOption } from '#lib/employee';
  import { columns, due, dueText, type Client, type Task } from '#lib/tasks';
  import { duration } from '#lib/tracking';

  const DONE = 20;
  let { tasks, clients, employees, canEdit, canTime, client = $bindable(''), creating = $bindable(false), onchanged, ontimer }: {
    tasks: Task[]; clients: Client[]; employees: EmployeeOption[]; canEdit: boolean; canTime: boolean; client?: string; creating?: boolean; onchanged: () => Promise<void>; ontimer: (t: Task) => void;
  } = $props();
  const today = new Date().toLocaleDateString('sv-SE', { timeZone: 'Asia/Jakarta' });
  const blank = { title: '', description: '', client_id: '', assigned_employee_id: '', due_date: '', status: 'todo' };

  let search = $state('');
  let person = $state('');
  let when = $state('');
  let allDone = $state(false);
  let busy = $state(false);
  let editing = $state.raw<Task | null>(null);
  let form = $state({ ...blank });
  let formError = $state('');

  const modal = (el: HTMLDialogElement) => el.showModal();
  const people = $derived([...new Map(tasks.filter((t) => t.assigned_employee_id).map((t) => [t.assigned_employee_id!, t.assigned_name ?? ''])).entries()].sort((a, b) => a[1].localeCompare(b[1])));
  const base = $derived(tasks.filter((t) => (!client || t.client_id === client) && (!person || (person === 'none' ? !t.assigned_employee_id : t.assigned_employee_id === person)) && `${t.title} ${t.description ?? ''} ${t.client_name ?? ''} ${t.assigned_name ?? ''}`.toLowerCase().includes(search.trim().toLowerCase())));
  const rows = $derived(base.filter((t) => !when || due(t, today) === when));
  const filtered = $derived(!!(search || person || when || client));
  // Pilihan yang sudah tersimpan tetap ada walau klien nonaktif atau karyawan sudah tidak aktif.
  const clientOptions = $derived(clients.filter((c) => c.is_active || c.id === editing?.client_id));
  const employeeOptions = $derived(editing?.assigned_employee_id && !employees.some((e) => e.id === editing?.assigned_employee_id) ? [{ id: editing.assigned_employee_id, name: editing.assigned_name ?? 'Karyawan', employee_no: 'tidak aktif' }, ...employees] : employees);

  $effect(() => { if (creating && !editing) { form = { ...blank, client_id: clients.some((c) => c.id === client && c.is_active) ? client : '' }; formError = ''; } });

  const body = (t: Task) => ({ title: t.title, description: t.description ?? '', client_id: t.client_id ?? null, assigned_employee_id: t.assigned_employee_id ?? null, due_date: t.due_date ?? '', status: t.status });
  function open(t: Task) {
    form = { title: t.title, description: t.description ?? '', client_id: t.client_id ?? '', assigned_employee_id: t.assigned_employee_id ?? '', due_date: t.due_date ?? '', status: t.status };
    formError = '';
    editing = t;
  }
  const close = () => { editing = null; creating = false; };
  async function move(t: Task, status: string) {
    busy = true;
    if (await act(() => api(`/api/v1/tasks/${t.id}`, { method: 'PUT', body: JSON.stringify({ ...body(t), status }) }), `${t.title}: ${columns.find((c) => c.id === status)?.label.toLowerCase()}.`, 'Gagal mengubah status tugas.')) await onchanged();
    busy = false;
  }
  async function save() {
    busy = true;
    formError = '';
    try {
      await api(editing ? `/api/v1/tasks/${editing.id}` : '/api/v1/tasks', { method: editing ? 'PUT' : 'POST', body: JSON.stringify({ ...form, client_id: form.client_id || null, assigned_employee_id: form.assigned_employee_id || null }) });
      notify('success', editing ? 'Tugas disimpan.' : 'Tugas ditambahkan.');
      close();
      await onchanged();
    } catch (err) {
      formError = errText(err, 'Gagal menyimpan tugas.');
    } finally {
      busy = false;
    }
  }
  async function remove(t: Task) {
    close(); // dialog modal menutupi pertanyaan konfirmasi
    if (!(await ask(`Hapus tugas "${t.title}"? Catatan waktu kerjanya tetap disimpan.`, 'danger'))) return;
    if (await act(() => api(`/api/v1/tasks/${t.id}`, { method: 'DELETE' }), 'Tugas dihapus.', 'Gagal menghapus tugas.')) await onchanged();
  }
</script>

<div class="mt-4 flex flex-wrap items-center gap-2">
  <div class="relative min-w-52 flex-1"><i class="icon-search absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-400" aria-hidden="true"></i><input type="search" class="input !pl-8" placeholder="Cari tugas…" aria-label="Cari tugas" data-nofl bind:value={search} /></div>
  <select class="input !w-auto max-w-56" aria-label="Klien" bind:value={client}><option value="">Semua klien</option>{#each clients as c (c.id)}<option value={c.id}>{c.name}</option>{/each}</select>
  <select class="input !w-auto max-w-56" aria-label="Penanggung jawab" bind:value={person}><option value="">Semua penanggung jawab</option><option value="none">Belum ditugaskan</option>{#each people as [id, name] (id)}<option value={id}>{name}</option>{/each}</select>
  <div class="flex gap-1" role="group" aria-label="Tenggat">
    {#each [['', 'Semua tenggat'], ['late', 'Terlambat'], ['soon', '7 hari ke depan']] as [k, label] (k)}
      {@const n = k ? base.filter((t) => due(t, today) === k).length : 0}
      <button data-noicon class="whitespace-nowrap rounded-full border px-3 py-1.5 text-xs !normal-case {when === k ? 'border-primary-600 bg-primary-100 font-medium text-primary-900' : 'border-slate-200 bg-white hover:bg-slate-100'} {k === 'late' && n ? 'text-danger' : ''}" aria-pressed={when === k} onclick={() => (when = k)}>{label}{k ? ` ${n}` : ''}</button>
    {/each}
  </div>
</div>

<div class="mt-4 grid items-start gap-4 lg:grid-cols-3">
  {#each columns as col (col.id)}
    {@const list = rows.filter((t) => t.status === col.id)}
    <section class="rounded-xl border border-slate-200 bg-slate-100 p-2" aria-labelledby="col-{col.id}">
      <h2 id="col-{col.id}" class="flex items-center justify-between px-2 py-1.5 text-sm font-semibold">{col.label}<span class="badge badge-neutral !bg-white tabular-nums">{list.length}</span></h2>
      <ul class="flex flex-col gap-2">
        {#each col.id === 'done' && !allDone ? list.slice(0, DONE) : list as t (t.id)}
          {@const d = due(t, today)}
          <li class="!mb-0 rounded-lg border border-slate-200 bg-white p-3 text-sm shadow-sm">
            {#if canEdit}<button data-noicon class="block w-full text-left font-medium !normal-case hover:text-primary-700 hover:underline" onclick={() => open(t)}><span data-noicon>{t.title}</span></button>{:else}<p class="font-medium">{t.title}</p>{/if}
            {#if t.description}<p class="mt-0.5 line-clamp-2 text-xs text-slate-500">{t.description}</p>{/if}
            <div class="mt-2 flex flex-wrap items-center gap-1.5">
              {#if t.due_date}<span class="badge {d === 'late' ? 'badge-danger' : d === 'soon' ? 'badge-warning' : 'badge-neutral'}"><i class="icon-calendar" aria-hidden="true"></i>{dueText(t, today)}</span>{/if}
              {#if t.client_name}<span class="badge badge-primary max-w-48 truncate !inline-block">{t.client_name}</span>{/if}
              {#if t.tracked_minutes}<span class="badge badge-neutral" title="Waktu kerja tercatat"><i class="icon-clock" aria-hidden="true"></i>{duration(t.tracked_minutes)}</span>{/if}
            </div>
            <div class="mt-3 flex items-center justify-between gap-2">
              <span class="flex min-w-0 items-center gap-2 text-xs text-slate-500">{#if t.assigned_name}<span class="avatar !h-6 !w-6 !text-[10px]" aria-hidden="true">{initials(t.assigned_name)}</span><span class="truncate">{t.assigned_name}</span>{:else}Belum ditugaskan{/if}</span>
              <span class="flex flex-none gap-1">
                {#if canTime && t.status !== 'done'}<button class="btn btn-ghost btn-sm" data-noicon title="Mulai timer untuk tugas ini" aria-label="Mulai timer {t.title}" onclick={() => ontimer(t)}><i class="icon-timer" aria-hidden="true"></i></button>{/if}
                {#if canEdit}<button class="btn btn-outline btn-sm" data-noicon disabled={busy} onclick={() => move(t, col.next)}><span data-noicon>{col.action}</span></button>{/if}
              </span>
            </div>
          </li>
        {:else}<li class="!mb-0 rounded-lg border border-dashed border-slate-300 p-6 text-center text-xs text-slate-500">{filtered ? 'Tidak ada yang cocok' : col.id === 'todo' ? 'Tidak ada tugas menunggu' : col.id === 'in_progress' ? 'Belum ada yang dikerjakan' : 'Belum ada yang selesai'}</li>{/each}
      </ul>
      {#if col.id === 'done' && list.length > DONE}<button data-noicon class="mt-2 w-full rounded-lg py-1.5 text-xs !normal-case text-primary-700 hover:bg-white" onclick={() => (allDone = !allDone)}>{allDone ? 'Ringkas' : `Tampilkan semua (${list.length})`}</button>{/if}
    </section>
  {/each}
</div>

{#if editing || creating}
  <dialog {@attach modal} aria-labelledby="tk-title" class="m-auto w-[min(94vw,34rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={close}>
    <form class="space-y-4 p-5" onsubmit={(e) => { e.preventDefault(); save(); }}>
      <h2 id="tk-title" class="font-semibold">{editing ? 'Ubah tugas' : 'Tambah tugas'}</h2>
      {#if formError}<p class="rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert">{formError}</p>{/if}
      <div class="grid items-start gap-3 sm:grid-cols-2">
        <div class="sm:col-span-2"><label class="label" for="tk-name">Judul tugas</label><input class="input" id="tk-name" maxlength="200" bind:value={form.title} required /></div>
        <div class="sm:col-span-2"><label class="label" for="tk-desc">Keterangan</label><textarea class="input" id="tk-desc" rows="3" bind:value={form.description}></textarea></div>
        <div><label class="label" for="tk-client">Klien</label><select class="input" id="tk-client" bind:value={form.client_id}><option value="">Tanpa klien</option>{#each clientOptions as c (c.id)}<option value={c.id}>{c.name}</option>{/each}</select></div>
        <div><label class="label" for="tk-emp">Penanggung jawab</label><select class="input" id="tk-emp" bind:value={form.assigned_employee_id}><option value="">Belum ditugaskan</option>{#each employeeOptions as e (e.id)}<option value={e.id}>{e.name} ({e.employee_no})</option>{/each}</select></div>
        <div><label class="label" for="tk-due">Tenggat</label><input class="input" id="tk-due" type="date" bind:value={form.due_date} /></div>
        <div><label class="label" for="tk-status">Status</label><select class="input" id="tk-status" bind:value={form.status}>{#each columns as c (c.id)}<option value={c.id}>{c.label}</option>{/each}</select></div>
      </div>
      <div class="flex items-center gap-2">
        {#if editing}{@const t = editing}<button type="button" class="btn btn-danger mr-auto" disabled={busy} onclick={() => remove(t)}>Hapus</button>{/if}
        <button type="button" class="btn btn-outline ml-auto" onclick={close}>Batal</button><button class="btn btn-primary" disabled={busy}>Simpan</button>
      </div>
    </form>
  </dialog>
{/if}
