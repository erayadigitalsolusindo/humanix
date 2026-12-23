<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import IasRolesPanel from '#lib/IasRolesPanel.svelte';
  import Icon from '#lib/Icon.svelte';
  import InviteCard from '#lib/InviteCard.svelte';
  import RolesEditor from '#lib/RolesEditor.svelte';

  type Member = {
    account_id: string;
    name: string;
    email: string;
    username?: string;
    role_id: string;
    role: string;
    email_verified: boolean;
    joined_at: string;
    // Hanya dikirim server ke pemegang app_access:view.
    apps?: string[];
    ias_role?: string;
    ias_sync_pending?: boolean;
    ias_sync_error?: string;
  };
  type Role = { id: string; name: string; is_system: boolean; permissions: string[] };

  // Terkirim tetapi masih ada keterangan = akun ini owner di IAS, jadi peran dari HR tidak dipakai.
  const iasOwner = (m: Member) => !m.ias_sync_pending && !!m.ias_sync_error;

  let tab = $state<'anggota' | 'peran' | 'peran-ias'>('anggota');
  let members = $state<Member[]>([]);
  let roles = $state<Role[]>([]);
  let modules = $state<string[]>([]);
  let actions = $state<string[]>([]);
  let moduleActions = $state<Record<string, string[]>>({});
  const roleLabel = (n: string) => (n === 'owner' ? 'Administrator' : n);
  // Akun karyawan tanpa email memakai email semu @tanpa-email.invalid.
  const noEmail = (m: Member) => m.email.endsWith('@tanpa-email.invalid');
  let loading = $state(true);
  let error = $state('');
  let busy = $state(false);
  let notice = $state('');
  let f = $state({ email: '', name: '', password: '', role: 'employee' });
  let pwFor = $state<Member | null>(null);
  let newPass = $state('');
  let pwBusy = $state(false);
  let appsFor = $state<Member | null>(null);
  let appsForm = $state({ hr: true, ias: false, ias_role: '' });
  let appsBusy = $state(false);
  // Peran IAS diambil dari IAS saat form akses pertama dibuka; null = belum termuat.
  let iasRoles = $state<string[] | null>(null);
  let iasError = $state('');
  let iasLoading = $state(false);
  const IAS_ROLE: Record<string, string> = { admin: 'Admin', accountant: 'Akuntan', staff: 'Staf', viewer: 'Pembaca' };
  const iasRoleLabel = (k = '') => IAS_ROLE[k] ?? k;
  // owner tidak bisa diberikan lewat API anggota.
  const assignable = $derived(roles.filter((r) => r.name !== 'owner'));

  function errMsg(err: unknown, fallback: string): string {
    if (!(err instanceof ApiError)) return fallback;
    const fields = err.details?.fields as Record<string, string> | undefined;
    return fields ? `${err.message} ${Object.entries(fields).map(([k, v]) => `${k}: ${v}`).join('; ')}` : err.message;
  }

  async function addMember() {
    busy = true;
    error = '';
    notice = '';
    try {
      const m = await api<Member>('/api/v1/members', { method: 'POST', body: JSON.stringify(f) });
      members = [...members, m].sort((a, b) => a.name.localeCompare(b.name));
      notice = `${m.name} ditambahkan sebagai ${m.role}.`;
      f = { email: '', name: '', password: '', role: f.role };
    } catch (err) {
      error = errMsg(err, 'Gagal menambah anggota.');
    } finally {
      busy = false;
    }
  }

  async function verifyEmail(m: Member) {
    error = '';
    notice = '';
    try {
      const res = await api<Member>(`/api/v1/members/${m.account_id}/verify-email`, { method: 'POST' });
      m.email_verified = res.email_verified;
      members = [...members];
      notice = `Email ${m.email} diverifikasi secara manual.`;
    } catch (err) {
      error = errMsg(err, 'Gagal memverifikasi email.');
    }
  }

  async function saveMemberPassword() {
    if (!pwFor) return;
    if (newPass.length < 8) {
      error = 'Kata sandi baru minimal 8 karakter.';
      return;
    }
    pwBusy = true;
    error = '';
    notice = '';
    try {
      await api(`/api/v1/members/${pwFor.account_id}/password`, { method: 'PUT', body: JSON.stringify({ password: newPass }) });
      notice = `Kata sandi ${pwFor.name} diganti. Sesi anggota itu dicabut.`;
      pwFor = null;
      newPass = '';
    } catch (err) {
      error = errMsg(err, 'Gagal mengganti kata sandi anggota.');
    } finally {
      pwBusy = false;
    }
  }

  function openApps(m: Member) {
    appsFor = m;
    appsForm = { hr: m.apps?.includes('hr') ?? false, ias: m.apps?.includes('ias') ?? false, ias_role: m.ias_role ?? '' };
    if (!iasRoles) loadIasRoles();
  }

  async function loadIasRoles() {
    iasLoading = true;
    iasError = '';
    try {
      iasRoles = (await api<{ items: { key: string }[] }>('/api/v1/integration/ias/roles')).items.map((r) => r.key);
    } catch (err) {
      iasError = errMsg(err, 'Gagal memuat daftar peran IAS.');
    } finally {
      iasLoading = false;
    }
  }

  async function saveApps() {
    if (!appsFor) return;
    appsBusy = true;
    error = '';
    notice = '';
    try {
      const apps = (['hr', 'ias'] as const).filter((a) => appsForm[a]);
      const res = await api<Member>(`/api/v1/members/${appsFor.account_id}/apps`, { method: 'PUT', body: JSON.stringify({ apps, ias_role: appsForm.ias_role }) });
      members = members.map((m) => (m.account_id === res.account_id ? { ...m, apps: res.apps, ias_role: res.ias_role, ias_sync_pending: res.ias_sync_pending, ias_sync_error: res.ias_sync_error } : m));
      notice = res.ias_sync_pending
        ? `Akses aplikasi ${res.name} disimpan, tetapi belum diterima IAS dan akan dikirim ulang otomatis. ${res.ias_sync_error ?? ''}`
        : `Akses aplikasi ${res.name} disimpan. ${res.ias_sync_error ?? ''}`;
      appsFor = null;
    } catch (err) {
      error = errMsg(err, 'Gagal menyimpan akses aplikasi.');
    } finally {
      appsBusy = false;
    }
  }

  async function changeRole(m: Member, role: string) {
    error = '';
    notice = '';
    try {
      const res = await api<Member>(`/api/v1/members/${m.account_id}/role`, { method: 'PUT', body: JSON.stringify({ role }) });
      m.role = res.role;
      m.role_id = res.role_id;
    } catch (err) {
      error = errMsg(err, 'Gagal mengubah peran.');
      members = [...members]; // kembalikan pilihan dropdown ke nilai lama
    }
  }

  function fmtDate(iso: string): string {
    return new Date(iso).toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'short' });
  }

  function initials(name: string): string {
    return name
      .split(/\s+/)
      .filter(Boolean)
      .slice(0, 2)
      .map((p) => p[0]?.toUpperCase() ?? '')
      .join('');
  }

  onMount(async () => {
    if (!auth.can('members', 'view')) {
      error = 'Anda tidak punya izin melihat anggota dan peran.';
      loading = false;
      return;
    }
    try {
      const [m, r] = await Promise.all([
        api<{ items: Member[] }>('/api/v1/members'),
        api<{ items: Role[]; modules: string[]; actions: string[]; module_actions: Record<string, string[]> }>('/api/v1/roles')
      ]);
      members = m.items;
      roles = r.items;
      modules = r.modules;
      actions = r.actions;
      moduleActions = r.module_actions ?? {};
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal memuat data.';
    } finally {
      loading = false;
    }
  });
