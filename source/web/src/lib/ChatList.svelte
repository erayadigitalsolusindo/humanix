<script lang="ts">
  import { ask } from '#lib/alerts.svelte.ts';
  import ChatFace from '#lib/ChatFace.svelte';
  import { bots, botUnread, box, type BotLink, type BotMessage, type Coworker } from '#lib/erachat/bots.svelte';
  import { MAIN, sections } from '#lib/erachat/channels';
  import { chat as era } from '#lib/erachat/store.svelte';
  import type { Conversation } from '#lib/erachat/types';
  import { shortTime } from '#lib/erachat/ui';
  import { webUrl } from '#lib/next';

  let { tab = $bindable(), shown }: { tab: 'chat' | 'news'; shown: boolean } = $props();
  const links = $derived(box.links);
  const keyOf = (l: BotLink) => `${l.bot}/${l.company_id}`;
  let people = $state<Record<string, Coworker[]>>({}); // per perusahaan yang terhubung
  let news = $state<Record<string, BotMessage[]>>({});
  let q = $state(''), error = $state('');
  const match = (s: string) => s.toLowerCase().includes(q.trim().toLowerCase());

  $effect(() => {
    if (!shown) return; // daftar dimuat lagi tiap panel dibuka: rekan bisa baru saja menghubungkan akunnya
    for (const l of links ?? []) bots.coworkers(l).then((got) => (people[keyOf(l)] = got), () => (error = 'Gagal memuat rekan kerja.'));
  });
  $effect(() => {
    if (!shown || tab !== 'news') return;
    for (const l of links ?? []) void readNews(l, l.unread);
  });
  async function readNews(l: BotLink, unread: number) {
    try {
      const got = await bots.messages(l);
      news[keyOf(l)] = got;
      if (unread && got[0]) await bots.read(l, got[0].id);
    } catch { error = 'Gagal memuat notifikasi.'; }
  }

  const direct = (id: string | null) => era.convs.find((c) => c.type === 'direct' && !c.parent_id && c.peer?.id === id);
  const listOf = (l: BotLink) => (people[keyOf(l)] ?? []).filter((p) => match(`${p.name} ${p.position} ${p.department}`));
  /** Yang belum dibaca dulu, lalu percakapan terbaru, lalu nama. */
  const active = (l: BotLink) => listOf(l).filter((p) => p.user_id).map((p) => ({ ...p, c: direct(p.user_id) }))
    .sort((a, b) => +!!b.c?.unread - +!!a.c?.unread || (b.c?.last_message ? b.c.updated_at : '').localeCompare(a.c?.last_message ? a.c.updated_at : '') || a.name.localeCompare(b.name, 'id'));
  const waiting = (l: BotLink) => listOf(l).filter((p) => !p.user_id);
  const home = (l: BotLink) => era.convs.find((c) => c.id === l.community_id);
  const groups = (h: Conversation) => sections(h, era.threadsOf(h.id), { q }).filter((s) => s.items.length);
  const icon = (c: Conversation) => (!c.is_channel && c.parent_id ? 'corner-down-right' : c.channel_type === 'voice' ? 'volume-2' : c.channel_type === 'stage' ? 'megaphone' : 'hash');

  async function talk(id: string) {
    error = '';
    try { await era.startChat(id); } catch { error = 'Percakapan tidak bisa dibuka. Coba lagi.'; }
  }
  async function signOut() {
    if (await ask('Keluar dari EraChat di HR? Login HR Anda tetap jalan.')) await era.logout();
  }
</script>

