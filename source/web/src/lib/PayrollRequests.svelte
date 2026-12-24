<script lang="ts">
  // Tab lembur dan kasbon: daftar pengajuan, keputusan, dan formulir. Izinnya terpisah dari payroll.
  import { onMount } from 'svelte';
  import { act, errText } from '#lib/act';
  import { api } from '#lib/api';
  import ApprovalSteps from '#lib/ApprovalSteps.svelte';
  import { activeEmployees, fmtDate, type EmployeeOption } from '#lib/employee';
  import MoneyInput from '#lib/MoneyInput.svelte';
  import { rp } from '#lib/payroll';

  type Overtime = { id: string; employee_name: string; date: string; hours: number; reason: string; status: string; amount: number };
  type Advance = { id: string; employee_name: string; amount: number; monthly_deduction: number; remaining: number; note: string; status: string; review_note?: string };
  let { kind, canCreate, canApprove }: { kind: 'overtime' | 'advance'; canCreate: boolean; canApprove: boolean } = $props();

  const path = $derived(kind === 'overtime' ? '/api/v1/overtime-requests' : '/api/v1/cash-advances');
  const labels: Record<string, [string, string]> = {
    pending: ['Menunggu', 'badge-warning'], approved: ['Disetujui', 'badge-success'], active: ['Berjalan', 'badge-primary'], paid: ['Lunas', 'badge-success'], rejected: ['Ditolak', 'badge-danger'], cancelled: ['Dibatalkan', 'badge-neutral']
  };
  let overtime = $state<Overtime[]>([]);
  let advances = $state<Advance[]>([]);
  let employees = $state<EmployeeOption[]>([]);
  let loading = $state(true);
  let error = $state('');
  let formError = $state('');
  let status = $state('');
  let search = $state('');
  let adding = $state(false);
  let busy = $state(false);
  let ot = $state({ employee_id: '', date: new Date().toLocaleDateString('sv-SE', { timeZone: 'Asia/Jakarta' }), hours: 1, reason: '' });
  let adv = $state({ employee_id: '', amount: 1000000, monthly_deduction: 250000, note: '' });

  const modal = (el: HTMLDialogElement) => el.showModal();
  const all = $derived<(Overtime | Advance)[]>(kind === 'overtime' ? overtime : advances);
  const match = (x: { status: string; employee_name: string }) => (!status || x.status === status) && x.employee_name.toLowerCase().includes(search.trim().toLowerCase());
  const pending = $derived(all.filter((x) => x.status === 'pending').length);
  const outstanding = $derived(advances.filter((a) => a.status === 'active').reduce((n, a) => n + a.remaining, 0));
  const statuses = $derived([...new Set(all.map((x) => x.status))]);
  const months = $derived(adv.monthly_deduction > 0 ? Math.ceil(adv.amount / adv.monthly_deduction) : 0);

  async function load() {
    error = '';
    try {
      if (kind === 'overtime') overtime = (await api<{ items: Overtime[] }>(path)).items;
      else advances = (await api<{ items: Advance[] }>(path)).items;
    } catch (err) {
      error = errText(err, 'Gagal memuat pengajuan.');
    } finally {
      loading = false;
    }
  }
  onMount(load);

  async function openForm() {
    formError = '';
    adding = true;
    if (employees.length) return;
    try { employees = await activeEmployees(); } catch (err) { formError = errText(err, 'Gagal memuat daftar karyawan.'); }
  }
  async function submit() {
    busy = true;
    formError = '';
    try {
      await api(path, { method: 'POST', body: JSON.stringify(kind === 'overtime' ? { ...ot, hours: Number(ot.hours) } : adv) });
      adding = false;
      ot.reason = adv.note = '';
      await load();
    } catch (err) {
      formError = errText(err, 'Gagal menyimpan.');
    } finally {
      busy = false;
    }
  }
  async function review(x: { id: string; employee_name: string }, approve: boolean) {
    busy = true;
    await act(() => api(`${path}/${x.id}/${approve ? 'approve' : 'reject'}`, { method: 'POST' }), `Pengajuan ${x.employee_name} ${approve ? 'disetujui' : 'ditolak'}.`, 'Gagal memproses pengajuan.');
    await load();
    busy = false;
  }