</script>

<div class="flex flex-wrap items-end justify-between gap-4">
  <div>
    <h1 class="text-2xl font-semibold">Anggota &amp; Peran</h1>
    <p class="mt-1 text-sm text-muted">
      Anggota perusahaan aktif ({auth.activeCompany?.name ?? '—'}) dan izin tiap peran. Izin final ditentukan server.
    </p>
  </div>
</div>

<div class="mt-6 tabs-bar">
  <button class="tab {tab === 'anggota' ? 'active' : ''}" onclick={() => (tab = 'anggota')}>
    Anggota <span class="badge badge-neutral">{members.length}</span>
  </button>
  <button class="tab {tab === 'peran' ? 'active' : ''}" onclick={() => (tab = 'peran')}>
    Peran <span class="badge badge-neutral">{roles.length}</span>
  </button>
  {#if auth.can('app_access', 'view')}
    <button class="tab {tab === 'peran-ias' ? 'active' : ''}" onclick={() => (tab = 'peran-ias')}>Peran IAS</button>
  {/if}
</div>

{#if error}
  <div class="mt-6 flex items-start gap-3 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">
    <Icon name="alert" /> <span>{error}</span>
  </div>
{/if}
{#if notice}
  <p class="mt-4 text-sm text-primary">{notice}</p>
{/if}

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else if !auth.can('members', 'view')}
  <!-- pesan izin sudah tampil di atas -->
{:else if tab === 'anggota'}
  <InviteCard {roles} canCreate={auth.can('members', 'create')} />
  {#if auth.can('members', 'create')}
    <details class="card card-pad mt-4">
      <summary class="cursor-pointer text-sm font-semibold">Cara lain: tambah anggota dengan email dan kata sandi (tanpa undangan email)</summary>
      <form class="mt-4 grid gap-3 md:grid-cols-5" onsubmit={(e) => { e.preventDefault(); addMember(); }}>
        <div><label class="label" for="m-email">Email (nama pengguna)</label><input class="input" id="m-email" type="email" bind:value={f.email} required /></div>
        <div><label class="label" for="m-name">Nama</label><input class="input" id="m-name" bind:value={f.name} /></div>
        <div>
          <label class="label" for="m-pass">Kata sandi awal</label>
          <input class="input" id="m-pass" type="password" minlength="8" autocomplete="new-password" bind:value={f.password} />
        </div>
        <div>
          <label class="label" for="m-role">Peran</label>
          <select class="input" id="m-role" bind:value={f.role}>
            {#each assignable as r (r.id)}<option value={r.name}>{r.name}</option>{/each}
          </select>
        </div>
        <div class="flex items-end"><button class="btn btn-primary w-full" disabled={busy}><Icon name="plus" /> Tambah anggota</button></div>
        <p class="text-xs text-muted md:col-span-5">
          Akun otomatis tertaut ke data karyawan yang emailnya sama. Bila email sudah punya akun (mis. di perusahaan lain), akun itu
          hanya ditambahkan ke perusahaan ini, nama dan kata sandi lamanya tidak berubah. Email bisa diverifikasi manual lewat tombol di tabel.
        </p>
      </form>
    </details>
  {/if}
  {#if pwFor}
    <form class="card card-pad mt-4 grid gap-3 md:grid-cols-3" onsubmit={(e) => { e.preventDefault(); saveMemberPassword(); }}>
      <div class="md:col-span-3">
        <p class="font-semibold">Ganti kata sandi: {pwFor.name}</p>
        <p class="text-xs text-muted">{pwFor.email} · sesi anggota ini akan dicabut setelah kata sandi diganti.</p>
      </div>
      <div>
        <label class="label" for="m-newpass">Kata sandi baru</label>
        <input class="input" id="m-newpass" type="password" minlength="8" autocomplete="new-password" bind:value={newPass} required />
      </div>
      <div class="flex items-end gap-2 md:col-span-2">
        <button class="btn btn-primary" disabled={pwBusy}>{pwBusy ? 'Menyimpan…' : 'Simpan kata sandi'}</button>
        <button type="button" class="btn btn-ghost" disabled={pwBusy} onclick={() => { pwFor = null; newPass = ''; }}>Batal</button>
      </div>
    </form>
  {/if}
  {#if appsFor}
    <form class="card card-pad mt-4" onsubmit={(e) => { e.preventDefault(); saveApps(); }}>
      <p class="font-semibold">Akses aplikasi: {appsFor.name}</p>
      <p class="text-xs text-muted">Perubahan langsung dikirim ke IAS. Mencabut akses IAS juga mengeluarkan orang ini dari IAS. Peran pemilik (owner) hanya bisa diatur di IAS.</p>
      <div class="mt-3 flex flex-wrap items-center gap-4">
        <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={appsForm.hr} disabled={appsFor.role === 'owner'} /> Eraya HR</label>
        <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={appsForm.ias} /> IAS</label>
        {#if appsForm.ias}
          <div>
            <label class="label" for="m-iasrole">Peran di IAS</label>
            <select class="input" id="m-iasrole" bind:value={appsForm.ias_role} required disabled={!iasRoles}>
              <option value="" disabled>{iasLoading ? 'Memuat peran…' : '— pilih —'}</option>
              {#each iasRoles ?? [] as k (k)}<option value={k}>{iasRoleLabel(k)}</option>{/each}
              {#if appsForm.ias_role && !iasRoles?.includes(appsForm.ias_role)}
                <option value={appsForm.ias_role}>{iasRoleLabel(appsForm.ias_role)}{iasRoles ? ' (tidak ada di IAS)' : ''}</option>
              {/if}
            </select>
          </div>
        {/if}
        <button class="btn btn-primary" disabled={appsBusy}>{appsBusy ? 'Menyimpan…' : 'Simpan akses'}</button>
        <button type="button" class="btn btn-ghost" disabled={appsBusy} onclick={() => (appsFor = null)}>Batal</button>
      </div>
      {#if appsForm.ias && iasError}
        <p class="mt-3 text-sm text-danger" role="alert">
          Daftar peran IAS tidak bisa dimuat. {iasError}
          <button type="button" class="btn btn-outline btn-sm ml-1" disabled={iasLoading} onclick={loadIasRoles}>Coba lagi</button>
        </p>
      {/if}
    </form>
  {/if}
  <div class="table-wrap mt-4">
    <table class="table">
      <thead>
        <tr><th>Nama</th><th>Email</th><th>Peran</th>{#if auth.can('app_access', 'view')}<th>Aplikasi</th>{/if}<th>Bergabung</th><th>Aksi</th></tr>
      </thead>
      <tbody>
        {#each members as m (m.account_id)}
          <tr>
            <td>
              <div class="flex items-center gap-3">
                <span class="avatar">{initials(m.name)}</span>
                <span class="font-medium">{m.name}</span>
              </div>
            </td>
            <td>
              {#if m.username}<p class="font-mono text-xs">@{m.username}</p>{/if}
              {#if noEmail(m)}
                <span class="text-xs text-muted">Tanpa email (login pakai username)</span>
              {:else}
              <p>{m.email}</p>
              {#if m.email_verified}
                <span class="badge badge-success">Terverifikasi</span>
              {:else}
                <span class="badge badge-warning">Belum diverifikasi</span>
                {#if auth.can('members', 'edit')}
                  <button class="btn btn-outline btn-sm ml-1" onclick={() => verifyEmail(m)}>Verifikasi manual</button>
                {/if}
              {/if}
              {/if}
            </td>
            <td>
              {#if auth.can('members', 'edit') && m.role !== 'owner' && m.account_id !== auth.me?.account.id}
                <select class="input py-1" aria-label="Peran {m.name}" value={m.role} onchange={(e) => changeRole(m, e.currentTarget.value)}>
                  {#each assignable as r (r.id)}<option value={r.name}>{r.name}</option>{/each}
                </select>
              {:else}
                <span class="badge badge-primary">{roleLabel(m.role)}</span>
              {/if}
            </td>
            {#if auth.can('app_access', 'view')}
              <td>
                {#if m.apps?.includes('hr')}<span class="badge badge-primary">HR</span>{/if}
                {#if m.apps?.includes('ias')}<span class="badge badge-primary">IAS: {iasOwner(m) ? 'owner' : iasRoleLabel(m.ias_role)}</span>{/if}
                {#if !m.apps?.length}<span class="badge badge-neutral">Tanpa akses</span>{/if}
                {#if m.ias_sync_pending}
                  <span class="badge badge-warning">Menunggu sinkron ke IAS</span>
                {/if}
                {#if m.ias_sync_error}<p class="mt-1 text-xs text-muted">{m.ias_sync_error}</p>{/if}
                {#if auth.can('app_access', 'edit')}<button class="btn btn-outline btn-sm ml-1" onclick={() => openApps(m)}>Ubah akses</button>{/if}
              </td>
            {/if}
            <td>{fmtDate(m.joined_at)}</td>
            <td>
              {#if auth.can('members', 'edit') && m.role !== 'owner'}
                <button class="btn btn-outline btn-sm" onclick={() => { pwFor = m; newPass = ''; }}>Ubah sandi</button>
              {:else}
                <span class="text-xs text-muted">—</span>
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{:else if tab === 'peran-ias'}
  <IasRolesPanel roleLabel={iasRoleLabel} />
{:else}
  <RolesEditor bind:roles {modules} {actions} {moduleActions} />
{/if}
