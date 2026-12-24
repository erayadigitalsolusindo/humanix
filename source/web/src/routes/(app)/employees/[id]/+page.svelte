<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { act, errText } from '#lib/act';
  import { ask, askText, notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import ContractsPanel from '#lib/ContractsPanel.svelte';
  import EmployeeAccess from '#lib/EmployeeAccess.svelte';
  import EmployeeCareer from '#lib/EmployeeCareer.svelte';
  import EmployeeLogin from '#lib/EmployeeLogin.svelte';
  import FilePick from '#lib/FilePick.svelte';
  import { employmentLabels, fmtDate, initials, tenure } from '#lib/employee';

  type Item = { id: string; name: string; is_active?: boolean };
  type Ref = 'branches' | 'departments' | 'positions' | 'shifts' | 'people';
  type Employee = Record<string, unknown> & {
    id: string; employee_no: string; name: string; email?: string; phone?: string; status: string; employment_status: string; join_date: string; end_date?: string;
    branch_id: string | null; department_id: string | null; position_id: string | null; shift_id: string | null; supervisor_id: string | null;
    department_name?: string; position_name?: string; branch_name?: string; shift_name?: string;
    tax_residency: string; pph26_rate: number; pph21_dtp: boolean; work_anywhere: boolean; device_bound_at?: string | null; ptkp_status?: string;
  };
  // Isian profil: dipakai untuk tampilan baca, form ubah, dan body PUT /employees/{id}.
  type Field = { k: string; label: string; type?: string; required?: boolean; wide?: boolean; placeholder?: string; max?: number; options?: Record<string, string>; ref?: Ref };
  const sections: { title: string; hint: string; fields: Field[] }[] = [
    { title: 'Data pribadi', hint: 'Identitas dan kontak karyawan.', fields: [
      { k: 'name', label: 'Nama lengkap', required: true }, { k: 'nik', label: 'NIK', max: 32 }, { k: 'gender', label: 'Jenis kelamin', options: { male: 'Laki-laki', female: 'Perempuan' } },
      { k: 'birth_place', label: 'Tempat lahir' }, { k: 'birth_date', label: 'Tanggal lahir', type: 'date' }, { k: 'marital_status', label: 'Status perkawinan', placeholder: 'Kawin / Belum kawin' },
      { k: 'email', label: 'Email', type: 'email' }, { k: 'phone', label: 'Telepon' }, { k: 'address', label: 'Alamat', wide: true }
    ] },
    { title: 'Kepegawaian', hint: 'Untuk promosi atau mutasi yang perlu tercatat, pakai tab Karier & kontrak.', fields: [
      { k: 'employee_no', label: 'Nomor karyawan', required: true }, { k: 'employment_status', label: 'Status kepegawaian', options: employmentLabels, required: true }, { k: 'position_id', label: 'Jabatan', ref: 'positions' },
      { k: 'department_id', label: 'Departemen', ref: 'departments' }, { k: 'branch_id', label: 'Cabang', ref: 'branches' }, { k: 'supervisor_id', label: 'Atasan langsung', ref: 'people' },
      { k: 'shift_id', label: 'Shift', ref: 'shifts' }, { k: 'join_date', label: 'Tanggal bergabung', type: 'date', required: true }, { k: 'end_date', label: 'Tanggal berakhir', type: 'date' }
    ] },
    { title: 'Pajak & BPJS', hint: 'Dipakai saat menghitung payroll.', fields: [
      { k: 'npwp', label: 'NPWP' }, { k: 'ptkp_status', label: 'Status PTKP', placeholder: 'TK/0' }, { k: 'bpjs_kesehatan', label: 'No. BPJS Kesehatan' }, { k: 'bpjs_ketenagakerjaan', label: 'No. BPJS Ketenagakerjaan' }
    ] },
    { title: 'Rekening gaji', hint: 'Dipakai untuk ekspor transfer gaji.', fields: [
      { k: 'bank_name', label: 'Nama bank', placeholder: 'BCA / BRI / Mandiri' }, { k: 'bank_account_no', label: 'Nomor rekening' }, { k: 'bank_account_name', label: 'Nama pemilik rekening' }
    ] }
  ];
  const fieldList = sections.flatMap((s) => s.fields);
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
  let tab = $state<'profile' | 'login' | 'career' | 'docs' | 'family' | 'fields'>('profile');
  let editing = $state(false);
  let docOpen = $state(false);
  let memberOpen = $state(false);
  let profile = $state<Record<string, string>>({});
  let tax = $state({ tax_residency: 'resident', pph26_rate: 20, pph21_dtp: false });
  let refs = $state<Record<Ref, Item[]>>({ branches: [], departments: [], positions: [], shifts: [], people: [] });
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  const canDelete = $derived(auth.can('employees', 'delete'));

  const emptyDoc = { doc_type: 'ktp', title: '', doc_number: '', issued_on: '', expires_on: '', notes: '', file_name: '', content: '' };
  let docForm = $state({ ...emptyDoc });
  let editingDoc = $state<string | null>(null);
  const emptyMember = { name: '', relation: 'child', nik: '', birth_date: '', gender: '', is_dependent: true, bpjs_covered: true, notes: '' };
  let memberForm = $state({ ...emptyMember });
  let editingMember = $state<string | null>(null);

  function kb(n: number): string {
    return n >= 1024 * 1024 ? `${(n / 1024 / 1024).toFixed(1)} MB` : `${Math.max(1, Math.round(n / 1024))} KB`;
  }

  async function load() {
    error = '';
    try {
      const [e, d, f, cf] = await Promise.all([
        api<Employee>(`/api/v1/employees/${id}`),
        api<{ items: Doc[] }>(`/api/v1/employees/${id}/documents`),
        api<Family>(`/api/v1/employees/${id}/family`),
        api<{ items: FieldValue[] }>(`/api/v1/employees/${id}/fields`)
      ]);
      emp = e;
      if (!editing) resetProfile();
      docs = d.items;
      family = f;
      fields = cf.items;
      const next: Record<string, string> = {};
      for (const item of cf.items) next[item.id] = item.value ?? '';
      fieldValues = next;
    } catch (err) {
      error = errText(err, 'Gagal memuat data karyawan.');
    } finally {
      loading = false;
    }
  }

  function resetProfile() {
    if (!emp) return;
    profile = Object.fromEntries(fieldList.map((f) => [f.k, (emp![f.k] as string | null | undefined) ?? '']));
    tax = { tax_residency: emp.tax_residency || 'resident', pph26_rate: emp.pph26_rate, pph21_dtp: emp.pph21_dtp };
  }

  async function run(fn: () => Promise<unknown>, ok: string, fallback: string) {
    busy = true;
    if (await act(fn, ok, fallback)) await load();
    busy = false;
  }

  function pickFile(ev: Event & { currentTarget: HTMLInputElement }) {
    const file = ev.currentTarget.files?.[0];
    if (!file) return;
    if (file.size > 3 * 1024 * 1024) {
      ev.currentTarget.value = '';
      docForm.content = docForm.file_name = '';
      notify('danger', 'Berkas maksimal 3 MB.');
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
        docOpen = false;
      },
      'Dokumen disimpan.',
      'Gagal menyimpan dokumen.'
    );
  }

  function editDoc(d: Doc) {
    editingDoc = d.id;
    docOpen = true;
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
      notify('danger', errText(err, 'Gagal mengunduh dokumen.'));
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
        memberOpen = false;
      },
      'Data keluarga disimpan.',
      'Gagal menyimpan data keluarga.'
    );
  }

  // Referensi opsional: tiap daftar yang gagal dimuat dibiarkan kosong.
  async function loadRefs() {
    const get = (path: string) => api<{ items: Item[] }>(`/api/v1/${path}`).then((r) => r.items).catch(() => []);
    const [branches, departments, positions, shifts, people] = await Promise.all([
      get('branches'), get('departments'), get('positions'), get('shifts'),
      // shortcut: atasan dipilih dari 200 karyawan aktif pertama; ganti ke pencarian bila karyawan > 200.
      get('employees?status=active&limit=200')
    ]);
    refs = { branches, departments, positions, shifts, people: people.filter((x) => x.id !== id) };
    await loadSupervisor();
  }

  // Atasan yang nonaktif atau di luar 200 pertama tetap harus tampil namanya.
  async function loadSupervisor() {
    const sup = emp?.supervisor_id;
    if (!sup || refs.people.some((x) => x.id === sup)) return;
    const s = await api<Employee>(`/api/v1/employees/${sup}`).catch(() => null);
    if (s) refs.people = [...refs.people, { id: s.id, name: s.name }];
  }

  const refName = (ref: Ref, v: string | null) => refs[ref].find((x) => x.id === v)?.name ?? '';
  function display(f: Field): string {
    const v = String(emp?.[f.k] ?? '');
    if (f.ref) return refName(f.ref, v) || (f.k === 'supervisor_id' ? '' : String(emp?.[f.k.replace('_id', '_name')] ?? ''));
    if (f.options) return f.options[v] ?? v;
    return f.type === 'date' && v ? fmtDate(v) : v;
  }

  function saveProfile() {
    run(
      async () => {
        const body: Record<string, string | null> = { ...profile, status: emp!.status };
        for (const f of fieldList) if (f.ref) body[f.k] = profile[f.k] || null;
        await api(`/api/v1/employees/${id}`, { method: 'PUT', body: JSON.stringify(body) });
        if (tax.tax_residency !== emp!.tax_residency || Number(tax.pph26_rate) !== emp!.pph26_rate || tax.pph21_dtp !== emp!.pph21_dtp) {
          await api(`/api/v1/employees/${id}/tax`, { method: 'PUT', body: JSON.stringify({ ...tax, pph26_rate: Number(tax.pph26_rate) }) });
        }
        editing = false;
      },
      'Data karyawan disimpan.',
      'Gagal menyimpan data karyawan.'
    );
  }

  async function setStatus() {
    if (!emp) return;
    const off = emp.status === 'active';
    if (!(await ask(off
      ? `Nonaktifkan ${emp.name}? Semua datanya tetap tersimpan. Data wajah${auth.iasOn ? ', ikatan perangkat, dan akses IAS' : ' dan ikatan perangkat'} dicabut.`
      : `Aktifkan kembali ${emp.name}? ${auth.iasOn ? 'Akses IAS dan data' : 'Data'} wajah harus diberikan ulang.`))) return;
    run(
      () => (off ? api(`/api/v1/employees/${id}`, { method: 'DELETE' }) : api(`/api/v1/employees/${id}/activate`, { method: 'POST' })),
      `${emp.name} ${off ? 'dinonaktifkan' : 'diaktifkan kembali'}.`,
      'Gagal mengubah status karyawan.'
    );
  }

  async function purge() {
    if (!emp) return;
    const { name, employee_no } = emp;
    busy = true;
    try {
      const x = await api<{ final_payslips: number; cash_advance_remaining: number; assets: number; subordinates: number }>(`/api/v1/employees/${id}/permanent`);
      const notes = [
        x.final_payslips > 0 && `- ${x.final_payslips} slip gaji final: slip dan bukti potong 1721-A1 tidak bisa dibuka lagi; angkanya tetap di payroll tanpa nama.`,
        x.cash_advance_remaining > 0 && `- Sisa kasbon Rp${x.cash_advance_remaining.toLocaleString('id-ID')} ikut terhapus.`,
        x.assets > 0 && `- ${x.assets} aset yang masih dipegang menjadi tersedia.`,
        x.subordinates > 0 && `- ${x.subordinates} bawahan menjadi tanpa atasan langsung.`
      ].filter(Boolean);
      const typed = await askText(
        `HAPUS PERMANEN ${name}\n\nPresensi, cuti, gaji, dokumen, ${auth.iasOn ? 'akun login, dan akses IAS' : 'dan akun login'} dihapus dan tidak bisa dikembalikan.\n${notes.join('\n')}\n\nKetik nomor karyawan ${employee_no} untuk melanjutkan.`,
        'Nomor karyawan',
        { kind: 'danger' }
      );
      if (typed === null) return;
      if (typed.trim() !== employee_no) {
        notify('warning', 'Nomor karyawan tidak cocok. Tidak ada yang dihapus.');
        return;
      }
      await api(`/api/v1/employees/${id}/permanent`, { method: 'DELETE' });
      notify('success', `${name} dihapus permanen.`);
      await goto('/employees');
    } catch (err) {
      notify('danger', errText(err, 'Gagal menghapus karyawan.'), undefined, 10000);
      await load(); // bisa jadi sudah nonaktif walau belum terhapus (IAS tidak menjawab)
    } finally {
      busy = false;
    }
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
    memberOpen = true;
    memberForm = { ...m, birth_date: m.birth_date ?? '' };
  }

  async function deleteMember(m: Member) {
    if (!(await ask(`Hapus ${m.name} dari data keluarga?`))) return;
    run(() => api(`/api/v1/employees/${id}/family/${m.id}`, { method: 'DELETE' }), 'Data keluarga dihapus.', 'Gagal menghapus.');
  }

  onMount(() => {
    if (canView) {
      load().then(loadRefs);
    }
    else loading = false;
  });
