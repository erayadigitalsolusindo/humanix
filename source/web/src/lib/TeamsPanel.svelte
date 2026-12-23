<script lang="ts">
  import { ask } from '#lib/alerts.svelte.ts';
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';

  type Member = { employee_id: string; employee_no: string; name: string };
  type Team = { id: string; name: string; note: string; leader_id: string | null; leader_name: string; members: Member[] };
  type Emp = { id: string; employee_no: string; name: string };

  let { canEdit }: { canEdit: boolean } = $props();

  let teams = $state<Team[]>([]);
  let employees = $state<Emp[]>([]);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let notice = $state('');
  let search = $state('');
  let editing = $state<string | null>(null); // id tim, '' = tim baru, null = form tertutup
  let form = $state({ name: '', note: '', leader_id: '', member_ids: [] as string[] });

  // Tim lain tempat karyawan berada (pindah otomatis bila dipilih di tim ini).
  const teamOf = $derived(new Map(teams.flatMap((t) => t.members.map((m) => [m.employee_id, t] as const))));
  const filtered = $derived(
    employees.filter((e) => !search || `${e.name} ${e.employee_no}`.toLowerCase().includes(search.toLowerCase()))
  );
  const chosen = $derived(employees.filter((e) => form.member_ids.includes(e.id)));

  function fail(err: unknown, fallback: string): string {
    let msg = err instanceof ApiError ? err.message : fallback;
    if (err instanceof ApiError && err.details?.fields) {
      msg += ' ' + Object.entries(err.details.fields as Record<string, string>).map(([k, v]) => `${k}: ${v}`).join('; ');
    }
    return msg;
  }

  async function load() {
    loading = true;
    try {
      const [t, e] = await Promise.all([
        api<{ items: Team[] }>('/api/v1/teams'),
        // shortcut: pemilih anggota memuat 200 karyawan aktif pertama; tambah pencarian server bila karyawan > 200.
        api<{ items: Emp[] }>('/api/v1/employees?status=active&limit=200').catch(() => ({ items: [] as Emp[] }))
      ]);
      teams = t.items;
      employees = e.items;
    } catch (err) {
      error = fail(err, 'Gagal memuat tim.');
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
    error = '';
    notice = '';
  }

  function toggle(id: string) {
    form.member_ids = form.member_ids.includes(id) ? form.member_ids.filter((x) => x !== id) : [...form.member_ids, id];
    if (!form.member_ids.includes(form.leader_id)) form.leader_id = '';
  }

  async function save() {
    busy = true;
    error = '';
    try {
      const body = JSON.stringify({ ...form, leader_id: form.leader_id || null });
      if (editing) await api(`/api/v1/teams/${editing}`, { method: 'PUT', body });
      else await api('/api/v1/teams', { method: 'POST', body });
      notice = `Tim ${form.name} disimpan.`;
      editing = null;
      await load();
    } catch (err) {
      error = fail(err, 'Gagal menyimpan tim.');
    } finally {
      busy = false;
    }
  }

  async function remove(t: Team) {
    if (!(await ask(`Hapus tim ${t.name}? Anggotanya tidak ikut terhapus.`))) return;
    error = '';
    try {
      await api(`/api/v1/teams/${t.id}`, { method: 'DELETE' });
      notice = `Tim ${t.name} dihapus.`;
      await load();
    } catch (err) {
      error = fail(err, 'Gagal menghapus tim.');
    }
  }

  onMount(load);
</script>

{#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}
{#if notice}<p class="mt-4 text-sm text-success">{notice}</p>{/if}

{#if canEdit && editing === null}
  <button class="btn btn-primary mt-4" onclick={() => open(null)}>Tambah tim / ruangan</button>
{/if}

{#if canEdit && editing !== null}
  <form class="card card-pad mt-4 grid gap-3 md:grid-cols-3" onsubmit={(e) => { e.preventDefault(); save(); }}>
    <p class="card-title md:col-span-3">{editing ? 'Ubah tim' : 'Tim baru'}</p>
    <div><label class="label" for="t-name">Nama tim / ruangan</label><input class="input" id="t-name" bind:value={form.name} maxlength="100" placeholder="Ruang Melati" required /></div>
    <div>
      <label class="label" for="t-leader">Ketua</label>
      <select class="input" id="t-leader" bind:value={form.leader_id}>
        <option value="">— Belum ada —</option>
        {#each chosen as e (e.id)}<option value={e.id}>{e.name}</option>{/each}
      </select>
      <p class="mt-1 text-xs text-muted">Pilih anggota dulu; ketua diambil dari anggota.</p>
    </div>
    <div><label class="label" for="t-note">Catatan</label><input class="input" id="t-note" bind:value={form.note} maxlength="500" /></div>
    <div class="md:col-span-3">
      <div class="flex flex-wrap items-end justify-between gap-2">
        <p class="label mb-0">Anggota ({form.member_ids.length})</p>
        <input class="input w-64 py-1.5" placeholder="Cari nama / nomor…" bind:value={search} aria-label="Cari karyawan" />
      </div>
      <div class="mt-2 grid max-h-72 gap-1 overflow-y-auto rounded-xl border border-line p-2 sm:grid-cols-2 lg:grid-cols-3">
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
      <p class="mt-1 text-xs text-muted">Satu karyawan hanya di satu tim; memilih karyawan dari tim lain akan memindahkannya ke tim ini.</p>
    </div>
    <div class="flex gap-2 md:col-span-3">
      <button class="btn btn-primary" disabled={busy}>{busy ? 'Menyimpan…' : 'Simpan tim'}</button>
      <button type="button" class="btn btn-ghost" onclick={() => (editing = null)}>Batal</button>
    </div>
  </form>
{/if}

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else}
  <div class="table-wrap mt-4">
    <table class="table">
      <thead><tr><th>Tim / ruangan</th><th>Ketua</th><th>Anggota</th><th></th></tr></thead>
      <tbody>
        {#each teams as t (t.id)}
          <tr>
            <td class="font-medium">{t.name}{#if t.note}<p class="text-xs text-muted">{t.note}</p>{/if}</td>
            <td>{t.leader_name || '—'}</td>
            <td><span class="text-sm">{t.members.map((m) => m.name).join(', ') || '—'}</span></td>
            <td class="whitespace-nowrap">
              {#if canEdit}
                <button class="btn btn-ghost px-2 py-1 text-xs" onclick={() => open(t)}>Ubah</button>
                <button class="btn btn-ghost px-2 py-1 text-xs text-danger" onclick={() => remove(t)}>Hapus</button>
              {/if}
            </td>
          </tr>
        {:else}
          <tr><td colspan="4" class="text-center text-muted">Belum ada tim.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
