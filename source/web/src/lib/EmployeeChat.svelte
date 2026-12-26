<script lang="ts">
  import { onMount } from 'svelte';
  import { act, errText } from '#lib/act';
  import { ask, notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import { suggestUsername } from '#lib/chatInvites';
  import { fmtDate } from '#lib/employee';

  // Akun EraChat karyawan: lewat link undangan (kata sandi dibuat sendiri), atau dibuatkan dengan kata sandi sementara yang wajib diganti
  // saat pertama masuk. Kata sandi itu hanya ada di layar ini, sekali.
  type Status = { enabled: boolean; linked: boolean; username?: string; display_name?: string; linked_at?: string; url?: string; temp_password_until?: string };
  type Made = { username: string; password: string; expires_at: string };
  let { emp }: { emp: { id: string; name: string; email?: string | null; status: string } } = $props();
  let st = $state<Status | null>(null);
  let url = $state('');
  let error = $state('');
  let busy = $state(false);
  let form = $state<{ username: string; email: string } | null>(null); // null = formulirnya tertutup
  let formError = $state('');
  let made = $state<Made | null>(null);
  const fmtDateTime = (d: string) => new Date(d).toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'short' });
  const expired = $derived(!!st?.temp_password_until && Date.parse(st.temp_password_until) <= Date.now());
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
  function open() {
    const email = emp.email ?? '';
    form = { username: st?.username ?? suggestUsername(email, emp.name), email };
    formError = '';
  }
  async function create(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    formError = '';
    try {
      made = await api<Made>(`/api/v1/employees/${emp.id}/erachat/account`, { method: 'POST', body: JSON.stringify(form) });
      form = null;
      await load();
    } catch (err) {
      formError = errText(err, 'Gagal membuat akun.');
    } finally {
      busy = false;
    }
  }
  const madeText = $derived(made ? `Akun EraChat ${emp.name}\nBuka: ${st?.url ?? ''}\nUsername: ${made.username}\nKata sandi sementara: ${made.password}\nBerlaku sampai ${fmtDateTime(made.expires_at)}. Anda diminta membuat kata sandi sendiri saat pertama masuk.` : '');
  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      notify('success', 'Disalin.');
    } catch {
      notify('warning', 'Peramban tidak mengizinkan menyalin. Pilih teksnya, lalu salin sendiri.');
    }
  }
  async function disconnect() {
    if (!(await ask(st?.temp_password_until ? `Batalkan akun EraChat @${st.username} untuk ${emp.name}? Kata sandi sementaranya tidak berlaku lagi.` : `Putuskan akun EraChat @${st?.username} dari ${emp.name}? Ia keluar dari komunitas perusahaan. Akun pribadinya tetap ada.`))) return;
    busy = true;
    await act(() => api(`/api/v1/employees/${emp.id}/erachat/link`, { method: 'DELETE' }), 'Akun EraChat diputus.', 'Gagal memutus akun EraChat.');
    made = form = null;
    await load();
    busy = false;
  }
</script>

<svelte:document onvisibilitychange={() => { if (!document.hidden && st?.enabled) void load(); }} />

