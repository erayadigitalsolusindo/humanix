<script lang="ts">
  // Panel Chat yang bergeser dari kanan. Tetap hidup saat ditutup: percakapan, panggilan, dan angka belum dibaca jalan terus.
  import { onMount, untrack } from 'svelte';
  import { notify } from '#lib/alerts.svelte.ts';
  import { auth } from '#lib/auth.svelte';
  import { chat, closeChat, guarded, keepPlace, lastPlace, type ChatSession } from '#lib/chat.svelte.ts';
  import ChatCall from '#lib/ChatCall.svelte';
  import ChatFace from '#lib/ChatFace.svelte';
  import ChatList from '#lib/ChatList.svelte';
  import ChatLogin from '#lib/ChatLogin.svelte';
  import ChatRoom from '#lib/ChatRoom.svelte';
  import { endOtherPanel, hasStoredSession, refresh, setOnOtherAccount, setServer, usePanel } from '#lib/erachat/api';
  import { box } from '#lib/erachat/bots.svelte';
  import { chat as era } from '#lib/erachat/store.svelte';
  import { voice } from '#lib/erachat/voice.svelte';
  import { framed } from '#lib/tokens';

  let { session }: { session: ChatSession } = $props();
  const { url, key, account } = untrack(() => session); // induknya memasang ulang panel saat sesinya berganti
  let panel = $state<HTMLElement>();
  let lost = $state(false); // EraChat tidak menjawab, atau menolak halaman ini (EMBED_ORIGINS)
  let bare = $state(false); // server web HR belum memasang header CSP
  let focused = $state(false), small = $state(false);
  let gone = false;
  // Kembali ke tempat sebelum halaman dimuat ulang, begitu percakapannya (dan rekan kerjanya) diketahui.
  let back = $state.raw(lastPlace(account));
  if (back) { chat.drafts = back.drafts; chat.spot = back.spot; if (back.open) chat.open = true; }
  $effect(() => {
    if (!back || !era.convs.length) return;
    const c = era.convs.find((x) => x.id === back!.active);
    if (!back.active || !c || era.active) back = null;
    else if (era.reachable(c)) { back = null; void era.open(c.id).catch(() => {}); }
  });
  $effect(() => { // rekan kerja yang sudah tidak ada tidak ditunggu terus
    if (!back || !era.convs.length) return;
    const t = setTimeout(() => (back = null), 10_000);
    return () => clearTimeout(t);
  });
  $effect(() => { if (!back && era.user && era.convs.length) keepPlace({ account, open: chat.open, active: era.active, drafts: chat.drafts, spot: chat.spot }); });
  const g = era.groupCall;
  const roomName = (id: string) => { const c = era.convs.find((x) => x.id === id); return c ? era.convName(c) : 'suara'; };

  async function connect() {
    lost = bare = false; era.booting = true;
    try {
      if (!(await guarded())) { bare = lost = true; era.booting = false; return; }
      await era.boot();
      if (!era.user) {
        lost = hasStoredSession();
        if (!lost) await endOtherPanel(); // sesi yang ditinggalkan login HR lain di peramban ini
      }
    } catch { lost = true; }
    era.booting = false;
    if (gone) era.reset();
  }
  setServer(url);
  usePanel(key);
  box.only = true; // hanya komunitas perusahaan, bot, dan rekan kerja
  era.booting = true;
  setOnOtherAccount(() => setTimeout(() => { if (gone) return; era.reset(); usePanel(key); void connect(); }));

  onMount(() => {
    void connect();
    const seen = () => era.markVisible();
    const bye = (e: PageTransitionEvent) => { if (e.persisted) return; era.calls.hangup(); void era.groupCall.leave(); }; // lawan bicara langsung tahu tab ini ditutup
    document.addEventListener('visibilitychange', seen);
    window.addEventListener('focus', seen);
    window.addEventListener('pagehide', bye);
    return () => {
      gone = true;
      document.removeEventListener('visibilitychange', seen);
      window.removeEventListener('focus', seen);
      window.removeEventListener('pagehide', bye);
      era.reset();
    };
  });

  $effect(() => {
    if (!chat.open) return;
    untrack(() => {
      if (!panel?.contains(document.activeElement)) panel?.focus({ preventScroll: true }); // panel masih di luar layar: tanpa ini dasbor di belakangnya ikut tergeser
      if (era.user || era.booting) return;
      if (lost) void connect();
      else refresh().then((ok) => { if (ok) void connect(); }, () => {}); // sudah masuk di tab lain sementara itu
    });
  });
  // Pesan baru dianggap dibaca hanya bila pengguna memang sedang di panel ini, bukan di jendela HR di sebelahnya.
  $effect(() => { era.shown = chat.open && focused; if (era.shown) era.markVisible(); });
  $effect(() => { chat.unread = era.user ? era.unread : 0; });
  $effect(() => { if (era.calls.phase === 'incoming') chat.open = true; }); // berdering tanpa terlihat dari mana
  // Permintaan masuk ruang yang baru, selagi panel tertutup.
  let asked = new Set<string>();
  $effect(() => {
    const now = new Map(g.applicants.map((p) => [p.convId + p.id, p]));
    untrack(() => {
      for (const [k, p] of now) if (!asked.has(k) && !chat.open && !auth.locked) tell(`${p.name} minta masuk ke ruang ${roomName(p.convId)}`, () => (chat.open = true));
      asked = new Set(now.keys());
    });
  });
  const tell = (text: string, run: () => void) => { if (chat.say) chat.say(text, run); else notify('info', text, { label: 'Buka', run }); };
  $effect(() => {
    for (const p of era.popups) untrack(() => {
      era.dismissPopup(p.key);
      if (!p.convId || auth.locked || (chat.open && era.active === p.convId)) return; // tanpa convId = pesan Bot HR: sudah ada di lonceng HR
      const conv = p.convId;
      // Isi pesan sengaja tidak ditampilkan: layar HR bisa sedang dilihat orang lain.
      const text = p.tagged && p.who ? `${p.who} menandai Anda di ${p.title}` : `Pesan baru dari ${p.title}`, run = () => {
        chat.open = true;
        void era.open(conv).catch(() => {});
      };
      tell(text, run);
    });
  });
