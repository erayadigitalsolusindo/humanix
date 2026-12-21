<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import Icon from '#lib/Icon.svelte';

  type InboxItem = { request_type: string; request_id: string; employee_name: string; summary: string; step_no: number; total_steps: number; created_at: string };
  type FlowStep = { request_type: string; department_id: string | null; department_name?: string; step_no: number; approver_kind: string; approver_role?: string; approver_account_id?: string; approver_name?: string };
  type StepForm = { approver_kind: string; approver_role: string; approver_account_id: string };
  type Delegation = { id: string; from_account_id: string; from_account_name: string; to_account_name: string; start_date: string; end_date: string; reason?: string };
  type Member = { id: string; name: string };
  type Role = { name: string };
  type Department = { id: string; name: string };

  const typeLabel: Record<string, string> = { leave: 'Cuti & izin', attendance_correction: 'Koreksi presensi', overtime: 'Lembur', reimbursement: 'Reimbursement', cash_advance: 'Kasbon' };
  const decidePath: Record<string, string> = { leave: 'leave-requests', attendance_correction: 'attendance-corrections', overtime: 'overtime-requests', reimbursement: 'reimbursements', cash_advance: 'cash-advances' };
  const kindLabel: Record<string, string> = { supervisor: 'Atasan langsung', role: 'Peran', account: 'Akun tertentu' };

  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let message = $state('');

  let inbox = $state<InboxItem[]>([]);
  let flows = $state<FlowStep[]>([]);
  let delegations = $state<Delegation[]>([]);
  let members = $state<Member[]>([]);
  let roles = $state<Role[]>([]);
  let departments = $state<Department[]>([]);
  let notes = $state<Record<string, string>>({});

  let flowType = $state('leave');
  let flowDept = $state('');
  let flowSteps = $state<StepForm[]>([]);
  let delForm = $state({ from_account_id: '', to_account_id: '', start_date: '', end_date: '', reason: '' });

  const canSettings = $derived(auth.can('settings', 'view'));
  const canEditFlows = $derived(auth.can('settings', 'edit'));
  const canMembers = $derived(auth.can('members', 'view'));

  function fail(err: unknown, fallback: string): string {
    let msg = err instanceof ApiError ? err.message : fallback;
    if (err instanceof ApiError && err.details?.fields) {
      msg += ' ' + Object.entries(err.details.fields as Record<string, string>).map(([k, v]) => `${k}: ${v}`).join('; ');
    }
    return msg;
  }

  // Muat tahap alur terpilih ke formulir saat jenis/departemen berganti.
  function pickFlow() {
    flowSteps = flows
      .filter((f) => f.request_type === flowType && (f.department_id ?? '') === flowDept)
      .map((f) => ({ approver_kind: f.approver_kind, approver_role: f.approver_role ?? '', approver_account_id: f.approver_account_id ?? '' }));
  }

  async function load() {
    loading = true;
    error = '';
    try {
      const [i, d, m] = await Promise.all([
        api<{ items: InboxItem[] }>('/api/v1/approvals/inbox'),
        api<{ items: Delegation[] }>('/api/v1/approval-delegations'),
        api<{ items: Member[] }>('/api/v1/approvals/accounts')
      ]);
      inbox = i.items;
      delegations = d.items;
      members = m.items;
      if (canMembers) roles = (await api<{ items: Role[] }>('/api/v1/roles')).items;
      if (canSettings) {
        flows = (await api<{ items: FlowStep[] }>('/api/v1/approval-flows')).items;
        departments = (await api<{ items: Department[] }>('/api/v1/departments').catch(() => ({ items: [] }))).items;
        pickFlow();
      }
    } catch (err) {
      error = fail(err, 'Gagal memuat data persetujuan.');
    } finally {
      loading = false;
    }
  }

  async function act(fn: () => Promise<void>, okMsg?: string) {
    busy = true;
    error = '';
    message = '';
    try {
      await fn();
      if (okMsg) message = okMsg;
    } catch (err) {
      error = fail(err, 'Operasi gagal.');
    } finally {
      busy = false;
    }
  }

  function decide(it: InboxItem, approve: boolean) {
    return act(async () => {
      const res = await api<{ status: string }>(`/api/v1/${decidePath[it.request_type]}/${it.request_id}/${approve ? 'approve' : 'reject'}`, {
        method: 'POST',
        body: JSON.stringify({ note: notes[it.request_id] ?? '' })
      });
      await load();
      message = !approve ? 'Pengajuan ditolak.' : res.status === 'pending' ? 'Tahap disetujui; diteruskan ke tahap berikutnya.' : 'Tahap terakhir disetujui; pengajuan selesai.';
    });
  }

  function saveFlow() {
    return act(async () => {
      const res = await api<{ items: FlowStep[] }>('/api/v1/approval-flows', {
        method: 'PUT',
        body: JSON.stringify({
          request_type: flowType,
          department_id: flowDept || null,
          steps: flowSteps.map((s) => ({
            approver_kind: s.approver_kind,
            approver_role: s.approver_kind === 'role' ? s.approver_role : '',
            approver_account_id: s.approver_kind === 'account' ? s.approver_account_id || null : null
          }))
        })
      });
      flows = res.items;
      pickFlow();
    }, flowSteps.length ? 'Alur disimpan. Berlaku untuk pengajuan baru.' : 'Alur dihapus; kembali ke persetujuan satu tahap.');
  }

  function createDelegation() {
    return act(async () => {
      await api('/api/v1/approval-delegations', {
        method: 'POST',
        body: JSON.stringify({ ...delForm, from_account_id: delForm.from_account_id || null })
      });
      delForm = { from_account_id: '', to_account_id: '', start_date: '', end_date: '', reason: '' };
      await load();
    }, 'Delegasi dibuat.');
  }

  function deleteDelegation(id: string) {
    return act(async () => {
      await api(`/api/v1/approval-delegations/${id}`, { method: 'DELETE' });
      await load();
    }, 'Delegasi dihapus.');
  }

  onMount(load);