{#snippet count(n: number)}{#if n}<span class="shrink-0 rounded-full bg-red-600 px-1.5 text-center text-[11px] font-bold leading-5 text-[#fff]" aria-label="{n} belum dibaca">{n > 99 ? '99+' : n}</span>{/if}{/snippet}

<div class="flex gap-1 border-b border-slate-200 px-3 pt-2" role="tablist" aria-label="Isi chat">
  {#each [{ k: 'chat' as const, label: 'Percakapan', n: era.unread }, { k: 'news' as const, label: 'Notifikasi', n: botUnread() }] as x (x.k)}
    <button type="button" role="tab" aria-selected={tab === x.k} class="-mb-px flex items-center gap-2 border-b-2 px-3 py-2 text-sm font-semibold {tab === x.k ? 'border-primary-600 text-primary-900' : 'border-transparent text-slate-500 hover:text-slate-800'}" onclick={() => (tab = x.k)}>{x.label}{@render count(x.n)}</button>
  {/each}
</div>

<div class="min-h-0 flex-1 overflow-y-auto">
  {#if error}<p class="m-3 rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700" role="alert">{error}</p>{/if}
  {#if !links}<p class="p-6 text-center text-sm text-slate-500" role="status">Memuat…</p>
  {:else if !links.length}
    <div class="p-6 text-center text-sm text-slate-600"><i class="icon-user-x mb-2 block text-3xl text-slate-400" aria-hidden="true"></i>Akun EraChat @{era.user?.username} belum terhubung ke data karyawan mana pun. Masuk dengan akun lain, atau hubungkan akun ini di Profil Saya.</div>
  {:else if tab === 'news'}
    {#each links as l (keyOf(l))}
      {#if links.length > 1}<h3 class="px-4 pt-4 text-xs font-bold uppercase tracking-wide text-slate-500">{l.company_name}</h3>{/if}
      <ul aria-label="Notifikasi {l.company_name}">
        {#each news[keyOf(l)] ?? [] as m (m.id)}
          {@const to = webUrl(m.url)}
          <li class="border-b border-slate-100"><svelte:element this={to ? 'a' : 'div'} class="flex items-start gap-3 px-4 py-3 text-sm {to ? 'hover:bg-primary-50' : ''}" href={to || undefined} target={to ? '_blank' : undefined} rel={to ? 'noopener noreferrer' : undefined}>
            <i class="icon-bell mt-0.5 text-primary-900" aria-hidden="true"></i><span class="min-w-0 flex-1"><span class="block text-slate-800 {m.read ? '' : 'font-semibold'}">{m.title}</span><time class="text-xs text-slate-500" datetime={m.created_at}>{shortTime(m.created_at)}</time></span>
          </svelte:element></li>
        {:else}<li class="p-6 text-center text-sm text-slate-500">{news[keyOf(l)] ? 'Belum ada notifikasi.' : 'Memuat…'}</li>{/each}
      </ul>
    {/each}
  {:else}
    <div class="sticky top-0 z-10 bg-white p-3">
      <div class="relative"><i class="icon-search pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-slate-400" aria-hidden="true"></i><input class="input !pl-9" type="search" placeholder="Cari rekan kerja atau channel" aria-label="Cari rekan kerja atau channel" bind:value={q} /></div>
    </div>
    {#each links as l (keyOf(l))}
      {@const h = home(l)}
      {#if links.length > 1}<h3 class="px-4 pt-3 text-sm font-bold text-primary-900">{l.company_name}</h3>{/if}
      {#if h}
        {#each groups(h) as s (s.id)}
          <h4 class="px-4 pb-1 pt-2 text-xs font-bold uppercase tracking-wide text-slate-500">{s.title || h.title}</h4>
          <ul>
            {#each s.items as c (c.id)}
              <li><button type="button" class="flex w-full items-center gap-2.5 px-4 py-2 text-left text-sm hover:bg-primary-50 {!c.is_channel && c.parent_id ? 'pl-9' : ''} {era.muted(c) ? 'opacity-60' : ''}" onclick={() => era.open(c.id)}>
                <i class="icon-{icon(c)} text-slate-400" aria-hidden="true"></i><span class="min-w-0 flex-1 truncate {c.unread ? 'font-bold text-slate-900' : 'text-slate-700'}">{c === h ? MAIN : era.convName(c)}</span>{@render count(c.unread)}
              </button></li>
            {/each}
          </ul>
        {/each}
      {/if}
      {@const rows = active(l)}{@const rest = waiting(l)}
      <h4 class="px-4 pb-1 pt-3 text-xs font-bold uppercase tracking-wide text-slate-500">Rekan kerja</h4>
      <ul aria-label="Rekan kerja {l.company_name}">
        {#each rows as p (p.user_id)}
          <li><button type="button" class="flex w-full items-center gap-3 px-4 py-2 text-left hover:bg-primary-50" onclick={() => talk(p.user_id!)}>
            <ChatFace id={p.user_id!} name={p.name} online={p.c?.peer?.online} class="h-10 w-10 text-sm" />
            <span class="min-w-0 flex-1"><span class="flex items-baseline gap-2"><span class="min-w-0 flex-1 truncate text-sm font-semibold text-slate-800">{p.name}</span>{#if p.c?.last_message}<time class="shrink-0 text-[11px] text-slate-500" datetime={p.c.updated_at}>{shortTime(p.c.updated_at)}</time>{/if}</span>
              <span class="block truncate text-xs {p.c?.unread ? 'font-semibold text-slate-800' : 'text-slate-500'}">{p.c?.last_message ? `${p.c.last_message.sender_id === era.user?.id ? 'Anda: ' : ''}${era.previewText(p.c.last_message)}` : [p.position, p.department].filter(Boolean).join(' · ') || 'Jabatan belum diisi'}</span></span>
            {@render count(p.c?.unread ?? 0)}
          </button></li>
        {:else}<li class="px-4 py-3 text-sm text-slate-500">{!people[keyOf(l)] ? 'Memuat…' : q.trim() ? 'Tidak ada yang cocok.' : 'Belum ada rekan yang menghubungkan akunnya.'}</li>{/each}
      </ul>
      {#if rest.length}
        <details class="px-4 py-2 text-sm"><summary class="cursor-pointer py-1 text-xs font-semibold text-slate-500 hover:text-slate-800">Belum terhubung ke EraChat ({rest.length})</summary>
          <ul>{#each rest as p}<li class="py-1 text-slate-500">{p.name}{p.position ? ` · ${p.position}` : ''}</li>{/each}</ul></details>
      {/if}
    {/each}
  {/if}
</div>
<div class="flex items-center gap-2 border-t border-slate-200 px-4 py-2 text-xs text-slate-500">
  <span class="min-w-0 flex-1 truncate">Masuk sebagai <b class="text-slate-700">@{era.user?.username}</b></span>
  <button type="button" class="rounded px-2 py-1 font-semibold text-slate-600 hover:bg-slate-100" onclick={signOut}>Keluar</button>
</div>