</script>

<aside bind:this={panel} id="chat-panel" aria-label="Chat" tabindex="-1" inert={!chat.open} onfocusin={() => (focused = true)} onfocusout={(e) => { if (e.relatedTarget && !e.currentTarget.contains(e.relatedTarget as Node)) focused = false; }}
  class="pointer-events-auto fixed inset-0 flex flex-col border-slate-200 bg-white text-slate-800 outline-none transition-[translate,width] duration-200 motion-reduce:transition-none {chat.area?.full ? '' : `sm:absolute sm:left-auto sm:border-l ${chat.wide ? 'sm:w-[min(64rem,100%)]' : 'sm:w-[27rem]'} ${chat.open ? 'shadow-2xl' : 'translate-x-full'}`}">
  <div class="flex items-center gap-2 border-b border-slate-200 px-3 py-2">
    <span class="flex h-6 w-6 items-center justify-center rounded-md bg-primary-800 text-sm text-white"><i class="icon-message-circle"></i></span>
    <h2 class="flex-1 text-sm font-semibold">Chat</h2>
    {#if era.user && !era.online}<span class="text-xs text-slate-500" role="status">Menyambung…</span>{/if}
    {#if chat.canWiden && (framed || !chat.area?.full)}<button type="button" class="{chat.area?.full ? 'flex' : 'hidden sm:flex'} h-9 w-9 items-center justify-center rounded-lg text-base text-slate-500 hover:bg-slate-100" title={chat.wide ? 'Kecilkan panel' : 'Lebarkan panel'} aria-label={chat.wide ? 'Kecilkan panel' : 'Lebarkan panel'} aria-pressed={chat.wide} onclick={() => (chat.wide = !chat.wide)}><i class="icon-{chat.wide ? 'minimize-2' : 'maximize-2'}"></i></button>{/if}
    <button type="button" class="flex h-9 w-9 items-center justify-center rounded-lg text-lg text-slate-500 hover:bg-slate-100" title="Tutup chat" aria-label="Tutup chat" onclick={closeChat}><i class="icon-x"></i></button>
  </div>
  <div class="relative flex min-h-0 flex-1 flex-col">
    {#if era.booting}<p class="m-auto text-sm text-slate-500" role="status">Memuat…</p>
    {:else if lost}
      <div class="m-auto flex flex-col items-center gap-3 p-6 text-center text-sm text-slate-600" role="alert">
        <i class="icon-wifi-off text-3xl text-slate-400" aria-hidden="true"></i><p>{bare ? 'Chat dimatikan karena pengaman halaman (header Content-Security-Policy) belum dipasang di server HR. Hubungi admin.' : 'EraChat tidak bisa dihubungi. Coba lagi, atau hubungi admin bila masih terjadi.'}</p>
        <button type="button" class="rounded-lg bg-primary-800 px-4 py-2 font-semibold text-[#fff] hover:opacity-90" onclick={connect}>Coba lagi</button>
        <a class="text-primary-900 hover:underline" href={url} target="_blank" rel="noopener">Buka EraChat di tab baru</a>
      </div>
    {:else if !era.user}<div class="flex min-h-0 flex-1 overflow-y-auto"><ChatLogin {url} /></div>
    {:else}
      <ChatCall bind:small />
      {#if g.inCall && era.active !== g.convId}
        <section aria-label="Ruang yang sedang diikuti" class="flex items-center gap-2 bg-[#15803d] px-3 py-1.5 text-sm text-[#fff]">
          <button type="button" class="flex min-w-0 flex-1 items-center gap-2 text-left" onclick={() => { g.expanded = true; void era.open(g.convId); }}><i class="icon-volume-2" aria-hidden="true"></i><span class="min-w-0 flex-1 truncate font-semibold">{roomName(g.convId)}</span><i class="icon-maximize-2" aria-hidden="true"></i><span class="sr-only">Buka ruang</span></button>
          {#if g.canSpeak}<button type="button" class="flex h-7 w-7 items-center justify-center rounded-full {voice.muted ? 'bg-[#fff] text-[#111827]' : 'bg-[#fff]/20'} disabled:opacity-40" title={voice.muted ? 'Nyalakan mic' : 'Matikan mic'} aria-label="Matikan mic" aria-pressed={voice.muted} disabled={g.busy || g.gagged} onclick={() => era.toggleMute()}><i class="icon-{voice.muted ? 'mic-off' : 'mic'}"></i></button>{/if}
          <button type="button" class="flex h-7 w-7 items-center justify-center rounded-full bg-[#dc2626] disabled:opacity-40" title="Keluar ruang" aria-label="Keluar ruang" disabled={g.busy} onclick={() => void g.leave()}><i class="icon-phone-off"></i></button>
        </section>
      {/if}
      {#each g.applicants.slice(0, 3) as p (p.convId + p.id)}
        <section aria-label="Permintaan masuk: {p.name}" class="flex items-center gap-2 border-b border-slate-200 bg-primary-50 px-3 py-2 text-sm">
          <ChatFace id={p.id} name={p.name} class="h-8 w-8 text-xs" /><span class="min-w-0 flex-1"><b class="block truncate">{p.name}</b><span class="block truncate text-xs text-slate-600">Minta masuk ke ruang {roomName(p.convId)}</span></span>
          <button type="button" class="shrink-0 rounded-lg bg-primary-800 px-3 py-1.5 text-xs font-semibold text-[#fff] hover:opacity-90" aria-label="Izinkan masuk: {p.name}" onclick={() => void g.answer(p.convId, p.id, true)}>Izinkan</button>
          <button type="button" class="shrink-0 rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-semibold hover:bg-slate-100" aria-label="Tolak: {p.name}" onclick={() => void g.answer(p.convId, p.id, false)}>Tolak</button>
        </section>
      {/each}
      {#if g.error}<p class="flex items-start gap-2 bg-red-50 px-3 py-2 text-xs text-red-700" role="alert"><span class="flex-1">{g.error}</span><button type="button" aria-label="Tutup pesan galat" onclick={() => (g.error = '')}><i class="icon-x"></i></button></p>{/if}
      {#if era.active}{#key era.active}<ChatRoom id={era.active} {url} />{/key}{:else}<ChatList shown={chat.open} />{/if}
    {/if}
  </div>
  <div id="gc-audio" hidden></div><!-- suara peserta ruang, diisi era.groupCall -->
</aside>
