<script lang="ts">
  import { onMount } from 'svelte';
  import { act, errText } from '#lib/act';
  import { ask, notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import { fmtDate } from '#lib/employee';

  // Akun EraChat karyawan. HR hanya memberi link: kata sandinya dibuat karyawan sendiri di EraChat.
  type Status = { enabled: boolean; linked: boolean; username?: string; display_name?: string; linked_at?: string };
  let { emp }: { emp: { id: string; name: string; status: string } } = $props();
  let st = $state<Status | null>(null);
  let url = $state('');
  let error = $state('');
  let busy = $state(false);
  const canEdit = $derived(auth.can('employees', 'edit') && emp.status === 'active');

  async function load() {
    try {
      st = await api<Status>(`/api/v1/employees/${emp.id}/erachat`);
      error = '';
      if (st.linked) url = '';
    } catch (err) {
      error = errText(err, 'Gagal memuat status EraChat.');
    }
  }
  onMount(load);

  async function invite() {
    busy = true;
    try {
      url = (await api<{ url: string }>(`/api/v1/employees/${emp.id}/erachat/invite`, { method: 'POST' })).url;
    } catch (err) {
      notify('danger', errText(err, 'Gagal membuat link undangan.'));
      await load();
    } finally {
      busy = false;
    }
  }
  async function copy() {
    try {
      await navigator.clipboard.writeText(url);
      notify('success', 'Link disalin.');
    } catch {
      notify('warning', 'Peramban tidak mengizinkan menyalin. Pilih teks link, lalu salin sendiri.');
    }
  }
  async function disconnect() {
    if (!(await ask(`Putuskan akun EraChat @${st?.username} dari ${emp.name}? Ia keluar dari komunitas perusahaan. Akun pribadinya tetap ada.`))) return;
    busy = true;
    await act(() => api(`/api/v1/employees/${emp.id}/erachat/link`, { method: 'DELETE' }), 'Akun EraChat diputus.', 'Gagal memutus akun EraChat.');
    await load();
    busy = false;
  }
</script>

<svelte:document onvisibilitychange={() => { if (!document.hidden && st?.enabled) void load(); }} />

{#if st?.enabled || error}
  <section class="card" aria-label="Akun EraChat">
    <div class="card-head">
      <h2 class="card-title">Akun EraChat</h2>
      {#if st}<span class="badge {st.linked ? 'badge-success' : 'badge-neutral'}">{st.linked ? 'Terhubung' : 'Belum terhubung'}</span>{/if}
    </div>
    <div class="card-pad space-y-3 text-sm">
      {#if error}
        <p class="text-danger" role="alert">{error} <button type="button" class="btn btn-outline btn-sm" onclick={load}>Coba lagi</button></p>
      {:else if st?.linked}
        <div class="flex flex-wrap items-center gap-3">
          <span class="min-w-0 flex-1 break-words"><span class="font-medium">{st.display_name}</span> @{st.username}{#if st.linked_at}<span class="block text-xs text-muted">Terhubung sejak {fmtDate(st.linked_at)}</span>{/if}</span>
          {#if canEdit}<button type="button" class="btn btn-ghost btn-sm text-danger" disabled={busy} onclick={disconnect}>Putuskan</button>{/if}
        </div>
      {:else if !canEdit}
        <p class="text-muted">Karyawan ini belum menghubungkan akun EraChat.</p>
      {:else}
        <p class="text-muted">Beri {emp.name} link undangan. Ia membuat akun dengan kata sandinya sendiri, atau masuk dengan akun yang sudah ada, lalu langsung terhubung.</p>
        {#if url}
          <div class="flex items-end gap-2">
            <div class="min-w-0 flex-1"><label class="label" for="chat-url">Link undangan</label><input class="input font-mono" id="chat-url" readonly value={url} onfocus={(e) => e.currentTarget.select()} /></div>
            <button type="button" class="btn btn-primary" onclick={copy}>Salin</button>
          </div>
          <p class="text-xs text-muted">Berlaku 3 hari dan hanya sekali pakai. Kirim langsung ke orangnya: siapa pun yang membukanya bisa terhubung sebagai {emp.name}. Membuat link baru membatalkan yang ini.</p>
        {/if}
        <button type="button" class="btn {url ? 'btn-outline' : 'btn-primary'}" disabled={busy} onclick={invite}>{url ? 'Buat link baru' : 'Buat link undangan'}</button>
      {/if}
    </div>
  </section>
{/if}
