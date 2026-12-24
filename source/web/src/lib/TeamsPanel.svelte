<script lang="ts">
  import { act, errText } from '#lib/act';
  import { ask, notify } from '#lib/alerts.svelte.ts';
  import { onMount } from 'svelte';
  import { api } from '#lib/api';

  type Member = { employee_id: string; employee_no: string; name: string };
  type Team = { id: string; name: string; note: string; leader_id: string | null; leader_name: string; members: Member[] };
  type Emp = { id: string; employee_no: string; name: string };

  let { canEdit, title, desc, count = $bindable() }: { canEdit: boolean; title: string; desc: string; count: number | null } = $props();

  let teams = $state<Team[]>([]);
  let employees = $state<Emp[]>([]);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let formError = $state('');
  let query = $state('');
  let search = $state('');
  let editing = $state<string | null>(null); // id tim, '' = tim baru, null = form tertutup
  let form = $state({ name: '', note: '', leader_id: '', member_ids: [] as string[] });

  // Tim lain tempat karyawan berada (pindah otomatis bila dipilih di tim ini).
  const teamOf = $derived(new Map(teams.flatMap((t) => t.members.map((m) => [m.employee_id, t] as const))));
  const filtered = $derived(
    employees.filter((e) => !search || `${e.name} ${e.employee_no}`.toLowerCase().includes(search.toLowerCase()))
  );
  const shown = $derived(teams.filter((t) => `${t.name} ${t.leader_name} ${t.members.map((m) => m.name).join(' ')}`.toLowerCase().includes(query.trim().toLowerCase())));
  const modal = (el: HTMLDialogElement) => el.showModal();
  const chosen = $derived(employees.filter((e) => form.member_ids.includes(e.id)));

  async function load() {
    loading = true;
    error = '';
    try {
      const [t, e] = await Promise.all([
        api<{ items: Team[] }>('/api/v1/teams'),
        // shortcut: pemilih anggota memuat 200 karyawan aktif pertama; tambah pencarian server bila karyawan > 200.
        api<{ items: Emp[] }>('/api/v1/employees?status=active&limit=200').catch(() => ({ items: [] as Emp[] }))
      ]);
      teams = t.items;
      count = teams.length;
      employees = e.items;
    } catch (err) {
      error = errText(err, 'Gagal memuat tim.');
    } finally {
      loading = false;
    }
  }

  function open(t: Team | null) {
    editing = t?.id ?? '';
    form = {
      name: t?.name ?? '',
      note: t?.note ?? '',
      leader_id: t?.leader_id ?? '',
      member_ids: t?.members.map((m) => m.employee_id) ?? []
    };
    search = '';
    formError = '';
  }

  function toggle(id: string) {
    form.member_ids = form.member_ids.includes(id) ? form.member_ids.filter((x) => x !== id) : [...form.member_ids, id];
    if (!form.member_ids.includes(form.leader_id)) form.leader_id = '';
  }

  async function save() {
    busy = true;
    formError = '';
    try {
      const body = JSON.stringify({ ...form, leader_id: form.leader_id || null });
      if (editing) await api(`/api/v1/teams/${editing}`, { method: 'PUT', body });
      else await api('/api/v1/teams', { method: 'POST', body });
      notify('success', `Tim ${form.name} disimpan.`);
      editing = null;
      await load();
    } catch (err) {
      formError = errText(err, 'Gagal menyimpan tim.');
    } finally {
      busy = false;
    }
  }

  async function remove(t: Team) {
    if (!(await ask(`Hapus tim ${t.name}? Anggotanya tidak ikut terhapus.`))) return;
    if (await act(() => api(`/api/v1/teams/${t.id}`, { method: 'DELETE' }), `Tim ${t.name} dihapus.`, 'Gagal menghapus tim.')) await load();
  }

  onMount(load);
</script>

