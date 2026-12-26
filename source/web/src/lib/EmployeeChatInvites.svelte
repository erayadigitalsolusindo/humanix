<script lang="ts">
  // Undangan EraChat untuk banyak karyawan. Link hanya ada di halaman ini: HR tidak menyimpannya, dan kata sandinya dibuat karyawan sendiri.
  import { onMount } from 'svelte';
  import { errText } from '#lib/act';
  import { notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { chunks, inviteCsv, inviteTsv, MAX_INVITES, type Candidate, type Invited } from '#lib/chatInvites';
  import { save } from '#lib/download';

  let list = $state<{ enabled: boolean; linked: number; items: Candidate[] } | null>(null);
  let error = $state('');
  let open = $state(false);
  let search = $state('');
  let department = $state('');
  let picked = $state<string[]>([]);
  let asked = $state<Candidate[]>([]); // yang diundang; terisi = tampilan hasil
  let results = $state<Record<string, Invited>>({});
  let busy = $state(false);

  const modal = (el: HTMLDialogElement) => el.showModal();
  const departments = $derived([...new Set(list?.items.map((p) => p.department).filter(Boolean))].sort());
  const shown = $derived((list?.items ?? []).filter((p) => (!department || p.department === department) && `${p.name} ${p.employee_no}`.toLowerCase().includes(search.trim().toLowerCase())));
  const all = $derived(Object.values(results));
  const count = (s: Invited['status']) => all.filter((r) => r.status === s).length;
  const created = $derived(count('created'));
  const failed = $derived(count('failed'));
  const labels = { linked: 'Sudah terhubung, dilewati', not_found: 'Bukan karyawan aktif', failed: 'Gagal' };

  async function load() {
    error = '';
    try {
      list = await api<NonNullable<typeof list>>('/api/v1/erachat/unlinked');
    } catch (err) {
      error = errText(err, 'Gagal memuat daftar karyawan.');
    }
  }
  onMount(load);

  async function reset() {
    asked = [];
    results = {};
    picked = [];
    await load();
  }
  function toggleShown(on: boolean) {
    const ids = new Set(shown.map((p) => p.id));
    picked = [...picked.filter((id) => !ids.has(id)), ...(on ? ids : [])];
  }

  async function invite(people: Candidate[]) {
    busy = true;
    error = '';
    for (const p of people) delete results[p.id];
    const parts = chunks(people, MAX_INVITES);
    for (const [i, part] of parts.entries()) {
      try {
        const { items } = await api<{ items: Invited[] }>('/api/v1/erachat/invites', { method: 'POST', body: JSON.stringify({ employee_ids: part.map((p) => p.id) }) });
        for (const r of items) results[r.employee_id] = r;
      } catch (err) {
        // Satu bagian gagal seluruhnya berarti EraChat atau koneksi bermasalah: sisanya tidak dicoba, hasil yang sudah ada tetap.
        error = errText(err, 'Gagal membuat link undangan.');
        for (const p of parts.slice(i).flat()) results[p.id] = { employee_id: p.id, status: 'failed' };
        break;
      }
    }
    busy = false;
  }
  function start() {
    const ids = new Set(picked);
    asked = list!.items.filter((p) => ids.has(p.id));
    void invite(asked);
  }

  async function copy(text: string, done: string) {
    try {
      await navigator.clipboard.writeText(text);
      notify('success', done);
    } catch {
      notify('warning', 'Peramban tidak mengizinkan menyalin. Pakai Unduh CSV.');
    }
  }
  const csv = () => save(new Blob([inviteCsv(asked, results)], { type: 'text/csv;charset=utf-8' }), `undangan-erachat-${new Date().toLocaleDateString('sv-SE')}.csv`);
</script>

{#if list?.enabled || error}
  <button type="button" class="btn btn-outline" data-noicon onclick={() => (open = true)}><i class="icon-send" aria-hidden="true"></i>Undang ke EraChat</button>
{/if}

{#if open}
  <dialog {@attach modal} aria-labelledby="ci-title" class="m-auto max-h-[92vh] w-[min(94vw,42rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => (open = false)}>
    <div class="space-y-4 p-5">
      <div>
        <h2 id="ci-title" class="font-semibold">Undang ke EraChat</h2>
        <p class="text-sm text-slate-500">Tiap orang mendapat link sendiri: sekali pakai, berlaku 3 hari. Ia membuat kata sandinya sendiri, atau masuk dengan akun yang sudah ada.</p>
      </div>
      {#if error}<p class="rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert">{error}{#if !asked.length}{' '}<button type="button" class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button>{/if}</p>{/if}

      {#if asked.length}
        <p class="text-sm" role="status">
          {#if busy}Membuat link… {all.length} dari {asked.length}
          {:else}<strong>{created} link dibuat</strong>{#if count('linked')}, {count('linked')} sudah terhubung dan dilewati{/if}{#if count('not_found')}, {count('not_found')} bukan karyawan aktif{/if}{#if failed}, {failed} gagal{/if}.{/if}
        </p>
        <p class="rounded-lg bg-slate-50 px-3 py-2 text-sm">Kirim setiap link langsung ke orangnya. Siapa pun yang membukanya bisa terhubung sebagai orang itu, jadi jangan sebar daftar ini di grup. Link tidak disimpan di HR: salin atau unduh sebelum meninggalkan halaman ini.</p>
        <div class="max-h-72 overflow-y-auto rounded-xl border border-slate-200">
          <table class="table" data-nofilter>
            <thead><tr><th>Karyawan</th><th>Hasil</th><th><span class="sr-only">Aksi</span></th></tr></thead>
            <tbody>
              {#each asked as p (p.id)}
                {@const r = results[p.id]}
                <tr>
                  <td><p class="font-medium">{p.name}</p><p class="text-xs text-slate-500">{[p.employee_no, p.department].filter(Boolean).join(', ')}</p></td>
                  <td>
                    {#if r?.url}<span class="block max-w-60 truncate font-mono text-xs" title={r.url}>{r.url}</span>
                    {:else if r}<span class="badge {r.status === 'failed' ? 'badge-danger' : 'badge-neutral'}">{labels[r.status as keyof typeof labels]}</span>
                    {:else}<span class="text-slate-500">…</span>{/if}
                  </td>
                  <td class="w-px text-right">{#if r?.url}<button type="button" class="btn btn-outline btn-sm" data-noicon aria-label="Salin link {p.name}" onclick={() => copy(r.url!, `Link ${p.name} disalin.`)}><i class="icon-copy" aria-hidden="true"></i></button>{/if}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
        <div class="flex flex-wrap justify-end gap-2">
          <button type="button" class="btn btn-ghost" disabled={busy} onclick={reset}>Undang yang lain</button>
          {#if failed}<button type="button" class="btn btn-outline" data-noicon disabled={busy} onclick={() => invite(asked.filter((p) => results[p.id]?.status === 'failed'))}>Coba lagi yang gagal</button>{/if}
          <button type="button" class="btn btn-outline" disabled={busy || !created} onclick={() => copy(inviteTsv(asked, results), `${created} link disalin.`)}>Salin semua</button>
          <button type="button" class="btn btn-primary" disabled={busy || !created} onclick={csv}>Unduh CSV</button>
        </div>
      {:else if list}
        {#if list.items.length}
          <div class="flex flex-wrap items-center gap-2">
            <input type="search" class="input min-w-52 !w-auto flex-1" placeholder="Cari nama atau nomor…" aria-label="Cari karyawan yang belum terhubung" data-nofl bind:value={search} />
            {#if departments.length}<select class="input !w-auto max-w-52" aria-label="Departemen" bind:value={department}><option value="">Semua departemen</option>{#each departments as d (d)}<option value={d}>{d}</option>{/each}</select>{/if}
          </div>
          <fieldset>
            <legend class="pb-1 text-sm font-medium">{picked.length} dari {list.items.length} karyawan dipilih</legend>
            <label class="flex items-center gap-2 border-b border-slate-200 pb-1.5 text-sm"><input type="checkbox" checked={shown.length > 0 && shown.every((p) => picked.includes(p.id))} indeterminate={shown.some((p) => picked.includes(p.id)) && !shown.every((p) => picked.includes(p.id))} onchange={(e) => toggleShown(e.currentTarget.checked)} />Semua di daftar ({shown.length})</label>
            <div class="max-h-60 overflow-y-auto py-1">
              {#each shown as p (p.id)}<label class="flex items-center gap-2 py-1 text-sm"><input type="checkbox" value={p.id} bind:group={picked} /><span class="min-w-0 flex-1 truncate">{p.name}</span><span class="font-normal text-slate-500">{[p.employee_no, p.department].filter(Boolean).join(', ')}</span></label>
              {:else}<p class="py-4 text-center text-sm text-slate-500">Tidak ada karyawan yang cocok.</p>{/each}
            </div>
          </fieldset>
        {:else}<p class="text-sm">Semua karyawan aktif sudah terhubung.</p>{/if}
        <p class="text-xs text-slate-500">{list.linked} karyawan aktif sudah terhubung dan tidak ditampilkan. Link baru membatalkan link lama orang itu yang belum dipakai.</p>
        <div class="flex justify-end gap-2">
          <button type="button" class="btn btn-outline" onclick={() => (open = false)}>Tutup</button>
          <button type="button" class="btn btn-primary" data-noicon disabled={!picked.length} onclick={start}>Buat {picked.length || ''} link</button>
        </div>
      {/if}
    </div>
  </dialog>
{/if}
