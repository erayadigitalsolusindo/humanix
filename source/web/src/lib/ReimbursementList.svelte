<script lang="ts">
  // Pengajuan reimbursement: daftar, nota, keputusan, dan formulir. Izinnya terpisah dari laporan.
  import { onMount } from 'svelte';
  import { act, errText } from '#lib/act';
  import { notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import ApprovalSteps from '#lib/ApprovalSteps.svelte';
  import { activeEmployees, fmtDate, type EmployeeOption } from '#lib/employee';
  import MoneyInput from '#lib/MoneyInput.svelte';
  import { rp } from '#lib/payroll';

  type Reimb = { id: string; employee_name: string; category: string; expense_date: string; amount: number; note?: string; status: string; review_note?: string; attachment_count?: number };
  let { canCreate, canApprove }: { canCreate: boolean; canApprove: boolean } = $props();
  const labels: Record<string, [string, string]> = { pending: ['Menunggu', 'badge-warning'], approved: ['Disetujui', 'badge-success'], rejected: ['Ditolak', 'badge-danger'], cancelled: ['Dibatalkan', 'badge-neutral'] };
  const blank = () => ({ employee_id: '', category: '', expense_date: new Date().toLocaleDateString('sv-SE', { timeZone: 'Asia/Jakarta' }), amount: 0, note: '' });

  let items = $state.raw<Reimb[]>([]);
  let employees = $state.raw<EmployeeOption[]>([]);
  let loading = $state(true);
  let error = $state('');
  let search = $state('');
  let status = $state('');
  let busy = $state(false);
  let adding = $state(false);
  let form = $state(blank());
  let formError = $state('');
  let receipts = $state.raw<{ of: Reimb; images: string[] } | null>(null);

  const modal = (el: HTMLDialogElement) => el.showModal();
  const pending = $derived(items.filter((r) => r.status === 'pending'));
  const rows = $derived(items.filter((r) => (!status || r.status === status) && `${r.employee_name} ${r.category} ${r.note ?? ''}`.toLowerCase().includes(search.trim().toLowerCase())));

  async function load() {
    error = '';
    try {
      items = (await api<{ items: Reimb[] }>('/api/v1/reimbursements')).items;
    } catch (err) {
      error = errText(err, 'Gagal memuat reimbursement.');
    } finally {
      loading = false;
    }
  }
  onMount(load);

  async function openForm() {
    form = blank();
    formError = '';
    adding = true;
    if (employees.length) return;
    try { employees = await activeEmployees(); } catch (err) { formError = errText(err, 'Gagal memuat daftar karyawan.'); }
  }
  async function submit() {
    busy = true;
    formError = '';
    try {
      await api('/api/v1/reimbursements', { method: 'POST', body: JSON.stringify(form) });
      notify('success', 'Reimbursement dicatat. Setelah disetujui, ikut dibayar di payroll bulan berikutnya.');
      adding = false;
      await load();
    } catch (err) {
      formError = errText(err, 'Gagal menyimpan reimbursement.');
    } finally {
      busy = false;
    }
  }
  async function review(r: Reimb, approve: boolean) {
    busy = true;
    try {
      const res = await api<{ status: string }>(`/api/v1/reimbursements/${r.id}/${approve ? 'approve' : 'reject'}`, { method: 'POST' });
      notify('success', res.status === 'pending' ? 'Tahap ini disetujui, menunggu tahap berikutnya.' : `Reimbursement ${r.employee_name} ${approve ? 'disetujui' : 'ditolak'}.`);
      await load();
    } catch (err) {
      notify('danger', errText(err, 'Gagal memproses reimbursement.'));
    } finally {
      busy = false;
    }
  }
  async function showReceipts(r: Reimb) {
    try { receipts = { of: r, images: (await api<{ items: string[] }>(`/api/v1/reimbursements/${r.id}/attachments`)).items }; } catch (err) { notify('danger', errText(err, 'Gagal memuat foto nota.')); }
  }
</script>

{#if error}<p class="p-8 text-center text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>
{:else if loading}<p class="p-8 text-center text-sm text-slate-500">Memuat…</p>
{:else}
  <div class="flex flex-wrap items-center gap-2 border-b border-slate-200 p-3">
    <p class="w-full text-sm text-slate-500 lg:w-auto lg:pr-3">{pending.length ? `${pending.length} menunggu persetujuan, ${rp(pending.reduce((n, r) => n + r.amount, 0))}` : 'Tidak ada yang menunggu persetujuan'}</p>
    <div class="relative min-w-52 flex-1"><i class="icon-search absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-400" aria-hidden="true"></i><input type="search" class="input !pl-8" placeholder="Cari karyawan, kategori, atau catatan…" aria-label="Cari reimbursement" data-nofl bind:value={search} /></div>
    <select class="input !w-auto" aria-label="Status" bind:value={status}><option value="">Semua status</option>{#each Object.entries(labels) as [k, v] (k)}<option value={k}>{v[0]}</option>{/each}</select>
    {#if canCreate}<button class="btn btn-primary" onclick={openForm}>Tambah reimbursement</button>{/if}
  </div>
  <div class="overflow-x-auto">
    <table class="table" data-nofilter>
      <thead><tr><th>Karyawan</th><th>Kategori</th><th>Tanggal</th><th class="!text-right">Nominal</th><th>Catatan</th><th>Status</th><th><span class="sr-only">Aksi</span></th></tr></thead>
      <tbody>
        {#each rows as r (r.id)}
          <tr>
            <td class="font-medium">{r.employee_name}</td>
            <td>{r.category}{#if r.attachment_count}<button class="ml-2 text-xs text-primary-700 underline !normal-case" data-noicon onclick={() => showReceipts(r)}>{r.attachment_count} nota</button>{/if}</td>
            <td>{fmtDate(r.expense_date)}</td><td class="text-right tabular-nums">{rp(r.amount)}</td>
            <td class="!whitespace-normal">{[r.note, r.review_note].filter(Boolean).join('. ') || '—'}</td>
            <td><span class="badge {labels[r.status]?.[1] ?? 'badge-neutral'}">{labels[r.status]?.[0] ?? r.status}</span><ApprovalSteps type="reimbursement" id={r.id} /></td>
            <td class="w-px text-right">{#if r.status === 'pending' && canApprove}<button class="btn btn-success btn-sm" disabled={busy} onclick={() => review(r, true)}>Setujui</button> <button class="btn btn-danger btn-sm" disabled={busy} onclick={() => review(r, false)}>Tolak</button>{/if}</td>
          </tr>
        {:else}<tr><td colspan="7" class="!py-12 text-center text-slate-500">{items.length ? 'Tidak ada reimbursement yang cocok.' : 'Belum ada reimbursement.'}</td></tr>{/each}
      </tbody>
    </table>
  </div>
{/if}

{#if adding}
  <dialog {@attach modal} aria-labelledby="rb-title" class="m-auto w-[min(94vw,30rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => (adding = false)}>
    <form class="space-y-4 p-5" onsubmit={(e) => { e.preventDefault(); submit(); }}>
      <h2 id="rb-title" class="font-semibold">Tambah reimbursement</h2>
      {#if formError}<p class="rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert">{formError}</p>{/if}
      <div class="grid items-start gap-3 sm:grid-cols-2">
        <div class="sm:col-span-2"><label class="label" for="rb-emp">Karyawan</label><select class="input" id="rb-emp" bind:value={form.employee_id} required><option value="">Pilih karyawan…</option>{#each employees as e (e.id)}<option value={e.id}>{e.name} ({e.employee_no})</option>{/each}</select></div>
        <div><label class="label" for="rb-cat">Kategori</label><input class="input" id="rb-cat" placeholder="Transport" bind:value={form.category} required /></div>
        <div><label class="label" for="rb-date">Tanggal pengeluaran</label><input class="input" id="rb-date" type="date" bind:value={form.expense_date} required /></div>
        <div><label class="label" for="rb-amt">Nominal (Rp)</label><MoneyInput class="input" id="rb-amt" bind:value={form.amount} required /></div>
        <div><label class="label" for="rb-note">Catatan</label><input class="input" id="rb-note" bind:value={form.note} /></div>
      </div>
      <div class="flex justify-end gap-2"><button type="button" class="btn btn-outline" onclick={() => (adding = false)}>Batal</button><button class="btn btn-primary" disabled={busy}>Simpan</button></div>
    </form>
  </dialog>
{/if}

{#if receipts}
  <dialog {@attach modal} aria-labelledby="rn-title" class="m-auto w-[min(94vw,44rem)] rounded-2xl border border-slate-200 bg-white p-5 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => (receipts = null)}>
    <h2 id="rn-title" class="font-semibold">Nota {receipts.of.employee_name}, {rp(receipts.of.amount)}</h2>
    <div class="mt-4 grid gap-3 sm:grid-cols-2">
      {#each receipts.images as src, i (i)}<a href={src} download="nota-{receipts.of.id}-{i + 1}.jpg" title="Unduh nota {i + 1}"><img {src} alt="Nota {i + 1}" class="max-h-96 w-full rounded-lg border border-slate-200 object-contain" /></a>{/each}
    </div>
    <div class="mt-4 flex justify-end"><button class="btn btn-outline" onclick={() => (receipts = null)}>Tutup</button></div>
  </dialog>
{/if}
