<script lang="ts">
  import { ask } from '#lib/alerts.svelte.ts';
  import { onMount } from 'svelte';
  import { page } from '$app/state';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';

  type Employee = Record<string, unknown> & { id: string; employee_no: string; name: string; status: string; ptkp_status?: string; gender?: string };
  type Item = { id: string; name: string; is_active?: boolean };
  type LoginInfo = { account_id: string | null; username: string; email: string; role: string };

  // Field yang dikirim ulang ke PUT /employees/{id} (rekening ikut agar tidak terhapus).
  const profileKeys = [
    'employee_no', 'nik', 'name', 'email', 'phone', 'address', 'birth_place', 'birth_date', 'gender', 'marital_status', 'ptkp_status',
    'npwp', 'bpjs_kesehatan', 'bpjs_ketenagakerjaan', 'bank_name', 'bank_account_no', 'bank_account_name',
    'branch_id', 'department_id', 'position_id', 'shift_id', 'supervisor_id', 'employment_status', 'join_date', 'end_date', 'status'
  ] as const;
  const refKeys = ['branch_id', 'department_id', 'position_id', 'shift_id', 'supervisor_id'];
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
  type FieldValue = {
    id: string;
    key: string;
    label: string;
    field_type: string;
    options: string[];
    required: boolean;
    sort_order: number;
    value: string;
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
  let fields = $state<FieldValue[]>([]);
  let fieldValues = $state<Record<string, string>>({});
  let tab = $state<'profile' | 'login' | 'docs' | 'family' | 'fields'>('profile');
  let profile = $state<Record<string, string>>({});
  let branches = $state<Item[]>([]);
  let departments = $state<Item[]>([]);
  let positions = $state<Item[]>([]);
  let shifts = $state<Item[]>([]);
  let people = $state<Item[]>([]);
  let login = $state<LoginInfo | null>(null);
  let loginForm = $state({ username: '', password: '' });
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
      const [e, d, f, cf] = await Promise.all([
        api<Employee>(`/api/v1/employees/${id}`),
        api<{ items: Doc[] }>(`/api/v1/employees/${id}/documents`),
        api<Family>(`/api/v1/employees/${id}/family`),
        api<{ items: FieldValue[] }>(`/api/v1/employees/${id}/fields`)
      ]);
      emp = e;
      const p: Record<string, string> = {};
      for (const k of profileKeys) p[k] = (e[k] as string | null | undefined) ?? '';
      profile = p;
      docs = d.items;
      family = f;
      fields = cf.items;
      const next: Record<string, string> = {};
      for (const item of cf.items) next[item.id] = item.value ?? '';
      fieldValues = next;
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

  async function deleteDoc(d: Doc) {
    if (!(await ask(`Hapus dokumen "${d.title}"?`))) return;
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

  async function loadRefs() {
    try {
      const [b, d, p, s, e, l] = await Promise.all([
        api<{ items: Item[] }>('/api/v1/branches'),
        api<{ items: Item[] }>('/api/v1/departments'),
        api<{ items: Item[] }>('/api/v1/positions'),
        api<{ items: Item[] }>('/api/v1/shifts'),
        // shortcut: atasan dipilih dari 200 karyawan aktif pertama; ganti ke pencarian bila karyawan > 200.
        api<{ items: Item[] }>('/api/v1/employees?status=active&limit=200'),
        api<LoginInfo>(`/api/v1/employees/${id}/login`)
      ]);
      branches = b.items;
      departments = d.items;
      positions = p.items;
      shifts = s.items;
      people = e.items.filter((x) => x.id !== id);
      login = l;
      loginForm = { username: l.username, password: '' };
    } catch {
      /* referensi opsional; form tetap bisa dipakai */
    }
  }

  function saveProfile() {
    run(
      async () => {
        const body: Record<string, string | null> = { ...profile };
        for (const k of refKeys) body[k] = profile[k] || null;
        await api(`/api/v1/employees/${id}`, { method: 'PUT', body: JSON.stringify(body) });
      },
      'Data karyawan disimpan.',
      'Gagal menyimpan data karyawan.'
    );
  }

  function saveLogin() {
    run(
      async () => {
        login = await api<LoginInfo>(`/api/v1/employees/${id}/login`, { method: 'PUT', body: JSON.stringify(loginForm) });
        loginForm = { username: login.username, password: '' };
      },
      'Akun login disimpan. Karyawan bisa masuk ke aplikasi mobile dengan username dan kata sandi ini.',
      'Gagal menyimpan akun login.'
    );
  }

  function saveFields() {
    run(
      async () => {
        await api(`/api/v1/employees/${id}/fields`, { method: 'PUT', body: JSON.stringify({ values: fieldValues }) });
      },
      'Data khusus disimpan.',
      'Gagal menyimpan data khusus.'
    );
  }

  function editMember(m: Member) {
    editingMember = m.id;
    memberForm = { ...m, birth_date: m.birth_date ?? '' };
  }

  async function deleteMember(m: Member) {
    if (!(await ask(`Hapus ${m.name} dari data keluarga?`))) return;
    run(() => api(`/api/v1/employees/${id}/family/${m.id}`, { method: 'DELETE' }), 'Data keluarga dihapus.', 'Gagal menghapus.');
  }

  onMount(() => {
    if (canView) {
      load();
      loadRefs();
    }
    else loading = false;
  });
</script>

<div>
  <a href="/employees" class="text-xs font-semibold text-muted">← Karyawan</a>
  <h1 class="text-2xl font-semibold">{emp?.name ?? 'Karyawan'}</h1>
  {#if emp}<p class="mt-1 text-sm text-muted">No. {emp.employee_no} · PTKP {emp.ptkp_status || '—'}</p>{/if}
</div>

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else if !canView}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat data karyawan.</p>
{:else}
  {#if message}<p class="mt-4 text-sm text-success">{message}</p>{/if}
  {#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}

  <div class="mt-5 tabs-bar">
    <button class="tab {tab === 'profile' ? 'active' : ''}" onclick={() => (tab = 'profile')}>Data karyawan</button>
    <button class="tab {tab === 'login' ? 'active' : ''}" onclick={() => (tab = 'login')}>Akun login</button>
    <button class="tab {tab === 'docs' ? 'active' : ''}" onclick={() => (tab = 'docs')}>Dokumen ({docs.length})</button>
    <button class="tab {tab === 'family' ? 'active' : ''}" onclick={() => (tab = 'family')}>
      Keluarga & tanggungan ({family?.items.length ?? 0})
    </button>
    <button class="tab {tab === 'fields' ? 'active' : ''}" onclick={() => (tab = 'fields')}>
      Data khusus ({fields.length})
    </button>
  </div>

  {#if tab === 'profile'}
    <form class="card card-pad mt-5 grid gap-3 md:grid-cols-3" onsubmit={(e) => { e.preventDefault(); saveProfile(); }}>
      <p class="card-title md:col-span-3">Data pribadi & kepegawaian</p>
      <fieldset class="contents" disabled={!canEdit}>
        <div><label class="label" for="p-no">Nomor karyawan</label><input class="input" id="p-no" bind:value={profile.employee_no} required /></div>
        <div><label class="label" for="p-name">Nama lengkap</label><input class="input" id="p-name" bind:value={profile.name} required /></div>
        <div><label class="label" for="p-nik">NIK</label><input class="input" id="p-nik" bind:value={profile.nik} maxlength="32" /></div>
        <div><label class="label" for="p-email">Email</label><input class="input" id="p-email" type="email" bind:value={profile.email} /></div>
        <div><label class="label" for="p-phone">Telepon</label><input class="input" id="p-phone" bind:value={profile.phone} /></div>
        <div><label class="label" for="p-bplace">Tempat lahir</label><input class="input" id="p-bplace" bind:value={profile.birth_place} /></div>
        <div><label class="label" for="p-bdate">Tanggal lahir</label><input class="input" id="p-bdate" type="date" bind:value={profile.birth_date} /></div>
        <div>
          <label class="label" for="p-gender">Jenis kelamin</label>
          <select class="input" id="p-gender" bind:value={profile.gender}>
            <option value="">Pilih…</option><option value="male">Laki-laki</option><option value="female">Perempuan</option>
          </select>
        </div>
        <div><label class="label" for="p-marital">Status perkawinan</label><input class="input" id="p-marital" bind:value={profile.marital_status} placeholder="Kawin / Belum kawin" /></div>
        <div class="md:col-span-3"><label class="label" for="p-addr">Alamat</label><input class="input" id="p-addr" bind:value={profile.address} /></div>
        <div><label class="label" for="p-ptkp">Status PTKP</label><input class="input" id="p-ptkp" bind:value={profile.ptkp_status} placeholder="TK/0" /></div>
        <div><label class="label" for="p-npwp">NPWP</label><input class="input" id="p-npwp" bind:value={profile.npwp} /></div>
        <div><label class="label" for="p-kes">No. BPJS Kesehatan</label><input class="input" id="p-kes" bind:value={profile.bpjs_kesehatan} /></div>
        <div><label class="label" for="p-tk">No. BPJS Ketenagakerjaan</label><input class="input" id="p-tk" bind:value={profile.bpjs_ketenagakerjaan} /></div>
        <div>
          <label class="label" for="p-branch">Cabang</label>
          <select class="input" id="p-branch" bind:value={profile.branch_id}>
            <option value="">—</option>{#each branches.filter((x) => x.is_active || x.id === profile.branch_id) as x (x.id)}<option value={x.id}>{x.name}</option>{/each}
          </select>
        </div>
        <div>
          <label class="label" for="p-dept">Departemen</label>
          <select class="input" id="p-dept" bind:value={profile.department_id}>
            <option value="">—</option>{#each departments.filter((x) => x.is_active || x.id === profile.department_id) as x (x.id)}<option value={x.id}>{x.name}</option>{/each}
          </select>
        </div>
        <div>
          <label class="label" for="p-pos">Jabatan</label>
          <select class="input" id="p-pos" bind:value={profile.position_id}>
            <option value="">—</option>{#each positions.filter((x) => x.is_active || x.id === profile.position_id) as x (x.id)}<option value={x.id}>{x.name}</option>{/each}
          </select>
        </div>
        <div>
          <label class="label" for="p-shift">Shift</label>
          <select class="input" id="p-shift" bind:value={profile.shift_id}>
            <option value="">—</option>{#each shifts.filter((x) => x.is_active || x.id === profile.shift_id) as x (x.id)}<option value={x.id}>{x.name}</option>{/each}
          </select>
        </div>
        <div>
          <label class="label" for="p-sup">Atasan langsung</label>
          <select class="input" id="p-sup" bind:value={profile.supervisor_id}>
            <option value="">—</option>{#each people as x (x.id)}<option value={x.id}>{x.name}</option>{/each}
          </select>
        </div>
        <div>
          <label class="label" for="p-estatus">Status kepegawaian</label>
          <select class="input" id="p-estatus" bind:value={profile.employment_status}>
            <option value="permanent">Tetap</option><option value="contract">Kontrak</option><option value="intern">Magang</option><option value="daily">Harian</option>
          </select>
        </div>
        <div><label class="label" for="p-join">Tanggal bergabung</label><input class="input" id="p-join" type="date" bind:value={profile.join_date} required /></div>
        <div><label class="label" for="p-end">Tanggal berakhir</label><input class="input" id="p-end" type="date" bind:value={profile.end_date} /></div>
      </fieldset>
      <p class="text-xs text-muted md:col-span-3">
        Untuk promosi/mutasi yang perlu dicatat di riwayat jabatan, pakai tombol "Riwayat jabatan" di daftar karyawan. Rekening & pajak punya tombol tersendiri di daftar karyawan.
      </p>
      {#if canEdit}<div class="md:col-span-3"><button class="btn btn-primary" disabled={busy}>Simpan data karyawan</button></div>{/if}
    </form>
  {:else if tab === 'login'}
    <form class="card card-pad mt-5 grid max-w-2xl gap-3 md:grid-cols-2" onsubmit={(e) => { e.preventDefault(); saveLogin(); }}>
      <div class="md:col-span-2">
        <p class="card-title">Akun login aplikasi</p>
        <p class="text-xs text-muted">
          {#if login?.account_id}
            Sudah punya akun{login.role ? ` (peran ${login.role === 'owner' ? 'Administrator' : login.role})` : ''}{login.email ? ` · ${login.email}` : ''}.
            Kosongkan kata sandi bila tidak diganti; mengganti kata sandi mencabut sesi yang aktif.
          {:else}
            Belum punya akun. Buat username dan kata sandi di sini, tanpa email. Akun baru berperan <b>employee</b>; ubah peran di menu Anggota bila perlu.
          {/if}
        </p>
      </div>
      <fieldset class="contents" disabled={!canEdit || emp?.status !== 'active'}>
        <div>
          <label class="label" for="l-user">Username</label>
          <input class="input" id="l-user" bind:value={loginForm.username} placeholder="mis. budi.s" autocomplete="off" required={!login?.account_id} />
          <p class="mt-1 text-xs text-muted">3–50 karakter: huruf kecil, angka, titik, minus, garis bawah.</p>
        </div>
        <div>
          <label class="label" for="l-pass">Kata sandi{login?.account_id ? ' baru' : ''}</label>
          <input class="input" id="l-pass" type="password" minlength="8" autocomplete="new-password" bind:value={loginForm.password} required={!login?.account_id} />
        </div>
      </fieldset>
      {#if emp?.status !== 'active'}<p class="text-sm text-muted md:col-span-2">Karyawan nonaktif tidak bisa dibuatkan akun.</p>{/if}
      {#if canEdit && emp?.status === 'active'}
        <div class="md:col-span-2"><button class="btn btn-primary" disabled={busy}>{login?.account_id ? 'Simpan perubahan' : 'Buat akun login'}</button></div>
      {/if}
    </form>
  {:else if tab === 'docs'}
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
  {:else if tab === 'fields'}
    {#if fields.length === 0}
      <p class="card card-pad mt-5 text-sm text-muted">
        Belum ada field khusus untuk perusahaan ini. Atur di menu <a class="font-semibold hover:underline" href="/settings/fields">Field Karyawan</a>.
      </p>
    {:else}
      <form class="card card-pad mt-5 grid gap-3 md:grid-cols-3" onsubmit={(e) => { e.preventDefault(); saveFields(); }}>
        <p class="card-title md:col-span-3">Data khusus perusahaan</p>
        {#each fields as f (f.id)}
          <div>
            <label class="label" for={`cf-${f.id}`}>{f.label}{f.required ? ' *' : ''}</label>
            {#if f.field_type === 'select'}
              <select class="input" id={`cf-${f.id}`} bind:value={fieldValues[f.id]} disabled={!canEdit}>
                <option value="">Pilih…</option>
                {#each f.options as o (o)}<option value={o}>{o}</option>{/each}
              </select>
            {:else if f.field_type === 'date'}
              <input class="input" id={`cf-${f.id}`} type="date" bind:value={fieldValues[f.id]} disabled={!canEdit} />
            {:else if f.field_type === 'number'}
              <input class="input" id={`cf-${f.id}`} type="number" step="any" bind:value={fieldValues[f.id]} disabled={!canEdit} />
            {:else if f.field_type === 'file'}
              <select class="input" id={`cf-${f.id}`} bind:value={fieldValues[f.id]} disabled={!canEdit}>
                <option value="">— Tanpa dokumen —</option>
                {#each docs as d (d.id)}<option value={d.id}>{docTypes[d.doc_type] ?? d.doc_type} — {d.title}</option>{/each}
              </select>
              <p class="mt-1 text-xs text-muted">Pilih dari dokumen karyawan (tab Dokumen).</p>
            {:else}
              <input class="input" id={`cf-${f.id}`} type="text" maxlength="500" bind:value={fieldValues[f.id]} disabled={!canEdit} />
            {/if}
          </div>
        {/each}
        {#if canEdit}
          <div class="md:col-span-3"><button class="btn btn-primary" disabled={busy}>Simpan data khusus</button></div>
        {/if}
      </form>
    {/if}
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
