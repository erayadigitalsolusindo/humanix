<script lang="ts">
  // Detail satu aset: ringkasan, serah terima/kembali, riwayat pemegang, dan catatan perawatan.
  import { onMount } from 'svelte';
  import { act, errText } from '#lib/act';
  import { ask } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { availability, availabilityMeta, categories, conditions, rp, statuses, todayWib, type Asset, type Assignment, type Maintenance } from '#lib/assets';
  import { fmtDate, type EmployeeOption } from '#lib/employee';
  import MoneyInput from '#lib/MoneyInput.svelte';

  let { asset, employees, start = 'info', canEdit, canDelete, onclose, onedit, onchanged }:
    { asset: Asset; employees: EmployeeOption[]; start?: 'info' | 'hand'; canEdit: boolean; canDelete: boolean; onclose: () => void; onedit: () => void; onchanged: () => void } = $props();

  let tab = $state<'info' | 'history' | 'service'>('info');
  let hand = $state(false); // form serah terima / pengembalian terbuka
  let history = $state<Assignment[]>([]);
  let services = $state<Maintenance[]>([]);
  let loading = $state(true);
  let error = $state('');
  let busy = $state(false);
  let assign = $state({ employee_id: '', note: '' });
  let back = $state({ condition: 'good', note: '' });
  const blank = () => ({ service_date: todayWib(), description: '', vendor: '', cost: 0, next_service_date: '' });
  let service = $state(blank());

  const modal = (el: HTMLDialogElement) => el.showModal();
  const avail = $derived(availability(asset));
  const facts = $derived<[string, string][]>([
    ['Kategori', categories[asset.category]?.label ?? asset.category],
    ['Nomor seri', asset.serial_no || '—'],
    ['Lokasi', asset.location || '—'],
    ['Status', statuses[asset.status]],
    ['Tanggal beli', fmtDate(asset.purchase_date)],
    ['Harga beli', rp(asset.purchase_price)],
    ['Nilai buku', rp(asset.book_value)],
    ['Masa manfaat', asset.useful_life_months ? `${asset.useful_life_months} bulan` : 'Tidak disusutkan'],
    ['Garansi sampai', fmtDate(asset.warranty_until)],
    ['Servis berikutnya', fmtDate(asset.next_service_date)],
    ['Biaya perawatan', rp(asset.maintenance_cost)]
  ]);

  async function load() {
    error = '';
    try {
      const [h, m] = await Promise.all([
        api<{ items: Assignment[] }>(`/api/v1/assets/assignments?asset_id=${asset.id}`),
        api<{ items: Maintenance[] }>(`/api/v1/assets/${asset.id}/maintenance`)
      ]);
      history = h.items;
      services = m.items;
    } catch (err) {
      error = errText(err, 'Gagal memuat riwayat aset.');
    } finally {
      loading = false;
    }
  }
  onMount(() => { back.condition = asset.condition; hand = start === 'hand'; load(); });

  async function run(fn: () => Promise<unknown>, ok: string, fallback: string) {
    busy = true;
    const done = await act(fn, ok, fallback);
    busy = false;
    if (done) { onchanged(); await load(); }
    return done;
  }
  const post = (path: string, body: unknown) => api(`/api/v1/assets/${asset.id}/${path}`, { method: 'POST', body: JSON.stringify(body) });

  async function submitHand() {
    const ok = asset.employee_id
      ? await run(() => post('return', back), `${asset.code} dikembalikan.`, 'Gagal mengembalikan aset.')
      : await run(() => post('assign', assign), `${asset.code} diserahkan.`, 'Gagal menyerahkan aset.');
    if (ok) { hand = false; assign = { employee_id: '', note: '' }; back = { condition: asset.condition, note: '' }; }
  }
  async function addService() {
    if (await run(() => post('maintenance', service), 'Catatan perawatan disimpan.', 'Gagal menyimpan perawatan.')) service = blank();
  }
  async function removeService(m: Maintenance) {
    if (!(await ask(`Hapus catatan perawatan "${m.description}"?`, 'danger'))) return;
    await run(() => api(`/api/v1/assets/${asset.id}/maintenance/${m.id}`, { method: 'DELETE' }), 'Catatan perawatan dihapus.', 'Gagal menghapus perawatan.');
  }
  async function remove() {
    if (!(await ask(`Hapus aset ${asset.code} (${asset.name}) beserta seluruh riwayatnya? Bila aset dijual atau dibuang, ubah statusnya menjadi Dilepas agar riwayat tetap ada.`, 'danger'))) return;
    if (await act(() => api(`/api/v1/assets/${asset.id}`, { method: 'DELETE' }), `${asset.code} dihapus.`, 'Gagal menghapus aset.')) { onchanged(); onclose(); }
  }
