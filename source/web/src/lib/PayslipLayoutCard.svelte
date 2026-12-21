<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';

  // HR-PR-08: kop, kaki, dan tanda tangan slip gaji PDF perusahaan.
  type Layout = { logo: string; header_text: string; footer_text: string; signer_name: string; signer_title: string; signature: string };
  let { canEdit }: { canEdit: boolean } = $props();

  let l = $state<Layout>({ logo: '', header_text: '', footer_text: '', signer_name: '', signer_title: '', signature: '' });
  let busy = $state(false);
  let error = $state('');
  let message = $state('');

  onMount(async () => {
    try {
      l = await api<Layout>('/api/v1/payroll/payslip-layout');
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal memuat tata letak slip.';
    }
  });

  function pick(e: Event & { currentTarget: HTMLInputElement }, field: 'logo' | 'signature') {
    const file = e.currentTarget.files?.[0];
    e.currentTarget.value = '';
    if (!file) return;
    if (!['image/png', 'image/jpeg'].includes(file.type)) {
      error = 'Gambar harus PNG atau JPEG.';
      return;
    }
    if (file.size > 290_000) {
      error = 'Ukuran gambar maks 300 KB.';
      return;
    }
    const r = new FileReader();
    r.onload = () => (l[field] = String(r.result));
    r.readAsDataURL(file);
  }

  async function save() {
    busy = true;
    error = '';
    message = '';
    try {
      l = await api<Layout>('/api/v1/payroll/payslip-layout', { method: 'PUT', body: JSON.stringify(l) });
      message = 'Tata letak slip disimpan. Berlaku untuk unduhan PDF slip berikutnya.';
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal menyimpan.';
    } finally {
      busy = false;
    }
  }
</script>

<div class="card card-pad mt-4">
  <p class="card-title">Tata letak slip gaji (PDF)</p>
  {#if message}<p class="mt-2 text-sm text-success">{message}</p>{/if}
  {#if error}<p class="mt-2 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}
  <div class="mt-4 grid gap-4 md:grid-cols-2">
    <div>
      <p class="label">Logo perusahaan</p>
      {#if l.logo}<img src={l.logo} alt="Logo" class="mb-2 h-14 rounded border border-line bg-white object-contain p-1" />{/if}
      {#if canEdit}
        <div class="flex gap-2">
          <input class="input" type="file" accept="image/png,image/jpeg" aria-label="Unggah logo" onchange={(e) => pick(e, 'logo')} />
          {#if l.logo}<button class="btn btn-ghost text-danger" onclick={() => (l.logo = '')}>Hapus</button>{/if}
        </div>
      {/if}
    </div>
    <div>
      <label class="label" for="ps-head">Teks kop (alamat, telepon)</label>
      <textarea class="input h-20" id="ps-head" maxlength="300" bind:value={l.header_text} disabled={!canEdit}></textarea>
    </div>
    <div>
      <label class="label" for="ps-sname">Nama penanda tangan</label>
      <input class="input" id="ps-sname" maxlength="100" bind:value={l.signer_name} disabled={!canEdit} />
      <label class="label mt-3" for="ps-stitle">Jabatan / keterangan</label>
      <input class="input" id="ps-stitle" maxlength="100" placeholder="Mengetahui, Manajer SDM" bind:value={l.signer_title} disabled={!canEdit} />
    </div>
    <div>
      <p class="label">Gambar tanda tangan</p>
      {#if l.signature}<img src={l.signature} alt="Tanda tangan" class="mb-2 h-14 rounded border border-line bg-white object-contain p-1" />{/if}
      {#if canEdit}
        <div class="flex gap-2">
          <input class="input" type="file" accept="image/png,image/jpeg" aria-label="Unggah tanda tangan" onchange={(e) => pick(e, 'signature')} />
          {#if l.signature}<button class="btn btn-ghost text-danger" onclick={() => (l.signature = '')}>Hapus</button>{/if}
        </div>
      {/if}
    </div>
    <div class="md:col-span-2">
      <label class="label" for="ps-foot">Teks kaki slip</label>
      <textarea class="input h-16" id="ps-foot" maxlength="500" placeholder="Slip ini rahasia…" bind:value={l.footer_text} disabled={!canEdit}></textarea>
    </div>
    {#if canEdit}<div><button class="btn btn-primary" onclick={save} disabled={busy}>Simpan tata letak</button></div>{/if}
  </div>
</div>
