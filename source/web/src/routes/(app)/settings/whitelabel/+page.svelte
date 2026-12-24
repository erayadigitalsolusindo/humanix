<script lang="ts">
  import { onMount } from 'svelte';
  import { errText } from '#lib/act.ts';
  import { notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import { brand, DEFAULT_LOGO, loadBrand, toImage, type Brand } from '#lib/brand.svelte.ts';

  type Img = 'logo' | 'favicon' | 'login_bg';
  type Status = { ias_available: boolean; ias_sync_pending: boolean; ias_sync_error: string | null };
  let f = $state<Omit<Brand, Img>>({ ...brand });
  // base64; undefined = tidak diubah, '' = hapus
  let images = $state<Partial<Record<Img, string>>>({});
  let status = $state<Status | null>(null);
  let error = $state('');
  let busy = $state(false);

  const IMAGES: Record<Img, { label: string; hint: string; make: (x: Blob) => Promise<string> }> = {
    logo: { label: 'Logo', hint: 'Tampil di halaman login, header, dan portal. Paling baik PNG atau SVG berlatar transparan.', make: (x) => toImage(x, 600, 240) },
    favicon: { label: 'Ikon tab', hint: 'Gambar persegi untuk tab peramban.', make: (x) => toImage(x, 128, 128, 'png', true) },
    login_bg: { label: 'Foto latar login', hint: 'Menggantikan latar bawaan di sisi kiri halaman login.', make: (x) => toImage(x, 1600, 1600, 'jpeg') }
  };

  function fill() {
    const { logo: _l, favicon: _f, login_bg: _b, ...text } = $state.snapshot(brand);
    f = text;
    images = {};
  }
  onMount(async () => {
    try {
      const [s] = await Promise.all([api<Status>('/api/v1/brand/status'), loadBrand()]);
      fill();
      status = s;
    } catch (err) {
      error = errText(err, 'Gagal memuat whitelabel.');
    }
  });

  const saved = (k: Img) => (images[k] === undefined ? brand[k] : images[k] && `data:image/${k === 'login_bg' ? 'jpeg' : 'png'};base64,${images[k]}`);
  const preview = (k: Img) => saved(k) || (k === 'logo' ? DEFAULT_LOGO : '');

  async function pick(k: Img, e: Event & { currentTarget: HTMLInputElement }) {
    const el = e.currentTarget, file = el.files?.[0];
    if (!file) return;
    error = '';
    try {
      images[k] = await IMAGES[k].make(file);
    } catch {
      error = `${IMAGES[k].label}: berkas ini tidak bisa dibaca sebagai gambar.`;
    }
    el.value = ''; // memilih berkas yang sama lagi tetap memicu change
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      status = await api<Status>('/api/v1/brand', { method: 'PUT', body: JSON.stringify({ ...f, ...images }) });
      await loadBrand();
      fill();
      if (status.ias_available && status.ias_sync_pending) notify('warning', `Tersimpan di HR, tetapi belum sampai ke IAS. ${status.ias_sync_error ?? ''} Dicoba lagi otomatis tiap 5 menit.`, undefined, 12000);
      else notify('success', status.ias_available ? 'Whitelabel tersimpan di HR dan IAS.' : 'Whitelabel tersimpan.');
    } catch (err) {
      error = errText(err, 'Gagal menyimpan whitelabel.');
    } finally {
      busy = false;
    }
  }
</script>