</script>

<dialog {@attach modal} aria-labelledby="ad-title" class="m-auto max-h-[92vh] w-[min(96vw,48rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" {onclose}>
  <header class="flex items-start gap-3 border-b border-slate-200 p-5">
    <span class="grid h-11 w-11 flex-none place-items-center rounded-xl bg-primary-100 text-xl text-primary-900"><i class="icon-{categories[asset.category]?.icon ?? 'package'}" aria-hidden="true"></i></span>
    <div class="min-w-0 flex-1">
      <h2 id="ad-title" class="font-semibold normal-case">{asset.name}</h2>
      <p class="mt-0.5 flex flex-wrap items-center gap-2 text-sm text-slate-500">
        <span class="font-mono text-xs">{asset.code}</span>
        <span class="badge {availabilityMeta[avail][1]}">{availabilityMeta[avail][0]}</span>
        <span class="badge {conditions[asset.condition]?.[1]}">Kondisi {conditions[asset.condition]?.[0].toLowerCase()}</span>
      </p>
    </div>
    <button class="btn btn-ghost btn-icon" data-noicon aria-label="Tutup" onclick={onclose}><i class="icon-x" aria-hidden="true"></i></button>
  </header>

  <div class="flex flex-wrap items-center justify-between gap-3 bg-slate-50 px-5 py-3 text-sm">
    {#if asset.employee_id}
      <p>Dipegang <strong>{asset.employee_name}</strong>{asset.department ? `, ${asset.department}` : ''} sejak {fmtDate(asset.assigned_at)}</p>
    {:else}<p class="text-slate-500">Tidak sedang dipegang karyawan.</p>{/if}
    {#if canEdit && !hand && (asset.employee_id || asset.status === 'active')}
      <button class="btn btn-primary" data-noicon onclick={() => (hand = true)}><i class="icon-{asset.employee_id ? 'undo-2' : 'user-check'}" aria-hidden="true"></i>{asset.employee_id ? 'Kembalikan' : 'Serahkan'}</button>
    {/if}
  </div>
  {#if hand}
    <form class="grid items-start gap-3 border-b border-slate-200 bg-slate-50 px-5 pb-4 pt-2 sm:grid-cols-2" onsubmit={(e) => { e.preventDefault(); submitHand(); }}>
      {#if asset.employee_id}
        <div><label class="label" for="ad-cond">Kondisi saat kembali</label><select class="input" id="ad-cond" bind:value={back.condition}>{#each Object.entries(conditions) as [k, v] (k)}<option value={k}>{v[0]}</option>{/each}</select></div>
        <div><label class="label" for="ad-bnote">Catatan pengembalian</label><input class="input" id="ad-bnote" maxlength="200" bind:value={back.note} /></div>
      {:else}
        <div><label class="label" for="ad-emp">Karyawan</label><select class="input" id="ad-emp" bind:value={assign.employee_id} required><option value="">Pilih karyawan…</option>{#each employees as e (e.id)}<option value={e.id}>{e.name} ({e.employee_no})</option>{/each}</select></div>
        <div><label class="label" for="ad-note">Catatan serah terima</label><input class="input" id="ad-note" maxlength="200" bind:value={assign.note} /></div>
      {/if}
      <div class="flex justify-end gap-2 sm:col-span-2">
        <button type="button" class="btn btn-outline" onclick={() => (hand = false)}>Batal</button>
        <button class="btn btn-primary" disabled={busy}>{asset.employee_id ? 'Terima kembali' : 'Serahkan aset'}</button>
      </div>
    </form>
  {/if}

  <div class="tabs-bar px-5">
    <button class="tab {tab === 'info' ? 'active' : ''}" onclick={() => (tab = 'info')}>Informasi</button>
    <button class="tab {tab === 'history' ? 'active' : ''}" onclick={() => (tab = 'history')}>Riwayat pemegang</button>
    <button class="tab {tab === 'service' ? 'active' : ''}" onclick={() => (tab = 'service')}>Perawatan</button>
  </div>
  <div class="min-h-64 p-5 text-sm">
    {#if tab === 'info'}
      <dl class="grid gap-x-6 gap-y-3 sm:grid-cols-3">
        {#each facts as [k, v] (k)}<div><dt class="text-xs text-slate-500">{k}</dt><dd class="font-medium tabular-nums">{v}</dd></div>{/each}
      </dl>
      {#if asset.notes}<p class="mt-4 whitespace-pre-line border-t border-slate-200 pt-3">{asset.notes}</p>{/if}
    {:else if error}
      <p class="text-danger" role="alert">{error} <button class="btn btn-outline btn-sm" onclick={load}>Muat ulang</button></p>
    {:else if loading}<p class="text-slate-500">Memuat…</p>
    {:else if tab === 'history'}
      <ol class="space-y-4 border-l-2 border-slate-200 pl-4">
        {#each history as h (h.id)}
          <li class="relative !mb-0">
            <span class="absolute -left-[1.4rem] top-1.5 h-2.5 w-2.5 rounded-full {h.returned_at ? 'bg-slate-300' : 'bg-primary-600'}"></span>
            <p class="font-medium">{h.employee_name}</p>
            <p class="text-xs text-slate-500">{fmtDate(h.assigned_at)} – {h.returned_at ? fmtDate(h.returned_at) : 'sekarang'}</p>
            {#if h.note}<p class="mt-0.5">{h.note}</p>{/if}
            {#if h.return_condition || h.return_note}<p class="mt-0.5 text-slate-500">Kembali{h.return_condition ? ` dalam kondisi ${conditions[h.return_condition][0].toLowerCase()}` : ''}{h.return_note ? `: ${h.return_note}` : ''}</p>{/if}
          </li>
        {:else}<li class="text-slate-500">Belum pernah diserahkan ke karyawan.</li>{/each}
      </ol>
    {:else}
      {#if canEdit}
        <form class="mb-4 grid items-start gap-3 rounded-xl border border-slate-200 p-3 sm:grid-cols-6" onsubmit={(e) => { e.preventDefault(); addService(); }}>
          <div class="sm:col-span-4"><label class="label" for="ad-desc">Pekerjaan</label><input class="input" id="ad-desc" maxlength="300" placeholder="Ganti oli" bind:value={service.description} required /></div>
          <div class="sm:col-span-2"><label class="label" for="ad-date">Tanggal servis</label><input class="input" id="ad-date" type="date" bind:value={service.service_date} required /></div>
          <div class="sm:col-span-2"><label class="label" for="ad-vendor">Bengkel / vendor</label><input class="input" id="ad-vendor" maxlength="120" bind:value={service.vendor} /></div>
          <div class="sm:col-span-2"><label class="label" for="ad-cost">Biaya</label><MoneyInput class="input" id="ad-cost" bind:value={service.cost} /></div>
          <div class="sm:col-span-2"><label class="label" for="ad-next">Servis berikutnya</label><input class="input" id="ad-next" type="date" bind:value={service.next_service_date} /></div>
          <div class="text-right sm:col-span-6"><button class="btn btn-primary" disabled={busy}>Tambah catatan</button></div>
        </form>
      {/if}
      <ul class="divide-y divide-slate-200">
        {#each services as m (m.id)}
          <li class="!mb-0 flex items-start justify-between gap-3 py-2.5">
            <div><p class="font-medium">{m.description}</p><p class="text-xs text-slate-500">{fmtDate(m.service_date)}{m.vendor ? `, ${m.vendor}` : ''}{m.next_service_date ? `. Berikutnya ${fmtDate(m.next_service_date)}` : ''}</p></div>
            <span class="flex items-center gap-2 whitespace-nowrap tabular-nums">{rp(m.cost)}{#if canEdit}<button class="btn btn-ghost btn-sm text-danger" data-noicon aria-label="Hapus {m.description}" disabled={busy} onclick={() => removeService(m)}><i class="icon-trash-2" aria-hidden="true"></i></button>{/if}</span>
          </li>
        {:else}<li class="py-2 text-slate-500">Belum ada catatan perawatan.</li>{/each}
      </ul>
    {/if}
  </div>
  {#if canEdit || canDelete}
    <footer class="flex justify-between gap-2 border-t border-slate-200 px-5 py-3">
      {#if canDelete}<button class="btn btn-ghost text-danger" disabled={busy || !!asset.employee_id} title={asset.employee_id ? 'Kembalikan dulu sebelum dihapus' : undefined} onclick={remove}>Hapus</button>{:else}<span></span>{/if}
      {#if canEdit}<button class="btn btn-outline" onclick={onedit}>Ubah data</button>{/if}
    </footer>
  {/if}
</dialog>
