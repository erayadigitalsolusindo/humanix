<script lang="ts">
  // Laporan bulanan: kalender perusahaan, matriks per karyawan, dan kalender satu karyawan.
  import { act, errText } from '#lib/act';
  import { api } from '#lib/api';
  import AttendanceDay from '#lib/AttendanceDay.svelte';
  import { addMonths, breakText, charted, countDay, duration, longDate, monthDays, monthLabel, pct, rate, statusMeta, time, timeInput, weekday, weekIndex, wibToday, type CorrectionSeed, type Day, type Report, type ReportEmployee, type Status, type Totals } from '#lib/attendance';
  import { download } from '#lib/download';

  let { month = $bindable(), department = $bindable(), canEdit, onday, oncorrect }:
    { month: string; department: string; canEdit: boolean; onday: (date: string) => void; oncorrect: (c: CorrectionSeed) => void } = $props();

  let view = $state<'calendar' | 'people'>('calendar');
  let data = $state<Report | null>(null);
  let loading = $state(false);
  let error = $state('');
  let search = $state('');
  let openId = $state<string | null>(null);
  let openDay = $state<{ employee: ReportEmployee; day: Day } | null>(null);

  let seq = 0;
  async function load() {
    if (!month) return;
    const mine = ++seq, d = monthDays(month);
    loading = true;
    error = '';
    try {
      const r = await api<Report>(`/api/v1/attendance/report?${new URLSearchParams({ from: d[0], to: d[d.length - 1], department_id: department })}`);
      if (mine === seq) data = r;
    } catch (err) {
      if (mine === seq) error = errText(err, 'Gagal memuat laporan bulanan.');
    } finally {
      if (mine === seq) loading = false;
    }
  }
  $effect(() => { void month; void department; load(); });

  const days = $derived(data ? monthDays(data.from.slice(0, 7)) : []);
  const lead = $derived(data ? weekIndex(data.from) : 0);
  const list = $derived(data?.employees ?? []);
  const daily = $derived(new Map(days.map((d) => [d, countDay(list, d)])));
  const total = $derived(list.reduce<Totals>((t, e) => { for (const k in t) t[k as keyof Totals] += e.totals[k as keyof Totals]; return t; },
    { present: 0, late: 0, late_minutes: 0, early_leave: 0, leave: 0, absent: 0, work_minutes: 0 }));
  const rows = $derived(list.filter((e) => `${e.name} ${e.employee_no} ${e.department}`.toLowerCase().includes(search.trim().toLowerCase())));
  const selected = $derived(list.find((e) => e.id === openId));
  const top = (k: 'late' | 'absent') => [...list].filter((e) => e.totals[k] > 0).sort((a, b) => b.totals[k] - a.totals[k] || b.totals.late_minutes - a.totals.late_minutes).slice(0, 5);
  const ranks = $derived([{ title: 'Paling sering terlambat', key: 'late' as const, rows: top('late') }, { title: 'Alpa terbanyak', key: 'absent' as const, rows: top('absent') }]);
  const byDate = (e: ReportEmployee) => new Map(e.days.map((d) => [d.date, d]));

  const modal = (el: HTMLDialogElement) => el.showModal();
  const cellTitle = (date: string, d?: Day) => `${longDate(date)}: ${d ? [statusMeta[d.status].label, d.leave, d.check_in_at && `${time(d.check_in_at)}–${time(d.check_out_at)}`, d.late_minutes && `telat ${d.late_minutes} menit`, d.breaks && `istirahat ${breakText(d.breaks)}`].filter(Boolean).join(', ') : 'di luar masa kerja'}`;
  const tint = (s: Status) => (charted.includes(s) ? `background:color-mix(in srgb, ${statusMeta[s].color} 18%, transparent)` : '');
  // Bentuk koreksi disusun dulu: menutup dialog mengosongkan karyawan terpilih.
  function correct(e: ReportEmployee, d: Day) {
    oncorrect({ employee_id: e.id, date: d.date, check_in: timeInput(d.check_in_at) || e.shift_start, check_out: timeInput(d.check_out_at) || e.shift_end });
    openId = null;
    openDay = null;
  }
  const summary = (n: Record<Status, number>) => charted.filter((s) => n[s]).map((s) => `${n[s]} ${statusMeta[s].label.toLowerCase()}`).join(', ');
  const exportXlsx = () => act(() => download(`/api/v1/attendance/report?${new URLSearchParams({ from: days[0], to: days[days.length - 1], department_id: department, format: 'xlsx' })}`, `rekap-kehadiran-${month}.xlsx`), 'Rekap bulanan diunduh.', 'Gagal mengekspor rekap.');
</script>

