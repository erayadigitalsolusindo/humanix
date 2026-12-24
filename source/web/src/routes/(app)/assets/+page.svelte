<script lang="ts">
  import { onMount } from 'svelte';
  import { act, errText } from '#lib/act';
  import { notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import AssetDetail from '#lib/AssetDetail.svelte';
  import { attention, availability, availabilityMeta, categories, conditions, rp, statuses, todayWib, type Asset, type Assignment } from '#lib/assets';
  import { auth } from '#lib/auth.svelte';
  import { download } from '#lib/download';
  import { activeEmployees, fmtDate, initials, type EmployeeOption } from '#lib/employee';
  import MoneyInput from '#lib/MoneyInput.svelte';

  const PAGE = 50;
  const today = todayWib();
  const blank = {
    code: '', name: '', category: 'laptop', serial_no: '', purchase_date: '', purchase_price: 0, condition: 'good', notes: '',
    status: 'active', location: '', warranty_until: '', useful_life_months: 48
  };

  let tab = $state<'list' | 'history'>('list');
  let items = $state<Asset[]>([]);
  let history = $state<Assignment[]>([]);
  let employees = $state<EmployeeOption[]>([]);
  let loading = $state(true);
  let error = $state('');
  let search = $state('');
  let category = $state('');
  let show = $state(''); // '' | ketersediaan | 'attention'
  let pageNo = $state(1);
  let openId = $state<string | null>(null);
  let openStart = $state<'info' | 'hand'>('info');
  let editing = $state<string | null>(null); // id aset, '' = baru, null = tertutup
  let form = $state({ ...blank });
  let formError = $state('');
  let busy = $state(false);

  const canView = $derived(auth.can('assets', 'view'));
  const canCreate = $derived(auth.can('assets', 'create'));
  const canEdit = $derived(auth.can('assets', 'edit'));
  const canDelete = $derived(auth.can('assets', 'delete'));

  const selected = $derived(items.find((a) => a.id === openId));
  const owned = $derived(items.filter((a) => a.status !== 'lost' && a.status !== 'disposed'));
  const sum = (l: Asset[], k: 'purchase_price' | 'book_value') => l.reduce((n, a) => n + a[k], 0);
  const count = (k: string) => items.filter((a) => availability(a) === k).length;
  const needs = $derived(items.filter((a) => attention(a, today).length));
  const rows = $derived(items.filter((a) =>
    (!category || a.category === category) &&
    (!show || (show === 'attention' ? attention(a, today).length > 0 : availability(a) === show)) &&
    `${a.code} ${a.name} ${a.serial_no ?? ''} ${a.employee_name ?? ''} ${a.location}`.toLowerCase().includes(search.trim().toLowerCase())));
  const pages = $derived(Math.max(1, Math.ceil(rows.length / PAGE)));
  const current = $derived(Math.min(pageNo, pages));
  const cards = $derived([
    { key: '', label: 'Aset dimiliki', value: String(owned.length), sub: `Nilai buku ${rp(sum(owned, 'book_value'))} dari ${rp(sum(owned, 'purchase_price'))}` },
    { key: 'held', label: 'Dipakai karyawan', value: String(count('held')), sub: `Oleh ${new Set(items.map((a) => a.employee_id).filter(Boolean)).size} karyawan` },
    { key: 'available', label: 'Tersedia', value: String(count('available')), sub: `${count('repair')} sedang diperbaiki` },
    { key: 'attention', label: 'Perlu perhatian', value: String(needs.length), sub: 'Servis, garansi, atau rusak' }
  ]);

  const modal = (el: HTMLDialogElement) => el.showModal();

  async function load() {
    error = '';
    try {
      const [a, h] = await Promise.all([api<{ items: Asset[] }>('/api/v1/assets'), api<{ items: Assignment[] }>('/api/v1/assets/assignments')]);
      items = a.items;
      history = h.items;
    } catch (err) {
      error = errText(err, 'Gagal memuat inventaris aset.');
    } finally {
      loading = false;
    }
  }
  onMount(() => {
    if (!canView) { loading = false; return; }
    load();
    if (canEdit) loadEmployees();
  });
  async function loadEmployees() {
    try {
      employees = await activeEmployees();
    } catch (err) {
      notify('danger', errText(err, 'Gagal memuat daftar karyawan untuk serah terima.'));
    }
  }

  function open(a: Asset, start: 'info' | 'hand' = 'info') { openStart = start; openId = a.id; }
  function edit(a: Asset | null) {
    form = a
      ? { code: a.code, name: a.name, category: a.category, serial_no: a.serial_no ?? '', purchase_date: a.purchase_date ?? '', purchase_price: a.purchase_price, condition: a.condition, notes: a.notes,
          status: a.status, location: a.location, warranty_until: a.warranty_until ?? '', useful_life_months: a.useful_life_months }
      : { ...blank };
    formError = '';
    openStart = 'info'; // detail yang tampil lagi setelah ini tidak membuka formulir serah terima
    editing = a?.id ?? '';
  }
  async function save() {
    busy = true;
    formError = '';
    try {
      await api(editing ? `/api/v1/assets/${editing}` : '/api/v1/assets', { method: editing ? 'PUT' : 'POST', body: JSON.stringify({ ...form, useful_life_months: form.useful_life_months || 0 }) });
      notify('success', `Aset ${form.code} disimpan.`);
      editing = null;
      await load();
    } catch (err) {
      formError = errText(err, 'Gagal menyimpan aset.');
    } finally {
      busy = false;
    }
  }
  const exportXlsx = () => act(() => download('/api/v1/assets?format=xlsx', `inventaris-aset-${today}.xlsx`), 'Inventaris aset diunduh.', 'Gagal mengekspor aset.');
</script>

<div class="flex flex-wrap items-end justify-between gap-3">
  <div>
    <h1 class="text-xl font-semibold">Inventaris Aset</h1>
    <p class="text-sm text-slate-500">Aset perusahaan, pemegangnya, nilai buku, dan jadwal perawatan.</p>
  </div>
  {#if canView}
    <div class="flex flex-wrap gap-2">
      <button class="btn btn-outline" disabled={!items.length} onclick={exportXlsx}>Ekspor Excel</button>
      {#if canCreate}<button class="btn btn-primary" onclick={() => edit(null)}>Tambah aset</button>{/if}
    </div>
  {/if}
</div>

{#if !canView}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat inventaris aset.</p>
{:else if error}
  <p class="mt-6 text-center text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>
{:else if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else}
  <div class="tabs-bar mt-3">
    <button class="tab {tab === 'list' ? 'active' : ''}" onclick={() => (tab = 'list')}>Daftar aset</button>
    <button class="tab {tab === 'history' ? 'active' : ''}" onclick={() => (tab = 'history')}>Riwayat serah terima</button>
  </div>

  {#if tab === 'list'}
    <div class="mt-4 grid grid-cols-2 gap-3 sm:gap-4 xl:grid-cols-4">
      {#each cards as c (c.label)}
        <button class="card card-pad text-left !normal-case transition-colors hover:border-primary-600 {show === c.key ? '!border-primary-600' : ''}" data-noicon aria-pressed={show === c.key} onclick={() => { show = c.key; pageNo = 1; }}>
          <span class="block text-sm text-slate-500">{c.label}</span>
          <span class="mt-1 block text-2xl font-semibold tabular-nums {c.key === 'attention' && needs.length ? 'text-warning' : ''}">{c.value}</span>
          <span class="mt-1 block text-xs text-slate-500 tabular-nums">{c.sub}</span>
        </button>
      {/each}
    </div>

    <section class="card mt-4 overflow-hidden">
      <div class="flex flex-wrap items-center gap-2 border-b border-slate-200 p-3">
        <div class="relative min-w-52 flex-1">
          <i class="icon-search absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-400" aria-hidden="true"></i>
          <input type="search" class="input !pl-8" placeholder="Cari kode, nama, nomor seri, pemegang, atau lokasi…" aria-label="Cari aset" data-nofl bind:value={search} oninput={() => (pageNo = 1)} />
        </div>
        <select class="input !w-auto" aria-label="Kategori" bind:value={category} onchange={() => (pageNo = 1)}>
          <option value="">Semua kategori</option>{#each Object.entries(categories) as [k, v] (k)}<option value={k}>{v.label}</option>{/each}
        </select>
        <select class="input !w-auto" aria-label="Status" bind:value={show} onchange={() => (pageNo = 1)}>
          <option value="">Semua status</option>{#each Object.entries(availabilityMeta) as [k, v] (k)}<option value={k}>{v[0]}</option>{/each}<option value="attention">Perlu perhatian</option>
        </select>
      </div>
      <div class="overflow-x-auto">
        <table class="table" data-nofilter>
          <thead><tr><th>Aset</th><th>Status</th><th>Kondisi</th><th>Pemegang / lokasi</th><th>Nilai buku</th><th><span class="sr-only">Aksi</span></th></tr></thead>
          <tbody>
            {#each rows.slice((current - 1) * PAGE, current * PAGE) as a (a.id)}
              {@const s = availabilityMeta[availability(a)]}
              <tr>
                <td>
                  <button class="flex items-center gap-3 py-1 text-left !normal-case" data-noicon onclick={() => open(a)}>
                    <span class="grid h-9 w-9 flex-none place-items-center rounded-lg bg-slate-100 text-base text-slate-600"><i class="icon-{categories[a.category]?.icon ?? 'package'}" aria-hidden="true"></i></span>
                    <span class="min-w-0"><span class="block max-w-72 truncate font-medium text-primary-900">{a.name}</span><span class="block font-mono text-xs text-slate-500">{a.code}</span></span>
                  </button>
                </td>
                <td>
                  <span class="badge {s[1]}">{s[0]}</span>
                  {#each attention(a, today).filter((x) => x.kind !== 'damaged') as x (x.kind)}<span class="badge badge-warning ml-1"><i class="icon-{x.kind === 'service' ? 'wrench' : 'shield-check'}" aria-hidden="true"></i>{x.text}</span>{/each}
                </td>
                <td><span class="badge {conditions[a.condition]?.[1]}">{conditions[a.condition]?.[0] ?? a.condition}</span></td>
                <td>
                  {#if a.employee_id}
                    <div class="flex items-center gap-2"><span class="avatar !h-7 !w-7 !text-[10px]">{initials(a.employee_name ?? '')}</span><div><p class="font-medium">{a.employee_name}</p><p class="text-xs text-slate-500">sejak {fmtDate(a.assigned_at)}</p></div></div>
                  {:else}{a.location || '—'}{/if}
                </td>
                <td class="tabular-nums">{rp(a.book_value)}{#if a.book_value !== a.purchase_price}<p class="text-xs text-slate-500">dari {rp(a.purchase_price)}</p>{/if}</td>
                <td class="w-px text-right">
                  {#if canEdit && a.employee_id}<button class="btn btn-outline btn-sm" data-noicon onclick={() => open(a, 'hand')}>Kembalikan</button>
                  {:else if canEdit && a.status === 'active'}<button class="btn btn-primary btn-sm" data-noicon onclick={() => open(a, 'hand')}>Serahkan</button>{/if}
                </td>
              </tr>
            {:else}
              <tr><td colspan="6" class="!whitespace-normal !py-12 text-center text-slate-500">{items.length ? 'Tidak ada aset yang cocok dengan saringan.' : 'Belum ada aset. Mulai dari laptop atau kendaraan yang sedang dipegang karyawan.'}</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if pages > 1}
        <div class="flex items-center justify-between gap-3 border-t border-slate-200 p-3 text-sm text-slate-500">
          <span>{rows.length} aset, halaman {current} dari {pages}</span>
          <span class="flex gap-2"><button class="btn btn-outline btn-sm" disabled={current <= 1} onclick={() => (pageNo = current - 1)}>Sebelumnya</button><button class="btn btn-outline btn-sm" disabled={current >= pages} onclick={() => (pageNo = current + 1)}>Berikutnya</button></span>
        </div>
      {/if}
    </section>
  {:else}
    <div class="table-wrap mt-4">
      <table class="table">
        <thead><tr><th>Aset</th><th>Karyawan</th><th>Diserahkan</th><th>Dikembalikan</th><th>Kondisi kembali</th><th>Catatan</th></tr></thead>
        <tbody>
          {#each history as h (h.id)}
            <tr>
              <td><p class="font-medium">{h.asset_name}</p><p class="font-mono text-xs text-slate-500">{h.asset_code}</p></td>
              <td>{h.employee_name}</td>
              <td>{fmtDate(h.assigned_at)}</td>
              <td>{#if h.returned_at}{fmtDate(h.returned_at)}{:else}<span class="badge badge-primary">Masih dipegang</span>{/if}</td>
              <td>{#if h.return_condition}<span class="badge {conditions[h.return_condition][1]}">{conditions[h.return_condition][0]}</span>{:else}—{/if}</td>
              <td class="!whitespace-normal">{[h.note, h.return_note].filter(Boolean).join('. ') || '—'}</td>
            </tr>
          {:else}<tr><td colspan="6" class="!py-10 text-center text-slate-500">Belum ada serah terima aset.</td></tr>{/each}
        </tbody>
      </table>
    </div>
    {#if history.length >= 200}<p class="mt-2 text-xs text-slate-500">Menampilkan 200 serah terima terbaru. Riwayat lengkap satu aset ada di detail aset.</p>{/if}
  {/if}
{/if}

{#if selected && editing === null}
  {#key selected.id}
    <AssetDetail asset={selected} {employees} start={openStart} {canEdit} {canDelete} onclose={() => { if (editing === null) openId = null; }} onedit={() => edit(selected)} onchanged={load} />
  {/key}
{/if}

{#if editing !== null}
  <dialog {@attach modal} aria-labelledby="af-title" class="m-auto w-[min(94vw,42rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => (editing = null)}>
    <form class="space-y-4 p-5" onsubmit={(e) => { e.preventDefault(); save(); }}>
      <h2 id="af-title" class="font-semibold">{editing ? 'Ubah aset' : 'Tambah aset'}</h2>
      {#if formError}<p class="rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert">{formError}</p>{/if}
      <div class="grid items-start gap-3 sm:grid-cols-6">
        <div class="sm:col-span-4"><label class="label" for="af-name">Nama aset</label><input class="input" id="af-name" maxlength="120" placeholder="Laptop Lenovo ThinkPad" bind:value={form.name} required /></div>
        <div class="sm:col-span-2"><label class="label" for="af-code">Kode</label><input class="input" id="af-code" maxlength="40" placeholder="LP-001" pattern="\S+" title="Tanpa spasi" bind:value={form.code} required /></div>
        <div class="sm:col-span-2"><label class="label" for="af-cat">Kategori</label><select class="input" id="af-cat" bind:value={form.category}>{#each Object.entries(categories) as [k, v] (k)}<option value={k}>{v.label}</option>{/each}</select></div>
        <div class="sm:col-span-2"><label class="label" for="af-status">Status</label><select class="input" id="af-status" bind:value={form.status}>{#each Object.entries(statuses) as [k, v] (k)}<option value={k}>{v}</option>{/each}</select></div>
        <div class="sm:col-span-2"><label class="label" for="af-cond">Kondisi</label><select class="input" id="af-cond" bind:value={form.condition}>{#each Object.entries(conditions) as [k, v] (k)}<option value={k}>{v[0]}</option>{/each}</select></div>
        <div class="sm:col-span-3"><label class="label" for="af-serial">Nomor seri / plat</label><input class="input" id="af-serial" maxlength="100" bind:value={form.serial_no} /></div>
        <div class="sm:col-span-3"><label class="label" for="af-loc">Lokasi</label><input class="input" id="af-loc" maxlength="120" bind:value={form.location} /></div>
        <div class="sm:col-span-3"><label class="label" for="af-date">Tanggal beli</label><input class="input" id="af-date" type="date" bind:value={form.purchase_date} /></div>
        <div class="sm:col-span-3"><label class="label" for="af-price">Harga beli</label><MoneyInput class="input" id="af-price" bind:value={form.purchase_price} /></div>
        <div class="sm:col-span-3"><label class="label" for="af-war">Garansi sampai</label><input class="input" id="af-war" type="date" bind:value={form.warranty_until} /></div>
        <div class="sm:col-span-3">
          <label class="label" for="af-life">Masa manfaat (bulan)</label><input class="input" id="af-life" type="number" min="0" max="600" step="1" bind:value={form.useful_life_months} />
          <p class="mt-1 text-xs text-slate-500">Dasar nilai buku garis lurus. 0 = tidak disusutkan.</p>
        </div>
        <div class="sm:col-span-6"><label class="label" for="af-notes">Catatan</label><textarea class="input" id="af-notes" rows="2" maxlength="500" bind:value={form.notes}></textarea></div>
      </div>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-outline" onclick={() => (editing = null)}>Batal</button>
        <button class="btn btn-primary" disabled={busy}>Simpan</button>
      </div>
    </form>
  </dialog>
{/if}
