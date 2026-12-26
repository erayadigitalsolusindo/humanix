<script lang="ts">
  import { onMount } from 'svelte';
  import { errText } from '#lib/act';
  import { ask, notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { auth, type MyEmployee } from '#lib/auth.svelte';
  import Avatar from '#lib/Avatar.svelte';
  import AvatarCrop from '#lib/AvatarCrop.svelte';
  import ErachatCard from '#lib/ErachatCard.svelte';
  import { employmentLabels, fmtDate, tenure } from '#lib/employee';

  // Data dan foto berasal dari data karyawan yang terhubung ke akun ini; akun login (nama, email, sandi, PIN) diatur di tab lain.
  // Satu form terbuka (open) dalam satu waktu; galat tampil di bagian yang dijalankan (failed.at).
  type Part = 'contact' | 'name' | 'email' | 'verify' | 'password' | 'mfa' | 'pin' | 'idle';
  let tab = $state<'employee' | 'account' | 'session'>('employee');
  let open = $state<Part | ''>('');
  let failed = $state<{ at: Part; text: string } | null>(null);
  let busy = $state(false);

  // Data karyawan
  let loaded = $state(false);
  let loadError = $state('');
  let crop = $state<AvatarCrop>();
  let over = $state(false);
  let contact = $state({ phone: '', address: '' });

  let name = $state('');
  let em = $state({ email: '', password: '', code: '', sent: false });
  let pw = $state({ current: '', next: '', confirm: '' });
  let mfa = $state<{ secret: string; otpauth_url: string; qr_code: string } | null>(null);
  let code = $state('');
  let pin = $state({ old: '', next: '', confirm: '' });

  async function loadEmployee() {
    loadError = '';
    try {
      await auth.loadEmployee();
      loaded = true;
    } catch (err) {
      loadError = errText(err, 'Gagal memuat data karyawan.');
    }
  }
  onMount(loadEmployee);

  function toggle(part: Part | '') {
    open = part;
    failed = null;
    contact = { phone: emp?.phone ?? '', address: emp?.address ?? '' };
    name = auth.me?.account.name ?? '';
    em = { email: '', password: '', code: '', sent: false };
    pw = { current: '', next: '', confirm: '' };
    pin = { old: '', next: '', confirm: '' };
    mfa = null;
    code = '';
  }

  const send = <T,>(method: string, path: string, body?: object) => api<T>(`/api/v1/auth/${path}`, { method, body: body && JSON.stringify(body) });
  const mine = (path: string, body: object) => api(`/api/mobile/v1/me/${path}`, { method: 'PUT', body: JSON.stringify(body) });
  const tellParent = () => (window.parent as Window & { __hrMe?: () => void }).__hrMe?.(); // nama, foto, PIN, dan batas waktu di jendela induk

  async function run(at: Part, fn: () => Promise<unknown>, done: string, keep = false) {
    failed = null;
    busy = true;
    try {
      await fn();
      if (!keep) toggle('');
      await auth.load();
      tellParent();
      if (done) notify('success', done);
    } catch (err) {
      failed = { at, text: errText(err, 'Gagal menghubungi server.') };
    } finally {
      busy = false;
    }
  }

  async function savePhoto(photo: string): Promise<boolean> {
    try {
      await mine('photo', { photo });
      await auth.loadEmployee();
      tellParent();
      notify('success', photo ? 'Foto profil diperbarui.' : 'Foto profil dihapus.');
      return true;
    } catch (err) {
      notify('danger', errText(err, 'Gagal menyimpan foto.'));
      return false;
    }
  }
  async function removePhoto() {
    if (await ask('Hapus foto profil?')) await savePhoto('');
  }
  function drop(e: DragEvent) {
    e.preventDefault(); // tanpa ini peramban membuka berkasnya
    over = false;
    const f = e.dataTransfer?.files[0];
    if (f && emp) crop?.open(f);
  }

  const saveContact = () => run('contact', async () => { await mine('contact', contact); await auth.loadEmployee(); }, 'Kontak disimpan.');
  const saveName = () => run('name', () => send('PUT', 'profile', { name }), 'Nama akun disimpan.');
  // Kode 6 digit dikirim ke email baru; email baru dipakai setelah kode dikonfirmasi.
  const saveEmail = () =>
    em.sent
      ? run('email', () => send('POST', 'email-change/confirm', { code: em.code }), 'Email akun diganti. Gunakan email baru untuk masuk.')
      : run('email', async () => {
          await send('POST', 'email-change', { email: em.email, current_password: em.password });
          em.sent = true;
          em.password = '';
        }, `Kode verifikasi dikirim ke ${em.email}. Berlaku 15 menit.`, true);
  const sendVerify = () => run('verify', () => send('POST', 'verify-email/send'), 'Tautan verifikasi dikirim ke email Anda (berlaku 24 jam).');
  function savePassword() {
    if (pw.next !== pw.confirm) return (failed = { at: 'password', text: 'Konfirmasi kata sandi tidak sama.' });
    run('password', () => send('PUT', 'password', { current_password: pw.current, new_password: pw.next }), 'Kata sandi diganti. Sesi perangkat lain sudah dicabut.');
  }
  function openMFA() {
    toggle('mfa');
    if (!sec?.mfa_enabled) run('mfa', async () => { mfa = await send('POST', 'mfa/setup'); }, '', true);
  }
  function saveMFA() {
    const on = !sec?.mfa_enabled;
    run('mfa', () => send('POST', `mfa/${on ? 'enable' : 'disable'}`, { code }), on ? 'MFA aktif. Login berikutnya meminta kode autentikator.' : 'MFA dimatikan.');
  }
  function savePin() {
    if (!/^\d{6}$/.test(pin.next)) return (failed = { at: 'pin', text: 'PIN harus 6 angka.' });
    if (pin.next !== pin.confirm) return (failed = { at: 'pin', text: 'PIN baru dan ulangannya tidak sama.' });
    run('pin', () => send('PUT', 'pin', { old: pin.old, new: pin.next }), 'PIN disimpan.');
  }
  const saveIdle = (action: string, minutes: number) => run('idle', () => send('PUT', 'idle', { action, minutes }), 'Tersimpan.');

  const me = $derived(auth.me);
  const sec = $derived(me?.security);
  const emp = $derived(auth.employee);
  const genders: Record<string, string> = { male: 'Laki-laki', female: 'Perempuan' };
  const text = (e: MyEmployee, k: string) => (e[k] as string | undefined) ?? '';
  const groups = $derived(emp ? [
    { title: 'Data pribadi', hint: 'Identitas Anda di data karyawan.', rows: [
      ['Nama lengkap', emp.name], ['NIK', text(emp, 'nik')], ['Jenis kelamin', genders[text(emp, 'gender')]],
      ['Tempat lahir', text(emp, 'birth_place')], ['Tanggal lahir', emp.birth_date ? fmtDate(text(emp, 'birth_date')) : ''], ['Status perkawinan', text(emp, 'marital_status')]
    ] },
    { title: 'Kepegawaian', hint: 'Penempatan dan masa kerja.', rows: [
      ['Nomor karyawan', emp.employee_no], ['Jabatan', emp.position_name], ['Status kepegawaian', employmentLabels[emp.employment_status]],
      ['Departemen', emp.department_name], ['Cabang', emp.branch_name], ['Shift', emp.shift_name],
      ['Tanggal bergabung', fmtDate(emp.join_date)], ['Tanggal berakhir', emp.end_date ? fmtDate(text(emp, 'end_date')) : '']
    ] },
    { title: 'Pajak, BPJS & rekening', hint: 'Dipakai saat menghitung dan mentransfer gaji.', rows: [
      ['NPWP', text(emp, 'npwp')], ['Status PTKP', text(emp, 'ptkp_status')], ['No. BPJS Kesehatan', text(emp, 'bpjs_kesehatan')], ['No. BPJS Ketenagakerjaan', text(emp, 'bpjs_ketenagakerjaan')],
      ['Rekening gaji', [text(emp, 'bank_name'), text(emp, 'bank_account_no')].filter(Boolean).join(' · ')], ['Nama pemilik rekening', text(emp, 'bank_account_name')]
    ] }
  ] : []);
</script>

{#snippet fact(icon: string, label: string, value: string | undefined)}
  <div class="flex min-w-0 items-center gap-2" title={label}>
    <i class="icon-{icon} text-slate-400" aria-hidden="true"></i><span class="sr-only">{label}:</span><span class="truncate {value ? '' : 'text-slate-400'}">{value || `${label} belum diisi`}</span>
  </div>
{/snippet}
{#snippet tabBtn(key: typeof tab, icon: string, label: string)}
  <button data-noicon class="tab {tab === key ? 'active' : ''}" onclick={() => { tab = key; toggle(''); }}><i class="icon-{icon}" aria-hidden="true"></i>{label}</button>
{/snippet}
{#snippet row(label: string, value: string | undefined)}
  <div class="min-w-0"><dt class="text-xs text-muted">{label}</dt><dd class="break-words {value ? 'font-medium' : 'text-slate-400'}">{value || '—'}</dd></div>
{/snippet}
{#snippet head(title: string, hint: string)}<div><h3 class="text-sm font-semibold">{title}</h3><p class="text-xs text-muted">{hint}</p></div>{/snippet}
{#snippet badge(ok: boolean, label: string)}<span class="badge {ok ? 'badge-success' : 'badge-neutral'}">{label}</span>{/snippet}
{#snippet fail(at: Part)}{#if failed?.at === at}<p class="text-sm text-danger" role="alert">{failed.text}</p>{/if}{/snippet}
{#snippet actions(label: string)}
  <div class="flex flex-wrap gap-2">
    <button class="btn btn-primary btn-sm" disabled={busy}>{label}</button>
    <button type="button" class="btn btn-outline btn-sm" onclick={() => toggle('')}>Batal</button>
  </div>
{/snippet}

{#if me && sec}
  <section class="card card-pad {over ? 'ring-2 ring-primary-400' : ''}" aria-label="Ringkasan profil" ondragover={(e) => { e.preventDefault(); over = !!emp; }} ondragleave={() => (over = false)} ondrop={drop}>
    <div class="flex flex-wrap items-center gap-5">
      <div class="relative shrink-0">
        <Avatar class="h-24 w-24 text-2xl ring-1 ring-slate-200" />
        {#if emp}<button type="button" data-noicon class="absolute -bottom-1 -right-1 flex h-9 w-9 items-center justify-center rounded-full border-2 border-white bg-primary-800 text-[#fff] hover:opacity-90" title="Ganti foto" aria-label="Ganti foto" onclick={() => crop?.open()}><i class="icon-camera" aria-hidden="true"></i></button>{/if}
      </div>
      <div class="min-w-0 flex-1 basis-56">
        <div class="flex flex-wrap items-center gap-2">
          <h1 class="break-words text-xl font-semibold !normal-case before:!hidden">{emp?.name ?? me.account.name}</h1>
          {#if emp}<span class="badge badge-primary">{employmentLabels[emp.employment_status] ?? emp.employment_status}</span>{/if}
        </div>
        <p class="mt-0.5 text-sm text-muted">{#if emp}<span class="font-mono">{emp.employee_no}</span> · {emp.position_name || 'Jabatan belum diisi'}{:else}{me.account.email}{/if}</p>
        {#if emp}
          <div class="mt-3 flex flex-wrap items-center gap-2">
            <button type="button" class="btn btn-outline btn-sm" data-noicon onclick={() => crop?.open()}><i class="icon-image-up" aria-hidden="true"></i>{emp.photo ? 'Ganti foto' : 'Unggah foto'}</button>
            {#if emp.photo}<button type="button" class="btn btn-ghost btn-sm text-danger" onclick={removePhoto}>Hapus foto</button>{/if}
            <span class="hidden text-xs text-muted sm:inline">atau seret foto ke kartu ini</span>
          </div>
        {/if}
      </div>
    </div>
    <div class="mt-4 grid gap-x-6 gap-y-2 border-t border-line pt-3 text-sm sm:grid-cols-2 lg:grid-cols-4">
      {#if emp}
        {@render fact('building-2', 'Departemen', [emp.department_name, emp.branch_name].filter(Boolean).join(' · '))}
        {@render fact('calendar', 'Bergabung', `${fmtDate(emp.join_date)} · ${tenure(emp.join_date)}`)}
        {@render fact('phone', 'Telepon', emp.phone)}
      {/if}
      {@render fact('shield-check', 'Peran', me.role_label)}
    </div>
  </section>

  {#if loaded && !emp}
    <div class="mt-4 flex flex-wrap items-center gap-3 rounded-xl border border-warning/40 bg-warning-soft px-4 py-3 text-sm" role="status">
      <i class="icon-triangle-alert text-lg text-warning" aria-hidden="true"></i>
      <p class="min-w-0 flex-1 basis-56"><span class="font-semibold">Akun ini belum terhubung ke data karyawan.</span> Detail profil dan foto tampil setelah admin HR menghubungkannya di Karyawan → Akun &amp; perangkat.</p>
      {#if auth.can('employees', 'edit') && auth.can('members', 'edit')}<a class="btn btn-outline btn-sm" href="/employees">Buka Karyawan</a>{/if}
    </div>
  {/if}

  <div class="tabs-bar mt-4">
    {@render tabBtn('employee', 'user-round', 'Data karyawan')}
    {@render tabBtn('account', 'key-round', 'Akun & keamanan')}
    {@render tabBtn('session', 'lock-keyhole', 'Kunci layar & sesi')}
  </div>

  {#if tab === 'employee'}
    {#if loadError}
      <div class="card card-pad mt-4 flex flex-wrap items-center gap-3 text-sm"><p class="flex-1 text-danger" role="alert">{loadError}</p><button class="btn btn-outline btn-sm" onclick={loadEmployee}>Coba lagi</button></div>
    {:else if !loaded}
      <p class="mt-4 text-sm text-muted">Memuat…</p>
    {:else if !emp}
      <p class="card card-pad mt-4 text-sm text-muted">Belum ada data karyawan untuk ditampilkan.</p>
    {:else}
      <section class="card mt-4">
        <div class="card-head">
          <h2 class="card-title">Data karyawan</h2>
          {#if auth.can('employees', 'edit') && auth.can('employees', 'view')}<a class="btn btn-outline btn-sm" href="/employees/{emp.id}"><i class="icon-pencil" aria-hidden="true"></i>Ubah semua data</a>{/if}
        </div>
        <div class="divide-y divide-line">
          <div class="grid gap-3 p-4 lg:grid-cols-[13rem_1fr]">
            {@render head('Kontak', 'Bisa Anda ubah sendiri.')}
            {#if open === 'contact'}
              <form class="grid gap-3 sm:grid-cols-2" onsubmit={(e) => { e.preventDefault(); saveContact(); }}>
                <div><label class="label" for="c-phone">Telepon</label><input class="input" id="c-phone" type="tel" autocomplete="tel" maxlength="30" bind:value={contact.phone} /></div>
                <div class="sm:col-span-2"><label class="label" for="c-address">Alamat</label><textarea class="input" id="c-address" rows="2" maxlength="500" bind:value={contact.address}></textarea></div>
                <div class="space-y-3 sm:col-span-2">{@render fail('contact')}{@render actions('Simpan')}</div>
              </form>
            {:else}
              <div class="flex flex-wrap items-start gap-3">
                <dl class="grid min-w-0 flex-1 basis-56 gap-x-6 gap-y-3 text-sm sm:grid-cols-2 xl:grid-cols-3">
                  {@render row('Telepon', emp.phone)}{@render row('Email', emp.email)}{@render row('Alamat', emp.address)}
                </dl>
                <button type="button" class="btn btn-outline btn-sm" onclick={() => toggle('contact')}>Ubah kontak</button>
              </div>
            {/if}
          </div>
          {#each groups as g (g.title)}
            <div class="grid gap-3 p-4 lg:grid-cols-[13rem_1fr]">
              {@render head(g.title, g.hint)}
              <dl class="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-2 xl:grid-cols-3">{#each g.rows as [label, value] (label)}{@render row(label ?? '', value)}{/each}</dl>
            </div>
          {/each}
        </div>
        {#if !auth.can('employees', 'edit')}<p class="border-t border-line px-4 py-3 text-xs text-muted">Ada data yang keliru? Selain kontak dan foto, perubahan dilakukan oleh admin HR.</p>{/if}
      </section>
      <ErachatCard />
    {/if}
  {:else if tab === 'account'}
    <section class="card mt-4 divide-y divide-line">
      <div class="grid gap-3 p-4 lg:grid-cols-[13rem_1fr]">
        {@render head('Nama akun', 'Tampil di bilah atas dan catatan aktivitas.')}
        {#if open === 'name'}
          <form class="max-w-xl space-y-3" onsubmit={(e) => { e.preventDefault(); saveName(); }}>
            <input class="input" bind:value={name} required maxlength="200" autocomplete="name" aria-label="Nama akun" />
            {@render fail('name')}{@render actions('Simpan')}
          </form>
        {:else}
          <div class="flex flex-wrap items-center gap-3 text-sm"><span class="min-w-0 flex-1 break-words font-medium">{me.account.name}</span><button type="button" class="btn btn-outline btn-sm" onclick={() => toggle('name')}>Ubah nama</button></div>
        {/if}
      </div>
      <div class="grid gap-3 p-4 lg:grid-cols-[13rem_1fr]">
        {@render head('Email akun', 'Dipakai untuk masuk dan menerima pemberitahuan.')}
        <div class="space-y-3">
          <div class="flex flex-wrap items-center gap-3 text-sm">
            <span class="flex min-w-0 flex-1 flex-wrap items-center gap-2"><span class="break-all font-medium">{me.account.email}</span>{@render badge(sec.email_verified, sec.email_verified ? 'Terverifikasi' : 'Belum diverifikasi')}</span>
            {#if !sec.email_verified}<button type="button" class="btn btn-outline btn-sm" disabled={busy} onclick={sendVerify}>Kirim tautan verifikasi</button>{/if}
            {#if open !== 'email'}<button type="button" class="btn btn-outline btn-sm" onclick={() => toggle('email')}>Ganti email</button>{/if}
          </div>
          {@render fail('verify')}
          {#if open === 'email'}
            <form class="max-w-xl space-y-3" onsubmit={(e) => { e.preventDefault(); saveEmail(); }}>
              {#if em.sent}
                <p class="text-xs text-muted">Masukkan kode 6 angka yang dikirim ke {em.email}.</p>
                <input class="input tracking-widest" inputmode="numeric" autocomplete="one-time-code" maxlength="6" required bind:value={em.code} aria-label="Kode verifikasi" placeholder="Kode verifikasi" />
              {:else}
                <input class="input" type="email" required bind:value={em.email} aria-label="Email baru" placeholder="Email baru" />
                {#if sec.has_password}<input class="input" type="password" required autocomplete="current-password" bind:value={em.password} aria-label="Kata sandi saat ini" placeholder="Kata sandi saat ini" />{/if}
              {/if}
              {@render fail('email')}{@render actions(em.sent ? 'Verifikasi & ganti email' : 'Kirim kode verifikasi')}
              {#if em.sent}<button type="button" class="btn btn-ghost btn-sm" disabled={busy} onclick={() => { em.sent = false; em.code = ''; }}>Ubah alamat / kirim ulang</button>{/if}
            </form>
          {/if}
        </div>
      </div>
      <div class="grid gap-3 p-4 lg:grid-cols-[13rem_1fr]">
        {@render head('Kata sandi', 'Menggantinya mencabut sesi di perangkat lain.')}
        {#if open === 'password'}
          <form class="max-w-xl space-y-3" onsubmit={(e) => { e.preventDefault(); savePassword(); }}>
            {#if sec.has_password}<input class="input" type="password" required autocomplete="current-password" bind:value={pw.current} aria-label="Kata sandi saat ini" placeholder="Kata sandi saat ini" />{/if}
            <input class="input" type="password" required minlength="8" autocomplete="new-password" bind:value={pw.next} aria-label="Kata sandi baru" placeholder="Kata sandi baru (minimal 8 karakter)" />
            <input class="input" type="password" required minlength="8" autocomplete="new-password" bind:value={pw.confirm} aria-label="Ulangi kata sandi baru" placeholder="Ulangi kata sandi baru" />
            {@render fail('password')}{@render actions('Simpan')}
          </form>
        {:else}
          <div class="flex flex-wrap items-center gap-3"><span class="flex-1">{@render badge(sec.has_password, sec.has_password ? 'Aktif' : 'Belum dibuat')}</span><button type="button" class="btn btn-outline btn-sm" onclick={() => toggle('password')}>{sec.has_password ? 'Ganti kata sandi' : 'Buat kata sandi'}</button></div>
        {/if}
      </div>
      {#if sec.has_password}
        <div class="grid gap-3 p-4 lg:grid-cols-[13rem_1fr]">
          {@render head('Verifikasi dua langkah', 'Kode dari aplikasi autentikator diminta setiap kali masuk.')}
          {#if open === 'mfa'}
            <div class="max-w-xl space-y-3 text-sm">
              {#if mfa}
                <p class="text-muted">Pindai kode QR dengan Google Authenticator, Microsoft Authenticator, atau Aegis, atau masukkan kuncinya secara manual.</p>
                <img src={mfa.qr_code} alt="Kode QR MFA" class="size-44 rounded border border-line bg-[#fff] p-1" />
                <p class="select-all break-all font-mono text-base tracking-wider">{mfa.secret}</p>
                <a class="text-xs text-primary hover:underline" href={mfa.otpauth_url}>Buka di aplikasi autentikator</a>
              {/if}
              {#if mfa || sec.mfa_enabled}
                <form class="space-y-3" onsubmit={(e) => { e.preventDefault(); saveMFA(); }}>
                  <input class="input tracking-widest" inputmode="numeric" autocomplete="one-time-code" maxlength="6" pattern="[0-9]{'{6}'}" required bind:value={code} aria-label="Kode autentikator" placeholder="Kode autentikator" />
                  {@render fail('mfa')}{@render actions(sec.mfa_enabled ? 'Matikan MFA' : 'Aktifkan MFA')}
                </form>
              {:else}{@render fail('mfa')}{/if}
            </div>
          {:else}
            <div class="flex flex-wrap items-center gap-3"><span class="flex-1">{@render badge(sec.mfa_enabled, sec.mfa_enabled ? 'Aktif' : 'Nonaktif')}</span><button type="button" class="btn btn-outline btn-sm" disabled={busy} onclick={openMFA}>{sec.mfa_enabled ? 'Matikan MFA' : 'Aktifkan MFA'}</button></div>
          {/if}
        </div>
      {/if}
    </section>
  {:else}
    <section class="card mt-4 divide-y divide-line">
      <div class="grid gap-3 p-4 lg:grid-cols-[13rem_1fr]">
        {@render head('PIN kunci layar', 'PIN 6 angka untuk membuka layar yang dikunci dengan Ctrl+Alt+L.')}
        {#if open === 'pin'}
          <form class="max-w-xl space-y-3" onsubmit={(e) => { e.preventDefault(); savePin(); }}>
            <div class="grid gap-3 sm:grid-cols-3">
              {#each [...(sec.has_pin ? [['old', 'PIN lama'] as const] : []), ['next', 'PIN baru'] as const, ['confirm', 'Ulangi PIN baru'] as const] as [k, label] (k)}
                <input class="input tracking-widest" type="password" inputmode="numeric" maxlength="6" autocomplete="off" required bind:value={pin[k]} oninput={() => (pin[k] = pin[k].replace(/\D/g, ''))} aria-label={label} placeholder={label} />
              {/each}
            </div>
            {@render fail('pin')}{@render actions('Simpan')}
          </form>
        {:else}
          <div class="flex flex-wrap items-center gap-3"><span class="flex-1">{@render badge(sec.has_pin, sec.has_pin ? 'Sudah dibuat' : 'Belum dibuat')}</span><button type="button" class="btn btn-outline btn-sm" onclick={() => toggle('pin')}>{sec.has_pin ? 'Ganti PIN' : 'Buat PIN'}</button></div>
        {/if}
      </div>
      <div class="grid gap-3 p-4 lg:grid-cols-[13rem_1fr]">
        {@render head('Saat sesi habis', 'Sesi habis bila tidak ada aktivitas di semua jendela dan tab. Berlaku untuk akun Anda saja.')}
        <div class="space-y-3">
          <label class="flex flex-wrap items-center gap-x-4 gap-y-2 text-sm"><span class="text-muted">Lama tanpa aktivitas</span>
            <select class="input !w-40" disabled={busy} value={sec.idle_minutes} onchange={(e) => saveIdle(sec.idle_action, Number(e.currentTarget.value))}>
              {#each [...new Set([5, 10, 15, 30, 60, 120, 240, 480, sec.idle_minutes])].sort((x, y) => x - y) as m (m)}<option value={m}>{m} menit</option>{/each}
            </select>
          </label>
          <div class="grid gap-2 sm:grid-cols-2" role="radiogroup" aria-label="Saat sesi habis">
            {#each [{ v: 'lock', title: 'Kunci layar', hint: 'Pilih lanjut kerja dengan PIN, atau keluar.' }, { v: 'logout', title: 'Langsung keluar', hint: 'Harus login ulang. Isian yang belum disimpan hilang.' }] as o (o.v)}
              <button type="button" role="radio" aria-checked={sec.idle_action === o.v} disabled={busy} class="flex items-start gap-3 rounded-lg border p-3 text-left {sec.idle_action === o.v ? 'border-primary-400 bg-primary-100' : 'border-slate-200 hover:bg-primary-50'}" onclick={() => { if (sec.idle_action !== o.v) saveIdle(o.v, sec.idle_minutes); }}>
                <i class="{sec.idle_action === o.v ? 'icon-circle-check text-primary-900' : 'icon-circle text-slate-400'} mt-0.5 text-base" aria-hidden="true"></i>
                <span><span class="block text-sm font-semibold">{o.title}</span><span class="block text-xs normal-case text-muted">{o.hint}</span></span>
              </button>
            {/each}
          </div>
          {#if sec.idle_action === 'lock' && !sec.has_pin}<p class="text-xs font-medium text-warning"><i class="icon-triangle-alert mr-1" aria-hidden="true"></i>PIN belum dibuat. Tanpa PIN, Anda langsung keluar saat sesi habis.</p>{/if}
          {@render fail('idle')}
        </div>
      </div>
    </section>
  {/if}
{/if}

<AvatarCrop bind:this={crop} onsave={savePhoto} />