</script>

{#snippet decide(x: Overtime | Advance)}
  {#if x.status === 'pending' && canApprove}<button class="btn btn-success btn-sm" disabled={busy} onclick={() => review(x, true)}>Setujui</button> <button class="btn btn-danger btn-sm" disabled={busy} onclick={() => review(x, false)}>Tolak</button>{/if}
{/snippet}
{#snippet state(x: Overtime | Advance)}
  <span class="badge {labels[x.status]?.[1] ?? 'badge-neutral'}">{labels[x.status]?.[0] ?? x.status}</span><ApprovalSteps type={kind === 'overtime' ? 'overtime' : 'cash_advance'} id={x.id} />
{/snippet}
{#snippet person(id: string)}
  <option value="">Pilih karyawan…</option>{#each employees as e (e.id)}<option value={e.id}>{e.name} ({e.employee_no})</option>{/each}
{/snippet}

{#if error}
  <p class="mt-6 text-center text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>
{:else if loading}<p class="mt-6 text-sm text-muted">Memuat…</p>
{:else}
  <section class="card mt-4 overflow-hidden">
    <div class="flex flex-wrap items-center gap-2 border-b border-slate-200 p-3">
      <p class="w-full text-sm text-slate-500 lg:w-auto lg:pr-3">{pending} menunggu persetujuan{kind === 'advance' ? `. Sisa kasbon berjalan ${rp(outstanding)}` : ''}</p>
      <div class="relative min-w-52 flex-1"><i class="icon-search absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-400" aria-hidden="true"></i><input type="search" class="input !pl-8" placeholder="Cari karyawan…" aria-label="Cari karyawan" data-nofl bind:value={search} /></div>
      <select class="input !w-auto" aria-label="Status" bind:value={status}><option value="">Semua status</option>{#each statuses as s (s)}<option value={s}>{labels[s]?.[0] ?? s}</option>{/each}</select>
      {#if canCreate}<button class="btn btn-primary" onclick={openForm}>{kind === 'overtime' ? 'Tambah lembur' : 'Tambah kasbon'}</button>{/if}
    </div>
    <div class="overflow-x-auto">
      <table class="table" data-nofilter>
        {#if kind === 'overtime'}
          <thead><tr><th>Karyawan</th><th>Tanggal</th><th class="!text-right">Jam</th><th>Pekerjaan</th><th class="!text-right">Upah</th><th>Status</th><th><span class="sr-only">Aksi</span></th></tr></thead>
          <tbody>
            {#each overtime.filter(match) as o (o.id)}
              <tr><td class="font-medium">{o.employee_name}</td><td>{fmtDate(o.date)}</td><td class="text-right tabular-nums">{o.hours.toLocaleString('id-ID')}</td><td class="!whitespace-normal">{o.reason}</td><td class="text-right tabular-nums">{o.status === 'approved' ? rp(o.amount) : '—'}</td><td>{@render state(o)}</td><td class="w-px text-right">{@render decide(o)}</td></tr>
            {:else}<tr><td colspan="7" class="!py-10 text-center text-slate-500">{all.length ? 'Tidak ada lembur yang cocok.' : 'Belum ada pengajuan lembur.'}</td></tr>{/each}
          </tbody>
        {:else}
          <thead><tr><th>Karyawan</th><th class="!text-right">Kasbon</th><th class="!text-right">Cicilan per bulan</th><th>Terbayar</th><th>Catatan</th><th>Status</th><th><span class="sr-only">Aksi</span></th></tr></thead>
          <tbody>
            {#each advances.filter(match) as a (a.id)}
              {@const paid = a.status === 'active' || a.status === 'paid' ? a.amount - a.remaining : 0}
              <tr><td class="font-medium">{a.employee_name}</td><td class="text-right tabular-nums">{rp(a.amount)}</td><td class="text-right tabular-nums">{rp(a.monthly_deduction)}</td>
                <td class="min-w-40"><span class="block h-1.5 rounded-full bg-slate-100"><span class="block h-1.5 rounded-full bg-primary-600" style="width:{(paid / a.amount) * 100}%"></span></span><span class="text-xs tabular-nums text-slate-500">{a.status === 'active' ? `sisa ${rp(a.remaining)}` : a.status === 'paid' ? 'lunas' : 'belum berjalan'}</span></td>
                <td class="!whitespace-normal">{[a.note, a.review_note].filter(Boolean).join('. ') || '—'}</td><td>{@render state(a)}</td><td class="w-px text-right">{@render decide(a)}</td></tr>
            {:else}<tr><td colspan="7" class="!py-10 text-center text-slate-500">{all.length ? 'Tidak ada kasbon yang cocok.' : 'Belum ada kasbon.'}</td></tr>{/each}
          </tbody>
        {/if}
      </table>
    </div>
  </section>
{/if}

{#if adding}
  <dialog {@attach modal} aria-labelledby="pq-title" class="m-auto w-[min(94vw,30rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => (adding = false)}>
    <form class="space-y-4 p-5" onsubmit={(e) => { e.preventDefault(); submit(); }}>
      <h2 id="pq-title" class="font-semibold">{kind === 'overtime' ? 'Tambah lembur' : 'Tambah kasbon'}</h2>
      {#if formError}<p class="rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert">{formError}</p>{/if}
      <div class="grid items-start gap-3 sm:grid-cols-2">
        {#if kind === 'overtime'}
          <div class="sm:col-span-2"><label class="label" for="ot-emp">Karyawan</label><select class="input" id="ot-emp" bind:value={ot.employee_id} required>{@render person(ot.employee_id)}</select></div>
          <div><label class="label" for="ot-date">Tanggal</label><input class="input" id="ot-date" type="date" bind:value={ot.date} required /></div>
          <div><label class="label" for="ot-hours">Jam lembur</label><input class="input" id="ot-hours" type="number" min="0.5" max="24" step="0.5" bind:value={ot.hours} required /></div>
          <div class="sm:col-span-2"><label class="label" for="ot-reason">Pekerjaan</label><input class="input" id="ot-reason" bind:value={ot.reason} required /></div>
          <p class="text-xs text-slate-500 sm:col-span-2">Upah dihitung saat disetujui: jam pertama 1,5×, jam berikutnya 2× upah sejam (gaji pokok ÷ 173).</p>
        {:else}
          <div class="sm:col-span-2"><label class="label" for="adv-emp">Karyawan</label><select class="input" id="adv-emp" bind:value={adv.employee_id} required>{@render person(adv.employee_id)}</select></div>
          <div><label class="label" for="adv-amount">Jumlah kasbon</label><MoneyInput class="input" id="adv-amount" bind:value={adv.amount} required /></div>
          <div><label class="label" for="adv-monthly">Cicilan per bulan</label><MoneyInput class="input" id="adv-monthly" bind:value={adv.monthly_deduction} required /></div>
          <div class="sm:col-span-2"><label class="label" for="adv-note">Catatan</label><input class="input" id="adv-note" bind:value={adv.note} /></div>
          <p class="text-xs text-slate-500 sm:col-span-2">Langsung aktif{months ? ` dan lunas dalam ${months} kali potong gaji` : ''}.</p>
        {/if}
      </div>
      <div class="flex justify-end gap-2"><button type="button" class="btn btn-outline" onclick={() => (adding = false)}>Batal</button><button class="btn btn-primary" disabled={busy}>Simpan</button></div>
    </form>
  </dialog>
{/if}
