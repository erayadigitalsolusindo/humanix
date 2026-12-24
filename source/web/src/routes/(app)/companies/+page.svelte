<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { page } from '$app/state';
  import { notify } from '#lib/alerts.svelte.ts';
  import { ApiError, api } from '#lib/api';
  import { auth, type Company } from '#lib/auth.svelte';

  // Perusahaan ditambah sekali di sini, lalu dibuat atau ditautkan di IAS bila dicentang.
  const months = Array.from({ length: 12 }, (_, i) => new Date(2000, i, 1).toLocaleDateString('id-ID', { month: 'long' }));
  const blank = { name: '', code: '', legal_name: '', npwp: '', ias: false, is_pkp: false, month: 1, group: false, group_name: '' };

  let open = $state(false);
  let editing = $state<Company | null>(null);
  let f = $state({ ...blank });
  let fields = $state<Record<string, string>>({});
  let error = $state('');
  let busy = $state(false);
  let nameEl = $state<HTMLInputElement>();

  onMount(() => {
    if (page.url.searchParams.has('new') && auth.canCreateCompany) add();
  });

  async function show(c: Company | null) {
    editing = c;
    fields = {};
    error = '';
    f = c
      ? { ...blank, name: c.name, code: c.code ?? '', legal_name: c.legal_name ?? '', npwp: c.npwp ?? '' }
      : { ...blank, ias: auth.iasAvailable };
    open = true;
    await tick();
    nameEl?.focus();
  }
  const add = () => show(null);

  async function send(id: string | undefined, body: object) {
    const c = await api<Company>(id ? `/api/v1/companies/${id}` : '/api/v1/companies', { method: id ? 'PUT' : 'POST', body: JSON.stringify(body) });
    await auth.load();
    if (window.parent !== window) (window.parent as Window & { __hrMe?: () => void }).__hrMe?.(); // pemilih perusahaan di bilah atas
    if (c.ias_sync_pending) notify('warning', `${c.name} tersimpan di HR, tetapi belum sampai ke IAS. ${c.ias_sync_error ?? ''} Dicoba lagi otomatis tiap 5 menit.`, undefined, 12000);
    else notify('success', `${c.name} tersimpan${c.ias_linked ? ' di HR dan IAS' : ''}.`);
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = '';
    fields = {};
    try {
      await send(editing?.id, {
        name: f.name, code: f.code, legal_name: f.legal_name, npwp: f.npwp,
        ias: f.ias ? { is_pkp: f.is_pkp, fiscal_year_start_month: f.month, company_type: f.group ? 'group' : 'single', group_company_name: f.group ? f.group_name : '' } : null
      });
      open = false;
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal menyimpan perusahaan.';
      if (err instanceof ApiError) fields = (err.details?.fields as Record<string, string>) ?? {};
    } finally {
      busy = false;
    }
  }

  async function resend(c: Company) {
    busy = true;
    try {
      await send(c.id, { name: c.name, code: c.code, legal_name: c.legal_name ?? '', npwp: c.npwp ?? '' });
    } catch (err) {
      notify('danger', err instanceof ApiError ? err.message : 'Gagal mengirim ulang ke IAS.');
    } finally {
      busy = false;
    }
  }

  async function enter(c: Company) {
    try {
      await auth.switchCompany(c.id);
      window.top!.location.assign('/'); // semua jendela harus memuat data perusahaan itu
    } catch (err) {
      notify('danger', err instanceof ApiError ? err.message : 'Gagal mengganti perusahaan.');
    }
  }
</script>

