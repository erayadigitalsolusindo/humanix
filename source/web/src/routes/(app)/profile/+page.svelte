<script lang="ts">
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import Icon from '#lib/Icon.svelte';
  import SecurityCard from '#lib/SecurityCard.svelte';

  function errMsg(err: unknown, fallback: string): string {
    if (!(err instanceof ApiError)) return fallback;
    const fields = err.details?.fields as Record<string, string> | undefined;
    if (fields) return `${err.message} ${Object.entries(fields).map(([k, v]) => `${k}: ${v}`).join('; ')}`;
    return err.message;
  }

  let name = $state(auth.me?.account.name ?? '');
  let em = $state({ email: '', password: '', code: '', sent: false });
  let busyEmail = $state(false);
  let pw = $state({ current: '', next: '', confirm: '' });
  let busyProfile = $state(false);
  let busyPass = $state(false);
  let error = $state('');
  let notice = $state('');

  async function saveProfile() {
    busyProfile = true;
    error = '';
    notice = '';
    try {
      await api('/api/v1/auth/profile', { method: 'PUT', body: JSON.stringify({ name }) });
      await auth.load();
      (window.parent as Window & { __hrMe?: () => void }).__hrMe?.(); // nama/email di bilah atas
      notice = 'Nama disimpan.';
    } catch (err) {
      error = errMsg(err, 'Gagal menyimpan profil.');
    } finally {
      busyProfile = false;
    }
  }

  // Kode 6 digit dikirim ke email baru; email baru dipakai setelah kode dikonfirmasi.
  async function requestCode() {
    busyEmail = true;
    error = '';
    notice = '';
    try {
      await api('/api/v1/auth/email-change', {
        method: 'POST',
        body: JSON.stringify({ email: em.email, current_password: em.password })
      });
      em.sent = true;
      em.password = '';
      notice = `Kode verifikasi dikirim ke ${em.email}. Berlaku 15 menit.`;
    } catch (err) {
      error = errMsg(err, 'Gagal mengirim kode verifikasi.');
    } finally {
      busyEmail = false;
    }
  }

  async function confirmCode() {
    busyEmail = true;
    error = '';
    notice = '';
    try {
      await api('/api/v1/auth/email-change/confirm', { method: 'POST', body: JSON.stringify({ code: em.code }) });
      await auth.load();
      (window.parent as Window & { __hrMe?: () => void }).__hrMe?.(); // nama/email di bilah atas
      em = { email: '', password: '', code: '', sent: false };
      notice = 'Email akun diganti. Gunakan email baru untuk masuk.';
    } catch (err) {
      error = errMsg(err, 'Gagal memverifikasi kode.');
    } finally {
      busyEmail = false;
    }
  }

  async function savePassword() {
    error = '';
    notice = '';
    if (pw.next.length < 8) {
      error = 'Kata sandi baru minimal 8 karakter.';
      return;
    }
    if (pw.next !== pw.confirm) {
      error = 'Konfirmasi kata sandi tidak sama.';
      return;
    }
    busyPass = true;
    try {
      await api('/api/v1/auth/password', {
        method: 'PUT',
        body: JSON.stringify({ current_password: pw.current, new_password: pw.next })
      });
      pw = { current: '', next: '', confirm: '' };
      notice = 'Kata sandi diganti. Sesi perangkat lain sudah dicabut.';
    } catch (err) {
      error = errMsg(err, 'Gagal mengganti kata sandi.');
    } finally {
      busyPass = false;
    }
  }
</script>

<div>
  <h1 class="text-2xl font-semibold">Profil Saya</h1>
  <p class="mt-1 text-sm text-muted">Ubah nama, email (dengan kode verifikasi), kata sandi, verifikasi email, dan MFA akun Anda.</p>
</div>

{#if error}
  <div class="mt-6 flex items-start gap-3 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">
    <Icon name="alert" /> <span>{error}</span>
  </div>
{/if}
{#if notice}
  <p class="mt-4 text-sm text-primary">{notice}</p>
{/if}

<form
  class="card card-pad mt-6 grid max-w-2xl gap-4"
  onsubmit={(e) => {
    e.preventDefault();
    saveProfile();
  }}
>
  <h2 class="font-bold">Nama</h2>
  <div>
    <label class="label" for="p-name">Nama</label>
    <input class="input" id="p-name" required maxlength="200" bind:value={name} />
  </div>
  <div>
    <button class="btn btn-primary" disabled={busyProfile}>Simpan nama</button>
  </div>
</form>

<form
  class="card card-pad mt-6 grid max-w-2xl gap-4"
  onsubmit={(e) => {
    e.preventDefault();
    if (em.sent) confirmCode();
    else requestCode();
  }}
>
  <h2 class="font-bold">Ganti email</h2>
  <p class="text-sm text-muted">Email sekarang: <span class="font-semibold text-ink">{auth.me?.account.email}</span></p>
  {#if !em.sent}
    <div>
      <label class="label" for="e-new">Email baru</label>
      <input class="input" id="e-new" type="email" required bind:value={em.email} />
    </div>
    <div>
      <label class="label" for="e-pass">Kata sandi saat ini</label>
      <input class="input" id="e-pass" type="password" autocomplete="current-password" bind:value={em.password} />
    </div>
    <div>
      <button class="btn btn-primary" disabled={busyEmail}>Kirim kode verifikasi</button>
    </div>
  {:else}
    <div>
      <label class="label" for="e-code">Kode verifikasi (dikirim ke {em.email})</label>
      <input
        class="input max-w-48 tracking-widest"
        id="e-code"
        inputmode="numeric"
        autocomplete="one-time-code"
        maxlength="6"
        required
        bind:value={em.code}
      />
    </div>
    <div class="flex flex-wrap gap-2">
      <button class="btn btn-primary" disabled={busyEmail}>Verifikasi &amp; ganti email</button>
      <button type="button" class="btn btn-ghost" disabled={busyEmail} onclick={() => (em = { ...em, sent: false, code: '' })}>
        Ubah alamat / kirim ulang
      </button>
    </div>
  {/if}
</form>

<form
  class="card card-pad mt-6 grid max-w-2xl gap-4"
  onsubmit={(e) => {
    e.preventDefault();
    savePassword();
  }}
>
  <h2 class="font-bold">Ganti kata sandi</h2>
  <div>
    <label class="label" for="pw-cur">Kata sandi saat ini</label>
    <input class="input" id="pw-cur" type="password" autocomplete="current-password" bind:value={pw.current} />
  </div>
  <div>
    <label class="label" for="pw-new">Kata sandi baru</label>
    <input class="input" id="pw-new" type="password" minlength="8" autocomplete="new-password" required bind:value={pw.next} />
  </div>
  <div>
    <label class="label" for="pw-confirm">Ulangi kata sandi baru</label>
    <input class="input" id="pw-confirm" type="password" minlength="8" autocomplete="new-password" required bind:value={pw.confirm} />
  </div>
  <p class="text-xs text-muted">Mengganti kata sandi akan mencabut sesi di perangkat lain. Sesi ini tetap aktif.</p>
  <div>
    <button class="btn btn-primary" disabled={busyPass}>Ganti kata sandi</button>
  </div>
</form>

<SecurityCard />
