<script lang="ts">
  // Pengajuan WFH / WFA berbatas tanggal: daftar (50 per muat dari server), keputusan, pencabutan, dan formulir.
  import { onMount } from 'svelte';
  import { act, errText } from '#lib/act';
  import { ask, notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import ApprovalSteps from '#lib/ApprovalSteps.svelte';
  import { wibToday } from '#lib/attendance';
  import { auth } from '#lib/auth.svelte';
  import { fmtDate, type EmployeeOption } from '#lib/employee';

  type Item = { id: string; employee_name: string; department_name: string; kind: 'wfh' | 'wfa'; start_date: string; end_date: string; reason: string; status: string; review_note?: string };
  let { canEdit, canApprove }: { canEdit: boolean; canApprove: boolean } = $props();

  const labels: Record<string, [string, string]> = { pending: ['Menunggu', 'badge-warning'], approved: ['Disetujui', 'badge-success'], rejected: ['Ditolak', 'badge-danger'], cancelled: ['Dibatalkan', 'badge-neutral'] };
  const kinds = { wfh: 'Work From Home', wfa: 'Work From Anywhere' };
  const base = '/api/v1/remote-work-requests';
  const mine = '/api/mobile/v1/me/remote-work-requests';
  const today = wibToday();
  // Sama dengan server: tanpa izin ini daftar hanya berisi pengajuan sendiri.
  const ownOnly = $derived(!canApprove && !auth.can('employees', 'view'));

  let items = $state<Item[]>([]);
  let more = $state(false);
  let status = $state('');
  let search = $state('');
  let loading = $state(true);
  let error = $state('');
  let busy = $state(false);
  let seq = 0;

  async function load(append = false) {
    const n = ++seq;
    loading = true;
    error = '';
    const q = new URLSearchParams({ status, search: search.trim() });
    if (append) q.set('before', items[items.length - 1].id);
    try {
      const r = await api<{ items: Item[]; has_more: boolean }>(`${base}?${q}`);
      if (n !== seq) return;
      items = append ? [...items, ...r.items] : r.items;
      more = r.has_more;
    } catch (err) {
      if (n === seq) error = errText(err, 'Gagal memuat pengajuan WFH / WFA.');
    } finally {
      if (n === seq) loading = false;
    }
  }
  onMount(() => { load(); });

  async function run(path: string, ok: string) {
    busy = true;
    if (await act(() => api(path, { method: 'POST', body: JSON.stringify({ note: '' }) }), ok, 'Gagal memproses pengajuan.')) await load();
    busy = false;
  }
  const review = (x: Item, approve: boolean) => run(`${base}/${x.id}/${approve ? 'approve' : 'reject'}`, approve ? `Persetujuan untuk ${x.employee_name} dicatat.` : `Pengajuan ${x.employee_name} ditolak.`);
  async function revoke(x: Item) {
    if (await ask(`Cabut izin ${x.kind.toUpperCase()} ${x.employee_name}? Presensi berikutnya, termasuk pulang hari ini, harus di dalam radius kantor.`, 'danger')) await run(`${base}/${x.id}/cancel`, `Izin ${x.employee_name} dicabut.`);
  }
  async function cancelMine(x: Item) {
    if (await ask('Batalkan pengajuan ini?')) await run(`${mine}/${x.id}/cancel`, 'Pengajuan dibatalkan.');
  }

  // ---- Hapus ----
  const canDelete = $derived(auth.can('attendance', 'delete'));
  const shift = (days: number) => new Date(Date.parse(today) + days * 86400000).toISOString().slice(0, 10);
  const yesterday = shift(-1);
  // Sama dengan server: hanya yang sudah selesai; izin disetujui menunggu sehari (pulang shift malam).
  const finished = (x: Item) => x.status === 'rejected' || x.status === 'cancelled' || (x.status === 'approved' && x.end_date < yesterday);
  let purgeOpen = $state(false);
  let purgeBefore = $state('');
  let purged = $state(0);
  let purgeError = $state('');

  async function remove(x: Item) {
    if (!(await ask(`Hapus permanen pengajuan ${x.kind.toUpperCase()} ${x.employee_name}, ${fmtDate(x.start_date)} – ${fmtDate(x.end_date)}? Catatan presensinya tetap ada.`, 'danger'))) return;
    busy = true;
    if (await act(() => api(`${base}/${x.id}`, { method: 'DELETE' }), 'Pengajuan dihapus.', 'Gagal menghapus pengajuan.')) {
      items = items.filter((i) => i.id !== x.id);
      if (!items.length) await load();
    }
    busy = false;
  }
  async function purge() {
    busy = true;
    purged = 0;
    purgeError = '';
    try {
      for (let next = true; next; ) {
        const r = await api<{ deleted: number; has_more: boolean }>(`${base}?before=${purgeBefore}`, { method: 'DELETE' });
        purged += r.deleted;
        next = r.has_more;
      }
      purgeOpen = false;
      notify('success', purged ? `${purged.toLocaleString('id-ID')} pengajuan dihapus.` : 'Tidak ada pengajuan selesai sebelum tanggal itu.');
    } catch (err) {
      purgeError = `${errText(err, 'Gagal menghapus riwayat.')}${purged ? ` ${purged.toLocaleString('id-ID')} pengajuan sudah terhapus.` : ''}`;
    } finally {
      busy = false;
      await load();
    }
  }

  // ---- Formulir ----
  const blank = () => ({ employee_id: '', kind: 'wfh', start_date: today, end_date: today, reason: '' });
  let open = $state(false);
  let form = $state(blank());
  let formError = $state('');
  let found = $state<EmployeeOption[]>([]);
  let foundMore = $state(false);
  let foundQ = $state('');
  let picked = $state<EmployeeOption | null>(null);
  const options = $derived(picked && !found.some((e) => e.id === picked!.id) ? [picked, ...found] : found);
  const modal = (el: HTMLDialogElement) => el.showModal();

  // Karyawan dicari di server (20 teratas), tidak memuat seluruh daftar.
  let findSeq = 0;
  async function find(q: string) {
    const n = ++findSeq;
    try {
      const r = await api<{ items: EmployeeOption[] }>(`/api/v1/employees?${new URLSearchParams({ status: 'active', limit: '20', search: q })}`);
      if (n !== findSeq) return;
      found = r.items;
      foundMore = r.items.length === 20;
      foundQ = q;
    } catch (err) {
      if (n === findSeq) formError = errText(err, 'Gagal mencari karyawan.');
    }
  }
  const remote = (el: HTMLSelectElement) => {
    const on = (e: Event) => { find((e as CustomEvent<string>).detail); };
    el.addEventListener('optsearch', on);
    return () => el.removeEventListener('optsearch', on);
  };

  function create() {
    form = blank();
    picked = null;
    formError = '';
    open = true;
    if (canEdit) find('');
  }
  async function submit() {
    busy = true;
    formError = '';
    try {
      const { employee_id, ...own } = form;
      await api(canEdit ? base : mine, { method: 'POST', body: JSON.stringify(canEdit ? { employee_id, ...own } : own) });
      open = false;
      notify('success', 'Pengajuan dibuat dan menunggu persetujuan.');
      await load();
    } catch (err) {
      formError = errText(err, 'Gagal membuat pengajuan.');
    } finally {
      busy = false;
    }
  }
</script>

<section class="card mt-4 overflow-hidden">
  <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 p-3">
    <div class="flex flex-wrap gap-2">
      <select class="input !w-auto" aria-label="Status pengajuan" bind:value={status} onchange={() => load()}><option value="">Semua status</option>{#each Object.entries(labels) as [k, v] (k)}<option value={k}>{v[0]}</option>{/each}</select>
      {#if !ownOnly}<input class="input !w-56" type="search" aria-label="Cari nama karyawan" placeholder="Cari nama, lalu Enter" bind:value={search} onchange={() => load()} />{/if}
    </div>
    <div class="flex flex-wrap gap-2">
      {#if canDelete}<button class="btn btn-outline" onclick={() => { purgeBefore = shift(-365); purged = 0; purgeError = ''; purgeOpen = true; }} disabled={busy}>Hapus riwayat lama</button>{/if}
      <button class="btn btn-primary" onclick={create}>Ajukan WFH / WFA</button>
    </div>
  </div>
  {#if error}<p class="p-3 text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={() => load()}>Muat ulang</button></p>{/if}
  <div class="overflow-x-auto">
    <table class="table" data-nofilter>
      <thead><tr><th>Karyawan</th><th>Jenis</th><th>Berlaku</th><th>Alasan</th><th>Status</th><th><span class="sr-only">Aksi</span></th></tr></thead>
      <tbody>
        {#each items as x (x.id)}
          <tr>
            <td><span class="font-medium">{x.employee_name}</span>{#if x.department_name}<p class="text-xs text-slate-500">{x.department_name}</p>{/if}</td>
            <td><span class="badge badge-info" title={kinds[x.kind]}>{x.kind.toUpperCase()}</span></td>
            <td class="tabular-nums">{fmtDate(x.start_date)}{#if x.end_date !== x.start_date} – {fmtDate(x.end_date)}{/if}</td>
            <td class="max-w-xs !whitespace-normal">{x.reason}{#if x.review_note}<p class="text-xs text-slate-500">{x.review_note}</p>{/if}</td>
            <td><span class="badge {labels[x.status]?.[1] ?? 'badge-neutral'}">{labels[x.status]?.[0] ?? x.status}</span><ApprovalSteps type="remote_work" id={x.id} /></td>
            <td class="w-px whitespace-nowrap text-right">
              {#if x.status === 'pending' && canApprove}
                <button class="btn btn-success btn-sm" onclick={() => review(x, true)} disabled={busy}>Setujui</button> <button class="btn btn-danger btn-sm" onclick={() => review(x, false)} disabled={busy}>Tolak</button>
              {:else if x.status === 'approved' && canApprove && x.end_date >= today}
                <button class="btn btn-outline btn-sm" onclick={() => revoke(x)} disabled={busy}>Cabut izin</button>
              {:else if x.status === 'pending' && ownOnly}
                <button class="btn btn-outline btn-sm" onclick={() => cancelMine(x)} disabled={busy}>Batalkan</button>
              {/if}
              {#if canDelete && finished(x)}<button class="btn btn-outline btn-sm" onclick={() => remove(x)} disabled={busy}>Hapus</button>{/if}
            </td>
          </tr>
        {:else}<tr><td colspan="6" class="!py-10 text-center text-slate-500">{loading ? 'Memuat…' : 'Tidak ada pengajuan WFH / WFA.'}</td></tr>{/each}
      </tbody>
    </table>
  </div>
  {#if more}<div class="border-t border-slate-200 p-3 text-center"><button class="btn btn-outline btn-sm" onclick={() => load(true)} disabled={loading}>Muat lebih banyak</button></div>{/if}
</section>

{#if purgeOpen}
  <dialog {@attach modal} aria-labelledby="rp-title" class="m-auto w-[min(94vw,28rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" oncancel={(e) => { if (busy) e.preventDefault(); }} onclose={() => (purgeOpen = false)}>
    <form class="space-y-4 p-5" onsubmit={(e) => { e.preventDefault(); purge(); }}>
      <h2 id="rp-title" class="font-semibold">Hapus riwayat lama</h2>
      {#if purgeError}<p class="rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert">{purgeError}</p>{/if}
      <div><label class="label" for="rp-before">Berakhir sebelum tanggal</label><input class="input" id="rp-before" type="date" max={today} bind:value={purgeBefore} required /></div>
      <p class="text-xs text-slate-500">Menghapus permanen pengajuan semua karyawan yang ditolak, dibatalkan, atau izinnya sudah berakhir. Pengajuan yang menunggu atau masih berlaku dan catatan presensi tidak ikut terhapus.</p>
      {#if busy}<p class="text-sm" role="status">{purged.toLocaleString('id-ID')} pengajuan terhapus…</p>{/if}
      <div class="flex justify-end gap-2"><button type="button" class="btn btn-outline" onclick={() => (purgeOpen = false)} disabled={busy}>Batal</button><button class="btn btn-danger" disabled={busy}>Hapus permanen</button></div>
    </form>
  </dialog>
{/if}

{#if open}
  <dialog {@attach modal} aria-labelledby="rw-title" class="m-auto w-[min(94vw,30rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => (open = false)}>
    <form class="space-y-4 p-5" onsubmit={(e) => { e.preventDefault(); submit(); }}>
      <h2 id="rw-title" class="font-semibold">Ajukan WFH / WFA</h2>
      {#if formError}<p class="rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert">{formError}</p>{/if}
      <div class="grid items-start gap-3 sm:grid-cols-2">
        {#if canEdit}
          <div class="sm:col-span-2"><label class="label" for="rw-emp">Karyawan</label>
            <select class="input" id="rw-emp" data-remote data-q={foundQ} data-more={foundMore ? '' : undefined} {@attach remote} bind:value={form.employee_id} onchange={() => (picked = options.find((e) => e.id === form.employee_id) ?? null)} required>
              <option value="">Pilih karyawan…</option>{#each options as e (e.id)}<option value={e.id} data-r={found.includes(e) ? '' : undefined}>{e.name} ({e.employee_no})</option>{/each}
            </select>
          </div>
        {/if}
        <div class="sm:col-span-2"><label class="label" for="rw-kind">Jenis</label><select class="input" id="rw-kind" bind:value={form.kind}>{#each Object.entries(kinds) as [k, v] (k)}<option value={k}>{v} ({k.toUpperCase()})</option>{/each}</select></div>
        <div><label class="label" for="rw-from">Mulai</label><input class="input" id="rw-from" type="date" min={today} bind:value={form.start_date} onchange={() => { if (form.end_date < form.start_date) form.end_date = form.start_date; }} required /></div>
        <div><label class="label" for="rw-to">Sampai</label><input class="input" id="rw-to" type="date" min={form.start_date} bind:value={form.end_date} required /></div>
        <div class="sm:col-span-2"><label class="label" for="rw-reason">Alasan</label><input class="input" id="rw-reason" maxlength="500" bind:value={form.reason} required /></div>
      </div>
      <p class="text-xs text-slate-500">Setelah disetujui, presensi di luar radius kantor diterima hanya pada tanggal di atas, walau departemennya tidak diizinkan WFH.</p>
      <div class="flex justify-end gap-2"><button type="button" class="btn btn-outline" onclick={() => (open = false)}>Batal</button><button class="btn btn-primary" disabled={busy}>Kirim pengajuan</button></div>
    </form>
  </dialog>
{/if}
