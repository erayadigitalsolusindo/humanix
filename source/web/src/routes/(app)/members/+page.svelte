<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import IasRolesPanel from '#lib/IasRolesPanel.svelte';
  import Icon from '#lib/Icon.svelte';
  import InviteCard from '#lib/InviteCard.svelte';
  import RolesEditor from '#lib/RolesEditor.svelte';
  import { t } from '#lib/i18n/index.svelte.ts';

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
  type Role = { id: string; name: string; label: string; is_system: boolean; permissions: string[] };

  // Terkirim tetapi masih ada keterangan = akun ini owner di IAS, jadi peran dari HR tidak dipakai.
  const iasOwner = (m: Member) => !m.ias_sync_pending && !!m.ias_sync_error;

  let tab = $state<'anggota' | 'peran' | 'peran-ias'>('anggota');
  let members = $state<Member[]>([]);
  let roles = $state<Role[]>([]);
  let modules = $state<string[]>([]);
  let actions = $state<string[]>([]);
  let moduleActions = $state<Record<string, string[]>>({});
  const roleLabel = (n: string) => roles.find((r) => r.name === n)?.label ?? n;
  // Akun karyawan tanpa email memakai email semu @tanpa-email.invalid.
  const noEmail = (m: Member) => m.email.endsWith('@tanpa-email.invalid');
  let loading = $state(true);
  let error = $state('');
  let busy = $state(false);
  let find = $state('');
  let invites = $state(0);
  let notice = $state('');
  let f = $state({ email: '', name: '', password: '', role: 'employee' });
  // Akses anggota baru: bawaan server hanya HR; selain itu akses diatur setelah akunnya dibuat.
  let newAccess = $state<'hr' | 'ias' | 'both'>('hr');
  let newIasRole = $state('');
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
  const IAS_ROLE: Record<string, string> = { owner: 'Pemilik', admin: 'Admin', accountant: 'Akuntan', staff: 'Staf', viewer: 'Pembaca' };
  const iasRoleLabel = (k = '') => IAS_ROLE[k] ?? k;
  // Peran yang benar-benar berlaku di IAS: pemilik IAS tetap pemilik apa pun pilihan yang tersimpan di HR.
  const iasRoleOf = (m: Member) => (iasOwner(m) ? 'owner' : (m.ias_role ?? ''));
  const canApps = $derived(auth.iasOn && auth.can('app_access', 'view'));
  const shown = $derived(members.filter((m) => `${m.name} ${noEmail(m) ? '' : m.email} ${m.username ?? ''} ${roleLabel(m.role)}`.toLowerCase().includes(find.trim().toLowerCase())));
  const TONE: Record<string, string> = { owner: 'bg-amber-100 text-amber-800', admin_hr: 'bg-violet-100 text-violet-800' };

  const modal = (el: HTMLDialogElement) => el.showModal();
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
      notice = `${m.name} ditambahkan sebagai ${roleLabel(m.role)}.`;
      f = { email: '', name: '', password: '', role: f.role };
      if (newAccess !== 'hr') {
        const apps = newAccess === 'ias' ? ['ias'] : ['hr', 'ias'];
        try {
          await putApps(m, apps, newIasRole);
        } catch (err) {
          error = `${m.name} sudah ditambahkan, tetapi aksesnya masih Human Resource saja. ${errMsg(err, 'Gagal menyimpan akses.')} Atur lewat tombol akses aplikasi di daftar.`;
        }
      }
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
    appsForm = { hr: m.apps?.includes('hr') ?? false, ias: m.apps?.includes('ias') ?? false, ias_role: iasRoleOf(m) };
    error = '';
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

  async function putApps(m: Member, apps: string[], ias_role?: string) {
    const res = await api<Member>(`/api/v1/members/${m.account_id}/apps`, { method: 'PUT', body: JSON.stringify({ apps, ias_role }) });
    members = members.map((x) => (x.account_id === res.account_id ? { ...x, apps: res.apps, ias_role: res.ias_role, ias_sync_pending: res.ias_sync_pending, ias_sync_error: res.ias_sync_error } : x));
    notice = res.ias_sync_pending
      ? `Akses aplikasi ${res.name} disimpan, tetapi belum diterima IAS dan akan dikirim ulang otomatis. ${res.ias_sync_error ?? ''}`
      : `Akses aplikasi ${res.name} disimpan.${iasOwner(res) ? ' Di IAS ia tetap Pemilik; peran itu hanya bisa diubah di IAS.' : ''}`;
  }

  async function saveApps() {
    if (!appsFor) return;
    appsBusy = true;
    error = '';
    notice = '';
    try {
      const apps = (['hr', 'ias'] as const).filter((a) => appsForm[a]);
      await putApps(appsFor, apps, appsForm.ias_role === 'owner' ? appsFor.ias_role : appsForm.ias_role);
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

{#snippet alertBox()}
  {#if error}
    <div class="mt-4 flex items-start gap-3 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger" role="alert">
      <Icon name="alert" /> <span>{error}</span>
    </div>
  {/if}
{/snippet}

{#snippet stat(n: number, label: string)}
  <div class="rounded-xl border border-slate-200 bg-white px-4 py-2"><div class="text-lg font-semibold">{n}</div>{label}</div>
{/snippet}

{#snippet appCard(key: 'hr' | 'ias', icon: string, hint: string, locked: boolean)}
  <label class="flex cursor-pointer items-center gap-3 rounded-xl border p-3 !normal-case {appsForm[key] ? 'border-primary-600 bg-primary-50' : 'border-slate-200'}">
    <span class="flex h-10 w-10 flex-none items-center justify-center rounded-lg bg-primary-800 text-lg text-white"><i class="icon-{icon}" aria-hidden="true"></i></span>
    <span class="min-w-0 flex-1">
      <span class="block font-semibold">{t(`app.${key}`)}</span>
      <span class="block text-xs font-normal text-slate-500">{hint}</span>
    </span>
    {#if locked}<span class="badge badge-success"><i class="icon-lock" aria-hidden="true"></i>Wajib</span>{:else}<input type="checkbox" bind:checked={appsForm[key]} />{/if}
  </label>
{/snippet}

<div class="flex flex-wrap items-end justify-between gap-3">
  <div>
    <h1 class="text-xl font-semibold">Anggota &amp; Peran</h1>
    <p class="text-sm text-slate-500">Atur siapa yang boleh masuk ke {auth.activeCompany?.name ?? 'perusahaan ini'} dan apa yang boleh dilakukannya.</p>
  </div>
  {#if !loading && auth.can('members', 'view')}
    <div class="flex gap-2 text-center text-xs">
      {@render stat(members.length, 'Anggota')}
      {@render stat(invites, 'Undangan')}
      {@render stat(roles.length, 'Peran')}
    </div>
  {/if}
</div>

{#if !pwFor && !appsFor}{@render alertBox()}{/if}
{#if notice && tab === 'anggota'}<p class="mt-4 rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-2 text-sm text-emerald-700" role="status">{notice}</p>{/if}

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else if auth.can('members', 'view')}
  <div class="tabs-bar mt-4">
    <button data-noicon class="tab {tab === 'anggota' ? 'active' : ''}" onclick={() => (tab = 'anggota')}><i class="icon-users" aria-hidden="true"></i>Anggota</button>
    <button data-noicon class="tab {tab === 'peran' ? 'active' : ''}" onclick={() => (tab = 'peran')}><i class="icon-shield-check" aria-hidden="true"></i>Peran &amp; hak akses</button>
    {#if canApps}
      <button data-noicon class="tab {tab === 'peran-ias' ? 'active' : ''}" onclick={() => (tab = 'peran-ias')}><i class="icon-calculator" aria-hidden="true"></i>Peran Keuangan (IAS)</button>
    {/if}
  </div>

  {#if tab === 'anggota'}
    <div class="mt-4 grid items-start gap-4 lg:grid-cols-[1fr_19rem]">
      <section class="min-w-0 rounded-xl border border-slate-200 bg-white">
        <div class="flex items-center gap-3 border-b border-slate-200 p-3">
          <div class="relative flex-1">
            <i class="icon-search absolute left-2.5 top-2.5 text-slate-400" aria-hidden="true"></i>
            <input type="search" class="input !pl-8" placeholder="Cari nama, email, atau peran…" aria-label="Cari anggota" data-nofl bind:value={find} />
          </div>
          <span class="text-xs text-slate-500">{shown.length} / {members.length}</span>
        </div>
        <div class="overflow-x-auto">
          <table class="w-full text-sm" data-nofilter>
            <thead class="bg-slate-50 text-left text-xs text-slate-500">
              <tr><th class="px-3 py-2">Anggota</th><th class="px-3 py-2">Peran</th>{#if canApps}<th class="px-3 py-2">Akses aplikasi</th>{/if}<th class="px-3 py-2"><span class="sr-only">Aksi</span></th></tr>
            </thead>
            <tbody>
              {#each shown as m (m.account_id)}
                <tr class="border-t border-slate-200">
                  <td class="px-3 py-2.5">
                    <div class="flex items-center gap-3">
                      <span class="avatar">{initials(m.name)}</span>
                      <div class="min-w-0">
                        <p class="font-medium">{m.name}{#if m.account_id === auth.me?.account.id}<span class="ml-2 rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-normal text-slate-500">Anda</span>{/if}</p>
                        <p class="flex flex-wrap items-center gap-x-1.5 text-xs text-slate-500">
                          {#if m.username}<span class="font-mono">@{m.username}</span>{/if}
                          {#if !noEmail(m)}
                            <span>{m.email}</span>
                            {#if m.email_verified}<i class="icon-badge-check text-success" title="Email terverifikasi" aria-label="Email terverifikasi" role="img"></i>
                            {:else if auth.can('members', 'edit')}<button class="text-warning underline" data-noicon title="Email belum diverifikasi. Klik untuk memverifikasi secara manual." onclick={() => verifyEmail(m)}>Verifikasi email</button>
                            {:else}<span class="text-warning">Belum diverifikasi</span>{/if}
                          {/if}
                        </p>
                        <p class="text-[11px] text-slate-400">Bergabung {fmtDate(m.joined_at)}</p>
                      </div>
                    </div>
                  </td>
                  <td class="px-3 py-2.5">
                    {#if auth.can('members', 'edit') && m.role !== 'owner' && m.account_id !== auth.me?.account.id}
                      <select class="input min-w-44 !py-1" aria-label="Peran {m.name}" value={m.role} onchange={(e) => changeRole(m, e.currentTarget.value)}>
                        {#each assignable as r (r.id)}<option value={r.name}>{r.label}</option>{/each}
                      </select>
                    {:else}
                      <span class="badge {TONE[m.role] ?? 'badge-primary'}">{roleLabel(m.role)}</span>
                    {/if}
                  </td>
                  {#if canApps}
                    <td class="px-3 py-2.5">
                      <div class="flex flex-wrap items-center gap-1.5">
                        {#if m.apps?.includes('hr')}<span class="badge badge-primary"><i class="icon-users" aria-hidden="true"></i>{t('app.hr')}</span>{/if}
                        {#if m.apps?.includes('ias')}<span class="badge {TONE[iasRoleOf(m)] ?? 'badge-info'}"><i class="icon-calculator" aria-hidden="true"></i>{t('app.ias.short')}: {iasRoleLabel(iasRoleOf(m))}</span>{/if}
                        {#if !m.apps?.length}<span class="badge badge-neutral">Tanpa akses</span>{/if}
                        {#if m.ias_sync_pending}<span class="badge badge-warning"><i class="icon-clock" aria-hidden="true"></i>Menunggu sinkron</span>{/if}
                      </div>
                      {#if m.ias_sync_pending && m.ias_sync_error}<p class="mt-1 max-w-72 text-xs text-slate-500">{m.ias_sync_error}</p>{/if}
                    </td>
                  {/if}
                  <td class="whitespace-nowrap px-3 py-2.5 text-right">
                    <!-- Tanpa IAS hanya perlu untuk mengembalikan akses HR yang pernah dicabut. -->
                    {#if auth.can('app_access', 'edit') && (auth.iasOn || !m.apps?.includes('hr'))}<button class="ic-btn" title="Atur akses aplikasi" aria-label="Atur akses aplikasi {m.name}" onclick={() => openApps(m)}><i class="icon-app-window" aria-hidden="true"></i></button>{/if}
                    {#if auth.can('members', 'edit') && m.role !== 'owner'}<button class="ic-btn" title="Ganti kata sandi" aria-label="Ganti kata sandi {m.name}" onclick={() => { pwFor = m; newPass = ''; error = ''; }}><i class="icon-key-round" aria-hidden="true"></i></button>{/if}
                  </td>
                </tr>
              {:else}
                <tr><td colspan="4" class="px-3 py-8 text-center text-slate-400">Tidak ada anggota yang cocok.</td></tr>
              {/each}
            </tbody>
          </table>
        </div>
      </section>

      <aside class="space-y-4">
        <InviteCard {roles} canCreate={auth.can('members', 'create')} bind:count={invites} />
        {#if auth.can('members', 'create')}
          <details class="rounded-xl border border-slate-200 bg-white p-4">
            <summary class="cursor-pointer text-sm font-medium">Tambah langsung tanpa undangan</summary>
            <form class="mt-4 space-y-3" onsubmit={(e) => { e.preventDefault(); addMember(); }}>
              <div><label class="label" for="m-email">Email</label><input class="input" id="m-email" type="email" bind:value={f.email} required /></div>
              <div><label class="label" for="m-name">Nama</label><input class="input" id="m-name" bind:value={f.name} /></div>
              <div><label class="label" for="m-pass">Kata sandi awal</label><input class="input" id="m-pass" type="password" minlength="8" autocomplete="new-password" bind:value={f.password} /></div>
              <div>
                <label class="label" for="m-role">Peran</label>
                <select class="input" id="m-role" bind:value={f.role}>
                  {#each assignable as r (r.id)}<option value={r.name}>{r.label}</option>{/each}
                </select>
              </div>
              {#if auth.iasOn && auth.can('app_access', 'edit')}
                <div>
                  <label class="label" for="m-access">Akses aplikasi</label>
                  <select class="input" id="m-access" bind:value={newAccess} onchange={() => { if (newAccess !== 'hr' && !iasRoles) loadIasRoles(); }}>
                    <option value="hr">{t('app.hr')} saja</option>
                    <option value="ias">{t('app.ias.short')} saja (mis. akuntan)</option>
                    <option value="both">{t('app.hr')} dan {t('app.ias.short')}</option>
                  </select>
                </div>
                {#if newAccess !== 'hr'}
                  <div>
                    <label class="label" for="m-newias">Peran di Keuangan (IAS)</label>
                    <select class="input" id="m-newias" bind:value={newIasRole} required disabled={!iasRoles}>
                      <option value="" disabled>{iasLoading ? 'Memuat peran…' : '— pilih —'}</option>
                      {#each iasRoles ?? [] as k (k)}<option value={k}>{iasRoleLabel(k)}</option>{/each}
                    </select>
                  </div>
                  {#if iasError}<p class="text-xs text-danger" role="alert">{iasError} <button type="button" class="underline" data-noicon onclick={loadIasRoles}>Coba lagi</button></p>{/if}
                {/if}
              {/if}
              <button class="btn btn-primary w-full" disabled={busy || (newAccess !== 'hr' && !iasRoles)}>Tambah anggota</button>
              <p class="text-xs text-slate-500">
                Tertaut otomatis ke data karyawan yang emailnya sama. Email yang sudah punya akun hanya ditambahkan ke perusahaan ini; nama dan kata sandinya tetap.
              </p>
            </form>
          </details>
        {/if}
      </aside>
    </div>
  {:else if tab === 'peran-ias'}
    <IasRolesPanel roleLabel={iasRoleLabel} memberCount={(k) => members.filter((m) => m.apps?.includes('ias') && iasRoleOf(m) === k).length} />
  {:else}
    <RolesEditor bind:roles {modules} {actions} {moduleActions} memberCount={(id) => members.filter((m) => m.role_id === id).length} />
  {/if}
{/if}

{#if appsFor}
  <dialog {@attach modal} aria-labelledby="apps-title" class="m-auto w-[min(94vw,30rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => (appsFor = null)}>
    <form class="space-y-3 p-5" onsubmit={(e) => { e.preventDefault(); saveApps(); }}>
      <div>
        <h2 id="apps-title" class="font-semibold">Akses aplikasi</h2>
        <p class="text-sm text-slate-500">{appsFor.name}</p>
      </div>
      {@render alertBox()}
      {@render appCard('hr', 'users', appsFor.role === 'owner' ? 'Wajib untuk Pemilik agar pengaturan perusahaan tidak terkunci.' : auth.iasOn ? 'Hilangkan centang bila orang ini cukup membuka IAS saja, misalnya akuntan.' : 'Membuka aplikasi HR di perusahaan ini.', appsFor.role === 'owner' && appsForm.hr)}
      {#if auth.iasOn}{@render appCard('ias', 'calculator', 'Tidak aktif otomatis; pilih perannya di bawah.', false)}{/if}
      {#if auth.iasOn && appsForm.ias}
        <div>
          <label class="label" for="m-iasrole">Peran di Keuangan (IAS)</label>
          <select class="input" id="m-iasrole" bind:value={appsForm.ias_role} required disabled={!iasRoles}>
            <option value="" disabled>{iasLoading ? 'Memuat peran…' : '— pilih —'}</option>
            {#if iasOwner(appsFor)}<option value="owner">{iasRoleLabel('owner')}</option>{/if}
            {#each iasRoles ?? [] as k (k)}<option value={k}>{iasRoleLabel(k)}</option>{/each}
            {#if appsForm.ias_role && appsForm.ias_role !== 'owner' && !iasRoles?.includes(appsForm.ias_role)}
              <option value={appsForm.ias_role}>{iasRoleLabel(appsForm.ias_role)}{iasRoles ? ' (tidak ada di IAS)' : ''}</option>
            {/if}
          </select>
        </div>
        {#if iasOwner(appsFor)}<p class="text-xs text-slate-500">Akun ini Pemilik di IAS. Peran itu hanya bisa diubah di IAS.</p>{/if}
        {#if iasError}
          <p class="text-sm text-danger" role="alert">
            Daftar peran IAS tidak bisa dimuat. {iasError}
            <button type="button" class="btn btn-outline btn-sm ml-1" disabled={iasLoading} onclick={loadIasRoles}>Coba lagi</button>
          </p>
        {/if}
      {/if}
      {#if auth.iasOn}<p class="text-xs text-slate-500">Perubahan langsung dikirim ke IAS. Mencabut akses IAS juga mengeluarkan orang ini dari IAS.</p>{/if}
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-outline" disabled={appsBusy} onclick={() => (appsFor = null)}>Batal</button>
        <button class="btn btn-primary" disabled={appsBusy}>{appsBusy ? 'Menyimpan…' : 'Simpan akses'}</button>
      </div>
    </form>
  </dialog>
{/if}

{#if pwFor}
  <dialog {@attach modal} aria-labelledby="pw-title" class="m-auto w-[min(94vw,26rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => { pwFor = null; newPass = ''; }}>
    <form class="space-y-3 p-5" onsubmit={(e) => { e.preventDefault(); saveMemberPassword(); }}>
      <div>
        <h2 id="pw-title" class="font-semibold">Ganti kata sandi</h2>
        <p class="text-sm text-slate-500">{pwFor.name}. Sesi yang sedang aktif akan dikeluarkan.</p>
      </div>
      {@render alertBox()}
      <div>
        <label class="label" for="m-newpass">Kata sandi baru</label>
        <input class="input" id="m-newpass" type="password" minlength="8" autocomplete="new-password" bind:value={newPass} required />
      </div>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-outline" disabled={pwBusy} onclick={() => { pwFor = null; newPass = ''; }}>Batal</button>
        <button class="btn btn-primary" disabled={pwBusy}>{pwBusy ? 'Menyimpan…' : 'Simpan kata sandi'}</button>
      </div>
    </form>
  </dialog>
{/if}
