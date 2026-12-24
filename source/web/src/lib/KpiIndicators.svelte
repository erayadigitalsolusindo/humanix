<script lang="ts">
  // Master indikator KPI: bobot, target, sumber realisasi, dan cakupan departemen/jabatan.
  import { act, errText } from '#lib/act';
  import { ask, notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { sourceLabels, targetText, type Indicator, type Ref, type Source } from '#lib/kpi';

  let { items, departments, positions, canEdit, canDelete, onsaved }: { items: Indicator[]; departments: Ref[]; positions: Ref[]; canEdit: boolean; canDelete: boolean; onsaved: () => void } = $props();

  const blank = { code: '', name: '', unit: '', weight: 10, is_active: true, mode: 'target', target: 100 as number | null, direction: 'higher', source: 'manual' as Source, department_id: '', position_id: '' };
  let form = $state({ ...blank });
  let editing = $state<string | null>(null); // id indikator, '' = baru, null = tertutup
  let busy = $state(false);
  let formError = $state('');
  const auto = $derived(form.source !== 'manual');
  const modal = (el: HTMLDialogElement) => el.showModal();
  // Pilihan nonaktif tidak dimuat; yang sedang dipakai indikator tetap harus tampil.
  const withCurrent = (list: Ref[], id: string | null, name: string) => (id && !list.some((x) => x.id === id) ? [...list, { id, name }] : list);
  const current = $derived(items.find((x) => x.id === editing));

  function open(x: Indicator | null) {
    form = x
      ? { code: x.code, name: x.name, unit: x.unit, weight: x.weight, is_active: x.is_active, mode: x.target == null ? 'score' : 'target', target: x.target ?? 100, direction: x.direction, source: x.source, department_id: x.department_id ?? '', position_id: x.position_id ?? '' }
      : { ...blank };
    formError = '';
    editing = x?.id ?? '';
  }

  async function save() {
    busy = true;
    formError = '';
    try {
      const { mode, ...f } = form;
      const body = JSON.stringify({ ...f, target: mode === 'score' && !auto ? null : f.target, department_id: f.department_id || null, position_id: f.position_id || null });
      await api(editing ? `/api/v1/kpi/indicators/${editing}` : '/api/v1/kpi/indicators', { method: editing ? 'PUT' : 'POST', body });
      notify('success', `Indikator ${form.name} disimpan.`);
      editing = null;
      onsaved();
    } catch (err) {
      formError = errText(err, 'Gagal menyimpan indikator.');
    } finally {
      busy = false;
    }
  }

  async function remove(x: Indicator) {
    if (!(await ask(`Hapus indikator ${x.name}?`, 'danger'))) return;
    if (await act(() => api(`/api/v1/kpi/indicators/${x.id}`, { method: 'DELETE' }), `Indikator ${x.name} dihapus.`, 'Gagal menghapus indikator.')) onsaved();
  }
</script>

<section class="card overflow-hidden">
  <div class="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 p-4">
    <div>
      <h2 class="font-semibold">Indikator KPI</h2>
      <p class="text-sm text-slate-500">Bobot menentukan pengaruh indikator pada skor akhir. Penilaian yang sudah dibuat tidak berubah bila indikator diubah.</p>
    </div>
    {#if canEdit}<button class="btn btn-primary" onclick={() => open(null)}>Tambah indikator</button>{/if}
  </div>
  <div class="overflow-x-auto">
    <table class="table" data-nofilter>
      <thead><tr><th>Indikator</th><th>Bobot</th><th>Target</th><th>Realisasi</th><th>Berlaku untuk</th><th>Status</th>{#if canEdit || canDelete}<th><span class="sr-only">Aksi</span></th>{/if}</tr></thead>
      <tbody>
        {#each items as x (x.id)}
          <tr>
            <td><p class="font-medium">{x.name}</p><p class="font-mono text-xs text-slate-500">{x.code}</p></td>
            <td class="tabular-nums">{x.weight}</td>
            <td class="tabular-nums">{targetText(x)}</td>
            <td>{#if x.source === 'manual'}{sourceLabels.manual}{:else}<span class="badge badge-info"><i class="icon-zap" aria-hidden="true"></i>Otomatis</span> {sourceLabels[x.source]}{/if}</td>
            <td>{[x.department_name, x.position_name].filter(Boolean).join(' · ') || 'Semua karyawan'}</td>
            <td><span class="badge {x.is_active ? 'badge-success' : 'badge-neutral'}">{x.is_active ? 'Aktif' : 'Nonaktif'}</span></td>
            {#if canEdit || canDelete}
              <td class="w-px text-right">
                {#if canEdit}<button class="btn btn-ghost" onclick={() => open(x)}>Ubah</button>{/if}
                {#if canDelete}<button class="btn btn-ghost !text-red-600" onclick={() => remove(x)}>Hapus</button>{/if}
              </td>
            {/if}
          </tr>
        {:else}
          <tr><td colspan="7" class="!whitespace-normal !py-12 text-center text-slate-500">Belum ada indikator. Mulai dari yang otomatis, misalnya Kehadiran, lalu tambah target khusus tiap departemen.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
</section>

{#if editing !== null}
  <dialog {@attach modal} aria-labelledby="ki-title" class="m-auto w-[min(94vw,38rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => (editing = null)}>
    <form class="space-y-4 p-5" onsubmit={(e) => { e.preventDefault(); save(); }}>
      <h2 id="ki-title" class="font-semibold">{editing ? 'Ubah indikator' : 'Tambah indikator'}</h2>
      {#if formError}<p class="rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert">{formError}</p>{/if}
      <div class="grid items-start gap-3 sm:grid-cols-2">
        <div><label class="label" for="ki-name">Nama indikator</label><input class="input" id="ki-name" maxlength="100" placeholder="Pelayanan resep" bind:value={form.name} required /></div>
        <div><label class="label" for="ki-code">Kode</label><input class="input" id="ki-code" maxlength="30" placeholder="RESEP" bind:value={form.code} required /></div>
        <div>
          <label class="label" for="ki-source">Sumber realisasi</label>
          <select class="input" id="ki-source" bind:value={form.source} onchange={() => { if (auto) form.target = 100; }}>
            {#each Object.entries(sourceLabels) as [k, v] (k)}<option value={k}>{k === 'manual' ? v : `Otomatis: ${v}`}</option>{/each}
          </select>
        </div>
        <div><label class="label" for="ki-weight">Bobot (1–100)</label><input class="input" id="ki-weight" type="number" min="1" max="100" step="1" bind:value={form.weight} required /></div>
        {#if !auto}
          <div>
            <label class="label" for="ki-mode">Cara menilai</label>
            <select class="input" id="ki-mode" bind:value={form.mode}>
              <option value="target">Realisasi dibanding target</option><option value="score">Skor langsung 0–100</option>
            </select>
          </div>
        {/if}
        {#if auto || form.mode === 'target'}
          <div><label class="label" for="ki-target">{auto ? 'Target (%)' : 'Target'}</label><input class="input" id="ki-target" type="number" min={form.direction === 'lower' ? 0 : 0.01} max={auto ? 100 : undefined} step="any" bind:value={form.target} required /></div>
        {/if}
        {#if !auto && form.mode === 'target'}
          <div>
            <label class="label" for="ki-dir">Arah</label>
            <select class="input" id="ki-dir" bind:value={form.direction}>
              <option value="higher">Makin tinggi makin baik</option><option value="lower">Makin rendah makin baik</option>
            </select>
          </div>
          <div><label class="label" for="ki-unit">Satuan</label><input class="input" id="ki-unit" maxlength="20" placeholder="resep / menit / %" bind:value={form.unit} /></div>
        {/if}
        <div>
          <label class="label" for="ki-dept">Departemen</label>
          <select class="input" id="ki-dept" bind:value={form.department_id}>
            <option value="">Semua departemen</option>
            {#each withCurrent(departments, current?.department_id ?? null, current?.department_name ?? '') as d (d.id)}<option value={d.id}>{d.name}</option>{/each}
          </select>
        </div>
        <div>
          <label class="label" for="ki-pos">Jabatan</label>
          <select class="input" id="ki-pos" bind:value={form.position_id}>
            <option value="">Semua jabatan</option>
            {#each withCurrent(positions, current?.position_id ?? null, current?.position_name ?? '') as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
          </select>
        </div>
      </div>
      {#if form.source === 'attendance'}<p class="text-xs text-slate-500">Hari hadir dibanding hari kerja shift, di luar hari libur dan cuti yang disetujui.</p>
      {:else if form.source === 'punctuality'}<p class="text-xs text-slate-500">Hari masuk tepat waktu dibanding seluruh hari hadir, mengikuti toleransi shift.</p>
      {:else if form.source === 'tasks'}<p class="text-xs text-slate-500">Tugas selesai dibanding tugas yang jatuh tempo pada periode itu.</p>{/if}
      <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={form.is_active} /> Aktif, dipakai untuk penilaian baru</label>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-outline" onclick={() => (editing = null)}>Batal</button>
        <button class="btn btn-primary" disabled={busy}>Simpan</button>
      </div>
    </form>
  </dialog>
{/if}
