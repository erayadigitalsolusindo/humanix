<script lang="ts">
  // Pengajuan koreksi presensi: daftar, keputusan, dan formulir (dibuka juga dari laporan harian/bulanan lewat seed).
  import { onMount } from 'svelte';
  import { act, errText } from '#lib/act';
  import { notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import ApprovalSteps from '#lib/ApprovalSteps.svelte';
  import { punchISO, time, wibToday, type CorrectionSeed } from '#lib/attendance';
  import { activeEmployees, fmtDate, type EmployeeOption } from '#lib/employee';

  export type Correction = { id: string; employee_name: string; date: string; check_in_at?: string; check_out_at?: string; reason: string; status: string; review_note?: string };
  let { visible, items, seed = $bindable(), canEdit, canApprove, onchanged }:
    { visible: boolean; items: Correction[]; seed: CorrectionSeed | null; canEdit: boolean; canApprove: boolean; onchanged: () => Promise<void> } = $props();

  const labels: Record<string, [string, string]> = { pending: ['Menunggu', 'badge-warning'], approved: ['Disetujui', 'badge-success'], rejected: ['Ditolak', 'badge-danger'], cancelled: ['Dibatalkan', 'badge-neutral'] };
  let status = $state('pending');
  let employees = $state<EmployeeOption[]>([]);
  let reason = $state('');
  let formError = $state('');
  let busy = $state(false);
  const rows = $derived(items.filter((c) => !status || c.status === status));
  const modal = (el: HTMLDialogElement) => el.showModal();

  onMount(async () => {
    if (!canEdit) return;
    try { employees = await activeEmployees(); } catch (err) { notify('danger', errText(err, 'Gagal memuat daftar karyawan.')); }
  });

  function close() { seed = null; reason = ''; formError = ''; }
  async function submit() {
    if (!seed) return;
    busy = true;
    formError = '';
    try {
      const [check_in_at, check_out_at] = punchISO(seed.date, seed.check_in, seed.check_out);
      await api('/api/v1/attendance-corrections', { method: 'POST', body: JSON.stringify({ employee_id: seed.employee_id, date: seed.date, check_in_at, check_out_at, reason }) });
      notify('success', 'Koreksi dibuat dan menunggu persetujuan.');
      close();
      await onchanged();
    } catch (err) {
      formError = errText(err, 'Gagal membuat koreksi.');
    } finally {
      busy = false;
    }
  }
  async function review(c: Correction, approve: boolean) {
    busy = true;
    await act(async () => {
      await api(`/api/v1/attendance-corrections/${c.id}/${approve ? 'approve' : 'reject'}`, { method: 'POST', body: JSON.stringify({ note: '' }) });
      await onchanged();
    }, approve ? `Koreksi ${c.employee_name} disetujui.` : `Koreksi ${c.employee_name} ditolak.`, 'Gagal memproses koreksi.');
    busy = false;
  }
</script>

{#if visible}
  <section class="card mt-4 overflow-hidden">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 p-3">
      <select class="input !w-auto" aria-label="Status koreksi" bind:value={status}><option value="">Semua status</option>{#each Object.entries(labels) as [k, v] (k)}<option value={k}>{v[0]}</option>{/each}</select>
      {#if canEdit}<button class="btn btn-primary" onclick={() => (seed = { employee_id: '', date: wibToday(), check_in: '08:00', check_out: '16:00' })}>Buat koreksi</button>{/if}
    </div>
    <div class="overflow-x-auto">
      <table class="table" data-nofilter>
        <thead><tr><th>Karyawan</th><th>Tanggal</th><th>Usulan jam</th><th>Alasan</th><th>Status</th><th><span class="sr-only">Aksi</span></th></tr></thead>
        <tbody>
          {#each rows as c (c.id)}
            <tr>
              <td class="font-medium">{c.employee_name}</td><td>{fmtDate(c.date)}</td><td class="tabular-nums">{time(c.check_in_at)} – {time(c.check_out_at)}</td>
              <td class="max-w-xs !whitespace-normal">{c.reason}{#if c.review_note}<p class="text-xs text-slate-500">{c.review_note}</p>{/if}</td>
              <td><span class="badge {labels[c.status]?.[1] ?? 'badge-neutral'}">{labels[c.status]?.[0] ?? c.status}</span><ApprovalSteps type="attendance_correction" id={c.id} /></td>
              <td class="w-px text-right">{#if c.status === 'pending' && canApprove}<button class="btn btn-success btn-sm" onclick={() => review(c, true)} disabled={busy}>Setujui</button> <button class="btn btn-danger btn-sm" onclick={() => review(c, false)} disabled={busy}>Tolak</button>{/if}</td>
            </tr>
          {:else}<tr><td colspan="6" class="!py-10 text-center text-slate-500">{status === 'pending' ? 'Tidak ada koreksi yang menunggu persetujuan.' : 'Belum ada koreksi presensi.'}</td></tr>{/each}
        </tbody>
      </table>
    </div>
  </section>
{/if}

{#if seed}
  <dialog {@attach modal} aria-labelledby="ac-title" class="m-auto w-[min(94vw,30rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={close}>
    <form class="space-y-4 p-5" onsubmit={(e) => { e.preventDefault(); submit(); }}>
      <h2 id="ac-title" class="font-semibold">Koreksi presensi</h2>
      {#if formError}<p class="rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert">{formError}</p>{/if}
      <div class="grid items-start gap-3 sm:grid-cols-2">
        <div class="sm:col-span-2"><label class="label" for="ac-emp">Karyawan</label><select class="input" id="ac-emp" bind:value={seed.employee_id} required><option value="">Pilih karyawan…</option>{#each employees as e (e.id)}<option value={e.id}>{e.name} ({e.employee_no})</option>{/each}</select></div>
        <div class="sm:col-span-2"><label class="label" for="ac-date">Tanggal</label><input class="input" id="ac-date" type="date" max={wibToday()} bind:value={seed.date} required /></div>
        <div><label class="label" for="ac-in">Jam masuk</label><input class="input" id="ac-in" type="time" bind:value={seed.check_in} /></div>
        <div><label class="label" for="ac-out">Jam pulang</label><input class="input" id="ac-out" type="time" bind:value={seed.check_out} /></div>
        <div class="sm:col-span-2"><label class="label" for="ac-reason">Alasan</label><input class="input" id="ac-reason" placeholder="Lupa presensi" bind:value={reason} required /></div>
      </div>
      <p class="text-xs text-slate-500">Jam dalam WIB. Jam pulang yang lebih kecil dari jam masuk dihitung sebagai esok hari. Presensi berubah setelah koreksi disetujui.</p>
      <div class="flex justify-end gap-2"><button type="button" class="btn btn-outline" onclick={close}>Batal</button><button class="btn btn-primary" disabled={busy}>Kirim koreksi</button></div>
    </form>
  </dialog>
{/if}
