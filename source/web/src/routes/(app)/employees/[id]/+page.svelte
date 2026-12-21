<script lang="ts">
  import { onMount } from 'svelte';
  import { page } from '$app/state';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';

  type Employee = { id: string; employee_no: string; name: string; ptkp_status?: string; gender?: string };
  type Doc = {
    id: string;
    doc_type: string;
    title: string;
    doc_number: string;
    issued_on: string | null;
    expires_on: string | null;
    notes: string;
    file_name: string;
    size_bytes: number;
    expired: boolean;
  };
  type Member = {
    id: string;
    name: string;
    relation: string;
    nik: string;
    birth_date: string | null;
    gender: string;
    is_dependent: boolean;
    bpjs_covered: boolean;
    notes: string;
  };
  type Family = {
    items: Member[];
    dependents: number;
    current_ptkp: string;
    suggested_ptkp: string;
    current_bpjs_family_extra: number;
    suggested_bpjs_family_extra: number;
  };

  const docTypes: Record<string, string> = {
    ktp: 'KTP',
    npwp: 'NPWP',
    kk: 'Kartu Keluarga',
    ijazah: 'Ijazah',
    kontrak: 'Kontrak',
    sertifikat: 'Sertifikat',
    bpjs: 'Kartu BPJS',
    lainnya: 'Lainnya'
  };
  const relations: Record<string, string> = {
    spouse: 'Pasangan',
    child: 'Anak',
    parent: 'Orang tua',
    sibling: 'Saudara',
    other: 'Lainnya'
  };

  const id = $derived(page.params.id ?? '');
  const canView = $derived(auth.can('employees', 'view'));
  const canEdit = $derived(auth.can('employees', 'edit'));

  let emp = $state<Employee | null>(null);
  let docs = $state<Doc[]>([]);
  let family = $state<Family | null>(null);
  let tab = $state<'docs' | 'family'>('docs');
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let message = $state('');

  const emptyDoc = { doc_type: 'ktp', title: '', doc_number: '', issued_on: '', expires_on: '', notes: '', file_name: '', content: '' };
  let docForm = $state({ ...emptyDoc });
  let editingDoc = $state<string | null>(null);
  const emptyMember = { name: '', relation: 'child', nik: '', birth_date: '', gender: '', is_dependent: true, bpjs_covered: true, notes: '' };
  let memberForm = $state({ ...emptyMember });
  let editingMember = $state<string | null>(null);

  function fail(err: unknown, fallback: string): string {
    let msg = err instanceof ApiError ? err.message : fallback;
    if (err instanceof ApiError && err.details?.fields) {
      msg += ' ' + Object.entries(err.details.fields as Record<string, string>).map(([k, v]) => `${k}: ${v}`).join('; ');
    }
    return msg;
  }

  function kb(n: number): string {
    return n >= 1024 * 1024 ? `${(n / 1024 / 1024).toFixed(1)} MB` : `${Math.max(1, Math.round(n / 1024))} KB`;
  }

  async function load() {
    loading = true;
    error = '';
    try {
      const [e, d, f] = await Promise.all([
        api<Employee>(`/api/v1/employees/${id}`),
        api<{ items: Doc[] }>(`/api/v1/employees/${id}/documents`),
        api<Family>(`/api/v1/employees/${id}/family`)
      ]);
      emp = e;
      docs = d.items;
      family = f;
    } catch (err) {
      error = fail(err, 'Gagal memuat data karyawan.');
    } finally {
      loading = false;
    }
  }

  async function run(fn: () => Promise<unknown>, ok: string, fallback: string) {
    busy = true;
    error = '';
    message = '';
    try {
      await fn();
      message = ok;
      await load();
    } catch (err) {
      error = fail(err, fallback);
    } finally {
      busy = false;
    }
  }

  function pickFile(ev: Event) {
    const file = (ev.currentTarget as HTMLInputElement).files?.[0];
    if (!file) return;
    if (file.size > 3 * 1024 * 1024) {
      error = 'Berkas maksimal 3 MB.';
      return;
    }
    const reader = new FileReader();
    reader.onload = () => {
      docForm.content = String(reader.result);
      docForm.file_name = file.name;
    };
    reader.readAsDataURL(file);
  }

  function saveDoc() {
    const path = editingDoc ? `/api/v1/employees/${id}/documents/${editingDoc}` : `/api/v1/employees/${id}/documents`;
    run(
      async () => {
        await api(path, { method: editingDoc ? 'PUT' : 'POST', body: JSON.stringify(docForm) });
        docForm = { ...emptyDoc };
        editingDoc = null;
      },
      'Dokumen disimpan.',
      'Gagal menyimpan dokumen.'
    );
  }

  function editDoc(d: Doc) {
    editingDoc = d.id;
    docForm = {
      doc_type: d.doc_type,
      title: d.title,
      doc_number: d.doc_number,
      issued_on: d.issued_on ?? '',
      expires_on: d.expires_on ?? '',
      notes: d.notes,
      file_name: '',
      content: ''
    };
  }

  async function openDoc(d: Doc) {
    try {
      const r = await api<{ file_name: string; content: string }>(`/api/v1/employees/${id}/documents/${d.id}/content`);
      const blob = await (await fetch(r.content)).blob();
      const a = document.createElement('a');
      a.href = URL.createObjectURL(blob);
      a.download = r.file_name;
      a.click();
      setTimeout(() => URL.revokeObjectURL(a.href), 10000);
    } catch (err) {
      error = fail(err, 'Gagal mengunduh dokumen.');
    }
  }

  function deleteDoc(d: Doc) {
    if (!confirm(`Hapus dokumen "${d.title}"?`)) return;
    run(() => api(`/api/v1/employees/${id}/documents/${d.id}`, { method: 'DELETE' }), 'Dokumen dihapus.', 'Gagal menghapus dokumen.');
  }

  function saveMember() {
    const path = editingMember ? `/api/v1/employees/${id}/family/${editingMember}` : `/api/v1/employees/${id}/family`;
    run(
      async () => {
        await api(path, { method: editingMember ? 'PUT' : 'POST', body: JSON.stringify(memberForm) });
        memberForm = { ...emptyMember };
        editingMember = null;
      },
      'Data keluarga disimpan.',
      'Gagal menyimpan data keluarga.'
    );
  }

  function editMember(m: Member) {
    editingMember = m.id;
    memberForm = { ...m, birth_date: m.birth_date ?? '' };
  }

  function deleteMember(m: Member) {
    if (!confirm(`Hapus ${m.name} dari data keluarga?`)) return;
    run(() => api(`/api/v1/employees/${id}/family/${m.id}`, { method: 'DELETE' }), 'Data keluarga dihapus.', 'Gagal menghapus.');
  }

  onMount(() => {
    if (canView) load();
    else loading = false;
  });
