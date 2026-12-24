<script lang="ts">
  // Dialog satu karyawan pada satu periode: rapor + riwayat, atau form penilaian.
  import { onMount } from 'svelte';
  import { act, errText } from '#lib/act';
  import { ask, notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { initials } from '#lib/employee';
  import { gradeTones, itemScore, num, periodLabel, sourceLabels, targetText, totalScore, type EmployeeScore, type EvalItem, type Evaluation } from '#lib/kpi';

  let { emp, period, canEdit, canDelete, onclose, onsaved }: { emp: EmployeeScore; period: string; canEdit: boolean; canDelete: boolean; onclose: () => void; onsaved: () => void } = $props();

  let detail = $state<Evaluation | null>(null);
  let history = $state<Evaluation[]>([]);
  let items = $state<EvalItem[]>([]);
  let note = $state('');
  let editing = $state(false);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  // Indikator otomatis tanpa data (mis. tidak punya tugas) tidak ikut dinilai.
  const noData = (it: EvalItem) => it.source !== 'manual' && it.actual == null;
  const usable = $derived(items.filter((it) => !noData(it)));
  const shown = $derived(editing ? items : (detail?.items ?? []));
  const total = $derived(totalScore(usable));
  const modal = (el: HTMLDialogElement) => el.showModal();

  async function load() {
    try {
      if (!emp.evaluation_id) return await edit();
      const [d, h] = await Promise.all([
        api<Evaluation>(`/api/v1/kpi/evaluations/${emp.evaluation_id}`),
        api<{ items: Evaluation[] }>(`/api/v1/kpi/evaluations?employee_id=${emp.employee_id}`)
      ]);
      detail = d;
      history = h.items.slice(0, 8);
    } catch (err) {
      error = errText(err, 'Gagal memuat penilaian.');
    } finally {
      loading = false;
    }
  }
  onMount(load);

  async function edit() {
    busy = true;
    error = '';
    try {
      const fresh = (await api<{ items: EvalItem[] }>(`/api/v1/kpi/form?employee_id=${emp.employee_id}&period=${encodeURIComponent(period)}`)).items;
      // Penilaian lama memakai definisinya sendiri; hanya realisasi otomatis yang diperbarui.
      items = detail?.items?.length
        ? detail.items.filter((it) => it.indicator_id).map((it) => ({ ...it, actual: (it.source !== 'manual' ? fresh.find((x) => x.indicator_id === it.indicator_id && x.source === it.source)?.actual : null) ?? it.actual }))
        : fresh.map((it) => (it.target == null ? { ...it, score: null } : it)); // kosong, bukan 0: penilai wajib mengisi
      note = detail?.note ?? '';
      editing = true;
    } catch (err) {
      error = errText(err, 'Gagal memuat indikator.');
    } finally {
      busy = false;
    }
  }

  async function save() {
    busy = true;
    error = '';
    try {
      const body = JSON.stringify({ employee_id: emp.employee_id, period, note, items: usable.map((it) => ({ indicator_id: it.indicator_id, score: it.target == null ? it.score : 0, actual: it.actual, note: it.note })) });
      const res = await api<Evaluation>(detail ? `/api/v1/kpi/evaluations/${detail.id}` : '/api/v1/kpi/evaluations', { method: detail ? 'PUT' : 'POST', body });
      notify('success', `Penilaian ${emp.name} disimpan: ${num(res.total_score)} (${res.grade}).`);
      onsaved();
    } catch (err) {
      error = errText(err, 'Gagal menyimpan penilaian.');
    } finally {
      busy = false;
    }
  }

  async function remove() {
    if (!detail || !(await ask(`Hapus penilaian ${emp.name} periode ${periodLabel(period)}? Tidak bisa dibatalkan.`, 'danger'))) return;
    if (await act(() => api(`/api/v1/kpi/evaluations/${detail!.id}`, { method: 'DELETE' }), 'Penilaian dihapus.', 'Gagal menghapus penilaian.')) onsaved();
  }
</script>

<dialog {@attach modal} aria-labelledby="ke-title" class="m-auto w-[min(96vw,54rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" {onclose}>
  <form class="space-y-4 p-5" onsubmit={(e) => { e.preventDefault(); save(); }}>
    <div class="flex items-center gap-3">
      <span class="avatar">{initials(emp.name)}</span>
      <div class="min-w-0 flex-1">
        <h2 id="ke-title" class="truncate font-semibold">{emp.name}</h2>
        <p class="truncate text-sm text-slate-500">{[emp.position, emp.department, periodLabel(period)].filter(Boolean).join(' · ')}</p>
      </div>
      {#if editing}
        <p class="text-right" aria-live="polite"><span class="block text-xs text-slate-500">Skor sementara</span><span class="text-xl font-semibold tabular-nums">{num(total)}</span></p>
      {:else if detail}
        <p class="text-right"><span class="text-xl font-semibold tabular-nums">{num(detail.total_score)}</span> <span class="badge {gradeTones[detail.grade]}">Grade {detail.grade}</span></p>
      {/if}
    </div>
    {#if error}<p class="rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert">{error}</p>{/if}

    {#if loading}
      <p class="py-8 text-center text-sm text-slate-500">Memuat…</p>
    {:else if editing || detail}
      <div class="table-wrap">
        <table class="table" data-nofilter>
          <thead><tr><th>Indikator</th><th>Bobot</th><th>Target</th><th>Realisasi</th><th>Skor</th><th>Catatan</th></tr></thead>
          <tbody>
            {#each shown as it, i (it.indicator_id ?? i)}
              <tr class={noData(it) ? 'opacity-60' : ''}>
                <td class="!whitespace-normal"><p class="font-medium">{it.indicator_name}</p>{#if it.source !== 'manual'}<p class="text-xs text-slate-500">Otomatis dari data {sourceLabels[it.source].toLowerCase()}</p>{/if}</td>
                <td class="tabular-nums">{it.weight}</td>
                <td class="tabular-nums">{targetText(it)}</td>
                <td class="tabular-nums">
                  {#if it.target == null}—
                  {:else if editing && it.source === 'manual'}<input class="input !w-28" type="number" min="0" step="any" aria-label="Realisasi {it.indicator_name}" bind:value={it.actual} required />
                  {:else if noData(it)}<span class="text-xs">Belum ada data, tidak dinilai</span>
                  {:else}{num(it.actual)}{it.unit === '%' ? '%' : ''}{/if}
                </td>
                <td class="font-medium tabular-nums">
                  {#if editing && it.target == null}<input class="input !w-20" type="number" min="0" max="100" step="1" aria-label="Skor {it.indicator_name}" bind:value={it.score} required />
                  {:else}{num(editing ? itemScore(it) : it.score)}{/if}
                </td>
                <td class="!whitespace-normal">
                  {#if editing}{#if !noData(it)}<input class="input min-w-32" maxlength="200" aria-label="Catatan {it.indicator_name}" bind:value={it.note} />{/if}
                  {:else}{it.note || '—'}{/if}
                </td>
              </tr>
            {:else}
              <tr><td colspan="6" class="!whitespace-normal !py-8 text-center text-slate-500">Belum ada indikator aktif yang berlaku untuk departemen/jabatan karyawan ini.</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if editing}
        <div><label class="label" for="ke-note">Catatan dan rencana perbaikan</label><textarea class="input" id="ke-note" rows="2" maxlength="500" bind:value={note}></textarea></div>
        <p class="!mt-1 text-xs text-slate-500">Skor dan semua catatan bisa dilihat karyawan ini di aplikasi mobile.</p>
      {:else if detail?.note}
        <div class="rounded-xl bg-slate-50 px-4 py-3 text-sm"><p class="text-xs text-slate-500">Catatan dan rencana perbaikan</p><p class="mt-0.5 whitespace-pre-line">{detail.note}</p></div>
      {/if}
      {#if !editing && history.length > 1}
        <div>
          <h3 class="text-sm font-semibold">Riwayat penilaian</h3>
          <ul class="mt-2 grid gap-x-6 gap-y-1.5 text-sm sm:grid-cols-2">
            {#each history as h (h.id)}
              <li class="!mb-0 flex items-center gap-3">
                <span class="w-32 shrink-0 {h.id === detail?.id ? 'font-semibold' : 'text-slate-500'}">{periodLabel(h.period)}</span>
                <span class="h-1.5 flex-1 rounded-full bg-slate-100"><span class="block h-1.5 rounded-full bg-primary-600" style="width:{h.total_score}%"></span></span>
                <span class="w-12 text-right tabular-nums">{num(h.total_score, 1)}</span>
                <span class="badge {gradeTones[h.grade]}">{h.grade}</span>
              </li>
            {/each}
          </ul>
        </div>
      {/if}
    {/if}

    <div class="flex flex-wrap justify-end gap-2">
      {#if editing}
        <button type="button" class="btn btn-outline" onclick={() => (detail ? (editing = false) : onclose())}>Batal</button>
        <button class="btn btn-primary" disabled={busy || !usable.length}>Simpan penilaian</button>
      {:else}
        {#if detail && canDelete}<button type="button" class="btn btn-ghost mr-auto !text-red-600" onclick={remove}>Hapus penilaian</button>{/if}
        <button type="button" class="btn btn-outline" onclick={onclose}>Tutup</button>
        {#if detail && canEdit}<button type="button" class="btn btn-primary" disabled={busy} onclick={edit}>Ubah penilaian</button>{/if}
      {/if}
    </div>
  </form>
</dialog>
