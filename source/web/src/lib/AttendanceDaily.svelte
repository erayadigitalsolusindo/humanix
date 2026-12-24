<script lang="ts">
  // Laporan harian: siapa hadir, telat, cuti, atau belum masuk, dengan garis waktu jam kerja.
  import { errText } from '#lib/act';
  import { api } from '#lib/api';
  import { addDays, breakLabel, breakText, countDay, duration, hourOf, longDate, pct, rate, shiftHours, statusMeta, time, timeInput, weekday, weekIndex, wibToday, type CorrectionSeed, type Report, type ReportEmployee, type Status } from '#lib/attendance';
  import { initials } from '#lib/employee';

  let { date = $bindable(), department = $bindable(), canEdit, oncorrect }: { date: string; department: string; canEdit: boolean; oncorrect: (c: CorrectionSeed) => void } = $props();

  let data = $state<Report | null>(null);
  let loading = $state(false);
  let error = $state('');
  let search = $state('');
  let show = $state<'' | 'in' | Status>(''); // in = hadir termasuk terlambat
  let now = $state(Date.now());

  let seq = 0;
  async function load() {
    if (!date) return;
    const mine = ++seq;
    loading = true;
    error = '';
    try {
      const r = await api<Report>(`/api/v1/attendance/report?${new URLSearchParams({ from: date, to: date, department_id: department })}`);
      if (mine === seq) { data = r; now = Date.now(); }
    } catch (err) {
      if (mine === seq) error = errText(err, 'Gagal memuat laporan harian.');
    } finally {
      if (mine === seq) loading = false;
    }
  }
  $effect(() => { void date; void department; load(); });

  const week = $derived(Array.from({ length: 7 }, (_, i) => addDays(date, i - weekIndex(date))));
  const list = $derived(data?.employees ?? []);
  const counts = $derived(countDay(list, data?.from ?? ''));
  const present = $derived(counts.present + counts.late);
  const rows = $derived(list.filter((e) => {
    const s = e.days[0]?.status;
    return (!show || s === show || (show === 'in' && (s === 'present' || s === 'late'))) && `${e.name} ${e.employee_no} ${e.position}`.toLowerCase().includes(search.trim().toLowerCase());
  }));
  const cards = $derived<{ key: '' | 'in' | Status; label: string; value: number; sub: string }[]>([
    { key: 'in', label: 'Hadir', value: present, sub: `${pct(rate({ present, absent: counts.absent + counts.waiting }))} dari yang wajib hadir` },
    { key: 'late', label: 'Terlambat', value: counts.late, sub: `${list.reduce((n, e) => n + (e.days[0]?.late_minutes ?? 0), 0)} menit seluruhnya` },
    { key: 'leave', label: 'Cuti', value: counts.leave, sub: 'Cuti dan izin disetujui' },
    data && data.from === data.today
      ? { key: 'waiting', label: 'Belum masuk', value: counts.waiting, sub: 'Belum presensi hari ini' }
      : { key: 'absent', label: 'Alpa', value: counts.absent, sub: 'Tanpa presensi dan cuti' }
  ]);

  // Sumbu waktu mengikuti jam paling awal dan paling akhir hari itu, dibulatkan ke jam.
  const nowHour = $derived(data && data.from === data.today ? (now - Date.parse(`${data.from}T00:00:00+07:00`)) / 3600000 : null);
  const axis = $derived.by(() => {
    const at = [7, 17];
    for (const e of rows) {
      const d = e.days[0], s = shiftHours(e);
      if (s && d && d.status !== 'off' && d.status !== 'holiday') at.push(...s);
      if (d?.check_in_at) at.push(hourOf(d.check_in_at, d.date));
      if (d?.check_out_at) at.push(hourOf(d.check_out_at, d.date));
    }
    const lo = Math.floor(Math.min(...at)), hi = Math.ceil(Math.max(...at));
    const step = hi - lo > 14 ? 4 : 2;
    return { lo, span: hi - lo, ticks: Array.from({ length: Math.floor((hi - lo) / step) + 1 }, (_, i) => lo + i * step) };
  });
  const x = (h: number) => Math.max(0, Math.min(100, ((h - axis.lo) / axis.span) * 100));
  const span = (a: number, b: number) => `left:${x(a)}%;width:${Math.max(0, x(b) - x(a))}%`;
  const clockText = (h: number) => `${String(h % 24).padStart(2, '0')}.00`;

  function bar(e: ReportEmployee) {
    const d = e.days[0];
    if (!d?.check_in_at) return null;
    const a = hourOf(d.check_in_at, d.date);
    const open = !d.check_out_at;
    // Belum pulang: hari ini digambar sampai sekarang; hari lama hanya tanda jam masuk.
    const b = d.check_out_at ? hourOf(d.check_out_at, d.date) : nowHour != null && nowHour > a ? nowHour : a + 0.15;
    return { a, b, open, title: `Masuk ${time(d.check_in_at)}, pulang ${time(d.check_out_at)}${d.late_minutes ? `, terlambat ${d.late_minutes} menit` : ''}` };
  }
  const seed = (e: ReportEmployee): CorrectionSeed => ({
    employee_id: e.id, date: e.days[0].date, check_in: timeInput(e.days[0].check_in_at) || e.shift_start, check_out: timeInput(e.days[0].check_out_at) || e.shift_end
  });
