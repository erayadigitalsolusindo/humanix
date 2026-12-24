<script lang="ts">
  // Satu proses gaji: langkah, pemeriksaan sebelum final, dan slip tiap karyawan dibanding bulan sebelumnya.
  import { onMount } from 'svelte';
  import { act, errText } from '#lib/act';
  import { ask, askText } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import { download } from '#lib/download';
  import { initials } from '#lib/employee';
  import { iasLabels, issueText, periodLabel, rp, runStatuses, runStep, runTypes, slip, type Item, type Review, type Run, type RunDetail } from '#lib/payroll';
  import PayrollExtraLines from '#lib/PayrollExtraLines.svelte';

  let { id, canEdit, canApprove, onback, onopen }: { id: string; canEdit: boolean; canApprove: boolean; onback: () => void; onopen: (id: string) => void } = $props();

  let detail = $state<RunDetail | null>(null);
  let review = $state<Review | null>(null);
  let error = $state('');
  let busy = $state(false);
  let search = $state('');
  let department = $state('');
  let open = $state<string | null>(null);

  const run = $derived(detail?.run);
  const items = $derived(detail?.items ?? []);
  const step = $derived(run ? runStep(run) : 0);
  const title = $derived(run ? `${runTypes[run.run_type]} ${periodLabel(run.period)}` : '');
  const previous = $derived(new Map((review?.previous ?? []).filter((p) => p.employee_id).map((p) => [p.employee_id!, p.net_pay])));
  const present = $derived(new Set(items.map((i) => i.employee_id)));
  const gone = $derived((review?.previous ?? []).filter((p) => p.employee_id && !present.has(p.employee_id)));
  const departments = $derived([...new Set(items.map((i) => i.department_name).filter(Boolean))].sort());
  const rows = $derived(items.filter((i) => (!department || i.department_name === department) && `${i.employee_name} ${i.position_name} ${i.slip_no ?? ''}`.toLowerCase().includes(search.trim().toLowerCase())));
  const steps = $derived(['Hitung', 'Periksa', 'Final', ...(auth.iasOn ? ['Jurnal IAS'] : [])]);
  const reached = $derived(run?.ias_status === 'posted' ? 4 : run?.ias_status === 'draft' ? 3 : step === 2 ? 3 : step);

  async function load() {
    error = '';
    try {
      const [d, r] = await Promise.all([api<RunDetail>(`/api/v1/payroll-runs/${id}`), api<Review>(`/api/v1/payroll-runs/${id}/review`)]);
      detail = d;
      review = r;
    } catch (err) {
      error = errText(err, 'Gagal memuat proses gaji.');
    }
  }
  onMount(load);

  async function run_(fn: () => Promise<unknown>, ok: string, fallback: string) {
    busy = true;
    const done = await act(fn, ok, fallback);
    if (done) await load();
    busy = false;
    return done;
  }
  const post = (path: string, body?: unknown) => api<never>(`/api/v1/payroll-runs/${id}/${path}`, { method: 'POST', body: body ? JSON.stringify(body) : undefined });
  const calculate = () => run_(() => post('calculate'), 'Perhitungan selesai. Periksa hasilnya sebelum finalisasi.', 'Gagal menghitung gaji.');
  async function finalize() {
    const n = review?.issues.length ?? 0;
    if (!(await ask(`Finalisasi ${title} untuk ${items.length} karyawan, total ${rp(run!.net_total)}? Data terkunci dan slip langsung terlihat karyawan.${n ? `\n\nMasih ada ${n} hal yang perlu diperiksa.` : ''}`))) return;
    await run_(() => post('finalize'), 'Payroll final. Slip gaji sudah terbit.', 'Gagal memfinalisasi payroll.');
  }
  async function cancel() {
    const r = run!;
    const reason = await askText(`Batalkan ${title} ${r.run_no}? Kasbon dan reimbursement dikembalikan, slip ditarik${r.ias_status === 'none' || !auth.iasOn ? '' : ', dan jurnal balik dikirim ke IAS'}.`, 'Alasan pembatalan');
    if (!reason?.trim()) return;
    const recreate = await ask('Buat proses koreksi (draft) untuk periode yang sama sekarang?');
    let correction: Run | null = null;
    const ok = await run_(async () => { correction = (await api<{ correction: Run | null }>(`/api/v1/payroll-runs/${id}/cancel`, { method: 'POST', body: JSON.stringify({ reason, recreate }) })).correction; }, 'Payroll dibatalkan.', 'Gagal membatalkan payroll.');
    if (ok && correction) onopen((correction as Run).id);
  }
  async function remove() {
    if (!(await ask(`Hapus draft ${title} ${run!.run_no}? Hasil hitungannya hilang, data gaji karyawan tetap.`, 'danger'))) return;
    busy = true;
    const ok = await act(() => api(`/api/v1/payroll-runs/${id}`, { method: 'DELETE' }), 'Draft dihapus.', 'Gagal menghapus draft.');
    busy = false;
    if (ok) onback();
  }
  const get = (path: string, name: string) => act(() => download(path, name), 'Berkas diunduh.', 'Gagal mengunduh berkas.');
  const transfer = (f: string) => get(`/api/v1/payroll-runs/${id}/bank-transfer?format=${f}`, `transfer-bank-${run!.period}-${run!.run_no}.${f}`);