</script>

{#snippet fact(icon: string, label: string, value: string | undefined)}
  <div class="flex min-w-0 items-center gap-2" title={label}>
    <i class="icon-{icon} text-slate-400" aria-hidden="true"></i><span class="sr-only">{label}:</span><span class="truncate {value ? '' : 'text-slate-400'}">{value || `${label} belum diisi`}</span>
  </div>
{/snippet}

{#snippet tabBtn(key: typeof tab, icon: string, label: string, count = 0)}
  <button data-noicon class="tab {tab === key ? 'active' : ''}" onclick={() => (tab = key)}><i class="icon-{icon}" aria-hidden="true"></i>{label}{#if count}<span class="badge badge-neutral">{count}</span>{/if}</button>
{/snippet}

<a href="/employees" class="inline-flex items-center gap-1 text-xs font-semibold text-muted hover:underline"><i class="icon-chevron-left" aria-hidden="true"></i>Karyawan</a>

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else if !canView}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat data karyawan.</p>
{:else}
  {#if error}<p class="mt-3 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger" role="alert">{error}</p>{/if}
  {#if emp}
  <section class="card card-pad mt-2">
    <div class="flex flex-wrap items-start gap-4">
      <span class="avatar !h-14 !w-14 !text-lg">{initials(emp.name)}</span>
      <div class="min-w-0 flex-1">
        <div class="flex flex-wrap items-center gap-2">
          <h1 class="text-xl font-semibold !normal-case before:!hidden">{emp.name}</h1>
          <span class="badge {emp.status === 'active' ? 'badge-success' : 'badge-neutral'}">{emp.status === 'active' ? 'Aktif' : 'Nonaktif'}</span>
          <span class="badge badge-primary">{employmentLabels[emp.employment_status] ?? emp.employment_status}</span>
          {#if emp.tax_residency === 'non_resident'}<span class="badge badge-info">PPh 26</span>{:else if emp.pph21_dtp}<span class="badge badge-info">PPh 21 DTP</span>{/if}
        </div>
        <p class="mt-0.5 text-sm text-muted"><span class="font-mono">{emp.employee_no}</span> · {emp.position_name || 'Jabatan belum diisi'}</p>
      </div>
      {#if canDelete}
        <div class="flex gap-2">
          <button class="btn btn-outline btn-sm" data-noicon disabled={busy} onclick={setStatus}><i class="icon-power" aria-hidden="true"></i>{emp.status === 'active' ? 'Nonaktifkan' : 'Aktifkan'}</button>
          <button class="btn btn-ghost btn-sm text-danger" disabled={busy} onclick={purge}>Hapus permanen</button>
        </div>
      {/if}
    </div>
    <div class="mt-4 grid gap-x-6 gap-y-2 border-t border-line pt-3 text-sm sm:grid-cols-2 lg:grid-cols-4">
      {@render fact('building-2', 'Departemen', [emp.department_name, emp.branch_name].filter(Boolean).join(' · '))}
      {@render fact('user-round', 'Atasan', refName('people', emp.supervisor_id))}
      {@render fact('clock', 'Shift', emp.shift_name)}
      {@render fact('calendar', 'Bergabung', `${fmtDate(emp.join_date)}${emp.status === 'active' ? ` · ${tenure(emp.join_date)}` : ''}`)}
      {@render fact('mail', 'Email', emp.email)}
      {@render fact('phone', 'Telepon', emp.phone)}
      {@render fact('id-card', 'PTKP', emp.ptkp_status && `PTKP ${emp.ptkp_status}`)}
      {#if emp.end_date}{@render fact('calendar', 'Berakhir', `Berakhir ${fmtDate(emp.end_date)}`)}{/if}
    </div>
  </section>

  <div class="tabs-bar mt-4">
    {@render tabBtn('profile', 'user-round', 'Profil')}
    {@render tabBtn('login', 'key-round', 'Akun & perangkat')}
    {@render tabBtn('career', 'briefcase-business', 'Karier & kontrak')}
    {@render tabBtn('docs', 'file-text', 'Dokumen', docs.length)}
    {@render tabBtn('family', 'heart', 'Keluarga', family?.items.length)}
    {@render tabBtn('fields', 'list', 'Data khusus', fields.length)}
  </div>

  {#if tab === 'profile'}
    <form class="card mt-4" onsubmit={(e) => { e.preventDefault(); saveProfile(); }}>
      <div class="card-head">
        <h2 class="card-title">Profil karyawan</h2>
        {#if editing}
          <div class="flex gap-2">
            <button type="button" class="btn btn-outline btn-sm" disabled={busy} onclick={() => { editing = false; resetProfile(); }}>Batal</button>
            <button class="btn btn-primary btn-sm" disabled={busy}>Simpan</button>
          </div>
        {:else if canEdit}
          <button type="button" class="btn btn-outline btn-sm" onclick={(e) => { e.preventDefault(); resetProfile(); editing = true; }}>Ubah data</button>
        {/if}
      </div>
      <div class="divide-y divide-line">
        {#each sections as sec, i (sec.title)}
          <div class="grid gap-3 p-4 lg:grid-cols-[13rem_1fr]">
            <div><h3 class="text-sm font-semibold">{sec.title}</h3><p class="text-xs text-muted">{sec.hint}</p></div>
            {#if editing}
              <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
                {#each sec.fields as f (f.k)}
                  <div class={f.wide ? 'sm:col-span-2 xl:col-span-3' : ''}>
                    <label class="label" for="p-{f.k}">{f.label}{f.required ? ' *' : ''}</label>
                    {#if f.options || f.ref}
                      <select class="input" id="p-{f.k}" bind:value={profile[f.k]} required={f.required}>
                        {#if !f.required}<option value="">—</option>{/if}
                        {#if f.ref}
                          {#each refs[f.ref].filter((x) => x.is_active !== false || x.id === profile[f.k]) as x (x.id)}<option value={x.id}>{x.name}</option>{/each}
                        {:else}
                          {#each Object.entries(f.options ?? {}) as [k, v] (k)}<option value={k}>{v}</option>{/each}
                        {/if}
                      </select>
                    {:else}
                      <input class="input" id="p-{f.k}" type={f.type ?? 'text'} maxlength={f.max} placeholder={f.placeholder} required={f.required} bind:value={profile[f.k]} />
                    {/if}
                  </div>
                {/each}
                {#if i === 2}
                  <div>
                    <label class="label" for="tx-res">Subjek pajak</label>
                    <select class="input" id="tx-res" bind:value={tax.tax_residency}><option value="resident">Dalam negeri (PPh 21)</option><option value="non_resident">WNA non-residen (PPh 26)</option></select>
                  </div>
                  {#if tax.tax_residency === 'non_resident'}
                    <div>
                      <label class="label" for="tx-rate">Tarif PPh 26 (%)</label>
                      <input class="input" id="tx-rate" type="number" min="0" max="20" step="0.01" bind:value={tax.pph26_rate} required />
                      <p class="mt-1 text-xs text-muted">20% dari bruto; isi tarif P3B bila ada SKD/DGT.</p>
                    </div>
                  {:else}
                    <label class="flex items-start gap-2 text-sm !normal-case">
                      <input type="checkbox" class="mt-1" bind:checked={tax.pph21_dtp} />
                      <span>PPh 21 ditanggung pemerintah (DTP)<span class="block text-xs text-muted">Tetap dihitung dan dilaporkan, tidak memotong gaji.</span></span>
                    </label>
                  {/if}
                {/if}
              </div>
            {:else}
              <dl class="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-2 xl:grid-cols-3">
                {#each sec.fields as f (f.k)}
                  {@const v = display(f)}
                  <div class="min-w-0 {f.wide ? 'sm:col-span-2 xl:col-span-3' : ''}"><dt class="text-xs text-muted">{f.label}</dt><dd class="break-words {v ? 'font-medium' : 'text-slate-400'}">{v || '—'}</dd></div>
                {/each}
                {#if i === 2}
                  <div><dt class="text-xs text-muted">Subjek pajak</dt><dd class="font-medium">{emp.tax_residency === 'non_resident' ? `WNA non-residen, PPh 26 ${emp.pph26_rate}%` : `Dalam negeri${emp.pph21_dtp ? ', PPh 21 DTP' : ''}`}</dd></div>
                {/if}
              </dl>
            {/if}
          </div>
        {/each}
      </div>
    </form>
  {:else if tab === 'login'}
    <div class="mt-4 grid items-start gap-4 lg:grid-cols-2">
      {#key emp.status}<EmployeeLogin {emp} onchanged={load} />{/key}
      {#key emp.status}<EmployeeAccess {emp} {canEdit} onchanged={load} />{/key}
    </div>
  {:else if tab === 'career'}
    <div class="mt-4 grid items-start gap-4 xl:grid-cols-2">
      <EmployeeCareer {emp} {refs} {canEdit} onsaved={() => load().then(loadSupervisor)} />
      <ContractsPanel employee={emp} {canEdit} />
    </div>
  {:else if tab === 'docs'}
    <section class="card mt-4">
    <div class="card-head">
      <h2 class="card-title">{!docOpen ? 'Dokumen' : editingDoc ? 'Ubah dokumen' : 'Unggah dokumen'}</h2>
      {#if canEdit && !docOpen}<button class="btn btn-outline btn-sm" onclick={() => (docOpen = true)}>Tambah dokumen</button>{/if}
    </div>
    {#if canEdit && docOpen}
      <form class="grid gap-4 border-b border-line p-4 lg:grid-cols-[17rem_1fr]" onsubmit={(e) => { e.preventDefault(); saveDoc(); }}>
        <FilePick id="d-file" label={editingDoc ? 'Ganti berkas (opsional)' : 'Pilih atau seret berkas'} hint="Gambar atau PDF, maks 3 MB" accept="image/*,application/pdf" name={docForm.file_name} required={!editingDoc} onchange={pickFile} />
        <div class="grid content-start items-start gap-3 sm:grid-cols-2">
          <div>
            <label class="label" for="d-type">Jenis dokumen</label>
            <select class="input" id="d-type" bind:value={docForm.doc_type}>
              {#each Object.entries(docTypes) as [k, v] (k)}<option value={k}>{v}</option>{/each}
            </select>
          </div>
          <div><label class="label" for="d-no">Nomor dokumen</label><input class="input" id="d-no" bind:value={docForm.doc_number} /></div>
          <div class="sm:col-span-2"><label class="label" for="d-title">Judul *</label><input class="input" id="d-title" bind:value={docForm.title} required /></div>
          <div><label class="label" for="d-issued">Tanggal terbit</label><input class="input" id="d-issued" type="date" bind:value={docForm.issued_on} /></div>
          <div><label class="label" for="d-exp">Berlaku sampai</label><input class="input" id="d-exp" type="date" bind:value={docForm.expires_on} /></div>
          <div class="sm:col-span-2"><label class="label" for="d-notes">Catatan</label><input class="input" id="d-notes" bind:value={docForm.notes} /></div>
          <div class="flex flex-wrap items-center justify-between gap-2 sm:col-span-2">
            <p class="text-xs text-muted">Kosongkan "Berlaku sampai" bila berlaku seumur hidup.</p>
            <div class="flex gap-2">
              <button type="button" class="btn btn-outline" onclick={() => { docOpen = false; editingDoc = null; docForm = { ...emptyDoc }; }}>Batal</button>
              <button class="btn btn-primary" disabled={busy}>Simpan</button>
            </div>
          </div>
        </div>
      </form>
    {/if}
    <div class="overflow-x-auto">
      <table class="table" data-nofilter>
        <thead><tr><th>Jenis</th><th>Judul</th><th>Nomor</th><th>Terbit</th><th>Berlaku s.d.</th><th>Berkas</th><th></th></tr></thead>
        <tbody>
          {#each docs as d (d.id)}
            <tr>
              <td>{docTypes[d.doc_type] ?? d.doc_type}</td>
              <td class="font-medium">{d.title}{#if d.notes}<p class="text-xs text-muted">{d.notes}</p>{/if}</td>
              <td class="font-mono text-xs">{d.doc_number || '—'}</td>
              <td>{fmtDate(d.issued_on)}</td>
              <td>
                {d.expires_on ? fmtDate(d.expires_on) : 'Seumur hidup'}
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
    </section>
  {:else if tab === 'fields'}
    {#if fields.length === 0}
      <p class="card card-pad mt-4 text-sm text-muted">
        Belum ada field khusus untuk perusahaan ini. Atur di menu <a class="font-semibold hover:underline" href="/settings/fields">Field Karyawan</a>.
      </p>
    {:else}
      <form class="card card-pad mt-4 grid gap-3 md:grid-cols-3" onsubmit={(e) => { e.preventDefault(); saveFields(); }}>
        <h2 class="card-title md:col-span-3">Data khusus perusahaan</h2>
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
    <div class="card card-pad mt-4 grid gap-3 text-sm md:grid-cols-3">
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
    <section class="card mt-4">
    <div class="card-head">
      <h2 class="card-title">{!memberOpen ? 'Anggota keluarga' : editingMember ? 'Ubah anggota keluarga' : 'Tambah anggota keluarga'}</h2>
      {#if canEdit && !memberOpen}<button class="btn btn-outline btn-sm" onclick={() => (memberOpen = true)}>Tambah anggota</button>{/if}
    </div>
    {#if canEdit && memberOpen}
      <form class="grid items-start gap-3 border-b border-line p-4 md:grid-cols-4" onsubmit={(e) => { e.preventDefault(); saveMember(); }}>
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
        <div class="flex justify-end gap-2 md:col-span-4">
          <button type="button" class="btn btn-outline" onclick={() => { memberOpen = false; editingMember = null; memberForm = { ...emptyMember }; }}>Batal</button>
          <button class="btn btn-primary" disabled={busy}>Simpan</button>
        </div>
      </form>
    {/if}
    <div class="overflow-x-auto">
      <table class="table" data-nofilter>
        <thead><tr><th>Nama</th><th>Hubungan</th><th>NIK</th><th>Tgl lahir</th><th>Tanggungan</th><th>BPJS Kes</th><th></th></tr></thead>
        <tbody>
          {#each family.items as m (m.id)}
            <tr>
              <td class="font-medium">{m.name}</td>
              <td>{relations[m.relation] ?? m.relation}</td>
              <td class="font-mono text-xs">{m.nik || '—'}</td>
              <td>{fmtDate(m.birth_date)}</td>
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
    </section>
  {/if}
  {/if}
{/if}