{#snippet image(k: Img)}
  <div class="flex flex-wrap items-center gap-4">
    <span class="flex h-20 w-40 shrink-0 items-center justify-center rounded-lg border border-slate-200 bg-slate-50 p-2">
      {#if preview(k)}<img src={preview(k)} alt={IMAGES[k].label} class="{k === 'logo' ? 'logo ' : ''}max-h-full max-w-full" />{:else}<span class="text-xs text-muted">Bawaan</span>{/if}
    </span>
    <div class="min-w-48 flex-1 space-y-2">
      <p class="text-sm font-semibold">{IMAGES[k].label}</p>
      <p class="text-xs text-muted">{IMAGES[k].hint}</p>
      <div class="flex flex-wrap gap-2">
        <label class="btn btn-outline relative cursor-pointer focus-within:ring-2 focus-within:ring-primary-400"><i class="icon-image-up" aria-hidden="true"></i>Pilih gambar<input type="file" accept="image/*" class="absolute inset-0 h-full w-full cursor-pointer opacity-0" aria-label="Pilih {IMAGES[k].label}" onchange={(e) => pick(k, e)} /></label>
        {#if saved(k)}<button type="button" class="btn btn-ghost text-danger" onclick={() => (images[k] = '')}><i class="icon-rotate-ccw" aria-hidden="true"></i>Pakai bawaan</button>{/if}
      </div>
    </div>
  </div>
{/snippet}

<h1 class="text-2xl font-semibold">Whitelabel</h1>
<p class="mt-1 text-sm text-muted">Nama, logo, warna, dan halaman login untuk seluruh instalasi. Isian yang kosong memakai tampilan bawaan, kecuali nama aplikasi yang tidak ditampilkan.</p>

{#if status}
  {#if auth.iasOn}<p class="mt-4 rounded-xl border border-slate-200 bg-white px-4 py-3 text-sm" role="status">
    {#if !status.ias_available}<i class="icon-plug mr-1.5" aria-hidden="true"></i>IAS belum dihubungkan di server. Begitu terhubung, whitelabel ini ikut dipakai di IAS.
    {:else if status.ias_sync_pending}<i class="icon-clock mr-1.5 text-warning" aria-hidden="true"></i>Belum sampai ke IAS. {status.ias_sync_error ?? ''} Dicoba lagi otomatis tiap 5 menit.
    {:else}<i class="icon-circle-check mr-1.5 text-success" aria-hidden="true"></i>Terhubung dengan IAS. Setiap simpan di sini mengganti seluruh whitelabel di IAS.{/if}
  </p>{/if}
  <form class="mt-5 space-y-4" onsubmit={save}>
    <div class="grid items-start gap-4 lg:grid-cols-2">
      <div class="space-y-4">
        <section class="card card-pad space-y-5">
          <h2 class="card-title">Identitas</h2>
          <div><label class="label" for="wl-name">Nama aplikasi</label><textarea class="input" id="wl-name" maxlength="40" rows="2" bind:value={f.name}></textarea><p class="mt-1 text-xs text-muted">Tekan Enter untuk baris kedua. Kosongkan bila cukup logo saja; di email dan aplikasi autentikator tertulis "HR".</p></div>
          {@render image('logo')}
          {@render image('favicon')}
        </section>
        <section class="card card-pad space-y-4">
          <h2 class="card-title">Kontak bantuan</h2>
          <p class="text-xs text-muted">Yang diisi tampil di halaman login dan menu akun.</p>
          <div><label class="label" for="wl-wa">WhatsApp</label><input class="input" id="wl-wa" type="tel" maxlength="20" bind:value={f.whatsapp} /></div>
          <div><label class="label" for="wl-email">Email</label><input class="input" id="wl-email" type="email" maxlength="254" bind:value={f.email} /></div>
          <div><label class="label" for="wl-terms">Alamat syarat layanan</label><input class="input" id="wl-terms" type="url" maxlength="300" bind:value={f.terms_url} /></div>
          <div><label class="label" for="wl-privacy">Alamat kebijakan privasi</label><input class="input" id="wl-privacy" type="url" maxlength="300" bind:value={f.privacy_url} /></div>
        </section>
      </div>
      <div class="space-y-4">
        <section class="card card-pad">
          <h2 class="card-title">Warna merek</h2>
          <p class="mb-3 mt-1 text-xs text-muted">Satu warna; tingkat terang dan gelapnya dihitung otomatis.</p>
          <div class="flex items-center gap-3">
            <input type="color" aria-label="Warna merek" value={f.color || '#2d659a'} oninput={(e) => (f.color = e.currentTarget.value)} class="h-10 w-16 cursor-pointer border p-1" />
            <span class="flex-1 text-sm tabular-nums">{f.color || 'Bawaan'}</span>
            {#if f.color}<button type="button" class="btn btn-outline" onclick={() => (f.color = '')}><i class="icon-rotate-ccw" aria-hidden="true"></i>Pakai bawaan</button>{/if}
          </div>
        </section>
        <section class="card card-pad space-y-4">
          <h2 class="card-title">Halaman login</h2>
          <div>
            <label class="label" for="wl-style">Gaya panel kiri</label>
            <select class="input" id="wl-style" bind:value={f.login_style}><option value="">Umum</option><option value="hospital">Rumah sakit</option></select>
            <p class="mt-1 text-xs text-muted">Gaya rumah sakit memuat logo besar, detak jantung, dan angka pasien contoh (bukan data asli).</p>
          </div>
          <div><label class="label" for="wl-head">Judul</label><input class="input" id="wl-head" maxlength="100" bind:value={f.headline} /></div>
          <div><label class="label" for="wl-tag">Keterangan</label><textarea class="input" id="wl-tag" maxlength="300" rows="3" bind:value={f.tagline}></textarea></div>
          {@render image('login_bg')}
          <label class="flex items-start gap-2 text-sm"><input type="checkbox" class="mt-0.5" bind:checked={f.hide_sso} /><span>Sembunyikan tombol Eraya SSO<span class="block text-xs text-muted">Akun yang belum punya kata sandi HR tidak bisa masuk.</span></span></label>
          <label class="flex items-start gap-2 text-sm"><input type="checkbox" class="mt-0.5" bind:checked={f.hide_docs} /><span>Sembunyikan tautan Dokumentasi API</span></label>
        </section>
      </div>
    </div>
    {#if error}<p class="text-sm text-danger" role="alert">{error}</p>{/if}
    <button class="btn btn-primary" disabled={busy}>{busy ? 'Menyimpan…' : 'Simpan'}</button>
  </form>
{:else if error}<p class="mt-6 text-sm text-danger" role="alert">{error}</p>
{:else}<p class="mt-6 text-sm text-muted">Memuat…</p>{/if}
