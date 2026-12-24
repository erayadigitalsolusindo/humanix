<script lang="ts">
  import { onMount } from 'svelte';
  import { errText } from '#lib/act';
  import { notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import { initials } from '#lib/employee';
  import { gradeTones, num, periodLabel, periodOptions, type EmployeeScore, type Indicator, type Summary } from '#lib/kpi';
  import KpiEvaluation from '#lib/KpiEvaluation.svelte';
  import KpiIndicators from '#lib/KpiIndicators.svelte';
  import { API_BASE, getAccessToken } from '#lib/tokens';

  let tab = $state<'monitor' | 'indicators'>('monitor');
  let data = $state<Summary | null>(null);
  let indicators = $state<Indicator[]>([]);
  let period = $state('');
  let department = $state('');
  let search = $state('');
  let show = $state(''); // '' | 'pending' | grade
  let selected = $state<EmployeeScore | null>(null);
  let loading = $state(true);
  let error = $state('');

  const canView = $derived(auth.can('kpi', 'view'));
  const canEdit = $derived(auth.can('kpi', 'edit'));
  const canDelete = $derived(auth.can('kpi', 'delete'));

  const all = $derived(data?.employees ?? []);
  const scored = $derived(all.filter((e) => e.score != null));
  const average = $derived(scored.length ? scored.reduce((a, e) => a + e.score!, 0) / scored.length : null);
  const previous = $derived(data && data.trend.length > 1 ? data.trend[data.trend.length - 2].average : null);
  const grades = $derived(['A', 'B', 'C', 'D'].map((g) => ({ grade: g, count: scored.filter((e) => e.grade === g).length })));
  const byDepartment = $derived.by(() => {
    const m = new Map<string, number[]>();
    for (const e of scored) m.set(e.department || 'Tanpa departemen', [...(m.get(e.department || 'Tanpa departemen') ?? []), e.score!]);
    return [...m].map(([name, s]) => ({ name, count: s.length, average: s.reduce((a, b) => a + b, 0) / s.length })).sort((a, b) => b.average - a.average);
  });
  const rows = $derived(all.filter((e) =>
    `${e.name} ${e.employee_no} ${e.position}`.toLowerCase().includes(search.trim().toLowerCase()) && (!show || (show === 'pending' ? e.score == null : e.grade === show))
  ));

  let seq = 0;
  async function load() {
    const mine = ++seq;
    loading = true;
    error = '';
    try {
      const [s, i] = await Promise.all([
        api<Summary>(`/api/v1/kpi/summary?${new URLSearchParams({ period, department_id: department })}`),
        api<{ items: Indicator[] }>('/api/v1/kpi/indicators')
      ]);
      if (mine !== seq) return; // periode/departemen sudah diganti lagi
      data = s;
      period = s.period;
      indicators = i.items;
    } catch (err) {
      if (mine === seq) error = errText(err, 'Gagal memuat data KPI.');
    } finally {
      if (mine === seq) loading = false;
    }
  }
  onMount(() => { if (canView) load(); });

  async function download() {
    try {
      const res = await fetch(`${API_BASE}/api/v1/kpi/summary?${new URLSearchParams({ period, department_id: department, format: 'xlsx' })}`, { headers: { Authorization: `Bearer ${getAccessToken() ?? ''}` } });
      if (!res.ok) throw new Error();
      const url = URL.createObjectURL(await res.blob());
      const el = document.createElement('a');
      el.href = url;
      el.download = `kpi-${period}.xlsx`;
      el.click();
      URL.revokeObjectURL(url);
    } catch {
      notify('danger', 'Gagal mengekspor KPI.');
    }
  }
</script>

{#snippet delta(now: number | null, before: number | null)}
  {#if now != null && before != null}
    {@const d = now - before}
    <span class="inline-flex items-center gap-1 text-xs tabular-nums {d > 0 ? 'text-success' : d < 0 ? 'text-danger' : 'text-slate-500'}">
      <i class="icon-{d > 0 ? 'trending-up' : d < 0 ? 'trending-down' : 'minus'}" aria-hidden="true"></i>{d > 0 ? '+' : ''}{num(d, 1)}<span class="sr-only"> dari periode sebelumnya</span>
    </span>
  {:else}<span class="text-xs text-slate-400">—</span>{/if}
{/snippet}

{#snippet bars(title: string, list: { name: string; average: number | null; count: number }[])}
  <div class="card card-pad">
    <h2 class="text-sm font-semibold">{title}</h2>
    <ul class="mt-3 max-h-56 space-y-2.5 overflow-y-auto text-sm">
      {#each list as x (x.name)}
        <li title="{x.name}: rata-rata {num(x.average, 1)} dari {x.count} penilaian">
          <div class="flex justify-between gap-2"><span class="truncate">{x.name}</span><span class="font-medium tabular-nums">{num(x.average, 1)}</span></div>
          <div class="mt-1 h-1.5 rounded-full bg-slate-100"><div class="h-1.5 rounded-full bg-primary-600" style="width:{x.average ?? 0}%"></div></div>
        </li>
      {:else}<li class="text-slate-500">Belum ada penilaian.</li>{/each}
    </ul>
  </div>
{/snippet}

<div class="flex flex-wrap items-end justify-between gap-3">
  <div>
    <h1 class="text-xl font-semibold">KPI</h1>
    <p class="text-sm text-slate-500">Pantau kinerja karyawan terhadap target tiap periode.</p>
  </div>
  {#if canView && tab === 'monitor'}
    <div class="flex flex-wrap items-center gap-2">
      <select class="input !w-auto" aria-label="Periode" bind:value={period} onchange={load}>
        {#each periodOptions([...(data?.periods ?? []), ...(period ? [period] : [])]) as p (p)}<option value={p}>{periodLabel(p)}</option>{/each}
      </select>
      <select class="input !w-auto max-w-52" aria-label="Departemen" bind:value={department} onchange={load}>
        <option value="">Semua departemen</option>
        {#each data?.departments ?? [] as d (d.id)}<option value={d.id}>{d.name}</option>{/each}
      </select>
      <button class="btn btn-outline" disabled={!data} onclick={download}>Ekspor Excel</button>
    </div>
  {/if}
</div>

{#if !canView}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat data KPI.</p>
{:else}
  <div class="tabs-bar mt-3">
    <button class="tab {tab === 'monitor' ? 'active' : ''}" onclick={() => (tab = 'monitor')}>Pemantauan</button>
    <button class="tab {tab === 'indicators' ? 'active' : ''}" onclick={() => (tab = 'indicators')}>Indikator & target</button>
  </div>

  {#if error}
    <p class="mt-6 text-center text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>
  {:else if !data}
    <p class="mt-6 text-sm text-muted">Memuat…</p>
  {:else if tab === 'indicators'}
    <div class="mt-4"><KpiIndicators items={indicators} departments={data.departments} positions={data.positions} {canEdit} {canDelete} onsaved={load} /></div>
  {:else}
    <div class="transition-opacity {loading ? 'opacity-50' : ''}" aria-busy={loading}>
      {#if !indicators.some((x) => x.is_active)}
        <div class="card card-pad mt-4 flex flex-wrap items-center justify-between gap-3 text-sm">
          <p>Belum ada indikator aktif. Tentukan indikator dan targetnya sebelum menilai karyawan.</p>
          <button class="btn btn-primary" onclick={() => (tab = 'indicators')}>Atur indikator</button>
        </div>
      {/if}

      <div class="mt-4 grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <div class="card card-pad">
          <p class="text-sm text-slate-500">Rata-rata skor</p>
          <p class="mt-1 flex items-baseline gap-2"><span class="text-2xl font-semibold tabular-nums">{num(average, 1)}</span>{@render delta(average, previous)}</p>
        </div>
        <div class="card card-pad">
          <p class="text-sm text-slate-500">Sudah dinilai</p>
          <p class="mt-1 text-2xl font-semibold tabular-nums">{scored.length}<span class="text-base font-normal text-slate-500"> / {all.length} karyawan</span></p>
        </div>
        <div class="card card-pad">
          <p class="text-sm text-slate-500">Berkinerja tinggi (A)</p>
          <p class="mt-1 text-2xl font-semibold tabular-nums">{grades[0].count}</p>
        </div>
        <div class="card card-pad">
          <p class="text-sm text-slate-500">Perlu pembinaan (D)</p>
          <p class="mt-1 text-2xl font-semibold tabular-nums">{grades[3].count}</p>
        </div>
      </div>

      <div class="mt-4 grid gap-4 md:grid-cols-2 xl:grid-cols-4">
        <div class="card card-pad">
          <h2 class="text-sm font-semibold">Tren rata-rata skor</h2>
          {#if data.trend.length}
            <ul class="mt-3 flex h-40 items-stretch gap-1.5">
              {#each data.trend as t (t.name)}
                <li class="!mb-0 flex min-w-0 flex-1 flex-col items-center gap-1 text-[11px]" title="{periodLabel(t.name)}: {t.count ? `rata-rata ${num(t.average, 1)} dari ${t.count} penilaian` : 'belum ada penilaian'}">
                  <span class="flex w-full flex-1 flex-col items-center justify-end gap-1">
                    <span class="font-medium tabular-nums">{t.average == null ? '—' : num(t.average, 0)}</span>
                    <span class="w-full max-w-6 rounded-t bg-primary-600" style="height:{(t.average ?? 0) * 0.8}%"></span>
                  </span>
                  <span class="h-7 text-center leading-tight text-slate-500">{periodLabel(t.name).replace('Triwulan ', 'TW').replace('Semester ', 'Sem ').replace('Tahun ', '')}</span>
                </li>
              {/each}
            </ul>
          {:else}<p class="mt-3 text-sm text-slate-500">Tren tidak tersedia untuk format periode ini.</p>{/if}
        </div>
        <div class="card card-pad">
          <h2 class="text-sm font-semibold">Sebaran grade</h2>
          <ul class="mt-3 space-y-3 text-sm">
            {#each grades as g, i (g.grade)}
              <li class="flex items-center gap-3">
                <span class="badge {gradeTones[g.grade]}">{g.grade}</span><span class="w-12 text-xs text-slate-500">{['≥ 90', '80–89', '70–79', '< 70'][i]}</span>
                <span class="h-1.5 flex-1 rounded-full bg-slate-100"><span class="block h-1.5 rounded-full bg-primary-600" style="width:{scored.length ? (g.count / scored.length) * 100 : 0}%"></span></span>
                <span class="w-6 text-right font-medium tabular-nums">{g.count}</span>
              </li>
            {/each}
          </ul>
        </div>
        {@render bars('Rata-rata per departemen', byDepartment)}
        {@render bars('Indikator dari skor terendah', data.indicators)}
      </div>

      <section class="card mt-4 overflow-hidden">
        <div class="flex flex-wrap items-center gap-2 border-b border-slate-200 p-3">
          <h2 class="mr-2 pl-1 font-semibold">Kinerja karyawan</h2>
          <div class="relative min-w-52 flex-1">
            <i class="icon-search absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-400" aria-hidden="true"></i>
            <input type="search" class="input !pl-8" placeholder="Cari nama, nomor, atau jabatan…" aria-label="Cari karyawan" data-nofl bind:value={search} />
          </div>
          <select class="input !w-auto" aria-label="Saring hasil" bind:value={show}>
            <option value="">Semua karyawan</option><option value="pending">Belum dinilai</option>
            {#each grades as g (g.grade)}<option value={g.grade}>Grade {g.grade}</option>{/each}
          </select>
        </div>
        <div class="overflow-x-auto">
          <table class="table" data-nofilter>
            <thead><tr><th>Karyawan</th><th>Jabatan</th><th>Skor</th><th>Grade</th><th>Perubahan</th><th><span class="sr-only">Aksi</span></th></tr></thead>
            <tbody>
              {#each rows as e (e.employee_id)}
                <tr>
                  <td>
                    <div class="flex items-center gap-3 py-0.5">
                      <span class="avatar !h-8 !w-8">{initials(e.name)}</span>
                      <div class="min-w-0"><p class="max-w-64 truncate font-medium">{e.name}</p><p class="font-mono text-xs text-slate-500">{e.employee_no}</p></div>
                    </div>
                  </td>
                  <td><p>{e.position || '—'}</p><p class="text-xs text-slate-500">{e.department}</p></td>
                  <td>
                    {#if e.score != null}
                      <div class="flex items-center gap-2"><span class="w-12 font-medium tabular-nums">{num(e.score, 1)}</span><span class="h-1.5 w-24 rounded-full bg-slate-100"><span class="block h-1.5 rounded-full bg-primary-600" style="width:{e.score}%"></span></span></div>
                    {:else}<span class="text-slate-500">Belum dinilai</span>{/if}
                  </td>
                  <td>{#if e.grade}<span class="badge {gradeTones[e.grade]}">{e.grade}</span>{:else}—{/if}</td>
                  <td>{@render delta(e.score, e.previous_score)}</td>
                  <td class="w-px text-right">
                    {#if e.evaluation_id}<button class="btn btn-outline btn-sm" data-noicon aria-label="Rapor {e.name}" onclick={() => (selected = e)}>Rapor</button>
                    {:else if canEdit}<button class="btn btn-primary btn-sm" data-noicon aria-label="Nilai {e.name}" onclick={() => (selected = e)}>Nilai</button>{/if}
                  </td>
                </tr>
              {:else}
                <tr><td colspan="6" class="!py-10 text-center text-slate-500">{search || show ? 'Tidak ada karyawan yang cocok.' : 'Belum ada karyawan aktif pada periode ini.'}</td></tr>
              {/each}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  {/if}
{/if}

{#if selected && data}
  <KpiEvaluation emp={selected} period={data.period} {canEdit} {canDelete} onclose={() => (selected = null)} onsaved={() => { selected = null; load(); }} />
{/if}
