<script lang="ts">
  import { onMount } from 'svelte';
  import { act } from '#lib/act';
  import { ask } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { fmtDate } from '#lib/employee';

  // Presensi karyawan: izin bebas lokasi (WFH), templat wajah, dan ikatan perangkat.
  let { emp, canEdit, onchanged }: { emp: { id: string; name: string; work_anywhere: boolean; device_bound_at?: string | null }; canEdit: boolean; onchanged: () => void } = $props();
  let face = $state<string | null | undefined>(undefined); // undefined = belum/gagal dimuat

  const loadFace = () =>
    api<{ items: { employee_id: string; updated_at: string }[] }>('/api/v1/attendance/faces')
      .then((r) => (face = r.items.find((f) => f.employee_id === emp.id)?.updated_at ?? null))
      .catch(() => (face = undefined));
  onMount(loadFace);

  async function toggleWfh(e: Event & { currentTarget: HTMLInputElement }) {
    const el = e.currentTarget, on = el.checked;
    if (await act(() => api(`/api/v1/employees/${emp.id}/work-anywhere`, { method: 'PUT', body: JSON.stringify({ work_anywhere: on }) }), on ? 'Boleh presensi di luar lokasi.' : 'Presensi harus di lokasi.', 'Gagal mengubah izin WFH.')) onchanged();
    else el.checked = !on;
  }

  async function deleteFace() {
    if (!(await ask(`Hapus data wajah ${emp.name}? Karyawan harus mendaftar ulang wajah di aplikasi.`))) return;
    if (await act(() => api(`/api/v1/employees/${emp.id}/face`, { method: 'DELETE' }), 'Data wajah dihapus.', 'Gagal menghapus data wajah.')) loadFace();
  }

  async function resetDevice() {
    if (!(await ask(`Reset ikatan perangkat ${emp.name}? Karyawan bisa presensi dari perangkat baru.`))) return;
    if (await act(() => api(`/api/v1/employees/${emp.id}/device`, { method: 'DELETE' }), 'Ikatan perangkat direset.', 'Gagal mereset ikatan perangkat.')) onchanged();
  }
</script>

{#snippet row(icon: string, title: string, hint: string)}
  <i class="icon-{icon} text-lg text-muted" aria-hidden="true"></i>
  <div class="min-w-0 flex-1"><p class="font-medium">{title}</p><p class="text-xs text-muted">{hint}</p></div>
{/snippet}

<section class="card">
  <div class="card-head"><h2 class="card-title">Presensi &amp; perangkat</h2></div>
  <div class="divide-y divide-line px-4 text-sm">
    <label class="flex cursor-pointer items-center gap-3 py-3 !normal-case">
      {@render row('map-pin', 'Bebas lokasi (WFH)', 'Boleh presensi di luar radius lokasi kantor.')}
      <input type="checkbox" checked={emp.work_anywhere} disabled={!canEdit} onchange={toggleWfh} />
    </label>
    <div class="flex items-center gap-3 py-3">
      {@render row('scan-face', 'Data wajah', face ? `Terdaftar, diperbarui ${fmtDate(face)}` : face === null ? 'Belum mendaftar di aplikasi mobile.' : 'Status belum tersedia.')}
      {#if face && canEdit}<button class="btn btn-ghost btn-sm text-danger" onclick={deleteFace}>Hapus</button>{/if}
    </div>
    <div class="flex items-center gap-3 py-3">
      {@render row('smartphone', 'Perangkat', emp.device_bound_at ? `Terikat sejak ${fmtDate(emp.device_bound_at)}` : 'Belum terikat; mengikuti perangkat pertama yang dipakai presensi.')}
      {#if emp.device_bound_at && canEdit}<button class="btn btn-outline btn-sm" onclick={resetDevice}>Reset</button>{/if}
    </div>
  </div>
</section>
