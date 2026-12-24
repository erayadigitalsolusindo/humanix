<script lang="ts">
  // Daftar klien: kontak, tugas terbuka, dan kunjungan lapangan.
  import { act, errText } from '#lib/act';
  import { ask, notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { fmtDate } from '#lib/employee';
  import type { Client } from '#lib/tasks';

  let { clients, canEdit, creating = $bindable(false), onchanged, ontasks }: { clients: Client[]; canEdit: boolean; creating?: boolean; onchanged: () => Promise<void>; ontasks: (clientId: string) => void } = $props();
  const blank = { name: '', contact_name: '', contact_email: '', phone: '', note: '', is_active: true };
  let search = $state('');
  let status = $state('active');
  let editing = $state.raw<Client | null>(null);
  let form = $state({ ...blank });
  let formError = $state('');
  let busy = $state(false);

  const modal = (el: HTMLDialogElement) => el.showModal();
  const rows = $derived(clients.filter((c) => (!status || c.is_active === (status === 'active')) && `${c.name} ${c.contact_name ?? ''} ${c.contact_email ?? ''} ${c.phone ?? ''}`.toLowerCase().includes(search.trim().toLowerCase())));

  $effect(() => { if (creating && !editing) { form = { ...blank }; formError = ''; } });
  function open(c: Client) {
    form = { name: c.name, contact_name: c.contact_name ?? '', contact_email: c.contact_email ?? '', phone: c.phone ?? '', note: c.note ?? '', is_active: c.is_active };
    formError = '';
    editing = c;
  }
  const close = () => { editing = null; creating = false; };
  async function save() {
    busy = true;
    formError = '';
    try {
      await api(editing ? `/api/v1/clients/${editing.id}` : '/api/v1/clients', { method: editing ? 'PUT' : 'POST', body: JSON.stringify(form) });
      notify('success', `Klien ${form.name} disimpan.`);
      close();
      await onchanged();
    } catch (err) {
      formError = errText(err, 'Gagal menyimpan klien.');
    } finally {
      busy = false;
    }
  }
  async function remove(c: Client) {
    close();
    if (!(await ask(`Hapus klien "${c.name}"?`, 'danger'))) return;
    if (await act(() => api(`/api/v1/clients/${c.id}`, { method: 'DELETE' }), 'Klien dihapus.', 'Gagal menghapus klien.')) await onchanged();
  }
</script>

<section class="card mt-4 overflow-hidden">
  <div class="flex flex-wrap items-center gap-2 border-b border-slate-200 p-3">
    <div class="relative min-w-52 flex-1"><i class="icon-search absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-400" aria-hidden="true"></i><input type="search" class="input !pl-8" placeholder="Cari nama atau kontak…" aria-label="Cari klien" data-nofl bind:value={search} /></div>
    <select class="input !w-auto" aria-label="Status" bind:value={status}><option value="active">Klien aktif</option><option value="inactive">Nonaktif</option><option value="">Semua klien</option></select>
  </div>
  <div class="overflow-x-auto">
    <table class="table" data-nofilter>
      <thead><tr><th>Klien</th><th>Kontak</th><th>Tugas terbuka</th><th>Kunjungan</th><th>Status</th>{#if canEdit}<th><span class="sr-only">Aksi</span></th>{/if}</tr></thead>
      <tbody>
        {#each rows as c (c.id)}
          <tr>
            <td><p class="font-medium">{c.name}</p>{#if c.note}<p class="max-w-72 truncate text-xs text-slate-500" title={c.note}>{c.note}</p>{/if}</td>
            <td>{c.contact_name || (c.phone || c.contact_email ? '' : '—')}<p class="text-xs text-slate-500">{#if c.phone}<a class="hover:underline" href="tel:{c.phone}">{c.phone}</a>{/if}{c.phone && c.contact_email ? ', ' : ''}{#if c.contact_email}<a class="hover:underline" href="mailto:{c.contact_email}">{c.contact_email}</a>{/if}</p></td>
            <td>{#if c.open_tasks}<button data-noicon class="text-primary-700 underline !normal-case" onclick={() => ontasks(c.id)}>{c.open_tasks} tugas</button>{:else}<span class="text-slate-500">Tidak ada</span>{/if}</td>
            <td>{#if c.visits}{c.visits} kali<p class="text-xs text-slate-500">terakhir {fmtDate(c.last_visit_at)}</p>{:else}<span class="text-slate-500">Belum pernah</span>{/if}</td>
            <td><span class="badge {c.is_active ? 'badge-success' : 'badge-neutral'}">{c.is_active ? 'Aktif' : 'Nonaktif'}</span></td>
            {#if canEdit}<td class="w-px text-right"><button class="btn btn-outline btn-sm" data-noicon aria-label="Ubah klien {c.name}" onclick={() => open(c)}>Ubah</button></td>{/if}
          </tr>
        {:else}<tr><td colspan="6" class="!whitespace-normal !py-12 text-center text-slate-500">{clients.length ? 'Tidak ada klien yang cocok.' : 'Belum ada klien. Klien dipakai di tugas dan di kunjungan lapangan aplikasi mobile.'}</td></tr>{/each}
      </tbody>
    </table>
  </div>
</section>

{#if editing || creating}
  <dialog {@attach modal} aria-labelledby="cl-title" class="m-auto w-[min(94vw,32rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={close}>
    <form class="space-y-4 p-5" onsubmit={(e) => { e.preventDefault(); save(); }}>
      <h2 id="cl-title" class="font-semibold">{editing ? 'Ubah klien' : 'Tambah klien'}</h2>
      {#if formError}<p class="rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert">{formError}</p>{/if}
      <div class="grid items-start gap-3 sm:grid-cols-2">
        <div class="sm:col-span-2"><label class="label" for="cl-name">Nama klien</label><input class="input" id="cl-name" maxlength="160" bind:value={form.name} required /></div>
        <div class="sm:col-span-2"><label class="label" for="cl-contact">Nama kontak</label><input class="input" id="cl-contact" bind:value={form.contact_name} /></div>
        <div><label class="label" for="cl-phone">Telepon</label><input class="input" id="cl-phone" type="tel" bind:value={form.phone} /></div>
        <div><label class="label" for="cl-email">Email</label><input class="input" id="cl-email" type="email" bind:value={form.contact_email} /></div>
        <div class="sm:col-span-2"><label class="label" for="cl-note">Catatan</label><textarea class="input" id="cl-note" rows="2" maxlength="1000" bind:value={form.note}></textarea></div>
        {#if editing}<label class="flex items-start gap-2 text-sm sm:col-span-2"><input type="checkbox" class="mt-0.5" bind:checked={form.is_active} /><span>Klien aktif<span class="block text-xs text-slate-500">Klien nonaktif tidak bisa dipilih untuk tugas atau kunjungan baru. Riwayatnya tetap ada.</span></span></label>{/if}
      </div>
      <div class="flex items-center gap-2">
        {#if editing}{@const c = editing}<button type="button" class="btn btn-danger" disabled={busy} onclick={() => remove(c)}>Hapus</button>{/if}
        <button type="button" class="btn btn-outline ml-auto" onclick={close}>Batal</button><button class="btn btn-primary" disabled={busy}>Simpan</button>
      </div>
    </form>
  </dialog>
{/if}
