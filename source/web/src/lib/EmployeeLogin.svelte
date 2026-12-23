<script lang="ts">
  import { onMount } from 'svelte';
  import { act, errText } from '#lib/act';
  import { ask } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';

  // Akun login karyawan: pilih dari Anggota & Peran atau buat baru, ubah username, ganti kata sandi.
  type Login = { account_id: string | null; username: string; email: string; role: string; role_label: string };
  type Account = { account_id: string; name: string; username: string; email: string; role_label: string };
  let { emp, onchanged }: { emp: { id: string; name: string; email?: string; status: string }; onchanged: () => void } = $props();

  let login = $state<Login | null>(null);
  let accounts = $state<Account[] | null>(null);
  let error = $state('');
  let busy = $state(false);
  let mode = $state<'pick' | 'new'>('new');
  let panel = $state<'' | 'password' | 'username' | 'switch'>('');
  let picked = $state('');
  let username = $state('');
  let password = $state('');

  const active = $derived(emp.status === 'active');
  const canEdit = $derived(auth.can('employees', 'edit'));
  const canLink = $derived(canEdit && auth.can('members', 'edit'));
  // Sama dengan aturan server: pemilik tidak pernah, peran selain karyawan butuh izin ubah anggota.
  const locked = $derived(login?.role === 'owner' || (!!login?.role && login.role !== 'employee' && !auth.can('members', 'edit')));

  async function loadAccounts() {
    accounts = null;
    accounts = (await api<{ items: Account[] }>('/api/v1/employees/login-accounts')).items;
    const mail = emp.email?.toLowerCase();
    picked = accounts.find((a) => mail && a.email.toLowerCase() === mail)?.account_id ?? '';
  }

  async function load() {
    error = '';
    try {
      const l = await api<Login>(`/api/v1/employees/${emp.id}/login`);
      if (!l.account_id && canLink) {
        await loadAccounts();
        mode = accounts?.length ? 'pick' : 'new';
      }
      login = l;
    } catch (err) {
      error = errText(err, 'Gagal memuat akun login.');
    }
  }

  async function save(fn: () => Promise<Login>, ok: string) {
    busy = true;
    if (await act(async () => (login = await fn()), ok, 'Gagal menyimpan akun login.')) {
      panel = '';
      username = password = picked = '';
      if (!login?.account_id) await load();
      onchanged();
    }
    busy = false;
  }

  const put = (body: object, path = '') => api<Login>(`/api/v1/employees/${emp.id}/login${path}`, { method: 'PUT', body: JSON.stringify(body) });

  async function toggle(p: 'password' | 'username' | 'switch') {
    panel = panel === p ? '' : p;
    username = p === 'username' ? (login?.username ?? '') : '';
    password = '';
    if (panel === 'switch') await loadAccounts().catch((err) => (error = errText(err, 'Gagal memuat daftar akun.')));
  }

  const link = () => save(() => put({ account_id: picked }, '/account'), panel === 'switch' ? 'Akun login diganti. Akun lama tetap ada di Anggota & Peran.' : 'Akun login dipilih.');

  async function unlink() {
    if (await ask(`Lepas akun login dari ${emp.name}? Akunnya tetap ada di Anggota & Peran, tetapi tidak lagi terhubung ke data karyawan ini.`)) await save(() => put({ account_id: null }, '/account'), 'Tautan akun dilepas.');
  }

  onMount(load);
</script>