<section class="card min-w-0 overflow-hidden">
  <div class="flex flex-wrap items-center justify-between gap-3 px-3 pt-3">
    <div>
      <h2 class="font-semibold">{title}</h2>
      <p class="text-sm text-slate-500">{desc}</p>
    </div>
    {#if canEdit}<button class="btn btn-primary" onclick={() => open(null)}>Tambah tim</button>{/if}
  </div>
  <div class="border-b border-slate-200 p-3">
    <div class="relative">
      <i class="icon-search absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-400" aria-hidden="true"></i>
      <input type="search" class="input !pl-8" placeholder="Cari tim, ketua, atau anggota…" aria-label="Cari tim" data-nofl bind:value={query} />
    </div>
  </div>
  {#if error}
    <p class="px-4 py-8 text-center text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>
  {:else}
    <div class="overflow-x-auto" aria-busy={loading}>
      <table class="table" data-nofilter>
        <thead><tr><th>Tim / ruangan</th><th>Ketua</th><th>Anggota</th>{#if canEdit}<th><span class="sr-only">Aksi</span></th>{/if}</tr></thead>
        <tbody>
          {#each shown as t (t.id)}
            <tr>
              <td><p class="font-medium">{t.name}</p>{#if t.note}<p class="text-xs text-slate-500">{t.note}</p>{/if}</td>
              <td>{t.leader_name || '—'}</td>
              <td><p>{t.members.length} orang</p><p class="max-w-72 truncate text-xs text-slate-500" title={t.members.map((m) => m.name).join(', ')}>{t.members.map((m) => m.name).join(', ')}</p></td>
              {#if canEdit}
                <td class="w-px text-right">
                  <button class="btn btn-ghost" onclick={() => open(t)}>Ubah</button>
                  <button class="btn btn-ghost !text-red-600" onclick={() => remove(t)}>Hapus</button>
                </td>
              {/if}
            </tr>
          {:else}
            <tr><td colspan={canEdit ? 4 : 3} class="!py-12 text-center text-slate-500">{loading ? 'Memuat…' : query ? 'Tidak ada tim yang cocok.' : 'Belum ada tim.'}</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</section>

{#if canEdit && editing !== null}
  <dialog {@attach modal} aria-labelledby="team-title" class="m-auto w-[min(94vw,46rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => (editing = null)}>
    <form class="space-y-4 p-5" onsubmit={(e) => { e.preventDefault(); save(); }}>
      <h2 id="team-title" class="font-semibold">{editing ? 'Ubah tim' : 'Tambah tim'}</h2>
      {#if formError}<p class="rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert">{formError}</p>{/if}
      <div class="grid items-start gap-3 sm:grid-cols-3">
        <div><label class="label" for="t-name">Nama tim / ruangan</label><input class="input" id="t-name" bind:value={form.name} maxlength="100" placeholder="Ruang Melati" required /></div>
        <div>
          <label class="label" for="t-leader">Ketua</label>
          <select class="input" id="t-leader" bind:value={form.leader_id}>
            <option value="">— Belum ada —</option>
            {#each chosen as e (e.id)}<option value={e.id}>{e.name}</option>{/each}
          </select>
        </div>
        <div><label class="label" for="t-note">Catatan</label><input class="input" id="t-note" bind:value={form.note} maxlength="500" /></div>
      </div>
      <div>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <p class="text-sm font-medium">Anggota ({form.member_ids.length})</p>
          <input type="search" class="input !w-64" placeholder="Cari nama / nomor…" data-nofl bind:value={search} aria-label="Cari karyawan" />
        </div>
        <div class="mt-2 grid max-h-64 gap-1 overflow-y-auto rounded-xl border border-line p-2 sm:grid-cols-2">
          {#each filtered as e (e.id)}
            <label class="flex items-center gap-2 rounded-lg px-2 py-1 text-sm hover:bg-surface-2">
              <input type="checkbox" checked={form.member_ids.includes(e.id)} onchange={() => toggle(e.id)} />
              <span class="truncate">{e.name} <span class="text-xs text-muted">{e.employee_no}</span></span>
              {#if teamOf.get(e.id) && teamOf.get(e.id)?.id !== editing}<span class="badge badge-warning ml-auto" title="Akan dipindah dari tim ini">{teamOf.get(e.id)?.name}</span>{/if}
            </label>
          {:else}
            <p class="text-sm text-muted">Tidak ada karyawan aktif.</p>
          {/each}
        </div>
        <p class="mt-1 text-xs text-muted">Ketua dipilih dari anggota. Karyawan dari tim lain akan dipindahkan ke tim ini.</p>
      </div>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-outline" onclick={() => (editing = null)}>Batal</button>
        <button class="btn btn-primary" disabled={busy}>Simpan</button>
      </div>
    </form>
  </dialog>
{/if}