{#snippet bad(k: string)}{#if fields[k]}<p class="mt-1 text-xs text-danger" role="alert">{fields[k]}</p>{/if}{/snippet}

<div class="flex flex-wrap items-end justify-between gap-4">
  <div>
    <h1 class="text-2xl font-semibold">Perusahaan</h1>
    <p class="mt-1 text-sm text-muted">{auth.iasOn ? 'Cukup ditambah dan diubah di sini. Nama, kode, dan NPWP perusahaan yang terhubung ikut berubah di IAS.' : 'Setiap perusahaan punya data karyawan, anggota, dan payroll sendiri.'}</p>
  </div>
  {#if auth.canCreateCompany && !open}<button class="btn btn-primary" onclick={add}><i class="icon-plus" aria-hidden="true"></i>Tambah perusahaan</button>{/if}
</div>

{#if page.url.searchParams.has('new') && !auth.canCreateCompany}
  <p class="card card-pad mt-4 text-sm">Hanya pemilik organisasi yang bisa menambah perusahaan. Hubungi pemilik akun HR Anda.</p>
{/if}

{#if open}
  <form class="card card-pad mt-4 grid gap-4 md:grid-cols-6" onsubmit={save}>
    <p class="card-title md:col-span-6">{editing ? `Ubah ${editing.name}` : 'Perusahaan baru'}</p>
    <div class="md:col-span-4"><label class="label" for="c-name">Nama perusahaan</label><input class="input" id="c-name" maxlength="150" bind:this={nameEl} bind:value={f.name} aria-invalid={!!fields.name} required />{@render bad('name')}</div>
    <div class="md:col-span-2"><label class="label" for="c-code">Kode</label><input class="input uppercase" id="c-code" maxlength="10" pattern="[A-Za-z0-9\-]+" title="Huruf, angka, atau tanda hubung, maksimal 10" bind:value={f.code} aria-invalid={!!fields.code} />{@render bad('code')}</div>
    <div class="md:col-span-3"><label class="label" for="c-legal">Nama legal (opsional)</label><input class="input" id="c-legal" maxlength="200" bind:value={f.legal_name} />{@render bad('legal_name')}</div>
    <div class="md:col-span-3"><label class="label" for="c-npwp">NPWP (15 atau 16 angka, opsional)</label><input class="input" id="c-npwp" maxlength="32" inputmode="numeric" bind:value={f.npwp} aria-invalid={!!fields.npwp} />{@render bad('npwp')}</div>

    {#if auth.iasAvailable && !editing?.ias_linked}
      <div class="md:col-span-6 grid gap-4 rounded-xl border border-line p-4 md:grid-cols-6">
        <label class="flex items-start gap-2 text-sm md:col-span-6">
          <input type="checkbox" class="mt-0.5" bind:checked={f.ias} />
          <span><span class="block font-semibold">{editing ? 'Hubungkan ke IAS' : 'Buat juga di IAS'}</span>
            <span class="block font-normal normal-case text-muted">{editing
              ? 'Kalau bukunya sudah ada di IAS, isi dulu kunci API-nya di menu Integrasi IAS supaya buku itu yang ditautkan. Tanpa kunci, buku baru yang dibuat.'
              : 'Buku akuntansi dibuat dan langsung terhubung. Tanpa centang, perusahaan hanya dipakai di HR.'}</span></span>
        </label>
        {#if f.ias}
          <div class="md:col-span-3">
            <label class="label" for="c-month">Awal tahun buku</label>
            <select class="input" id="c-month" bind:value={f.month}>{#each months as m, i (m)}<option value={i + 1}>{m}</option>{/each}</select>
          </div>
          <div class="md:col-span-3">
            <label class="label" for="c-type">Jenis perusahaan</label>
            <select class="input" id="c-type" bind:value={f.group}><option value={false}>Berdiri sendiri</option><option value={true}>Bagian dari grup</option></select>
          </div>
          {#if f.group}<div class="md:col-span-6"><label class="label" for="c-group">Nama grup</label><input class="input" id="c-group" maxlength="150" bind:value={f.group_name} required />{@render bad('group_company_name')}</div>{/if}
          <label class="flex items-center gap-2 text-sm md:col-span-6"><input type="checkbox" bind:checked={f.is_pkp} />Pengusaha Kena Pajak (PKP), wajib mengisi NPWP</label>
        {/if}
      </div>
    {/if}

    {#if error}<p class="text-sm text-danger md:col-span-6" role="alert">{error}</p>{/if}
    <div class="flex gap-2 md:col-span-6">
      <button class="btn btn-primary" disabled={busy}><i class="icon-check" aria-hidden="true"></i>{busy ? 'Menyimpan…' : 'Simpan'}</button>
      <button type="button" class="btn btn-ghost" onclick={() => (open = false)}>Batal</button>
    </div>
  </form>
{/if}

<div class="table-wrap mt-4">
  <table class="table">
    <thead><tr><th>Kode</th><th>Perusahaan</th><th>NPWP</th>{#if auth.iasOn}<th>IAS</th>{/if}<th></th></tr></thead>
    <tbody>
      {#each auth.companies as c (c.id)}
        <tr>
          <td class="font-semibold">{c.code || '—'}</td>
          <td><p class="font-medium">{c.name}</p>{#if c.legal_name}<p class="text-xs text-muted">{c.legal_name}</p>{/if}</td>
          <td>{c.npwp || '—'}</td>
          {#if auth.iasOn}<td class="whitespace-normal!">
            {#if c.ias_sync_pending}<span class="badge badge-warning">Menunggu IAS</span>{#if c.ias_sync_error}<p class="mt-1 max-w-80 text-xs text-muted">{c.ias_sync_error}</p>{/if}
            {:else if c.ias_linked}<span class="badge badge-success">Terhubung</span>
            {:else}<span class="badge badge-neutral">Tidak dihubungkan</span>{/if}
          </td>{/if}
          <td class="text-right">
            {#if auth.iasOn && c.can_edit && c.ias_sync_pending}<button class="btn btn-ghost" disabled={busy} onclick={() => resend(c)}>Kirim ulang</button>{/if}
            {#if c.can_edit}<button class="btn btn-ghost" onclick={() => show(c)}>Ubah</button>{/if}
            {#if c.id === auth.me?.company_id}<span class="badge badge-primary">Sedang dibuka</span>
            {:else}<button class="btn btn-ghost" onclick={() => enter(c)}>Buka</button>{/if}
          </td>
        </tr>
      {/each}
    </tbody>
  </table>
</div>
