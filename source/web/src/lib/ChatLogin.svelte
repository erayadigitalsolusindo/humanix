<script lang="ts">
  import { ApiError } from '#lib/erachat/api';
  import { chat as era } from '#lib/erachat/store.svelte';

  // Masuk ke akun EraChat sendiri. Kata sandi dikirim langsung ke EraChat, tidak lewat server HR.
  let { url }: { url: string } = $props();
  let login = $state(''), password = $state(''), error = $state(''), busy = $state(false), reveal = $state(false);
  let temporary = $state(''); // kata sandi sementara dari HR yang baru saja cocok: hanya untuk membuat kata sandi sendiri

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true; error = '';
    try {
      if (temporary) await era.authenticate('password/first', { login, password: temporary, new_password: password });
      else await era.authenticate('login', { login, password });
    } catch (err) {
      const x = err instanceof ApiError ? err : null;
      if (x?.code === 'password_change_required') { temporary = password; password = ''; reveal = false; }
      else error = !x ? 'Tidak dapat terhubung ke server EraChat.'
        : x.status === 429 ? 'Terlalu banyak percobaan dari jaringan ini. Tunggu satu menit, lalu coba lagi.'
        : x.code === 'temp_password_expired' ? 'Kata sandi sementara ini sudah kedaluwarsa. Minta yang baru ke admin HR.'
        : temporary && x.status === 400 ? 'Kata sandi harus 8 sampai 128 karakter dan berbeda dari kata sandi sementara.'
        : x.status === 401 ? 'Username, email, atau kata sandi salah.' : x.message;
    } finally { busy = false; }
  }
</script>

<form class="m-auto w-full max-w-sm p-6" onsubmit={submit}>
  <span class="mb-4 flex h-12 w-12 items-center justify-center rounded-xl bg-primary-100 text-2xl text-primary-900"><i class="icon-messages-square" aria-hidden="true"></i></span>
  <h3 class="text-lg font-bold text-slate-900">{temporary ? 'Buat kata sandi Anda sendiri' : 'Masuk ke EraChat'}</h3>
  <p class="mb-5 mt-1 text-sm text-slate-500">{temporary ? 'Kata sandi dari admin hanya untuk masuk pertama kali. Setelah diganti, hanya Anda yang mengetahuinya.' : 'Chat biasanya terbuka otomatis, tetapi kali ini perlu masuk. Baru dibuatkan akun oleh admin? Pakai kata sandi sementara Anda; ini cukup sekali.'}</p>
  {#if !temporary}
    <label class="label" for="chat-login">Username atau email</label>
    <input class="input mb-3" id="chat-login" bind:value={login} autocomplete="username" autocapitalize="none" spellcheck="false" required />
  {/if}
  <label class="label" for="chat-password">{temporary ? 'Kata sandi baru' : 'Kata sandi'}</label>
  <div class="relative">
    <input class="input !pr-10" id="chat-password" type={reveal ? 'text' : 'password'} bind:value={password} autocomplete={temporary ? 'new-password' : 'current-password'} required minlength={temporary ? 8 : undefined} maxlength="128" />
    <button type="button" class="absolute inset-y-0 right-0 flex w-10 items-center justify-center text-slate-500 hover:text-slate-800" aria-label={reveal ? 'Sembunyikan kata sandi' : 'Tampilkan kata sandi'} aria-pressed={reveal} onclick={() => (reveal = !reveal)}><i class="icon-{reveal ? 'eye-off' : 'eye'}"></i></button>
  </div>
  {#if error}<p class="mt-3 text-sm text-red-600" role="alert">{error}</p>{/if}
  <button class="mt-5 w-full rounded-lg bg-primary-800 px-3 py-2.5 text-sm font-semibold text-[#fff] hover:opacity-90 disabled:opacity-50" disabled={busy}>{busy ? 'Memeriksa…' : temporary ? 'Simpan dan masuk' : 'Masuk'}</button>
  {#if temporary}<button type="button" class="mt-2 w-full py-2 text-sm text-slate-500 hover:text-slate-800" onclick={() => { temporary = password = error = ''; }}>Batal</button>
  {:else}<a class="mt-3 block text-center text-sm text-primary-900 hover:underline" href={url} target="_blank" rel="noopener">Lupa kata sandi? Buka EraChat</a>{/if}
</form>
