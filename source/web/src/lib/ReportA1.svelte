<script lang="ts">
  // Bukti potong tahunan 1721-A1: periksa selisih, terbitkan nomor, unduh PDF.
  import { onMount } from 'svelte';
  import { act, errText } from '#lib/act';
  import { ask } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { download } from '#lib/download';
  import { rp } from '#lib/payroll';
  import { a1Diff, num, type A1 } from '#lib/reports';

  let { year, canIssue }: { year: string; canIssue: boolean } = $props();
  let items = $state.raw<A1[]>([]);
  let loading = $state(true);
  let error = $state('');
  let search = $state('');
  let show = $state('');
  let busy = $state(false);

  const unissued = $derived(items.filter((a) => !a.number));
  const off = $derived(items.filter((a) => a1Diff(a) !== 0));
  const sum = (f: (a: A1) => number) => items.reduce((n, a) => n + f(a), 0);
  const rows = $derived(items.filter((a) => (!show || (show === 'unissued' ? !a.number : a1Diff(a) !== 0)) && `${a.employee_name} ${a.npwp ?? ''} ${a.number}`.toLowerCase().includes(search.trim().toLowerCase())));
  const cards = $derived([
    { key: '', label: 'Karyawan', value: String(items.length), sub: `PPh terutang ${rp(sum((a) => a.pph_terutang))}` },
    { key: 'unissued', label: 'Belum terbit', value: String(unissued.length), sub: `${items.length - unissued.length} sudah bernomor` },
    { key: 'diff', label: 'Ada selisih PPh', value: String(off.length), sub: `Selisih bersih ${rp(sum(a1Diff))}` }
  ]);

  async function load() {
    error = '';
    try {
      items = (await api<{ items: A1[] }>(`/api/v1/payroll-a1?year=${year}`)).items;
    } catch (err) {
      error = errText(err, 'Gagal memuat bukti potong 1721-A1.');
    } finally {
      loading = false;
    }
  }
  onMount(load);

  async function issue() {
    if (!(await ask(`Terbitkan nomor 1721-A1 tahun ${year} untuk ${unissued.length} karyawan? Nomor yang sudah terbit tidak bisa ditarik. Pastikan payroll Desember sudah final.`))) return;
    busy = true;
    if (await act(() => api('/api/v1/payroll-a1/issue', { method: 'POST', body: JSON.stringify({ year }) }), 'Nomor 1721-A1 diterbitkan.', 'Gagal menerbitkan nomor 1721-A1.')) await load();
    busy = false;
  }
  async function save(path: string, name: string) {
    busy = true;
    await act(() => download(path, name), 'Berkas diunduh.', 'Gagal mengunduh berkas.');
    busy = false;
  }
</script>

{#if error}<p class="mt-6 text-center text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>
{:else if loading}<p class="mt-6 text-sm text-muted">Memuat…</p>
{:else}
  <div class="mt-4 grid gap-3 sm:grid-cols-3 sm:gap-4">
    {#each cards as c (c.key)}
      <button class="card card-pad text-left !normal-case transition-colors hover:border-primary-600 {show === c.key ? '!border-primary-600' : ''}" data-noicon aria-pressed={show === c.key} onclick={() => (show = c.key)}>
        <span class="block text-sm text-slate-500">{c.label}</span><span class="mt-1 block text-2xl font-semibold tabular-nums {c.key && c.value !== '0' ? 'text-warning' : ''}">{c.value}</span><span class="mt-1 block text-xs tabular-nums text-slate-500">{c.sub}</span>
      </button>
    {/each}
  </div>
  <section class="card mt-4 overflow-hidden">
    <div class="flex flex-wrap items-center gap-2 border-b border-slate-200 p-3">
      <div class="relative min-w-52 flex-1"><i class="icon-search absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-400" aria-hidden="true"></i><input type="search" class="input !pl-8" placeholder="Cari nama, NPWP, atau nomor…" aria-label="Cari bukti potong" data-nofl bind:value={search} /></div>
      {#each [['xlsx', 'Excel'], ['csv', 'CSV']] as [f, label] (f)}<button class="btn btn-outline" data-noicon disabled={busy || !items.length} aria-label="Unduh {label}" onclick={() => save(`/api/v1/payroll-a1/csv?year=${year}&format=${f}`, `1721-A1-${year}.${f}`)}>{label}</button>{/each}
      {#if canIssue && unissued.length}<button class="btn btn-primary" data-noicon disabled={busy} onclick={issue}>Terbitkan {unissued.length} nomor</button>{/if}
    </div>
    <div class="overflow-x-auto">
      <table class="table" data-nofilter>
        <thead><tr><th>Karyawan</th><th>Nomor</th><th class="!text-right">Masa</th><th class="!text-right">Bruto</th><th class="!text-right">Pengurang</th><th class="!text-right">Neto</th><th class="!text-right">PKP</th><th class="!text-right">PPh terutang</th><th class="!text-right">PPh dipotong</th><th class="!text-right">Selisih</th><th><span class="sr-only">Aksi</span></th></tr></thead>
        <tbody>
          {#each rows as a (a.employee_id)}
            {@const d = a1Diff(a)}
            <tr>
              <td><p class="font-medium">{a.employee_name}</p><p class="text-xs text-slate-500">{a.ptkp_status || 'PTKP kosong'}, {a.npwp ? `NPWP ${a.npwp}` : 'NPWP belum diisi'}</p></td>
              <td>{#if a.number}<span class="font-mono text-xs">{a.number}</span>{:else}<span class="badge badge-neutral">Belum terbit</span>{/if}</td>
              <td class="text-right tabular-nums">{a.months} bln</td>
              <td class="text-right tabular-nums">{num(a.gross)}</td>
              <td class="text-right tabular-nums" title="Biaya jabatan {rp(a.biaya_jabatan)}, iuran JHT dan JP {rp(a.pension)}">{num(a.biaya_jabatan + a.pension)}</td>
              {#each [a.net, a.pkp, a.pph_terutang, a.pph_withheld] as n, i (i)}<td class="text-right tabular-nums">{num(n)}</td>{/each}
              <td class="text-right tabular-nums">{#if d}<span class="font-medium {d > 0 ? 'text-danger' : 'text-warning'}">{num(Math.abs(d))}</span><span class="block text-xs text-slate-500">{d > 0 ? 'kurang potong' : 'lebih potong'}</span>{:else}<span class="text-slate-500">Pas</span>{/if}</td>
              <td class="w-px text-right">{#if a.number}<button class="btn btn-outline btn-sm" data-noicon disabled={busy} aria-label="Unduh PDF 1721-A1 {a.employee_name}" onclick={() => save(`/api/v1/payroll-a1/pdf?year=${year}&employee_id=${a.employee_id}`, `1721-A1-${year}-${a.employee_name}.pdf`)}>PDF</button>{/if}</td>
            </tr>
          {:else}<tr><td colspan="11" class="!whitespace-normal !py-12 text-center text-slate-500">{items.length ? 'Tidak ada bukti potong yang cocok.' : `Belum ada payroll final di tahun ${year}.`}</td></tr>{/each}
        </tbody>
      </table>
    </div>
    <p class="border-t border-slate-200 px-3 py-2 text-xs text-slate-500">Nilai dalam rupiah. Pengurang = biaya jabatan + iuran JHT dan JP karyawan. PDF tersedia setelah nomornya terbit. Selisih wajar muncul selama payroll Desember belum final.</p>
  </section>
{/if}
