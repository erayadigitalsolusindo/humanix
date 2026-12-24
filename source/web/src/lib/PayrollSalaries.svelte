<script lang="ts">
  // Gaji semua karyawan dalam satu tabel, ubah per orang atau sesuaikan massal.
  import { onMount } from 'svelte';
  import { errText } from '#lib/act';
  import { notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { initials } from '#lib/employee';
  import MoneyInput from '#lib/MoneyInput.svelte';
  import { adjusted, rp, type Component } from '#lib/payroll';

  type Row = { employee_id: string; employee_no: string; name: string; department: string; ptkp_status: string; bpjs_family_extra: number; amounts: Record<string, number> };
  let { components, canEdit }: { components: Component[]; canEdit: boolean } = $props();

  const PAGE = 50;
  let rows = $state<Row[]>([]);
  let loading = $state(true);
  let error = $state('');
  let search = $state('');
  let department = $state('');
  let unset = $state(false);
  let pageNo = $state(1);
  let editing = $state<Row | null>(null);
  let amounts = $state<Record<string, number>>({});
  let family = $state(0);
  let bulk = $state(false);
  let adjust = $state({ component_id: '', mode: 'percent', percent: 5, money: 0 });
  let picked = $state<string[]>([]);
  let formError = $state('');
  let busy = $state(false);

  const modal = (el: HTMLDialogElement) => el.showModal();
  const active = $derived(components.filter((c) => c.is_active));
  // Potongan tidak tetap tidak dibaca hitungan payroll, jadi tidak ditawarkan.
  const fields = $derived(active.filter((c) => c.type === 'earning' || c.is_fixed));
  const base = $derived(active.find((c) => c.code === 'GP'));
  const sum = (r: Row, type: string) => fields.filter((c) => c.type === type).reduce((n, c) => n + (r.amounts[c.id] ?? 0), 0);
  const empty = (r: Row) => !active.some((c) => r.amounts[c.id] != null);
  const missing = $derived(rows.filter(empty).length);
  const departments = $derived([...new Set(rows.map((r) => r.department).filter(Boolean))].sort());
  const shown = $derived(rows.filter((r) => (!unset || empty(r)) && (!department || r.department === department) && `${r.name} ${r.employee_no}`.toLowerCase().includes(search.trim().toLowerCase())));
  const pages = $derived(Math.max(1, Math.ceil(shown.length / PAGE)));
  const current = $derived(Math.min(pageNo, pages));

  const value = $derived(adjust.mode === 'percent' ? Number(adjust.percent) || 0 : adjust.mode === 'cut' ? -adjust.money : adjust.money);
  const mode = $derived(adjust.mode === 'cut' ? 'add' : adjust.mode);
  const touched = $derived(rows.filter((r) => picked.includes(r.employee_id) && (mode === 'set' || r.amounts[adjust.component_id] != null)));
  const change = $derived(touched.reduce((n, r) => n + adjusted(r.amounts[adjust.component_id] ?? 0, mode, value) - (r.amounts[adjust.component_id] ?? 0), 0));

  async function load() {
    error = '';
    try {
      rows = (await api<{ items: Row[] }>('/api/v1/payroll-salaries')).items;
    } catch (err) {
      error = errText(err, 'Gagal memuat gaji karyawan.');
    } finally {
      loading = false;
    }
  }
  onMount(load);

  function edit(r: Row) {
    amounts = Object.fromEntries(fields.map((c) => [c.id, r.amounts[c.id] ?? 0]));
    family = r.bpjs_family_extra;
    formError = '';
    editing = r;
  }
  function openBulk() {
    adjust = { component_id: base?.id ?? active[0]?.id ?? '', mode: 'percent', percent: 5, money: 0 };
    picked = shown.map((r) => r.employee_id);
    formError = '';
    bulk = true;
  }
  async function submit(fn: () => Promise<string>, done: () => void) {
    busy = true;
    formError = '';
    try {
      notify('success', await fn());
      done();
      await load();
    } catch (err) {
      formError = errText(err, 'Gagal menyimpan gaji.');
    } finally {
      busy = false;
    }
  }
  const save = () => submit(async () => {
    const r = editing!;
    // Komponen lain yang sudah tersimpan ikut dikirim: PUT mengganti semua komponen aktif.
    const next = { ...Object.fromEntries(active.map((c) => [c.id, r.amounts[c.id] ?? 0])), ...amounts };
    await api(`/api/v1/employees/${r.employee_id}/salary`, { method: 'PUT', body: JSON.stringify({ items: Object.entries(next).filter(([, v]) => v > 0).map(([component_id, amount]) => ({ component_id, amount })), bpjs_family_extra: Number(family) || 0 }) });
    return `Gaji ${r.name} disimpan.`;
  }, () => (editing = null));
  const apply = () => submit(async () => {
    const r = await api<{ updated: number }>('/api/v1/payroll-salaries/adjust', { method: 'POST', body: JSON.stringify({ component_id: adjust.component_id, employee_ids: picked, mode, value }) });
    return `Gaji ${r.updated} karyawan disesuaikan.`;
  }, () => (bulk = false));
</script>

{#if error}
  <p class="mt-6 text-center text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>
{:else if loading}<p class="mt-6 text-sm text-muted">Memuat…</p>
{:else}
  <section class="card mt-4 overflow-hidden">
    <div class="flex flex-wrap items-center gap-2 border-b border-slate-200 p-3">
      <div class="relative min-w-52 flex-1"><i class="icon-search absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-400" aria-hidden="true"></i><input type="search" class="input !pl-8" placeholder="Cari nama atau nomor…" aria-label="Cari karyawan" data-nofl bind:value={search} oninput={() => (pageNo = 1)} /></div>
      <select class="input !w-auto" aria-label="Departemen" bind:value={department} onchange={() => (pageNo = 1)}><option value="">Semua departemen</option>{#each departments as d (d)}<option value={d}>{d}</option>{/each}</select>
      {#if missing}<label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={unset} onchange={() => (pageNo = 1)} />Belum diatur ({missing})</label>{/if}
      {#if canEdit}<button class="btn btn-outline" data-noicon disabled={!shown.length || !active.length} onclick={openBulk}><i class="icon-percent" aria-hidden="true"></i>Sesuaikan massal</button>{/if}
    </div>
    <div class="overflow-x-auto">
      <table class="table" data-nofilter>
        <thead><tr><th>Karyawan</th><th>PTKP</th><th class="!text-right">Gaji pokok</th><th class="!text-right">Tunjangan</th><th class="!text-right">Potongan tetap</th><th class="!text-right">Total pendapatan</th>{#if canEdit}<th><span class="sr-only">Aksi</span></th>{/if}</tr></thead>
        <tbody>
          {#each shown.slice((current - 1) * PAGE, current * PAGE) as r (r.employee_id)}
            {@const gp = base ? (r.amounts[base.id] ?? 0) : 0}
            <tr>
              <td><div class="flex items-center gap-3 py-1"><span class="avatar !h-8 !w-8">{initials(r.name)}</span><div><p class="font-medium">{r.name}</p><p class="text-xs text-slate-500">{[r.employee_no, r.department].filter(Boolean).join(', ')}</p></div></div></td>
              <td>{r.ptkp_status || '—'}</td>
              {#if empty(r)}<td colspan="4" class="text-right"><span class="badge badge-warning">Gaji belum diatur</span></td>
              {:else}<td class="text-right tabular-nums">{rp(gp)}</td><td class="text-right tabular-nums">{rp(sum(r, 'earning') - gp)}</td><td class="text-right tabular-nums">{rp(sum(r, 'deduction'))}</td><td class="text-right font-semibold tabular-nums">{rp(sum(r, 'earning'))}</td>{/if}
              {#if canEdit}<td class="w-px text-right"><button class="btn btn-outline btn-sm" aria-label="{empty(r) ? 'Atur' : 'Ubah'} gaji {r.name}" onclick={() => edit(r)}>{empty(r) ? 'Atur' : 'Ubah'}</button></td>{/if}
            </tr>
          {:else}<tr><td colspan="7" class="!py-10 text-center text-slate-500">{rows.length ? 'Tidak ada karyawan yang cocok.' : 'Belum ada karyawan aktif.'}</td></tr>{/each}
        </tbody>
      </table>
    </div>
    {#if pages > 1}<div class="flex items-center justify-between gap-3 border-t border-slate-200 p-3 text-sm text-slate-500"><span>{shown.length} karyawan, halaman {current} dari {pages}</span><span class="flex gap-2"><button class="btn btn-outline btn-sm" disabled={current <= 1} onclick={() => (pageNo = current - 1)}>Sebelumnya</button><button class="btn btn-outline btn-sm" disabled={current >= pages} onclick={() => (pageNo = current + 1)}>Berikutnya</button></span></div>{/if}
  </section>
{/if}

{#if editing}
  <dialog {@attach modal} aria-labelledby="ps-title" class="m-auto max-h-[92vh] w-[min(94vw,38rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => (editing = null)}>
    <form class="space-y-4 p-5" onsubmit={(e) => { e.preventDefault(); save(); }}>
      <div><h2 id="ps-title" class="font-semibold normal-case">Gaji {editing.name}</h2><p class="text-sm text-slate-500">Rupiah per bulan. Berlaku untuk proses gaji yang dihitung setelah ini.</p></div>
      {#if formError}<p class="rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert">{formError}</p>{/if}
      <div class="grid items-start gap-3 sm:grid-cols-2">
        {#each fields as c (c.id)}<div><label class="label" for="ps-{c.id}">{c.name}{c.type === 'deduction' ? ' (potongan)' : ''}</label><MoneyInput class="input" id="ps-{c.id}" bind:value={() => amounts[c.id] ?? 0, (v) => (amounts[c.id] = v ?? 0)} /></div>{/each}
        <div><label class="label" for="ps-family">Keluarga tambahan BPJS Kesehatan</label><input class="input" id="ps-family" type="number" min="0" max="10" step="1" bind:value={family} /><p class="mt-1 text-xs text-slate-500">Di luar 5 tanggungan; iuran 1% per orang memotong gaji.</p></div>
      </div>
      <div class="flex justify-end gap-2"><button type="button" class="btn btn-outline" onclick={() => (editing = null)}>Batal</button><button class="btn btn-primary" disabled={busy}>Simpan</button></div>
    </form>
  </dialog>
{/if}

{#if bulk}
  <dialog {@attach modal} aria-labelledby="pb-title" class="m-auto max-h-[92vh] w-[min(94vw,36rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => (bulk = false)}>
    <form class="space-y-4 p-5" onsubmit={(e) => { e.preventDefault(); apply(); }}>
      <h2 id="pb-title" class="font-semibold">Sesuaikan gaji massal</h2>
      {#if formError}<p class="rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert">{formError}</p>{/if}
      <div class="grid items-start gap-3 sm:grid-cols-3">
        <div><label class="label" for="pb-comp">Komponen</label><select class="input" id="pb-comp" bind:value={adjust.component_id} required>{#each fields as c (c.id)}<option value={c.id}>{c.name}</option>{/each}</select></div>
        <div><label class="label" for="pb-mode">Perubahan</label><select class="input" id="pb-mode" bind:value={adjust.mode}><option value="percent">Naik/turun persen</option><option value="add">Tambah rupiah</option><option value="cut">Kurangi rupiah</option><option value="set">Tetapkan nominal</option></select></div>
        {#if adjust.mode === 'percent'}<div><label class="label" for="pb-pct">Persen (- turun)</label><input class="input" id="pb-pct" type="number" min="-99" max="100" step="any" bind:value={adjust.percent} required /></div>
        {:else}<div><label class="label" for="pb-money">Nominal</label><MoneyInput class="input" id="pb-money" bind:value={adjust.money} /></div>{/if}
      </div>
      <fieldset>
        <legend class="flex w-full items-center justify-between pb-1 text-sm font-medium"><span>{picked.length} karyawan dipilih</span></legend>
        <label class="flex items-center gap-2 border-b border-slate-200 pb-1.5 text-sm"><input type="checkbox" checked={picked.length === shown.length} indeterminate={picked.length > 0 && picked.length < shown.length} onchange={(e) => (picked = e.currentTarget.checked ? shown.map((r) => r.employee_id) : [])} />Semua di daftar ({shown.length})</label>
        <div class="max-h-52 overflow-y-auto py-1">
          {#each shown as r (r.employee_id)}<label class="flex items-center gap-2 py-1 text-sm"><input type="checkbox" value={r.employee_id} bind:group={picked} /><span class="min-w-0 flex-1 truncate">{r.name}</span><span class="font-normal tabular-nums text-slate-500">{r.amounts[adjust.component_id] == null ? 'belum punya' : rp(r.amounts[adjust.component_id])}</span></label>{/each}
        </div>
      </fieldset>
      <p class="rounded-lg bg-slate-50 px-3 py-2 text-sm">{touched.length} karyawan berubah, total {change >= 0 ? 'bertambah' : 'berkurang'} <strong class="tabular-nums">{rp(Math.abs(change))}</strong> per bulan.{#if mode !== 'set' && touched.length < picked.length}{' '}Yang belum punya komponen ini dilewati.{/if}</p>
      <div class="flex justify-end gap-2"><button type="button" class="btn btn-outline" onclick={() => (bulk = false)}>Batal</button><button class="btn btn-primary" data-noicon disabled={busy || !touched.length || (mode !== 'set' && !value)}>Terapkan</button></div>
    </form>
  </dialog>
{/if}