</script>

<div class="flex flex-wrap items-end justify-between gap-4">
  <div>
    <p class="text-xs font-semibold text-muted">Approval bertingkat</p>
    <h1 class="mt-1 text-2xl font-extrabold tracking-tight">Persetujuan</h1>
    <p class="mt-1 text-sm text-muted">Putuskan pengajuan yang menunggu Anda, atur alur per jenis pengajuan & departemen, dan delegasikan saat berhalangan.</p>
  </div>
</div>

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else}
  {#if message}<p class="mt-4 text-sm text-success">{message}</p>{/if}
  {#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}

  <div class="card mt-5">
    <div class="card-head"><p class="card-title">Menunggu persetujuan Anda</p></div>
    <ul class="divide-y divide-line">
      {#each inbox as it (it.request_type + it.request_id)}
        <li class="card-pad flex flex-wrap items-end gap-4">
          <div class="min-w-64 flex-1">
            <p class="text-xs text-muted">
              {typeLabel[it.request_type] ?? it.request_type} · diajukan {new Date(it.created_at).toLocaleString('id-ID')}
              <span class="badge badge-primary ml-1">Tahap {it.step_no} / {it.total_steps}</span>
            </p>
            <p class="mt-1 font-medium">{it.employee_name}</p>
            <p class="text-sm">{it.summary}</p>
          </div>
          <div class="w-56"><input class="input" aria-label="Catatan keputusan untuk {it.employee_name}" bind:value={notes[it.request_id]} placeholder="Catatan (opsional)" /></div>
          <div class="flex gap-2">
            <button class="btn btn-primary" onclick={() => decide(it, true)} disabled={busy}><Icon name="check" /> Setujui</button>
            <button class="btn btn-outline" onclick={() => decide(it, false)} disabled={busy}>Tolak</button>
          </div>
        </li>
      {:else}
        <li class="card-pad text-center text-sm text-muted">Tidak ada pengajuan bertingkat yang menunggu Anda. Pengajuan tanpa alur tetap diputus di halaman modulnya.</li>
      {/each}
    </ul>
  </div>

  {#if canSettings}
    <div class="card mt-4">
      <div class="card-head"><p class="card-title">Alur persetujuan</p></div>
      <div class="card-pad">
        <div class="grid gap-3 md:grid-cols-3">
          <div>
            <label class="label" for="fl-type">Jenis pengajuan</label>
            <select class="input" id="fl-type" bind:value={flowType} onchange={pickFlow}>
              {#each Object.entries(typeLabel) as [k, v] (k)}<option value={k}>{v}</option>{/each}
            </select>
          </div>
          <div>
            <label class="label" for="fl-dept">Departemen</label>
            <select class="input" id="fl-dept" bind:value={flowDept} onchange={pickFlow}>
              <option value="">Semua departemen (alur umum)</option>
              {#each departments as d (d.id)}<option value={d.id}>{d.name}</option>{/each}
            </select>
          </div>
        </div>
        <p class="mt-3 text-xs text-muted">
          Tanpa tahap = persetujuan satu tahap oleh pemegang izin approve modul. Alur departemen menggantikan alur umum untuk karyawan departemen itu.
          Tahap atasan dilewati bila atasan belum punya akun. Owner selalu bisa memutus tahap mana pun.
        </p>

        <div class="mt-4 space-y-2">
          {#each flowSteps as s, i (i)}
            <div class="grid items-end gap-3 md:grid-cols-4">
              <div>
                <label class="label" for="st-kind-{i}">Tahap {i + 1}</label>
                <select class="input" id="st-kind-{i}" bind:value={s.approver_kind} disabled={!canEditFlows}>
                  {#each Object.entries(kindLabel) as [k, v] (k)}<option value={k}>{v}</option>{/each}
                </select>
              </div>
              {#if s.approver_kind === 'role'}
                <div>
                  <label class="label" for="st-role-{i}">Peran</label>
                  <select class="input" id="st-role-{i}" bind:value={s.approver_role} disabled={!canEditFlows}>
                    <option value="">— pilih —</option>
                    {#each roles as r (r.name)}<option value={r.name}>{r.name}</option>{/each}
                  </select>
                </div>
              {:else if s.approver_kind === 'account'}
                <div>
                  <label class="label" for="st-acc-{i}">Akun</label>
                  <select class="input" id="st-acc-{i}" bind:value={s.approver_account_id} disabled={!canEditFlows}>
                    <option value="">— pilih —</option>
                    {#each members as m (m.id)}<option value={m.id}>{m.name}</option>{/each}
                  </select>
                </div>
              {:else}
                <p class="self-center text-sm text-muted md:col-span-1">Atasan langsung dari data karyawan.</p>
              {/if}
              {#if canEditFlows}
                <div><button class="btn btn-ghost" type="button" onclick={() => (flowSteps = flowSteps.filter((_, j) => j !== i))}>Hapus tahap</button></div>
              {/if}
            </div>
          {:else}
            <p class="text-sm text-muted">Belum ada tahap untuk kombinasi ini.</p>
          {/each}
        </div>

        {#if canEditFlows}
          <div class="mt-4 flex gap-2">
            <button class="btn btn-outline" type="button" disabled={flowSteps.length >= 10}
              onclick={() => (flowSteps = [...flowSteps, { approver_kind: flowSteps.length ? 'role' : 'supervisor', approver_role: '', approver_account_id: '' }])}>
              <Icon name="plus" /> Tambah tahap
            </button>
            <button class="btn btn-primary" type="button" onclick={saveFlow} disabled={busy}>Simpan alur</button>
          </div>
        {/if}
      </div>
    </div>
  {/if}

  <div class="card mt-4">
    <div class="card-head"><p class="card-title">Delegasi persetujuan</p></div>
    <form class="card-pad grid gap-3 border-b border-line md:grid-cols-6" onsubmit={(e) => { e.preventDefault(); createDelegation(); }}>
        {#if canEditFlows}
          <div>
            <label class="label" for="dl-from">Dari</label>
            <select class="input" id="dl-from" bind:value={delForm.from_account_id}>
              <option value="">Saya sendiri</option>
              {#each members as m (m.id)}<option value={m.id}>{m.name}</option>{/each}
            </select>
          </div>
        {/if}
        <div>
          <label class="label" for="dl-to">Kepada</label>
          <select class="input" id="dl-to" bind:value={delForm.to_account_id} required>
            <option value="">— pilih —</option>
            {#each members as m (m.id)}<option value={m.id}>{m.name}</option>{/each}
          </select>
        </div>
        <div><label class="label" for="dl-start">Mulai</label><input class="input" id="dl-start" type="date" bind:value={delForm.start_date} required /></div>
        <div><label class="label" for="dl-end">Sampai</label><input class="input" id="dl-end" type="date" bind:value={delForm.end_date} required /></div>
        <div><label class="label" for="dl-reason">Alasan</label><input class="input" id="dl-reason" bind:value={delForm.reason} placeholder="mis. cuti tahunan" /></div>
        <div class="flex items-end"><button class="btn btn-primary" disabled={busy}><Icon name="plus" /> Delegasikan</button></div>
      </form>
    <div class="table-wrap">
      <table class="table">
        <thead><tr><th>Dari</th><th>Kepada</th><th>Periode</th><th>Alasan</th><th>Aksi</th></tr></thead>
        <tbody>
          {#each delegations as d (d.id)}
            <tr>
              <td>{d.from_account_name}</td>
              <td>{d.to_account_name}</td>
              <td class="text-xs">{d.start_date} s.d. {d.end_date}</td>
              <td>{d.reason || '—'}</td>
              <td>
                {#if canEditFlows || d.from_account_id === auth.me?.account.id}
                  <button class="btn btn-ghost" onclick={() => deleteDelegation(d.id)} disabled={busy}>Hapus</button>
                {/if}
              </td>
            </tr>
          {:else}
            <tr><td colspan="5" class="text-center text-muted">Belum ada delegasi.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>
{/if}
