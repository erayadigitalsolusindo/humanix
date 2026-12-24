<script lang="ts">
  // Rincian satu hari satu karyawan: jam masuk, pulang, dan setiap istirahat.
  import { breakLabel, breakMinutes, breakText, duration, longDate, statusMeta, time, type Day, type ReportEmployee } from '#lib/attendance';

  let { employee, day, holiday, oncorrect, onclose }: { employee: ReportEmployee; day: Day; holiday?: string; oncorrect?: () => void; onclose: () => void } = $props();
  const modal = (el: HTMLDialogElement) => el.showModal();
  const facts = $derived([
    ['Masuk', time(day.check_in_at), day.late_minutes ? `telat ${day.late_minutes} mnt` : ''],
    ['Pulang', time(day.check_out_at), day.check_out_auto ? 'otomatis' : day.early_leave_minutes ? `cepat ${day.early_leave_minutes} mnt` : ''],
    ['Jam kerja', duration(day.work_minutes), employee.shift_start && `shift ${employee.shift_start}–${employee.shift_end}`]
  ]);
</script>

<dialog {@attach modal} aria-labelledby="ad-title" class="m-auto w-[min(94vw,28rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" {onclose}>
  <header class="flex items-start justify-between gap-3 p-5 pb-3">
    <div><h2 id="ad-title" class="font-semibold normal-case">{employee.name}</h2><p class="text-sm text-slate-500">{longDate(day.date)}</p></div>
    <button class="btn btn-ghost btn-icon" data-noicon aria-label="Tutup" onclick={onclose}><i class="icon-x" aria-hidden="true"></i></button>
  </header>
  <p class="flex flex-wrap items-center gap-2 px-5 text-sm">
    <span class="badge {statusMeta[day.status].badge}">{statusMeta[day.status].label}</span>
    {#if day.wfh}<span class="badge badge-info">WFH</span>{/if}
    {#if holiday || day.leave}<span class="text-slate-500">{[holiday, day.leave].filter(Boolean).join(', ')}</span>{/if}
  </p>
  <dl class="mt-4 grid grid-cols-3 divide-x divide-slate-200 border-y border-slate-200">
    {#each facts as [k, v, sub] (k)}<div class="p-4"><dt class="text-sm text-slate-500">{k}</dt><dd class="mt-1 text-lg font-semibold tabular-nums">{v}</dd><dd class="text-xs text-slate-500">{sub}</dd></div>{/each}
  </dl>
  <div class="p-5">
    <h3 class="flex justify-between text-sm font-semibold">Istirahat <span class="font-normal normal-case text-slate-500">{day.breaks ? breakText(day.breaks) : 'Tidak ada catatan'}</span></h3>
    {#if day.breaks}
      <ol class="mt-2 text-sm">
        {#each day.breaks as b (b.started_at)}<li class="!mb-0 flex justify-between gap-3 border-t border-slate-100 py-2"><span>{breakLabel[b.reason]}</span><span class="tabular-nums">{time(b.started_at)} – {b.ended_at ? time(b.ended_at) : 'belum selesai'}{#if b.ended_at}<span class="ml-2 text-slate-500">{breakMinutes(b)} mnt</span>{/if}</span></li>{/each}
      </ol>
    {/if}
    {#if oncorrect}<div class="mt-4 flex justify-end"><button class="btn btn-outline" onclick={oncorrect}>Ajukan koreksi</button></div>{/if}
  </div>
</dialog>
