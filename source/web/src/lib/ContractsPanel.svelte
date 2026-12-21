<script lang="ts">
  import { ApiError, api } from '#lib/api';

  // Panel kontrak kerja karyawan (HR-EMP-03): daftar, tambah kontrak + PDF, unggah/ganti/hapus/lihat PDF.
  type Contract = {
    id: string;
    contract_no: string;
    contract_type: string;
    start_date: string;
    end_date: string | null;
    notes?: string;
    has_attachment: boolean;
  };
  let { employee, canEdit, onclose }: { employee: { id: string; name: string }; canEdit: boolean; onclose: () => void } = $props();

  const typeLabels: Record<string, string> = { pkwt: 'PKWT', pkwtt: 'PKWTT', internship: 'Magang', other: 'Lainnya' };
  const MAX = 2_800_000;
  let items = $state<Contract[]>([]);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let form = $state({ contract_no: '', contract_type: 'pkwt', start_date: '', end_date: '', notes: '', attachment: '' });

  function msg(err: unknown) {
    return err instanceof ApiError ? err.message : 'Gagal menghubungi server.';
  }

  async function load() {
    loading = true;
    try {
      items = (await api<{ items: Contract[] }>(`/api/v1/employees/${employee.id}/contracts`)).items;
    } catch (err) {
      error = msg(err);
    } finally {
      loading = false;
    }
  }

  function readPDF(file: File): Promise<string> {
    return new Promise((resolve, reject) => {
      const r = new FileReader();
      r.onload = () => resolve(String(r.result));
      r.onerror = () => reject(r.error);
      r.readAsDataURL(file);
    });
  }

  async function pickFile(e: Event & { currentTarget: HTMLInputElement }): Promise<string | null> {
    const file = e.currentTarget.files?.[0];
    e.currentTarget.value = '';
    if (!file) return null;
    const data = await readPDF(file);
    if (!data.startsWith('data:application/pdf;base64,')) {
      error = 'Lampiran harus berkas PDF.';
      return null;
    }
    if (data.length > MAX) {
      error = 'Ukuran PDF maks 2 MB.';
      return null;
    }
    error = '';
    return data;
  }

  async function create() {
    busy = true;
    error = '';
    try {
      await api(`/api/v1/employees/${employee.id}/contracts`, { method: 'POST', body: JSON.stringify(form) });
      form = { contract_no: '', contract_type: 'pkwt', start_date: '', end_date: '', notes: '', attachment: '' };
      await load();
    } catch (err) {
      error = msg(err);
    } finally {
      busy = false;
    }
  }

  async function setAttachment(c: Contract, attachment: string) {
    busy = true;
    error = '';
    try {
      await api(`/api/v1/employees/${employee.id}/contracts/${c.id}/attachment`, { method: 'PUT', body: JSON.stringify({ attachment }) });
      await load();
    } catch (err) {
      error = msg(err);
    } finally {
      busy = false;
    }
  }

  async function view(c: Contract) {
    try {
      const res = await api<{ attachment: string }>(`/api/v1/employees/${employee.id}/contracts/${c.id}/attachment`);
      const blob = await (await fetch(res.attachment)).blob();
      window.open(URL.createObjectURL(blob), '_blank');
    } catch (err) {
      error = msg(err);
    }
  }

  $effect(() => {
    void employee.id;
    load();
  });
</script>

<div class="card card-pad mt-5">
  <div class="flex items-center justify-between gap-3">
    <p class="card-title">Kontrak kerja · {employee.name}</p>
    <button class="btn btn-ghost" onclick={onclose}>Tutup</button>
  </div>
  {#if error}<p class="mt-3 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}
  {#if canEdit}
    <form class="mt-4 grid gap-4 md:grid-cols-3" onsubmit={(e) => { e.preventDefault(); create(); }}>
      <div><label class="label" for="ct-no">Nomor kontrak</label><input class="input" id="ct-no" maxlength="80" bind:value={form.contract_no} required /></div>
      <div>
        <label class="label" for="ct-type">Jenis</label>
        <select class="input" id="ct-type" bind:value={form.contract_type}>
          {#each Object.entries(typeLabels) as [v, l] (v)}<option value={v}>{l}</option>{/each}
        </select>
      </div>
      <div><label class="label" for="ct-note">Catatan</label><input class="input" id="ct-note" bind:value={form.notes} placeholder="Opsional" /></div>
      <div><label class="label" for="ct-start">Mulai</label><input class="input" id="ct-start" type="date" bind:value={form.start_date} required /></div>
      <div><label class="label" for="ct-end">Berakhir</label><input class="input" id="ct-end" type="date" bind:value={form.end_date} /></div>
      <div>
        <label class="label" for="ct-pdf">PDF kontrak (maks 2 MB)</label>
        <input class="input" id="ct-pdf" type="file" accept="application/pdf" onchange={async (e) => (form.attachment = (await pickFile(e)) ?? form.attachment)} />
      </div>
      <div class="md:col-span-3"><button class="btn btn-primary" disabled={busy}>{busy ? 'Menyimpan…' : 'Tambah kontrak'}</button></div>
    </form>
  {/if}
  <div class="table-wrap mt-4">
    <table class="table">
      <thead><tr><th>Nomor</th><th>Jenis</th><th>Mulai</th><th>Berakhir</th><th>PDF</th></tr></thead>
      <tbody>
        {#if loading}
          <tr><td colspan="5" class="text-center text-sm text-muted">Memuat…</td></tr>
        {:else}
          {#each items as c (c.id)}
            <tr>
              <td><p class="font-medium">{c.contract_no}</p>{#if c.notes}<p class="text-xs text-muted">{c.notes}</p>{/if}</td>
              <td><span class="badge badge-neutral">{typeLabels[c.contract_type] ?? c.contract_type}</span></td>
              <td class="whitespace-nowrap">{c.start_date}</td>
              <td class="whitespace-nowrap">{c.end_date ?? 'Tetap'}</td>
              <td class="whitespace-nowrap">
                {#if c.has_attachment}<button class="btn btn-outline px-2 py-0.5 text-xs" onclick={() => view(c)}>Lihat</button>{/if}
                {#if canEdit}
                  <label class="btn btn-outline cursor-pointer px-2 py-0.5 text-xs">
                    {c.has_attachment ? 'Ganti' : 'Unggah'}
                    <input class="hidden" type="file" accept="application/pdf" onchange={async (e) => { const d = await pickFile(e); if (d) setAttachment(c, d); }} />
                  </label>
                  {#if c.has_attachment}<button class="btn btn-ghost px-2 py-0.5 text-xs text-danger" onclick={() => setAttachment(c, '')} disabled={busy}>Hapus</button>{/if}
                {/if}
              </td>
            </tr>
          {:else}
            <tr><td colspan="5" class="text-center text-sm text-muted">Belum ada kontrak.</td></tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
</div>