{#snippet picker()}
  <form class="space-y-3" onsubmit={(e) => { e.preventDefault(); link(); }}>
    <div>
      <label class="label" for="l-acc">Akun Anggota</label>
      <select class="input" id="l-acc" bind:value={picked} required disabled={!accounts}>
        <option value="" disabled>{accounts ? (accounts.length ? '— pilih akun —' : 'Semua akun sudah tertaut') : 'Memuat…'}</option>
        {#each accounts ?? [] as a (a.account_id)}<option value={a.account_id}>{a.name} · {a.email || `@${a.username}`} · {a.role_label}</option>{/each}
      </select>
    </div>
    <p class="text-xs text-muted">Hanya akun yang belum dipakai karyawan lain. Sandi dan perannya tidak berubah. Pastikan orangnya benar: akun ini bisa melihat slip gaji dan data pribadi {emp.name}.</p>
    <button class="btn btn-primary" data-noicon disabled={busy || !picked}><i class="icon-link" aria-hidden="true"></i>Pakai akun ini</button>
  </form>
{/snippet}

{#snippet passInput(label: string)}
  <div><label class="label" for="l-pass">{label}</label><input class="input" id="l-pass" type="password" minlength="8" autocomplete="new-password" bind:value={password} required /></div>
{/snippet}

{#snippet userInput()}
  <div><label class="label" for="l-user">Username</label><input class="input" id="l-user" pattern="[a-z0-9._\-]{'{3,50}'}" title="3–50 karakter: huruf kecil, angka, titik, minus, garis bawah" autocomplete="off" bind:value={username} required /></div>
{/snippet}

<section class="card">
  <div class="card-head">
    <h2 class="card-title">Akun login</h2>
    {#if login}<span class="badge {login.account_id ? 'badge-success' : 'badge-neutral'}">{login.account_id ? 'Terhubung' : 'Belum ada'}</span>{/if}
  </div>
  <div class="card-pad space-y-4 text-sm">
    {#if error}<p class="text-danger" role="alert">{error} <button class="btn btn-outline btn-sm" onclick={load}>Muat ulang</button></p>{/if}
    {#if !login}
      {#if !error}<p class="text-muted">Memuat…</p>{/if}
    {:else if login.account_id}
      <dl class="divide-y divide-line">
        <div class="flex items-center gap-3 pb-2.5">
          <dt class="w-24 flex-none text-xs text-muted">Username</dt><dd class="min-w-0 flex-1 truncate font-mono">{login.username || '—'}</dd>
          {#if canEdit && active && !locked}<button class="btn btn-ghost btn-sm" onclick={() => toggle('username')}>Ubah</button>{/if}
        </div>
        {#if panel === 'username'}
          <form class="flex items-start gap-2 py-3" onsubmit={(e) => { e.preventDefault(); save(() => put({ username }), 'Username disimpan.'); }}>
            <div class="flex-1">{@render userInput()}</div><button class="btn btn-primary" disabled={busy}>Simpan</button>
          </form>
        {/if}
        <div class="flex items-center gap-3 py-2.5"><dt class="w-24 flex-none text-xs text-muted">Email</dt><dd class="min-w-0 flex-1 truncate">{login.email || 'Tanpa email'}</dd></div>
        <div class="flex items-center gap-3 py-2.5">
          <dt class="w-24 flex-none text-xs text-muted">Peran</dt><dd class="flex-1"><span class="badge badge-primary">{login.role_label || '—'}</span></dd>
          {#if auth.can('members', 'view')}<a class="text-xs font-semibold text-primary-700 hover:underline" href="/members">Atur di Anggota &amp; Peran</a>{/if}
        </div>
        <div class="flex items-center gap-3 py-2.5">
          <dt class="w-24 flex-none text-xs text-muted">Kata sandi</dt><dd class="flex-1 text-muted">••••••••</dd>
          {#if canEdit && active && !locked}<button class="btn btn-outline btn-sm" data-noicon onclick={() => toggle('password')}><i class="icon-key-round" aria-hidden="true"></i>Ganti kata sandi</button>{/if}
        </div>
        {#if panel === 'password'}
          <form class="space-y-2 py-3" onsubmit={(e) => { e.preventDefault(); save(() => put({ password }), 'Kata sandi diganti. Sesi yang aktif sudah dikeluarkan.'); }}>
            <div class="flex items-start gap-2"><div class="flex-1">{@render passInput('Kata sandi baru')}</div><button class="btn btn-primary" disabled={busy}>Simpan</button></div>
            <p class="text-xs text-muted">Minimal 8 karakter. Karyawan harus masuk ulang di semua perangkat.</p>
          </form>
        {/if}
      </dl>
      {#if locked}
        <p class="text-xs text-muted">{login.role === 'owner' ? 'Kata sandi Pemilik hanya bisa diganti olehnya sendiri lewat Profil Saya.' : 'Akun ini berperan selain Karyawan; perlu izin ubah anggota untuk mengubahnya.'}</p>
      {/if}
      {#if canLink}
        <div class="flex flex-wrap gap-2">
          {#if active}<button class="btn btn-outline btn-sm" data-noicon onclick={() => toggle('switch')}><i class="icon-users" aria-hidden="true"></i>Pakai akun lain</button>{/if}
          <button class="btn btn-ghost btn-sm text-danger" data-noicon disabled={busy} onclick={unlink}><i class="icon-unlink" aria-hidden="true"></i>Lepas tautan</button>
        </div>
        {#if panel === 'switch'}{@render picker()}{/if}
      {/if}
    {:else if !active}
      <p class="text-muted">Karyawan nonaktif tidak bisa diberi akun.</p>
    {:else if !canEdit}
      <p class="text-muted">Karyawan ini belum punya akun login.</p>
    {:else}
      {#if canLink}
        <div class="flex gap-1 rounded-lg bg-slate-100 p-1">
          {#each [['pick', 'Pilih dari Anggota & Peran'], ['new', 'Buat akun baru']] as const as [k, label] (k)}
            <button data-noicon class="flex-1 rounded-md px-3 py-1.5 text-xs font-semibold {mode === k ? 'bg-white shadow-sm' : 'text-muted'}" aria-pressed={mode === k} onclick={() => (mode = k)}>{label}</button>
          {/each}
        </div>
      {/if}
      {#if mode === 'pick'}
        {@render picker()}
      {:else}
        <form class="space-y-3" onsubmit={(e) => { e.preventDefault(); save(() => put({ username, password }), 'Akun login dibuat.'); }}>
          {@render userInput()}
          {@render passInput('Kata sandi')}
          <p class="text-xs text-muted">Tanpa email. Akun baru berperan Karyawan dan langsung muncul di Anggota &amp; Peran.</p>
          <button class="btn btn-primary" disabled={busy}>Buat akun login</button>
        </form>
      {/if}
    {/if}
  </div>
</section>
