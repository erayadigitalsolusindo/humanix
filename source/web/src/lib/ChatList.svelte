<script lang="ts">
  import { onMount } from 'svelte';
  import { ask } from '#lib/alerts.svelte.ts';
  import ChatFace from '#lib/ChatFace.svelte';
  import ChatMembers from '#lib/ChatMembers.svelte';
  import { ApiError } from '#lib/erachat/api';
  import { bots, box, type BotLink, type Coworker } from '#lib/erachat/bots.svelte';
  import { MAIN, sections, type ChannelType } from '#lib/erachat/channels';
  import { chat as era } from '#lib/erachat/store.svelte';
  import type { Conversation } from '#lib/erachat/types';
  import { clock, shortTime } from '#lib/erachat/ui';

  let { shown }: { shown: boolean } = $props();
  const links = $derived(box.links);
  const keyOf = (l: BotLink) => `${l.bot}/${l.company_id}`;
  let people = $state<Record<string, Coworker[]>>({}); // per perusahaan yang terhubung
  let q = $state(''), error = $state('');
  const match = (s: string) => s.toLowerCase().includes(q.trim().toLowerCase());

  $effect(() => {
    if (!shown) return; // daftar dimuat lagi tiap panel dibuka: rekan bisa baru saja menghubungkan akunnya
    for (const l of links ?? []) bots.coworkers(l).then((got) => (people[keyOf(l)] = got), () => (error = 'Gagal memuat rekan kerja.'));
  });
  const direct = (id: string | null) => era.convs.find((c) => c.type === 'direct' && !c.parent_id && c.peer?.id === id);
  const listOf = (l: BotLink) => (people[keyOf(l)] ?? []).filter((p) => match(`${p.name} ${p.position} ${p.department}`));
  /** Yang belum dibaca dulu, lalu percakapan terbaru, lalu nama. */
  const active = (l: BotLink) => listOf(l).filter((p) => p.user_id).map((p) => ({ ...p, c: direct(p.user_id) }))
    .sort((a, b) => +!!b.c?.unread - +!!a.c?.unread || (b.c?.last_message ? b.c.updated_at : '').localeCompare(a.c?.last_message ? a.c.updated_at : '') || a.name.localeCompare(b.name, 'id'));
  const waiting = (l: BotLink) => listOf(l).filter((p) => !p.user_id);
  const home = (l: BotLink) => era.convs.find((c) => c.id === l.community_id);
  const groups = (h: Conversation) => sections(h, era.threadsOf(h.id), { q }).filter((s) => s.items.length);
  const icon = (c: Pick<Conversation, 'is_channel' | 'parent_id' | 'channel_type'>) => (!c.is_channel && c.parent_id ? 'corner-down-right' : c.channel_type === 'voice' ? 'volume-2' : c.channel_type === 'stage' ? 'megaphone' : 'hash');

  const g = era.groupCall;
  let now = $state(Date.now()); // lama ruang terbuka
  onMount(() => { const t = setInterval(() => (now = Date.now()), 1000); return () => clearInterval(t); });

  async function talk(id: string) {
    error = '';
    try { await era.startChat(id); } catch { error = 'Percakapan tidak bisa dibuka. Coba lagi.'; }
  }
  // Pemilik dan admin komunitas: channel baru dan hak akses, tanpa membuka EraChat.
  const tool = 'flex h-8 w-8 items-center justify-center rounded-lg text-base text-slate-500 hover:bg-slate-100 hover:text-slate-800';
  let managing = $state(''), adding = $state(''), name = $state(''), kind = $state<ChannelType>('text'), approval = $state(false), busy = $state(false); // managing, adding: id komunitas
  // Namanya di sini berbahasa Indonesia; di EraChat: Text, Voice, Stage.
  const KINDS: { id: ChannelType; label: string; note: string }[] = [
    { id: 'text', label: 'Teks', note: 'Kirim pesan, gambar, berkas, dan pesan suara.' },
    { id: 'voice', label: 'Suara', note: 'Ruang suara dan video. Semua anggota bisa masuk dan langsung bicara.' },
    { id: 'stage', label: 'Panggung', note: 'Untuk acara. Pemilik dan admin bicara, yang lain mendengarkan dan bisa angkat tangan.' }
  ];
  async function addChannel(group: string) {
    busy = true; error = '';
    try {
      const id = await era.createChannel(group, name.trim(), kind, '');
      adding = name = '';
      if (approval && kind !== 'text') {
        try { await era.setRoomApproval(group, id, true); }
        catch { error = 'Channel sudah dibuat, tetapi masuknya BELUM perlu izin. Buka channelnya, lalu tekan ikon gembok.'; return; }
      }
      era.open(id).catch(() => (error = 'Channel sudah dibuat, tetapi belum bisa dibuka. Pilih dari daftar.'));
    } catch (err) { error = err instanceof ApiError && err.status === 409 ? 'Maksimal 50 channel per komunitas, termasuk yang di Sampah EraChat.' : 'Gagal membuat channel. Coba lagi.'; }
    finally { busy = false; }
  }
  async function signOut() {
    if (await ask('Keluar dari EraChat di HR? Login HR Anda tetap jalan.')) await era.logout();
  }
