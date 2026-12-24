<script lang="ts">
  // Master komponen gaji.
  import { errText } from '#lib/act';
  import { notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import type { Component } from '#lib/payroll';

  let { items, canEdit, onsaved }: { items: Component[]; canEdit: boolean; onsaved: () => void } = $props();
  const blank = { code: '', name: '', type: 'earning', is_fixed: true, is_taxable: true, is_active: true };
  let form = $state({ ...blank });
  let editing = $state<string | null>(null); // id, '' = baru, null = tertutup
  let formError = $state('');
  let busy = $state(false);
  const modal = (el: HTMLDialogElement) => el.showModal();

  function open(c: Component | null) {
    form = c ? { code: c.code, name: c.name, type: c.type, is_fixed: c.is_fixed, is_taxable: c.is_taxable, is_active: c.is_active } : { ...blank };
    formError = '';
    editing = c?.id ?? '';
  }
  async function save() {
    busy = true;
    formError = '';
    try {
      const { code, type, is_active, ...rest } = form;
      await api(editing ? `/api/v1/payroll-components/${editing}` : '/api/v1/payroll-components', { method: editing ? 'PUT' : 'POST', body: JSON.stringify(editing ? { ...rest, is_active } : { ...rest, code, type }) });
      notify('success', `Komponen ${form.name} disimpan.`);
      editing = null;
      onsaved();
    } catch (err) {
      formError = errText(err, 'Gagal menyimpan komponen.');
    } finally {
      busy = false;
    }
  }
</script>

<section class="card overflow-hidden">
  <div class="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 p-4">
    <div><h2 class="font-semibold">Komponen gaji</h2><p class="text-sm text-slate-500">Komponen tetap menjadi dasar upah BPJS dan THR.</p></div>
    {#if canEdit}<button class="btn btn-primary" onclick={() => open(null)}>Tambah komponen</button>{/if}
  </div>
  <div class="overflow-x-auto">
    <table class="table" data-nofilter>
      <thead><tr><th>Komponen</th><th>Jenis</th><th>Tetap</th><th>Kena pajak</th><th>Status</th>{#if canEdit}<th><span class="sr-only">Aksi</span></th>{/if}</tr></thead>
      <tbody>
        {#each items as c (c.id)}
          <tr><td><p class="font-medium">{c.name}</p><p class="font-mono text-xs text-slate-500">{c.code}</p></td><td>{c.type === 'earning' ? 'Pendapatan' : 'Potongan'}</td><td>{c.is_fixed ? 'Ya' : 'Tidak'}</td><td>{c.type !== 'earning' ? '—' : c.is_taxable ? 'Ya' : 'Tidak'}</td>
            <td><span class="badge {c.is_active ? 'badge-success' : 'badge-neutral'}">{c.is_active ? 'Aktif' : 'Nonaktif'}</span></td>
            {#if canEdit}<td class="w-px text-right"><button class="btn btn-ghost" onclick={() => open(c)}>Ubah</button></td>{/if}</tr>
        {:else}<tr><td colspan="6" class="!py-10 text-center text-slate-500">Belum ada komponen.</td></tr>{/each}
      </tbody>
    </table>
  </div>
</section>

{#if editing !== null}
  <dialog {@attach modal} aria-labelledby="pc-title" class="m-auto w-[min(94vw,28rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => (editing = null)}>
    <form class="space-y-4 p-5" onsubmit={(e) => { e.preventDefault(); save(); }}>
      <h2 id="pc-title" class="font-semibold">{editing ? 'Ubah komponen' : 'Tambah komponen'}</h2>
      {#if formError}<p class="rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert">{formError}</p>{/if}
      <div><label class="label" for="pc-name">Nama komponen</label><input class="input" id="pc-name" maxlength="100" placeholder="Tunjangan Transport" bind:value={form.name} required /></div>
      {#if !editing}
        <div class="grid gap-3 sm:grid-cols-2">
          <div><label class="label" for="pc-code">Kode</label><input class="input" id="pc-code" maxlength="20" placeholder="TRANS" bind:value={form.code} required /></div>
          <div><label class="label" for="pc-type">Jenis</label><select class="input" id="pc-type" bind:value={form.type}><option value="earning">Pendapatan</option><option value="deduction">Potongan</option></select></div>
        </div>
      {/if}
      <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={form.is_fixed} />Tetap setiap bulan</label>
      {#if form.type === 'earning'}<label class="flex items-start gap-2 text-sm"><input type="checkbox" class="mt-1 shrink-0" bind:checked={form.is_taxable} disabled={form.code === 'GP'} /><span>Kena pajak<span class="block text-xs font-normal normal-case text-slate-500">{form.code === 'GP' ? 'Gaji pokok selalu kena pajak.' : 'Tanpa centang, komponen ini tetap dibayar tetapi tidak masuk hitungan PPh. Berlaku untuk payroll yang dihitung setelah disimpan.'}</span></span></label>{/if}
      {#if editing}<label class="flex items-start gap-2 text-sm"><input type="checkbox" class="mt-1 shrink-0" bind:checked={form.is_active} /><span>Aktif<span class="block text-xs font-normal normal-case text-slate-500">Komponen nonaktif tidak dihitung; nominal karyawan tetap tersimpan.</span></span></label>{/if}
      <div class="flex justify-end gap-2"><button type="button" class="btn btn-outline" onclick={() => (editing = null)}>Batal</button><button class="btn btn-primary" disabled={busy}>Simpan</button></div>
    </form>
  </dialog>
{/if}