</script>

<div class="mt-4 flex flex-wrap items-center gap-2">
  <button class="btn btn-outline btn-icon" data-noicon aria-label="Minggu sebelumnya" onclick={() => (date = addDays(date, -7))}><i class="icon-chevron-left" aria-hidden="true"></i></button>
  <div class="flex overflow-hidden rounded-lg border border-slate-300" role="group" aria-label="Pilih hari">
    {#each week as d (d)}
      <button data-noicon class="min-w-9 border-r sm:min-w-12 border-slate-200 px-2 py-1 text-center text-xs last:border-r-0 {d === date ? 'bg-primary-700 text-[#fff]' : d === wibToday() ? 'bg-primary-50 text-primary-900' : 'bg-white hover:bg-slate-100'}" aria-pressed={d === date} aria-label={longDate(d)} onclick={() => (date = d)}>
        <span class="block opacity-80">{weekday(d)}</span><span class="block text-sm font-semibold tabular-nums">{Number(d.slice(8))}</span>
      </button>
    {/each}
  </div>
  <button class="btn btn-outline btn-icon" data-noicon aria-label="Minggu berikutnya" onclick={() => (date = addDays(date, 7))}><i class="icon-chevron-right" aria-hidden="true"></i></button>
  <input class="input !w-40" type="date" aria-label="Tanggal" bind:value={date} required />
  {#if date !== wibToday()}<button class="btn btn-ghost" onclick={() => (date = wibToday())}>Hari ini</button>{/if}
  <select class="input ml-auto !w-auto max-w-52" aria-label="Departemen" bind:value={department}>
    <option value="">Semua departemen</option>{#each data?.departments ?? [] as d (d.id)}<option value={d.id}>{d.name}</option>{/each}
  </select>
</div>

{#if error}
  <p class="mt-6 text-center text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>
{:else if !data}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else}
  <div class="transition-opacity {loading ? 'opacity-50' : ''}" aria-busy={loading}>
    <p class="mt-3 text-sm font-medium">{longDate(data.from)}{#if data.holidays[data.from]}<span class="badge badge-danger ml-2">{data.holidays[data.from]}</span>{/if}</p>
    <div class="mt-3 grid grid-cols-2 gap-3 sm:gap-4 xl:grid-cols-4">
      {#each cards as c (c.label)}
        <button data-noicon class="card card-pad text-left !normal-case transition-colors hover:border-primary-600 {show === c.key ? '!border-primary-600' : ''}" aria-pressed={show === c.key} onclick={() => (show = show === c.key ? '' : c.key)}>
          <span class="flex items-center gap-2 text-sm text-slate-500"><span class="h-2.5 w-2.5 rounded-full" style="background:{statusMeta[c.key === 'in' ? 'present' : c.key || 'present'].color}"></span>{c.label}</span>
          <span class="mt-1 block text-2xl font-semibold tabular-nums">{c.value}<span class="text-base font-normal text-slate-500"> / {list.length}</span></span>
          <span class="mt-1 block text-xs text-slate-500">{c.sub}</span>
        </button>
      {/each}
    </div>

    <section class="card mt-4 overflow-hidden">
      <div class="flex flex-wrap items-center gap-2 border-b border-slate-200 p-3">
        <div class="relative min-w-52 flex-1">
          <i class="icon-search absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-400" aria-hidden="true"></i>
          <input type="search" class="input !pl-8" placeholder="Cari nama, nomor, atau jabatan…" aria-label="Cari karyawan" data-nofl bind:value={search} />
        </div>
        {#if show}<button class="btn btn-ghost" data-noicon onclick={() => (show = '')}>Tampilkan semua</button>{/if}
      </div>
      <div class="overflow-x-auto">
        <table class="table" data-nofilter>
          <thead>
            <tr>
              <th>Karyawan</th><th>Status</th>
              <th class="min-w-96"><span class="sr-only">Garis waktu</span><span class="relative block h-4" aria-hidden="true">{#each axis.ticks as h (h)}<span class="absolute -translate-x-1/2 font-normal" style="left:{x(h)}%">{clockText(h)}</span>{/each}</span></th>
              <th>Masuk</th><th>Pulang</th><th>Istirahat</th><th>Jam kerja</th>{#if canEdit}<th><span class="sr-only">Aksi</span></th>{/if}
            </tr>
          </thead>
          <tbody>
            {#each rows as e (e.id)}
              {@const d = e.days[0]}
              {@const s = shiftHours(e)}
              {@const b = bar(e)}
              <tr>
                <td>
                  <div class="flex items-center gap-3 py-1"><span class="avatar !h-8 !w-8">{initials(e.name)}</span><div class="min-w-0"><p class="max-w-52 truncate font-medium">{e.name}</p><p class="max-w-52 truncate text-xs text-slate-500">{[e.department, e.shift_name].filter(Boolean).join(', ') || e.employee_no}</p></div></div>
                </td>
                <td>
                  <span class="badge {statusMeta[d.status].badge}">{statusMeta[d.status].label}</span>
                  {#if d.wfh}<span class="badge badge-info">WFH</span>{/if}
                  {#if d.leave}<p class="mt-0.5 text-xs text-slate-500">{d.leave}</p>{/if}
                </td>
                <td>
                  <div class="relative h-6" title={b?.title}>
                    {#each axis.ticks as h (h)}<span class="absolute inset-y-0 w-px bg-slate-100" style="left:{x(h)}%"></span>{/each}
                    {#if s && d.status !== 'off' && d.status !== 'holiday'}<span class="absolute top-2 h-2 rounded-full bg-slate-200" style={span(...s)}></span>{/if}
                    {#if b}<span class="absolute top-1.5 h-3 rounded {b.open ? 'opacity-60' : ''}" style="{span(b.a, b.b)};background:{statusMeta[d.status].color}"></span>{/if}
                    {#if b}{#each d.breaks ?? [] as br (br.started_at)}{@const from = hourOf(br.started_at, d.date)}<span class="absolute top-1.5 h-3 bg-white opacity-80" style={span(from, br.ended_at ? hourOf(br.ended_at, d.date) : Math.max(from, b.b))}></span>{/each}{/if}
                    {#if nowHour != null && nowHour <= axis.lo + axis.span}<span class="absolute inset-y-0 w-px bg-primary-600" style="left:{x(nowHour)}%"></span>{/if}
                  </div>
                </td>
                <td class="tabular-nums">{time(d.check_in_at)}{#if d.late_minutes}<p class="text-xs text-warning">telat {d.late_minutes} mnt</p>{/if}</td>
                <td class="tabular-nums">{time(d.check_out_at)}{#if d.check_out_auto}<p class="text-xs text-slate-500">otomatis</p>{:else if d.early_leave_minutes}<p class="text-xs text-warning">cepat {d.early_leave_minutes} mnt</p>{/if}</td>
                <td class="whitespace-nowrap tabular-nums">{breakText(d.breaks)}{#each d.breaks ?? [] as br (br.started_at)}<p class="text-xs text-slate-500">{breakLabel[br.reason]} {time(br.started_at)}–{br.ended_at ? time(br.ended_at) : 'sekarang'}</p>{/each}</td>
                <td class="tabular-nums">{duration(d.work_minutes)}</td>
                {#if canEdit}<td class="w-px text-right">{#if d.status !== 'upcoming'}<button class="btn btn-outline btn-sm" data-noicon aria-label="Koreksi presensi {e.name}" onclick={() => oncorrect(seed(e))}>Koreksi</button>{/if}</td>{/if}
              </tr>
            {:else}
              <tr><td colspan="8" class="!py-10 text-center text-slate-500">{search || show ? 'Tidak ada karyawan yang cocok.' : 'Belum ada karyawan pada tanggal ini.'}</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
      <p class="flex flex-wrap gap-x-4 gap-y-1 border-t border-slate-200 px-4 py-2 text-xs text-slate-500">
        <span class="flex items-center gap-1.5"><span class="h-2 w-5 rounded-full bg-slate-200"></span>Jadwal shift</span>
        <span class="flex items-center gap-1.5"><span class="h-2.5 w-5 rounded" style="background:{statusMeta.present.color}"></span>Jam kerja tepat waktu</span>
        <span class="flex items-center gap-1.5"><span class="h-2.5 w-5 rounded" style="background:{statusMeta.late.color}"></span>Jam kerja, masuk terlambat</span>
        <span>Celah di batang: istirahat</span>
        <span>Warna lebih muda: belum presensi pulang</span>
      </p>
    </section>
  </div>
{/if}