{#snippet legend()}
  <p class="flex flex-wrap gap-x-4 gap-y-1 text-xs text-slate-500">
    {#each charted as s (s)}<span class="flex items-center gap-1.5"><span class="grid h-4 w-4 place-items-center rounded text-[10px] font-semibold text-slate-800" style={tint(s)}>{statusMeta[s].code}</span>{statusMeta[s].label}</span>{/each}
    <span class="flex items-center gap-1.5"><span class="grid h-4 w-4 place-items-center rounded bg-slate-100 text-[10px] font-semibold">L</span>Hari libur</span>
  </p>
{/snippet}

<div class="mt-4 flex flex-wrap items-center gap-2">
  <button class="btn btn-outline btn-icon" data-noicon aria-label="Bulan sebelumnya" onclick={() => (month = addMonths(month, -1))}><i class="icon-chevron-left" aria-hidden="true"></i></button>
  <input class="input !w-44" type="month" aria-label="Bulan" bind:value={month} required />
  <button class="btn btn-outline btn-icon" data-noicon aria-label="Bulan berikutnya" onclick={() => (month = addMonths(month, 1))}><i class="icon-chevron-right" aria-hidden="true"></i></button>
  {#if month !== wibToday().slice(0, 7)}<button class="btn btn-ghost" onclick={() => (month = wibToday().slice(0, 7))}>Bulan ini</button>{/if}
  <div class="flex overflow-hidden rounded-lg border border-slate-300 text-sm" role="group" aria-label="Tampilan">
    {#each [['calendar', 'Kalender', 'calendar-days'], ['people', 'Per karyawan', 'users']] as [k, label, icon] (k)}
      <button data-noicon class="flex items-center gap-1.5 px-3 py-2 {view === k ? 'bg-primary-700 text-[#fff]' : 'bg-white hover:bg-slate-100'}" aria-pressed={view === k} onclick={() => (view = k as typeof view)}><i class="icon-{icon}" aria-hidden="true"></i>{label}</button>
    {/each}
  </div>
  <select class="input ml-auto !w-auto max-w-52" aria-label="Departemen" bind:value={department}>
    <option value="">Semua departemen</option>{#each data?.departments ?? [] as d (d.id)}<option value={d.id}>{d.name}</option>{/each}
  </select>
  <button class="btn btn-outline" disabled={!list.length} onclick={exportXlsx}>Ekspor Excel</button>
</div>

{#if error}
  <p class="mt-6 text-center text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>
{:else if !data}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else}
  <div class="transition-opacity {loading ? 'opacity-50' : ''}" aria-busy={loading}>
    <dl class="card mt-4 grid grid-cols-2 divide-slate-200 md:grid-cols-5 md:divide-x">
      {#each [['Tingkat kehadiran', pct(rate(total)), `${list.length} karyawan`], ['Terlambat', `${total.late} kali`, `${total.late_minutes.toLocaleString('id-ID')} menit`], ['Alpa', `${total.absent} hari`, 'Tanpa presensi dan cuti'], ['Cuti', `${total.leave} hari`, 'Disetujui'], ['Jam kerja', `${Math.round(total.work_minutes / 60).toLocaleString('id-ID')} jam`, `${total.early_leave} kali pulang cepat`]] as [k, v, sub] (k)}
        <div class="p-4"><dt class="text-sm text-slate-500">{k}</dt><dd class="mt-1 text-xl font-semibold tabular-nums">{v}</dd><dd class="text-xs text-slate-500">{sub}</dd></div>
      {/each}
    </dl>

    {#if view === 'calendar'}
      <div class="mt-4 grid items-start gap-4 xl:grid-cols-[1fr_18rem]">
        <section class="card overflow-hidden">
          <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 px-4 py-3"><h2 class="font-semibold">{monthLabel(data.from.slice(0, 7))}</h2>{@render legend()}</div>
          <div class="overflow-x-auto"><div class="min-w-[44rem]">
            <div class="grid grid-cols-7 border-b border-slate-200 bg-slate-50 text-xs font-semibold text-slate-500">{#each ['Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu', 'Minggu'] as d (d)}<span class="px-3 py-1.5">{d}</span>{/each}</div>
            <div class="grid grid-cols-7 gap-px bg-slate-200">
              {#each { length: lead } as _, i (i)}<span class="bg-slate-50"></span>{/each}
              {#each days as d (d)}
                {@const n = daily.get(d)!}
                {@const sum = charted.reduce((a, s) => a + n[s], 0)}
                {@const holiday = data.holidays[d]}
                <button data-noicon class="flex min-h-24 flex-col gap-1 bg-white p-2 text-left !normal-case hover:bg-primary-50 focus-visible:relative focus-visible:outline-2 focus-visible:outline-primary-600" title="{longDate(d)}{holiday ? ` (${holiday})` : ''}: {summary(n) || 'belum ada data'}" onclick={() => onday(d)}>
                  <span class="flex items-center justify-between">
                    <span class="grid h-6 min-w-6 place-items-center rounded-full text-sm font-semibold tabular-nums {d === data.today ? 'bg-primary-700 text-[#fff]' : holiday || weekIndex(d) === 6 ? 'text-danger' : ''}">{Number(d.slice(8))}</span>
                    {#if sum && d <= data.today}<span class="text-xs font-medium tabular-nums text-slate-600">{pct(rate({ present: n.present + n.late, absent: n.absent + n.waiting }))}</span>{/if}
                  </span>
                  {#if holiday}<span class="line-clamp-2 text-xs text-danger">{holiday}</span>{/if}
                  {#if sum}
                    <span class="mt-auto flex h-2 gap-0.5" aria-hidden="true">{#each charted.filter((s) => n[s]) as s (s)}<span class="rounded-sm" style="flex:{n[s]};background:{statusMeta[s].color}"></span>{/each}</span>
                    <span class="flex flex-wrap gap-x-2 text-[11px] tabular-nums text-slate-500">{#each charted.filter((s) => n[s]) as s (s)}<span>{statusMeta[s].code} {n[s]}</span>{/each}</span>
                  {/if}
                </button>
              {/each}
              {#each { length: (7 - ((lead + days.length) % 7)) % 7 } as _, i (i)}<span class="bg-slate-50"></span>{/each}
            </div>
          </div></div>
        </section>
        <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-1">
          {#each ranks as r (r.key)}
            <section class="card card-pad">
              <h2 class="text-sm font-semibold">{r.title}</h2>
              <ol class="mt-2 text-sm">
                {#each r.rows as e (e.id)}
                  <li class="!mb-0"><button data-noicon class="flex w-full items-center justify-between gap-2 rounded-lg px-1 py-1.5 text-left !normal-case hover:bg-slate-100" onclick={() => (openId = e.id)}><span class="min-w-0"><span class="block truncate">{e.name}</span><span class="block text-xs text-slate-500">{e.department || e.employee_no}</span></span><span class="whitespace-nowrap font-medium tabular-nums">{e.totals[r.key]} {r.key === 'late' ? 'kali' : 'hari'}</span></button></li>
                {:else}<li class="py-1 text-slate-500">Tidak ada bulan ini.</li>{/each}
              </ol>
            </section>
          {/each}
        </div>
      </div>
    {:else}
      <section class="card mt-4 overflow-hidden">
        <div class="flex flex-wrap items-center gap-3 border-b border-slate-200 p-3">
          <div class="relative min-w-52 flex-1"><i class="icon-search absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-400" aria-hidden="true"></i><input type="search" class="input !pl-8" placeholder="Cari nama, nomor, atau departemen…" aria-label="Cari karyawan" data-nofl bind:value={search} /></div>
          {@render legend()}
        </div>
        <div class="max-h-[70vh] overflow-auto">
          <table class="border-separate border-spacing-0 text-xs" data-nofilter>
            <thead class="sticky top-0 z-20">
              <tr>
                <th class="sticky left-0 z-10 min-w-48 border-r border-slate-200 text-left">Karyawan</th>
                {#each days as d (d)}<th class="!px-0 text-center {data.holidays[d] || weekIndex(d) === 6 ? '!text-danger' : ''} {d === data.today ? '!bg-primary-100' : ''}" title={longDate(d) + (data.holidays[d] ? ` (${data.holidays[d]})` : '')}><button data-noicon class="w-8 py-0.5" aria-label="Laporan harian {longDate(d)}" onclick={() => onday(d)}><span class="block font-normal">{weekday(d)}</span>{Number(d.slice(8))}</button></th>{/each}
                <th title="Hadir, termasuk terlambat">Hadir</th><th>Telat</th><th>Cuti</th><th>Alpa</th><th>Jam kerja</th><th>Kehadiran</th>
              </tr>
            </thead>
            <tbody>
              {#each rows as e (e.id)}
                {@const m = byDate(e)}
                <tr>
                  <td class="sticky left-0 z-10 border-b border-r border-slate-200 bg-white"><button data-noicon class="block max-w-48 truncate py-1 text-left text-sm font-medium !normal-case text-primary-900" title="Kalender {e.name}" onclick={() => (openId = e.id)}>{e.name}</button></td>
                  {#each days as d (d)}
                    {@const x = m.get(d)}
                    <td class="border-b border-slate-100 !p-0.5 text-center">{#if x && x.status !== 'upcoming'}<button data-noicon class="grid h-7 w-7 place-items-center rounded font-semibold hover:ring-2 hover:ring-primary-600 {charted.includes(x.status) ? '' : 'bg-slate-100 text-slate-500'}" style={tint(x.status)} title={cellTitle(d, x)} aria-label="{e.name}, {cellTitle(d, x)}" onclick={() => (openDay = { employee: e, day: x })}>{statusMeta[x.status].code}</button>{/if}</td>
                  {/each}
                  {#each [e.totals.present, e.totals.late, e.totals.leave, e.totals.absent] as n, i (i)}<td class="border-b border-slate-100 text-center tabular-nums {i === 3 && n ? 'font-semibold text-danger' : ''}">{n}</td>{/each}
                  <td class="whitespace-nowrap border-b border-slate-100 tabular-nums">{duration(e.totals.work_minutes)}</td>
                  <td class="border-b border-slate-100 font-medium tabular-nums">{pct(rate(e.totals))}</td>
                </tr>
              {:else}<tr><td colspan={days.length + 7} class="!py-10 text-center text-sm text-slate-500">{search ? 'Tidak ada karyawan yang cocok.' : 'Belum ada karyawan pada bulan ini.'}</td></tr>{/each}
            </tbody>
          </table>
        </div>
      </section>
    {/if}
  </div>
{/if}

{#if selected && data}
  {@const m = byDate(selected)}
  <dialog {@attach modal} aria-labelledby="am-title" class="m-auto max-h-[94vh] w-[min(97vw,56rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => (openId = null)}>
    <header class="flex items-start justify-between gap-3 p-5 pb-3">
      <div><h2 id="am-title" class="font-semibold normal-case">{selected.name}</h2><p class="text-sm text-slate-500">{[selected.employee_no, selected.position, selected.department].filter(Boolean).join(', ')}. {monthLabel(data.from.slice(0, 7))}</p></div>
      <button class="btn btn-ghost btn-icon" data-noicon aria-label="Tutup" onclick={() => (openId = null)}><i class="icon-x" aria-hidden="true"></i></button>
    </header>
    <p class="flex flex-wrap gap-x-5 gap-y-1 px-5 pb-3 text-sm">
      {#each [['Kehadiran', pct(rate(selected.totals))], ['Hadir', selected.totals.present], ['Terlambat', `${selected.totals.late} (${selected.totals.late_minutes} mnt)`], ['Cuti', selected.totals.leave], ['Alpa', selected.totals.absent], ['Jam kerja', duration(selected.totals.work_minutes)]] as [k, v] (k)}<span class="text-slate-500">{k} <strong class="tabular-nums text-slate-800">{v}</strong></span>{/each}
    </p>
    <div class="overflow-x-auto border-t border-slate-200"><div class="min-w-[40rem]">
      <div class="grid grid-cols-7 bg-slate-50 text-xs font-semibold text-slate-500">{#each ['Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab', 'Min'] as d (d)}<span class="px-2 py-1.5">{d}</span>{/each}</div>
      <div class="grid grid-cols-7 gap-px border-y border-slate-200 bg-slate-200">
        {#each { length: lead } as _, i (i)}<span class="bg-slate-50"></span>{/each}
        {#each days as d (d)}
          {@const x = m.get(d)}
          <svelte:element this={x && d <= data.today ? 'button' : 'div'} role={x && d <= data.today ? 'button' : undefined} data-noicon class="relative flex min-h-20 flex-col gap-0.5 bg-white p-1.5 text-left text-xs !normal-case" title={cellTitle(d, x)}
            onclick={x && d <= data.today ? () => (openDay = { employee: selected, day: x }) : undefined}>
            <span class="pointer-events-none absolute inset-0" style={x ? tint(x.status) : ''}></span>
            <span class="relative text-sm font-semibold tabular-nums {data.holidays[d] || weekIndex(d) === 6 ? 'text-danger' : ''}">{Number(d.slice(8))}</span>
            {#if x}
              <span class="relative font-medium">{x.status === 'holiday' ? data.holidays[d] : x.status === 'off' || x.status === 'upcoming' ? '' : x.status === 'leave' ? x.leave : statusMeta[x.status].label}</span>
              {#if x.check_in_at}<span class="relative tabular-nums text-slate-600">{time(x.check_in_at)} – {time(x.check_out_at)}</span>{/if}
              {#if x.late_minutes}<span class="relative text-slate-600">telat {x.late_minutes} mnt</span>{/if}
              {#if x.breaks}<span class="relative text-slate-600">istirahat {x.breaks.length}×</span>{/if}
            {/if}
          </svelte:element>
        {/each}
        {#each { length: (7 - ((lead + days.length) % 7)) % 7 } as _, i (i)}<span class="bg-slate-50"></span>{/each}
      </div>
    </div></div>
    <p class="px-5 py-3 text-xs text-slate-500">Klik tanggal untuk melihat jam masuk, pulang, dan istirahat.</p>
  </dialog>
{/if}

{#if openDay}
  {@const o = openDay}
  <AttendanceDay employee={o.employee} day={o.day} holiday={data?.holidays[o.day.date]} oncorrect={canEdit ? () => correct(o.employee, o.day) : undefined} onclose={() => (openDay = null)} />
{/if}