</script>

{#snippet count(n: number)}{#if n}<span class="shrink-0 rounded-full bg-red-600 px-1.5 text-center text-[11px] font-bold leading-5 text-[#fff]" aria-label="{n} belum dibaca">{n > 99 ? '99+' : n}</span>{/if}{/snippet}

{#snippet off(icon: string, label: string, admin = false)}<i class="icon-{icon} {admin ? 'text-red-600' : 'text-slate-400'}" role="img" aria-label={label} title={label}></i>{/snippet}

<div class="min-h-0 flex-1 overflow-y-auto overscroll-contain">
  {#if error}<p class="m-3 rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700" role="alert">{error}</p>{/if}
  {#if !links}<p class="p-6 text-center text-sm text-slate-500" role="status">Memuat…</p>
  {:else if !links.length}
    <div class="p-6 text-center text-sm text-slate-600"><i class="icon-user-x mb-2 block text-3xl text-slate-400" aria-hidden="true"></i>Akun EraChat @{era.user?.username} belum terhubung ke data karyawan mana pun. Masuk dengan akun lain, atau hubungkan akun ini di Profil Saya.</div>
  {:else}
    <div class="sticky top-0 z-10 bg-white p-3">
      <div class="relative"><i class="icon-search pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-slate-400" aria-hidden="true"></i><input class="input !pl-9" type="search" placeholder="Cari rekan kerja atau channel" aria-label="Cari rekan kerja atau channel" bind:value={q} /></div>
    </div>
    {#each links as l (keyOf(l))}
      {@const h = home(l)}
      {#if links.length > 1}<h3 class="px-4 pt-3 text-sm font-bold text-primary-900">{l.company_name}</h3>{/if}
      {@const sects = h ? groups(h) : []}
      {#if h && (sects.length || era.manages(h))}
        <div class="flex items-center gap-1 pl-4 pr-3 pt-1">
          <h4 class="min-w-0 flex-1 truncate py-1 text-xs font-bold uppercase tracking-wide text-slate-500">{h.title}</h4>
          {#if era.manages(h)}
            <button type="button" class={tool} title="Anggota & hak akses" aria-label="Anggota & hak akses" onclick={() => (managing = h.id)}><i class="icon-user-cog"></i></button>
            <button type="button" class={tool} title="Channel baru" aria-label="Channel baru" aria-expanded={adding === h.id} onclick={() => { adding = adding === h.id ? '' : h.id; name = ''; kind = 'text'; approval = false; }}><i class="icon-{adding === h.id ? 'x' : 'plus'}"></i></button>
          {/if}
        </div>
        {#if managing === h.id && era.manages(h)}<ChatMembers home={h} onclose={() => (managing = '')} />{/if}
        {#if adding === h.id && era.manages(h)}
          <form class="flex flex-wrap gap-2 px-4 pb-2 pt-1" onsubmit={(e) => { e.preventDefault(); void addChannel(h.id); }}>
            {#if g.available}
              <fieldset class="flex w-full gap-1.5"><legend class="sr-only">Jenis channel</legend>
                {#each KINDS as t (t.id)}<label class="flex flex-1 cursor-pointer items-center justify-center gap-1.5 rounded-lg border px-2 py-1.5 text-xs font-semibold has-focus-visible:outline-2 {kind === t.id ? 'border-primary-800 bg-primary-100 text-primary-900' : 'border-slate-200 text-slate-600 hover:bg-slate-100'}"><input type="radio" class="sr-only" name="kind" value={t.id} bind:group={kind} /><i class="icon-{icon({ is_channel: true, channel_type: t.id })}" aria-hidden="true"></i>{t.label}</label>{/each}
              </fieldset>
              <p class="w-full text-xs text-slate-500">{kind === 'voice' && approval ? 'Ruang suara dan video. Anggota minta masuk dulu, lalu diizinkan pemilik atau admin.' : KINDS.find((t) => t.id === kind)?.note}</p>
              {#if kind !== 'text'}<label class="flex w-full cursor-pointer items-center gap-2 text-xs font-semibold text-slate-700"><input type="checkbox" bind:checked={approval} /><i class="icon-lock" aria-hidden="true"></i>Privat: masuk ruang perlu izin pemilik atau admin</label>{/if}
            {/if}
            <input {@attach (el) => el.focus()} class="input min-w-0 flex-1" placeholder="Nama channel" aria-label="Nama channel" bind:value={name} required maxlength="100" autocomplete="off" />
            <button class="shrink-0 rounded-lg bg-primary-800 px-3 text-sm font-semibold text-[#fff] hover:opacity-90 disabled:opacity-40" disabled={busy || !name.trim()}>Buat</button>
          </form>
        {/if}
        {#each sects as s (s.id)}
          {#if s.title}<h4 class="px-4 pb-1 pt-2 text-xs font-bold uppercase tracking-wide text-slate-500">{s.title}</h4>{/if}
          <ul>
            {#each s.items as c (c.id)}
              {@const room = g.people(c.id)}
              <li><button type="button" class="flex w-full items-center gap-2.5 px-4 py-2 text-left text-sm hover:bg-primary-50 {!c.is_channel && c.parent_id ? 'pl-9' : ''} {era.muted(c) ? 'opacity-60' : ''}" onclick={() => era.open(c.id)}>
                <i class="icon-{icon(c)} text-slate-400" aria-hidden="true"></i><span class="min-w-0 flex-1 truncate {c.unread ? 'font-bold text-slate-900' : 'text-slate-700'}">{c === h ? MAIN : era.convName(c)}</span>{#if c.room_approval}<i class="icon-lock text-xs text-slate-400" role="img" aria-label="Masuk perlu izin" title="Masuk ruangnya perlu izin"></i>{/if}{#if room.length}<time class="text-[11px] tabular-nums text-[#15803d]" title="Ruang terbuka">{clock(now - g.since(c.id))}</time>{/if}{@render count(c.unread)}
              </button>
                {#if room.length}
                  <ul class="mb-1 ml-10 mr-4" aria-label="Di {era.convName(c)}">
                    {#each room.slice(0, 10) as p (p.user_id)}
                      <li class="flex items-center gap-2 py-1 text-xs text-slate-600"><ChatFace id={p.user_id} name={p.display_name} class="h-5 w-5 text-[9px]" /><span class="min-w-0 flex-1 truncate">{p.display_name}</span>
                        {#if p.deafened || p.self_deafened}{@render off('headphone-off', p.deafened ? 'Ditulikan admin' : 'Suara dimatikan', p.deafened)}{:else if p.muted || p.self_muted}{@render off('mic-off', p.muted ? 'Mic dimatikan admin' : 'Mic mati', p.muted)}{/if}
                        {#if p.sharing}<span class="rounded bg-[#dc2626] px-1 text-[10px] font-bold text-[#fff]" title="Sedang membagikan layar">LAYAR</span>{/if}</li>
                    {/each}
                    {#if room.length > 10}<li class="py-1 text-xs text-slate-500">+{room.length - 10} orang lagi</li>{/if}
                  </ul>
                {/if}
              </li>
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