</script>

{#snippet delta(it: Item)}
  {#if !review?.previous_period}<span class="text-slate-400">—</span>
  {:else if !previous.has(it.employee_id)}<span class="badge badge-info">Baru</span>
  {:else}{@const d = it.net_pay - previous.get(it.employee_id)!}<span class={d === 0 ? 'text-slate-500' : ''}>{d === 0 ? 'Tetap' : `${d > 0 ? '+' : ''}${rp(d)}`}</span>{/if}
{/snippet}
{#snippet column(heading: string, list: { name: string; amount: number; note?: string }[], total: number)}
  <div>
    <p class="border-b border-slate-200 pb-1 text-xs font-semibold text-slate-500">{heading}</p>
    <dl>{#each list as b, i (i)}<div class="flex justify-between gap-4 py-1"><dt class="min-w-0 whitespace-normal">{b.name}{#if b.note}<span class="block text-xs text-slate-500">{b.note}</span>{/if}</dt><dd class="tabular-nums">{rp(b.amount)}</dd></div>{/each}</dl>
    <p class="flex justify-between border-t border-slate-200 pt-1 font-semibold"><span>Jumlah</span><span class="tabular-nums">{rp(total)}</span></p>
  </div>
{/snippet}

<button class="btn btn-ghost mt-3" data-noicon onclick={onback}><i class="icon-arrow-left" aria-hidden="true"></i>Semua proses gaji</button>
{#if error}
  <p class="mt-4 text-center text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>
{:else if !run}<p class="mt-4 text-sm text-muted">Memuat…</p>
{:else}
  <section class="card mt-2">
    <div class="flex flex-wrap items-start justify-between gap-3 p-5">
      <div>
        <h2 class="flex items-center gap-2 text-lg font-semibold">{title} <span class="badge {runStatuses[run.status][1]}">{runStatuses[run.status][0]}</span></h2>
        <p class="text-sm text-slate-500">{run.run_no}{run.corrects_run_id ? ', koreksi dari proses yang dibatalkan' : ''}{run.calculated_at ? `. Dihitung ${new Date(run.calculated_at).toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Asia/Jakarta' })}` : ''}</p>
        {#if run.cancel_reason}<p class="mt-1 text-sm">Alasan pembatalan: {run.cancel_reason}</p>{/if}
      </div>
      <div class="flex flex-wrap gap-2">
        {#if run.status === 'draft'}
          {#if canEdit}<button class="btn btn-ghost !text-danger" disabled={busy} onclick={remove}>Hapus draft</button><button class="btn {step ? 'btn-outline' : 'btn-primary'}" disabled={busy} onclick={calculate}>{step ? 'Hitung ulang' : 'Hitung gaji'}</button>{/if}
          {#if canApprove && items.length}<button class="btn btn-primary" data-noicon disabled={busy} onclick={finalize}><i class="icon-lock" aria-hidden="true"></i>Finalisasi</button>{/if}
        {:else if run.status === 'finalized'}
          {#if canApprove}<button class="btn btn-ghost !text-danger" disabled={busy} onclick={cancel}>Batalkan</button>{/if}
          <button class="btn btn-outline" onclick={() => get(`/api/v1/payroll-runs/${id}/payslips`, `slip-gaji-${run.period}-${run.run_no}.zip`)}>Unduh semua slip</button>
          <button class="btn btn-outline" data-noicon onclick={() => transfer('csv')}><i class="icon-landmark" aria-hidden="true"></i>Transfer bank (CSV)</button>
          <button class="btn btn-outline" data-noicon onclick={() => transfer('xlsx')}>Excel</button>
          {#if auth.iasOn && canApprove && run.ias_status !== 'posted' && run.ias_status !== 'reversed'}<button class="btn btn-primary" disabled={busy} onclick={() => run_(() => post('post-to-ias'), 'Jurnal payroll terkirim ke IAS sebagai draf.', 'Gagal mengirim jurnal.')}>Kirim ke IAS</button>{/if}
        {/if}
        {#if auth.iasOn && run.ias_status !== 'none'}<button class="btn btn-ghost" data-noicon disabled={busy} onclick={() => run_(() => post('refresh-ias'), 'Status jurnal diperbarui.', 'Gagal memeriksa status IAS.')}>Cek status IAS</button>{/if}
        {#if auth.iasOn && run.status === 'cancelled' && run.reversal_ias_status === 'failed' && canApprove}<button class="btn btn-primary" disabled={busy} onclick={() => run_(() => post('retry-reversal'), 'Jurnal balik terkirim ke IAS.', 'Gagal mengirim jurnal balik.')}>Kirim jurnal balik</button>{/if}
      </div>
    </div>
    {#if run.status !== 'cancelled'}
      <ol class="flex flex-wrap gap-x-6 gap-y-2 border-t border-slate-200 px-5 py-3 text-sm">
        {#each steps as s, i (s)}
          <li class="!mb-0 flex items-center gap-2 {i < reached ? 'text-slate-500' : i === reached ? 'font-semibold' : 'text-slate-400'}" aria-current={i === reached ? 'step' : undefined}>
            <span class="grid h-6 w-6 place-items-center rounded-full text-xs font-semibold {i < reached ? 'bg-success-soft text-success' : i === reached ? 'bg-primary-700 text-[#fff]' : 'bg-slate-100'}">{#if i < reached}<i class="icon-check" aria-hidden="true"></i>{:else}{i + 1}{/if}</span>{s}
          </li>
        {/each}
      </ol>
    {/if}
    {#if auth.iasOn && (run.ias_status !== 'none' || run.reversal_ias_status !== 'none')}
      <p class="border-t border-slate-200 px-5 py-2.5 text-sm text-slate-500">Jurnal IAS: {iasLabels[run.ias_status] ?? run.ias_status}{run.ias_number ? ` (${run.ias_number})` : ''}{run.reversal_ias_status !== 'none' ? `. Jurnal balik: ${iasLabels[run.reversal_ias_status] ?? run.reversal_ias_status}` : ''}
        {#if run.ias_error || run.reversal_ias_error}<span class="block text-danger">{run.ias_error ?? run.reversal_ias_error}</span>{/if}</p>
    {/if}
  </section>

  {#if review?.issues.length}
    <section class="card mt-4 overflow-hidden" aria-labelledby="pr-check">
      <h2 id="pr-check" class="flex items-center gap-2 border-b border-slate-200 px-4 py-3 text-sm font-semibold"><i class="icon-triangle-alert text-warning" aria-hidden="true"></i>Periksa sebelum finalisasi</h2>
      <ul class="divide-y divide-slate-200 text-sm">
        {#each review.issues as x (x.code)}
          {@const t = issueText[x.code] ?? { title: x.code, help: '' }}
          <li class="!mb-0 px-4 py-2.5"><details><summary class="cursor-pointer !normal-case"><span class="font-medium">{t.title}</span>{#if x.names.length}<span class="badge badge-warning ml-2">{x.names.length}</span>{/if}<span class="ml-2 text-slate-500">{t.help}</span></summary>
            <p class="mt-2 pl-4">{x.names.join(', ')}{#if t.fix}{' '}<a class="text-primary-900 underline" href={t.fix}>Perbaiki</a>{/if}</p></details></li>
        {/each}
      </ul>
    </section>
  {/if}

  {#if run.run_type === 'extra'}<PayrollExtraLines runId={run.id} draft={run.status === 'draft' && canEdit} />{/if}

  {#if items.length}
    <dl class="card mt-4 grid grid-cols-2 divide-slate-200 md:grid-cols-5 md:divide-x">
      {#each [['Karyawan', String(items.length)], ['Bruto', rp(run.gross_total)], ['Potongan', rp(run.deduction_total)], ['PPh dipotong', rp(run.pph_total)], ['Gaji bersih', rp(run.net_total)]] as [k, v] (k)}<div class="p-4"><dt class="text-sm text-slate-500">{k}</dt><dd class="mt-1 text-lg font-semibold tabular-nums">{v}</dd></div>{/each}
    </dl>
  {/if}

  <section class="card mt-4 overflow-hidden">
    <div class="flex flex-wrap items-center gap-2 border-b border-slate-200 p-3">
      <div class="relative min-w-52 flex-1"><i class="icon-search absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-400" aria-hidden="true"></i><input type="search" class="input !pl-8" placeholder="Cari nama, jabatan, atau nomor slip…" aria-label="Cari karyawan" data-nofl bind:value={search} /></div>
      <select class="input !w-auto" aria-label="Departemen" bind:value={department}><option value="">Semua departemen</option>{#each departments as d (d)}<option value={d}>{d}</option>{/each}</select>
    </div>
    <div class="overflow-x-auto">
      <table class="table" data-nofilter>
        <thead><tr><th>Karyawan</th><th class="!text-right">Bruto</th><th class="!text-right">Potongan</th><th class="!text-right">PPh</th><th class="!text-right">Bersih</th><th class="!text-right">{review?.previous_period ? `Selisih dari ${periodLabel(review.previous_period, 'short')}` : 'Selisih'}</th><th><span class="sr-only">Slip</span></th></tr></thead>
        <tbody>
          {#each rows as it (it.id)}
            <tr>
              <td><button data-noicon class="flex items-center gap-3 py-1 text-left !normal-case" aria-expanded={open === it.id} onclick={() => (open = open === it.id ? null : it.id)}>
                <i class="icon-chevron-{open === it.id ? 'down' : 'right'} text-slate-400" aria-hidden="true"></i><span class="avatar !h-8 !w-8">{initials(it.employee_name)}</span>
                <span><span class="block font-medium">{it.employee_name}</span><span class="block text-xs text-slate-500">{[it.position_name, it.department_name].filter(Boolean).join(', ') || '—'}</span></span></button></td>
              <td class="text-right tabular-nums">{rp(it.earnings_total)}</td><td class="text-right tabular-nums">{rp(it.deductions_total)}</td><td class="text-right tabular-nums">{rp(it.pph21 - it.pph_dtp)}</td>
              <td class="text-right font-semibold tabular-nums {it.net_pay <= 0 ? 'text-danger' : ''}">{rp(it.net_pay)}</td><td class="text-right tabular-nums">{@render delta(it)}</td>
              <td class="w-px text-right">{#if it.slip_no && run.status === 'finalized'}<button class="btn btn-outline btn-sm" data-noicon aria-label="Unduh slip {it.employee_name}" onclick={() => get(`/api/v1/payslips/${it.id}/pdf`, `slip-gaji-${run.period}-${it.employee_name}.pdf`)}>Slip PDF</button>{/if}</td>
            </tr>
            {#if open === it.id}
              {@const s = slip(it)}
              <tr><td colspan="7" class="!whitespace-normal bg-slate-50 !p-5">
                <div class="grid gap-x-10 gap-y-4 md:grid-cols-2">
                  {@render column('Pendapatan', s.earnings, it.earnings_total)}
                  {@render column('Potongan', [...s.deductions, { name: `${it.tax_type === 'pph26' ? 'PPh 26' : 'PPh 21'}${it.ter_rate ? ` (${it.ter_rate.toLocaleString('id-ID')}%)` : ''}`, amount: s.tax, note: [it.ptkp_status, it.ter_category && `TER ${it.ter_category}`].filter(Boolean).join(', ') }], it.deductions_total + s.tax)}
                </div>
                {#if s.info.length}<p class="mt-3 text-xs text-slate-500">Tidak memotong gaji: {s.info.map((b) => `${b.name} ${rp(b.amount)}`).join(', ')}.</p>{/if}
              </td></tr>
            {/if}
          {:else}<tr><td colspan="7" class="!whitespace-normal !py-12 text-center text-slate-500">{items.length ? 'Tidak ada karyawan yang cocok.' : run.run_type === 'extra' ? 'Isi baris slip tambahan di atas, lalu klik Hitung gaji.' : 'Belum ada hasil. Klik Hitung gaji untuk menghitung dari komponen gaji, kehadiran, lembur, dan kasbon.'}</td></tr>{/each}
        </tbody>
      </table>
    </div>
    {#if gone.length}<p class="border-t border-slate-200 px-4 py-2.5 text-xs text-slate-500">Digaji {periodLabel(review!.previous_period)} tetapi tidak ada di proses ini: {gone.map((p) => p.employee_name).join(', ')}.</p>{/if}
  </section>
{/if}
