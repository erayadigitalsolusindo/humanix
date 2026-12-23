<script lang="ts">
  // Riwayat tahap approval bertingkat satu pengajuan; dimuat saat tombol diklik.
  import { ApiError, api } from './api';

  type Step = { step_no: number; approver_kind: string; approver_role?: string; approver_name?: string; status: string; decided_by_name?: string; decided_at?: string; note?: string };

  let { type, id }: { type: string; id: string } = $props();

  let open = $state(false);
  let steps = $state<Step[] | null>(null);
  let error = $state('');

  const kindLabel: Record<string, string> = { supervisor: 'Atasan', role: 'Peran', account: 'Akun', permission: 'Pemegang izin approve' };
  const statusLabel: Record<string, string> = { pending: 'menunggu', approved: 'disetujui', rejected: 'ditolak', cancelled: 'dibatalkan' };
  const statusClass: Record<string, string> = { pending: 'font-semibold', approved: 'text-success', rejected: 'text-danger', cancelled: 'text-muted' };

  async function toggle() {
    open = !open;
    if (!open) return;
    error = '';
    try {
      steps = (await api<{ items: Step[] }>(`/api/v1/approvals/${type}/${id}`)).items;
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal memuat tahap.';
    }
  }
</script>

<button type="button" class="ml-1 text-xs text-muted underline" onclick={toggle} aria-expanded={open}>Tahap</button>
{#if open}
  <div class="mt-1 min-w-56 whitespace-normal text-xs">
    {#if error}
      <p class="text-danger">{error}</p>
    {:else if steps === null}
      <p class="text-muted">Memuat…</p>
    {:else if steps.length === 0}
      <p class="text-muted">Persetujuan satu tahap.</p>
    {:else}
      <ol class="space-y-0.5">
        {#each steps as s (s.step_no)}
          <li>
            {s.step_no}. {kindLabel[s.approver_kind] ?? s.approver_kind}{s.approver_kind === 'permission' ? '' : `: ${s.approver_name || s.approver_role || '—'}`}
            · <span class={statusClass[s.status] ?? ''}>{statusLabel[s.status] ?? s.status}</span>
            {#if s.decided_by_name}oleh {s.decided_by_name}{/if}
            {#if s.note}<span class="text-muted">— {s.note}</span>{/if}
          </li>
        {/each}
      </ol>
    {/if}
  </div>
{/if}
