<script lang="ts">
  import { onMount } from 'svelte';
  import { act, errText } from '#lib/act';
  import { ask, notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import { fmtDate } from '#lib/employee';

  // Tautan ke akun EraChat pribadi. Penautan selesai di tab EraChat, jadi status dimuat ulang saat tab ini dibuka lagi.
  type Status = { enabled: boolean; linked: boolean; username?: string; display_name?: string; linked_at?: string };
  let st = $state<Status | null>(null);
  let error = $state('');
  let busy = $state(false);
  // Komunitas perusahaan: hanya bagi yang boleh mengubah pengaturan.
  type Community = { exists: boolean; title?: string; member_count: number; owner: string; mine: boolean; trashed: boolean };
  const canSet = $derived(auth.hr && auth.can('settings', 'edit'));
  let group = $state<Community | null>(null);

  async function load() {
    try {
      st = await api<Status>('/api/v1/me/erachat');
      error = '';
      if (st.enabled && canSet) group = await api<Community>('/api/v1/erachat/community');
    } catch (err) {
      error = errText(err, 'Gagal memuat status EraChat.');
    }
  }
  onMount(load);

  async function connect() {
    // Tab dibuka sebelum menunggu server; setelah itu peramban memblokirnya sebagai pop-up.
    const tab = window.open('', '_blank');
    if (!tab) return notify('danger', 'Peramban memblokir tab baru. Izinkan pop-up untuk situs ini, lalu coba lagi.');
    tab.opener = null;
    busy = true;
    try {
      tab.location.href = (await api<{ url: string }>('/api/v1/me/erachat/link', { method: 'POST' })).url;
    } catch (err) {
      tab.close();
      notify('danger', errText(err, 'Gagal membuat link EraChat.'));
    } finally {
      busy = false;
    }
  }
  async function own() {
    if (group?.exists && !(await ask(`Jadi pemilik komunitas ${group.title}?${group.owner ? ` ${group.owner} menjadi moderator.` : ''}`))) return;
    busy = true;
    await act(async () => (group = await api<Community>('/api/v1/erachat/community', { method: 'PUT' })), group?.exists ? 'Anda pemilik komunitas perusahaan.' : 'Komunitas perusahaan dibuat.', 'Gagal menyimpan komunitas.');
    busy = false;
  }
  async function disconnect() {
    if (!(await ask(`Putuskan akun EraChat @${st?.username}?`))) return;
    busy = true;
    await act(() => api('/api/v1/me/erachat/link', { method: 'DELETE' }), 'Akun EraChat diputus.', 'Gagal memutus akun EraChat.');
    await load();
    busy = false;
  }
</script>

<svelte:document onvisibilitychange={() => { if (!document.hidden && st?.enabled) void load(); }} />

{#if st?.enabled || error}
  <section class="card mt-4" aria-label="EraChat">
    <div class="grid gap-3 p-4 lg:grid-cols-[13rem_1fr]">
      <div><h3 class="text-sm font-semibold">EraChat</h3><p class="text-xs text-muted">Chat dengan rekan satu perusahaan.</p></div>
      <div class="flex flex-wrap items-center gap-3 text-sm">
        {#if error}
          <p class="flex-1 text-danger" role="alert">{error}</p><button type="button" class="btn btn-outline btn-sm" onclick={load}>Coba lagi</button>
        {:else if st?.linked}
          <span class="min-w-0 flex-1 break-words"><span class="font-medium">{st.display_name}</span> @{st.username}{#if st.linked_at}<span class="block text-xs text-muted">Terhubung sejak {fmtDate(st.linked_at)}</span>{/if}</span>
          <button type="button" class="btn btn-outline btn-sm" disabled={busy} onclick={connect}>Ganti akun</button>
          <button type="button" class="btn btn-ghost btn-sm text-danger" disabled={busy} onclick={disconnect}>Putuskan</button>
        {:else}
          <span class="min-w-0 flex-1"><span class="badge badge-neutral">Belum terhubung</span><span class="mt-1 block text-xs text-muted">Setelah terhubung, Chat terbuka otomatis setiap kali Anda masuk di HR.</span></span>
          <button type="button" class="btn btn-primary btn-sm" disabled={busy} onclick={connect}>Hubungkan ke EraChat</button>
        {/if}
      </div>
    </div>
    {#if group && !error}
      <div class="grid gap-3 border-t border-line p-4 lg:grid-cols-[13rem_1fr]">
        <div><h3 class="text-sm font-semibold">Komunitas perusahaan</h3><p class="text-xs text-muted">Privat. Karyawan aktif yang terhubung otomatis masuk, yang nonaktif otomatis keluar.</p></div>
        <div class="flex flex-wrap items-center gap-3 text-sm">
          {#if !group.exists}
            <span class="min-w-0 flex-1 text-muted">{st?.linked ? 'Belum ada. Anda menjadi pemiliknya.' : 'Belum ada. Hubungkan akun EraChat Anda dulu untuk membuatnya.'}</span>
            <button type="button" class="btn btn-primary btn-sm" disabled={busy || !st?.linked} onclick={own}>Buat komunitas</button>
          {:else}
            <span class="min-w-0 flex-1 break-words"><span class="font-medium">{group.title}</span> · {group.member_count} anggota<span class="block text-xs text-muted">{group.trashed ? 'Ada di Sampah EraChat; pemiliknya bisa memulihkan dalam 7 hari.' : `Pemilik: ${group.mine ? 'Anda' : group.owner || 'tidak ada'}`}</span></span>
            {#if !group.trashed && !group.mine}<button type="button" class="btn btn-outline btn-sm" disabled={busy || !st?.linked} onclick={own}>Jadi pemilik</button>{/if}
          {/if}
        </div>
      </div>
    {/if}
  </section>
{/if}
