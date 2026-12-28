<script lang="ts">
  import ChatFace from '#lib/ChatFace.svelte';
  import { ApiError } from '#lib/erachat/api';
  import { chat as era } from '#lib/erachat/store.svelte';
  import type { Conversation, Member } from '#lib/erachat/types';

  // Anggota komunitas perusahaan dan perannya. Siapa anggotanya diatur daftar karyawan; perannya hanya bisa diubah pemilik (dicek server EraChat).
  let { home, onclose }: { home: Conversation; onclose: () => void } = $props();
  const modal = (el: HTMLDialogElement) => el.showModal();
  const LABEL = { owner: 'Pemilik', admin: 'Admin', member: 'Anggota' }, RANK = { owner: 0, admin: 1, member: 2 };
  let q = $state(''), busy = $state(''), error = $state('');
  const all = $derived(era.members[home.id]);
  const nameOf = (m: Member) => era.nick(m.user_id, m.display_name);
  const list = $derived((all ?? []).filter((m) => `${nameOf(m)} ${m.username}`.toLowerCase().includes(q.trim().toLowerCase()))
    .sort((a, b) => RANK[a.role] - RANK[b.role] || nameOf(a).localeCompare(nameOf(b), 'id')));

  // svelte-ignore state_referenced_locally
  era.loadMembers(home.id).catch(() => (error = 'Gagal memuat anggota. Tutup, lalu coba lagi.'));

  async function setRole(m: Member, role: 'admin' | 'member') {
    busy = m.user_id; error = '';
    try { await era.setRole(home.id, m.user_id, role); }
    catch (err) { error = err instanceof ApiError && err.status === 403 ? 'Hanya pemilik komunitas yang bisa mengubah hak akses.' : 'Gagal mengubah hak akses. Coba lagi.'; }
    finally { busy = ''; }
  }
</script>

<dialog {@attach modal} aria-labelledby="cm-title" class="m-auto w-[min(94vw,30rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" {onclose}>
  <div class="flex max-h-[85vh] flex-col gap-3 p-5">
    <div class="flex items-start gap-3">
      <div class="min-w-0 flex-1"><h2 id="cm-title" class="font-semibold">Anggota &amp; hak akses</h2>
        <p class="text-sm text-slate-500">{home.my_role === 'owner' ? 'Admin bisa menambah channel dan menghapus pesan orang lain. Di EraChat, admin disebut moderator.' : 'Hanya pemilik komunitas yang bisa mengubah hak akses.'}</p></div>
      <button type="button" class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg text-lg text-slate-500 hover:bg-slate-100" title="Tutup" aria-label="Tutup" onclick={onclose}><i class="icon-x"></i></button>
    </div>
    <input class="input" type="search" placeholder="Cari anggota" aria-label="Cari anggota" bind:value={q} />
    {#if error}<p class="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700" role="alert">{error}</p>{/if}
    <ul class="min-h-0 flex-1 overflow-y-auto" aria-label="Anggota komunitas">
      {#each list as m (m.user_id)}
        <li class="flex items-center gap-3 py-2">
          <ChatFace id={m.user_id} name={nameOf(m)} online={m.online} class="h-9 w-9 text-xs" />
          <span class="min-w-0 flex-1"><span class="block truncate text-sm font-semibold">{nameOf(m)}</span><span class="block truncate text-xs text-slate-500">@{m.username}</span></span>
          <span class="badge {m.role === 'member' ? 'badge-neutral' : 'badge-primary'}">{LABEL[m.role]}</span>
          {#if home.my_role === 'owner' && m.role !== 'owner'}
            <button type="button" class="shrink-0 rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs font-semibold hover:bg-slate-100 disabled:opacity-50" disabled={!!busy} aria-label="{m.role === 'member' ? 'Jadikan admin' : 'Cabut admin'}: {nameOf(m)}" onclick={() => setRole(m, m.role === 'member' ? 'admin' : 'member')}>{m.role === 'member' ? 'Jadikan admin' : 'Cabut admin'}</button>
          {/if}
        </li>
      {:else}{#if !error}<li class="py-6 text-center text-sm text-slate-500">{all ? 'Tidak ada yang cocok.' : 'Memuat…'}</li>{/if}{/each}
    </ul>
  </div>
</dialog>
