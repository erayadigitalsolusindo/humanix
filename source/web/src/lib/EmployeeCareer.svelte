<script lang="ts">
  import { onMount } from 'svelte';
  import { act, errText } from '#lib/act';
  import { api } from '#lib/api';
  import { fmtDate } from '#lib/employee';

  // Riwayat jabatan, mutasi, dan promosi (HR-EMP-06).
  type Item = { id: string; name: string; is_active?: boolean };
  type Emp = { id: string; status: string; branch_id?: string | null; department_id?: string | null; position_id?: string | null; supervisor_id?: string | null };
  type Rec = Record<'id' | 'change_type' | 'effective_date' | 'note' | `${'from' | 'to'}_${'branch' | 'department' | 'position' | 'supervisor'}_name`, string>;
  let { emp, refs, canEdit, onsaved }: { emp: Emp; refs: Record<'branches' | 'departments' | 'positions' | 'people', Item[]>; canEdit: boolean; onsaved: () => void } = $props();

  const labels: Record<string, string> = { initial: 'Awal', promotion: 'Promosi', mutation: 'Mutasi', demotion: 'Demosi', other: 'Lainnya' };
  const tones: Record<string, string> = { promotion: 'badge-success', mutation: 'badge-info', demotion: 'badge-warning' };
  const places = [['position_id', 'Jabatan', 'positions'], ['department_id', 'Departemen', 'departments'], ['branch_id', 'Cabang', 'branches'], ['supervisor_id', 'Atasan langsung', 'people']] as const;

  let items = $state<Rec[] | null>(null);
  let error = $state('');
  let open = $state(false);
  let busy = $state(false);
  let form = $state({ change_type: 'promotion', effective_date: '', note: '', branch_id: '', department_id: '', position_id: '', supervisor_id: '' });

  const load = () =>
    api<{ items: Rec[] }>(`/api/v1/employees/${emp.id}/career`)
      .then((r) => (items = r.items))
      .catch((err) => (error = errText(err, 'Gagal memuat riwayat jabatan.')));
  onMount(load);

  function start() {
    form = { change_type: 'promotion', effective_date: new Date().toLocaleDateString('sv-SE'), note: '', branch_id: emp.branch_id ?? '', department_id: emp.department_id ?? '', position_id: emp.position_id ?? '', supervisor_id: emp.supervisor_id ?? '' };
    open = true;
  }

  async function save() {
    busy = true;
    // Penempatan kosong = tetap, jadi tidak dikirim.
    const body = Object.fromEntries(Object.entries(form).filter(([k, v]) => v || k === 'note'));
    if (await act(() => api(`/api/v1/employees/${emp.id}/career`, { method: 'POST', body: JSON.stringify(body) }), 'Perubahan jabatan disimpan.', 'Gagal menyimpan riwayat jabatan.')) {
      open = false;
      await load();
      onsaved();
    }
    busy = false;
  }

  function changes(r: Rec): string[] {
    if (r.change_type === 'initial') return [[r.to_position_name, r.to_department_name, r.to_branch_name].filter(Boolean).join(' · ') || 'Penempatan belum diisi'];
    return ([['Jabatan', 'position'], ['Departemen', 'department'], ['Cabang', 'branch'], ['Atasan', 'supervisor']] as const)
      .filter(([, k]) => r[`from_${k}_name`] !== r[`to_${k}_name`])
      .map(([label, k]) => `${label}: ${r[`from_${k}_name`] || '—'} → ${r[`to_${k}_name`] || '—'}`);
  }
</script>

<section class="card">
  <div class="card-head">
    <h2 class="card-title">Riwayat jabatan</h2>
    {#if canEdit && emp.status === 'active' && !open}<button class="btn btn-outline btn-sm" data-noicon onclick={start}><i class="icon-plus" aria-hidden="true"></i>Promosi / mutasi</button>{/if}
  </div>
  {#if open}
    <form class="grid items-start gap-3 border-b border-line p-4 sm:grid-cols-2" onsubmit={(e) => { e.preventDefault(); save(); }}>
      <div>
        <label class="label" for="cr-type">Jenis</label>
        <select class="input" id="cr-type" bind:value={form.change_type}>{#each Object.entries(labels).slice(1) as [k, v] (k)}<option value={k}>{v}</option>{/each}</select>
      </div>
      <div><label class="label" for="cr-date">Tanggal efektif</label><input class="input" id="cr-date" type="date" bind:value={form.effective_date} required /></div>
      {#each places as [k, label, ref] (k)}
        <div>
          <label class="label" for="cr-{k}">{label}</label>
          <select class="input" id="cr-{k}" bind:value={form[k]}>
            <option value="">Tetap</option>
            {#each refs[ref].filter((x) => x.is_active !== false || x.id === form[k]) as x (x.id)}<option value={x.id}>{x.name}</option>{/each}
          </select>
        </div>
      {/each}
      <div class="sm:col-span-2"><label class="label" for="cr-note">Catatan</label><input class="input" id="cr-note" maxlength="500" bind:value={form.note} /></div>
      <div class="flex justify-end gap-2 sm:col-span-2">
        <button type="button" class="btn btn-outline" onclick={() => (open = false)}>Batal</button>
        <button class="btn btn-primary" disabled={busy}>Simpan</button>
      </div>
    </form>
  {/if}
  <div class="card-pad text-sm">
    {#if error}<p class="text-danger" role="alert">{error}</p>
    {:else if !items}<p class="text-muted">Memuat…</p>
    {:else}
      <ol class="space-y-4 border-l border-line pl-4">
        {#each items as r (r.id)}
          <li class="relative">
            <span class="absolute -left-[1.3rem] top-1.5 h-2 w-2 rounded-full bg-primary-600" aria-hidden="true"></span>
            <p class="flex flex-wrap items-center gap-2"><span class="badge {tones[r.change_type] ?? 'badge-neutral'}">{labels[r.change_type] ?? r.change_type}</span><span class="text-xs text-muted">{fmtDate(r.effective_date)}</span></p>
            {#each changes(r) as c (c)}<p class="mt-1">{c}</p>{/each}
            {#if r.note}<p class="mt-0.5 text-xs text-muted">{r.note}</p>{/if}
          </li>
        {:else}<li class="text-muted">Belum ada riwayat jabatan.</li>{/each}
      </ol>
    {/if}
  </div>
</section>