{#if st?.enabled || error}
  <section class="card" aria-label="Akun EraChat">
    <div class="card-head">
      <h2 class="card-title">Akun EraChat</h2>
      {#if st}<span class="badge {st.temp_password_until ? 'badge-warning' : st.linked ? 'badge-success' : 'badge-neutral'}">{st.temp_password_until ? 'Menunggu masuk pertama' : st.linked ? 'Terhubung' : 'Belum terhubung'}</span>{/if}
    </div>
    <div class="card-pad space-y-3 text-sm">
      {#if error}
        <p class="text-danger" role="alert">{error} <button type="button" class="btn btn-outline btn-sm" onclick={load}>Coba lagi</button></p>
      {:else if st?.linked}
        <div class="flex flex-wrap items-center gap-3">
          <span class="min-w-0 flex-1 break-words"><span class="font-medium">{st.display_name}</span> @{st.username}{#if st.temp_password_until}<span class="block text-xs {expired ? 'text-danger' : 'text-muted'}">{expired ? 'Kata sandi sementaranya kedaluwarsa sebelum dipakai. Buat yang baru.' : `Belum pernah masuk. Kata sandi sementara berlaku sampai ${fmtDateTime(st.temp_password_until)}.`}</span>{:else if st.linked_at}<span class="block text-xs text-muted">Terhubung sejak {fmtDate(st.linked_at)}</span>{/if}</span>
          {#if canEdit}<button type="button" class="btn btn-ghost btn-sm text-danger" disabled={busy} onclick={disconnect}>{st.temp_password_until ? 'Batalkan akun' : 'Putuskan'}</button>{/if}
        </div>
        {#if made && st.temp_password_until}
          <div class="space-y-2 rounded-lg border border-line p-3">
            <dl class="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1"><dt class="text-muted">Username</dt><dd class="break-all font-mono">{made.username}</dd><dt class="text-muted">Kata sandi sementara</dt><dd class="break-all font-mono" data-testid="temp-password">{made.password}</dd></dl>
            <button type="button" class="btn btn-primary btn-sm" onclick={() => copy(madeText)}>Salin untuk {emp.name}</button>
            <p class="text-xs text-muted">Hanya ditampilkan sekali dan tidak disimpan di HR. Kirim langsung ke orangnya. Ia wajib membuat kata sandi sendiri sebelum bisa memakai chat; setelah itu HR tidak bisa mengubahnya.</p>
          </div>
        {/if}
        {#if st.temp_password_until && canEdit}
          {#if form}{@render accountForm()}{:else}<button type="button" class="btn btn-outline btn-sm" disabled={busy} onclick={open}>Buat kata sandi sementara baru</button>{/if}
        {/if}
      {:else if !canEdit}
        <p class="text-muted">Karyawan ini belum menghubungkan akun EraChat.</p>
      {:else}
        <p class="text-muted">Beri {emp.name} link undangan. Ia membuat akun dengan kata sandinya sendiri, atau masuk dengan akun yang sudah ada, lalu langsung terhubung.</p>
        {#if url}
          <div class="flex items-end gap-2">
            <div class="min-w-0 flex-1"><label class="label" for="chat-url">Link undangan</label><input class="input font-mono" id="chat-url" readonly value={url} onfocus={(e) => e.currentTarget.select()} /></div>
            <button type="button" class="btn btn-primary" onclick={() => copy(url)}>Salin</button>
          </div>
          <p class="text-xs text-muted">Berlaku 3 hari dan hanya sekali pakai. Kirim langsung ke orangnya: siapa pun yang membukanya bisa terhubung sebagai {emp.name}. Membuat link baru membatalkan yang ini.</p>
        {/if}
        {#if form}
          {@render accountForm()}
        {:else}
          <div class="flex flex-wrap gap-2">
            <button type="button" class="btn {url ? 'btn-outline' : 'btn-primary'}" disabled={busy} onclick={invite}>{url ? 'Buat link baru' : 'Buat link undangan'}</button>
            <button type="button" class="btn btn-outline" disabled={busy} onclick={open}>Buatkan akun</button>
          </div>
        {/if}
      {/if}
    </div>
  </section>
{/if}

{#snippet accountForm()}
  {#if form}
    <form class="space-y-3 rounded-lg border border-line p-3" onsubmit={create} aria-label="Buatkan akun EraChat">
      <div class="grid gap-3 sm:grid-cols-2">
        <div><label class="label" for="chat-user">Username</label><input class="input" id="chat-user" bind:value={form.username} required minlength="3" maxlength="32" pattern="[a-z0-9_]+" title="Huruf kecil, angka, dan garis bawah" autocomplete="off" /></div>
        <div><label class="label" for="chat-email">Email karyawan</label><input class="input" id="chat-email" type="email" bind:value={form.email} required maxlength="254" autocomplete="off" /></div>
      </div>
      <p class="text-xs text-muted">Hanya untuk akun baru. EraChat membuat kata sandi sementara yang berlaku 3 hari.</p>
      {#if formError}<p class="text-danger" role="alert">{formError}</p>{/if}
      <div class="flex flex-wrap gap-2">
        <button class="btn btn-primary btn-sm" disabled={busy}>{busy ? 'Membuat…' : 'Buat akun'}</button>
        <button type="button" class="btn btn-ghost btn-sm" disabled={busy} onclick={() => (form = null)}>Batal</button>
      </div>
    </form>
  {/if}
{/snippet}