</script>

<div>
  <a href="/employees" class="text-xs font-semibold text-muted">← Karyawan</a>
  <h1 class="mt-1 text-2xl font-extrabold tracking-tight">{emp?.name ?? 'Karyawan'}</h1>
  {#if emp}<p class="mt-1 text-sm text-muted">No. {emp.employee_no} · PTKP {emp.ptkp_status || '—'}</p>{/if}
</div>

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else if !canView}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat data karyawan.</p>
{:else}
  {#if message}<p class="mt-4 text-sm text-success">{message}</p>{/if}
  {#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}

  <div class="mt-5 flex gap-2">
    <button class="btn {tab === 'docs' ? 'btn-primary' : 'btn-ghost'}" onclick={() => (tab = 'docs')}>Dokumen ({docs.length})</button>
    <button class="btn {tab === 'family' ? 'btn-primary' : 'btn-ghost'}" onclick={() => (tab = 'family')}>
      Keluarga & tanggungan ({family?.items.length ?? 0})
    </button>
  </div>

  {#if tab === 'docs'}
    {#if canEdit}
      <form class="card card-pad mt-5 grid gap-3 md:grid-cols-4" onsubmit={(e) => { e.preventDefault(); saveDoc(); }}>
        <p class="card-title md:col-span-4">{editingDoc ? 'Ubah dokumen' : 'Unggah dokumen'}</p>
        <div>
          <label class="label" for="d-type">Jenis</label>
          <select class="input" id="d-type" bind:value={docForm.doc_type}>
            {#each Object.entries(docTypes) as [k, v] (k)}<option value={k}>{v}</option>{/each}
          </select>
        </div>
        <div><label class="label" for="d-title">Judul</label><input class="input" id="d-title" bind:value={docForm.title} required /></div>
        <div><label class="label" for="d-no">Nomor dokumen</label><input class="input" id="d-no" bind:value={docForm.doc_number} /></div>
        <div>
          <label class="label" for="d-file">Berkas (gambar/PDF, maks 3 MB){editingDoc ? ' — kosong = tetap' : ''}</label>
          <input class="input" id="d-file" type="file" accept="image/*,application/pdf" onchange={pickFile} required={!editingDoc} />
        </div>
        <div><label class="label" for="d-issued">Tanggal terbit</label><input class="input" id="d-issued" type="date" bind:value={docForm.issued_on} /></div>
        <div><label class="label" for="d-exp">Berlaku sampai</label><input class="input" id="d-exp" type="date" bind:value={docForm.expires_on} /></div>
        <div class="md:col-span-2"><label class="label" for="d-notes">Catatan</label><input class="input" id="d-notes" bind:value={docForm.notes} /></div>
        <div class="flex gap-2 md:col-span-4">
          <button class="btn btn-primary" disabled={busy}>Simpan dokumen</button>
          {#if editingDoc}<button type="button" class="btn btn-ghost" onclick={() => { editingDoc = null; docForm = { ...emptyDoc }; }}>Batal</button>{/if}
        </div>
      </form>
    {/if}
    <div class="table-wrap mt-5">
      <table class="table">
        <thead><tr><th>Jenis</th><th>Judul</th><th>Nomor</th><th>Terbit</th><th>Berlaku s.d.</th><th>Berkas</th><th></th></tr></thead>
        <tbody>
          {#each docs as d (d.id)}
            <tr>
              <td>{docTypes[d.doc_type] ?? d.doc_type}</td>
              <td class="font-medium">{d.title}{#if d.notes}<p class="text-xs text-muted">{d.notes}</p>{/if}</td>
              <td class="font-mono text-xs">{d.doc_number || '—'}</td>
              <td>{d.issued_on ?? '—'}</td>
              <td>
                {d.expires_on ?? 'Seumur hidup'}
                {#if d.expired}<span class="badge badge-danger ml-1">Kedaluwarsa</span>{/if}
              </td>
              <td><button class="btn btn-ghost px-2 py-1 text-xs" onclick={() => openDoc(d)}>{d.file_name}</button> <span class="text-xs text-muted">{kb(d.size_bytes)}</span></td>
              <td class="whitespace-nowrap">
                {#if canEdit}
                  <button class="btn btn-ghost px-2 py-1 text-xs" onclick={() => editDoc(d)}>Ubah</button>
                  <button class="btn btn-ghost px-2 py-1 text-xs text-danger" onclick={() => deleteDoc(d)}>Hapus</button>
                {/if}
              </td>
            </tr>
          {:else}
            <tr><td colspan="7" class="text-center text-muted">Belum ada dokumen.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else if family}
    <div class="card card-pad mt-5 grid gap-3 text-sm md:grid-cols-3">
      <div><p class="text-xs text-muted">Tanggungan (selain pasangan)</p><p class="text-lg font-bold">{family.dependents}</p></div>
      <div>
        <p class="text-xs text-muted">PTKP tercatat / saran</p>
        <p class="text-lg font-bold">
          {family.current_ptkp || '—'} / {family.suggested_ptkp}
          {#if family.current_ptkp && family.current_ptkp !== family.suggested_ptkp}<span class="badge badge-warning ml-1">Beda</span>{/if}
        </p>
      </div>
      <div>
        <p class="text-xs text-muted">Peserta tambahan BPJS Kes tercatat / saran</p>
        <p class="text-lg font-bold">
          {family.current_bpjs_family_extra} / {family.suggested_bpjs_family_extra}
          {#if family.current_bpjs_family_extra !== family.suggested_bpjs_family_extra}<span class="badge badge-warning ml-1">Beda</span>{/if}
        </p>
      </div>
      <p class="text-xs text-muted md:col-span-3">
        Saran hanya informasi. Payroll tetap memakai status PTKP di data karyawan dan jumlah keluarga tambahan di Gaji Karyawan; ubah di sana bila perlu.
      </p>
    </div>
    {#if canEdit}
      <form class="card card-pad mt-5 grid gap-3 md:grid-cols-4" onsubmit={(e) => { e.preventDefault(); saveMember(); }}>
        <p class="card-title md:col-span-4">{editingMember ? 'Ubah anggota keluarga' : 'Tambah anggota keluarga'}</p>
        <div><label class="label" for="m-name">Nama</label><input class="input" id="m-name" bind:value={memberForm.name} required /></div>
        <div>
          <label class="label" for="m-rel">Hubungan</label>
          <select class="input" id="m-rel" bind:value={memberForm.relation}>
            {#each Object.entries(relations) as [k, v] (k)}<option value={k}>{v}</option>{/each}
          </select>
        </div>
        <div><label class="label" for="m-nik">NIK</label><input class="input" id="m-nik" bind:value={memberForm.nik} maxlength="16" /></div>
        <div><label class="label" for="m-birth">Tanggal lahir</label><input class="input" id="m-birth" type="date" bind:value={memberForm.birth_date} /></div>
        <div>
          <label class="label" for="m-gender">Jenis kelamin</label>
          <select class="input" id="m-gender" bind:value={memberForm.gender}>
            <option value="">Pilih…</option><option value="male">Laki-laki</option><option value="female">Perempuan</option>
          </select>
        </div>
        <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={memberForm.is_dependent} /> Tanggungan (PTKP)</label>
        <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={memberForm.bpjs_covered} /> Ditanggung BPJS Kesehatan</label>
        <div><label class="label" for="m-notes">Catatan</label><input class="input" id="m-notes" bind:value={memberForm.notes} /></div>
        <div class="flex gap-2 md:col-span-4">
          <button class="btn btn-primary" disabled={busy}>Simpan</button>
          {#if editingMember}<button type="button" class="btn btn-ghost" onclick={() => { editingMember = null; memberForm = { ...emptyMember }; }}>Batal</button>{/if}
        </div>
      </form>
    {/if}
    <div class="table-wrap mt-5">
      <table class="table">
        <thead><tr><th>Nama</th><th>Hubungan</th><th>NIK</th><th>Tgl lahir</th><th>Tanggungan</th><th>BPJS Kes</th><th></th></tr></thead>
        <tbody>
          {#each family.items as m (m.id)}
            <tr>
              <td class="font-medium">{m.name}</td>
              <td>{relations[m.relation] ?? m.relation}</td>
              <td class="font-mono text-xs">{m.nik || '—'}</td>
              <td>{m.birth_date ?? '—'}</td>
              <td>{m.is_dependent ? 'Ya' : '—'}</td>
              <td>{m.bpjs_covered ? 'Ya' : '—'}</td>
              <td class="whitespace-nowrap">
                {#if canEdit}
                  <button class="btn btn-ghost px-2 py-1 text-xs" onclick={() => editMember(m)}>Ubah</button>
                  <button class="btn btn-ghost px-2 py-1 text-xs text-danger" onclick={() => deleteMember(m)}>Hapus</button>
                {/if}
              </td>
            </tr>
          {:else}
            <tr><td colspan="7" class="text-center text-muted">Belum ada data keluarga.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
{/if}
