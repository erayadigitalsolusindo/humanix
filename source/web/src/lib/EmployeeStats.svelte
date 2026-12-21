<script lang="ts">
  // HR-ORG-09: statistik karyawan (demografi, tren headcount) + dokumen yang akan kedaluwarsa (HR-EMP-04).
  import { onMount } from 'svelte';
  import { api } from '#lib/api';

  type Bucket = { key: string; count: number };
  type Stats = {
    as_of: string;
    active: number;
    inactive: number;
    gender: Bucket[];
    age: Bucket[];
    tenure: Bucket[];
    employment_status: Bucket[];
    department: Bucket[];
    trend: { month: string; headcount: number; hires: number; exits: number }[];
    avg_age: number | null;
    avg_tenure_years: number;
  };
  type Doc = { id: string; employee_id: string; employee_name: string; title: string; expires_on: string; expired: boolean };

  const labels: Record<string, string> = {
    male: 'Laki-laki',
    female: 'Perempuan',
    unknown: 'Belum diisi',
    permanent: 'Tetap',
    contract: 'Kontrak',
    intern: 'Magang',
    daily: 'Harian'
  };

  let stats = $state<Stats | null>(null);
  let docs = $state<Doc[]>([]);
  let error = $state('');
  const maxHead = $derived(Math.max(1, ...(stats?.trend.map((t) => t.headcount) ?? [1])));

  onMount(async () => {
    try {
      const [s, d] = await Promise.all([
        api<Stats>('/api/v1/employee-stats?months=12'),
        api<{ items: Doc[] }>('/api/v1/employee-documents/expiring?days=30')
      ]);
      stats = s;
      docs = d.items;
    } catch {
      error = 'Statistik karyawan belum dapat dimuat.';
    }
  });

  function pct(n: number, list: Bucket[]): number {
    const total = list.reduce((a, b) => a + b.count, 0);
    return total ? Math.round((n / total) * 100) : 0;
  }
</script>

{#snippet bars(title: string, list: Bucket[])}
  <div class="card card-pad">
    <p class="card-title">{title}</p>
    <ul class="mt-3 space-y-2 text-sm">
      {#each list as b (b.key)}
        <li>
          <div class="flex justify-between gap-2"><span class="truncate">{labels[b.key] ?? b.key}</span><span class="font-semibold">{b.count} <span class="text-xs text-muted">({pct(b.count, list)}%)</span></span></div>
          <div class="mt-1 h-1.5 rounded-full bg-line"><div class="h-1.5 rounded-full bg-primary" style="width: {pct(b.count, list)}%"></div></div>
        </li>
      {:else}
        <li class="text-muted">Belum ada data.</li>
      {/each}
    </ul>
  </div>
{/snippet}

{#if error}
  <p class="mt-4 text-sm text-danger">{error}</p>
{:else if stats}
  <h2 class="mt-8 text-sm font-bold tracking-tight">Statistik karyawan</h2>
  <div class="mt-3 grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
    <div class="card card-pad">
      <p class="text-xs font-semibold tracking-wide text-muted uppercase">Aktif / nonaktif</p>
      <p class="mt-2 text-2xl font-extrabold">{stats.active} <span class="text-base text-muted">/ {stats.inactive}</span></p>
    </div>
    <div class="card card-pad">
      <p class="text-xs font-semibold tracking-wide text-muted uppercase">Rata-rata usia</p>
      <p class="mt-2 text-2xl font-extrabold">{stats.avg_age != null ? stats.avg_age.toFixed(1) + ' th' : '—'}</p>
    </div>
    <div class="card card-pad">
      <p class="text-xs font-semibold tracking-wide text-muted uppercase">Rata-rata masa kerja</p>
      <p class="mt-2 text-2xl font-extrabold">{stats.avg_tenure_years.toFixed(1)} th</p>
    </div>
    <div class="card card-pad">
      <p class="text-xs font-semibold tracking-wide text-muted uppercase">Dokumen ≤ 30 hari kedaluwarsa</p>
      <p class="mt-2 text-2xl font-extrabold">{docs.length}</p>
    </div>
  </div>

  <div class="card card-pad mt-4">
    <p class="card-title">Tren headcount 12 bulan</p>
    <div class="mt-4 flex h-40 items-end gap-2" role="img" aria-label="Grafik headcount per bulan">
      {#each stats.trend as t (t.month)}
        <div class="flex flex-1 flex-col items-center gap-1" title="{t.month}: {t.headcount} karyawan, +{t.hires} masuk, −{t.exits} keluar">
          <span class="text-[10px] font-semibold">{t.headcount}</span>
          <div class="w-full rounded-t bg-primary" style="height: {(t.headcount / maxHead) * 100}px"></div>
          <span class="text-[10px] text-muted">{t.month.slice(2)}</span>
          <span class="text-[10px] text-success">{t.hires ? `+${t.hires}` : ''}</span>
          <span class="text-[10px] text-danger">{t.exits ? `−${t.exits}` : ''}</span>
        </div>
      {/each}
    </div>
  </div>

  <div class="mt-4 grid gap-4 md:grid-cols-2 xl:grid-cols-3">
    {@render bars('Jenis kelamin', stats.gender)}
    {@render bars('Kelompok usia', stats.age)}
    {@render bars('Masa kerja (tahun)', stats.tenure)}
    {@render bars('Status kepegawaian', stats.employment_status)}
    {@render bars('Departemen', stats.department)}
    <div class="card card-pad">
      <p class="card-title">Dokumen akan/sudah kedaluwarsa</p>
      <ul class="mt-3 space-y-1.5 text-sm">
        {#each docs.slice(0, 8) as d (d.id)}
          <li class="flex justify-between gap-2">
            <a class="truncate hover:underline" href="/employees/{d.employee_id}">{d.employee_name} · {d.title}</a>
            <span class="badge {d.expired ? 'badge-danger' : 'badge-warning'}">{d.expires_on}</span>
          </li>
        {:else}
          <li class="text-muted">Tidak ada.</li>
        {/each}
      </ul>
    </div>
  </div>
{/if}
