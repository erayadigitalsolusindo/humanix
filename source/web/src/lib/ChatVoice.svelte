<script lang="ts">
  import ChatFace from '#lib/ChatFace.svelte';
  import ChatPerson from '#lib/ChatPerson.svelte';
  import { roomLabel } from '#lib/erachat/channels';
  import { people as prefs } from '#lib/erachat/people.svelte';
  import { chat as era } from '#lib/erachat/store.svelte';
  import type { Conversation } from '#lib/erachat/types';
  import { track } from '#lib/erachat/ui';
  import { voice } from '#lib/erachat/voice.svelte';

  // Ruang channel Voice atau Stage, di atas pesannya. Mesinnya (LiveKit, izin, peserta) ada di era.groupCall; suaranya diputar di #gc-audio (ChatPanel).
  let { conv }: { conv: Conversation } = $props();
  const g = $derived(era.groupCall);
  const label = $derived(roomLabel(conv));
  const stage = $derived(conv.channel_type === 'stage');
  const inside = $derived(g.convId === conv.id);
  const open = $derived(inside && g.expanded);
  const people = $derived(g.people(conv.id));
  const byId = $derived(new Map(people.map((p) => [p.user_id, p])));
  const me = $derived(byId.get(era.user?.id ?? ''));
  const hand = $derived(!!me?.hand_raised);
  const hands = $derived(people.filter((p) => p.hand_raised));
  const speakers = $derived(people.filter((p) => p.speaker));
  const isMember = (id: string) => era.members[conv.parent_id ?? '']?.find((m) => m.user_id === id)?.role === 'member'; // pemilik dan admin selalu boleh bicara
  const nameOf = (id: string) => (id === era.user?.id ? 'Anda' : era.senderName(conv.id, id) || 'Peserta');
  const talking = $derived(inside ? g.tiles.filter((t) => t.speaking) : []);
  const entry = $derived(g.entry(conv, era.manages(conv)));
  const summary = $derived(!inside && entry === 'waiting' ? 'Menunggu izin pemilik atau admin.' : !inside && entry === 'ask' && !people.length ? 'Kosong. Masuknya perlu izin pemilik atau admin.' : !people.length ? 'Kosong. Masuk saja, yang lain bisa menyusul.' : !stage ? `${g.names(conv.id)} di dalam`
    : `${speakers.length ? `Pembicara: ${g.list(speakers)}` : 'Belum ada pembicara'} · ${people.length - speakers.length} pendengar`);
  const caption = $derived(me?.deafened ? 'Anda ditulikan oleh pemilik atau admin' : g.gagged ? 'Mic Anda dimatikan oleh pemilik atau admin'
    : talking.length ? `${g.list(talking.map((t) => ({ user_id: t.id, display_name: nameOf(t.id) })))} sedang bicara` : '');
  let menu = $state<{ id: string; x: number; y: number } | null>(null);

  async function enter() {
    await g.enter(conv.id);
    if (g.convId === conv.id) g.expanded = true;
  }
  const full = (e: MouseEvent & { currentTarget: HTMLElement }) => {
    if (document.fullscreenElement) return void document.exitFullscreen();
    const box = e.currentTarget.closest<HTMLElement>('[data-video]')!, video = box.querySelector('video') as (HTMLVideoElement & { webkitEnterFullscreen?: () => void }) | null;
    if (box.requestFullscreen) void box.requestFullscreen().catch(() => {});
    else video?.webkitEnterFullscreen?.(); // iPhone: hanya videonya
  };
  const float = (e: MouseEvent & { currentTarget: HTMLElement }) => {
    const video = e.currentTarget.closest('[data-video]')!.querySelector('video')!;
    void (document.pictureInPictureElement === video ? document.exitPictureInPicture() : video.requestPictureInPicture()).catch(() => {}); // gambarnya belum ada
  };
</script>

{#snippet btn(icon: string, label: string, run: () => void, o: { off?: boolean; end?: boolean; disabled?: boolean; title?: string } = {})}
  <button type="button" class="flex h-10 w-10 shrink-0 items-center justify-center rounded-full text-lg disabled:opacity-40 {o.end ? 'bg-[#dc2626] hover:bg-[#b91c1c]' : o.off ? 'bg-[#fff] text-[#111827]' : 'bg-[#fff]/15 hover:bg-[#fff]/25'}" title={o.title ?? label} aria-label={label} aria-pressed={o.off} disabled={o.disabled} onclick={run}><i class="icon-{icon}"></i></button>
{/snippet}
{#snippet mic()}{@render btn(voice.muted ? 'mic-off' : 'mic', 'Matikan mic', () => era.toggleMute(), { off: voice.muted, disabled: g.busy || g.gagged, title: voice.muted ? 'Nyalakan mic' : 'Matikan mic' })}{/snippet}
{#snippet small(icon: string, label: string, run: (e: MouseEvent & { currentTarget: HTMLElement }) => void)}<button type="button" class="flex h-7 w-7 items-center justify-center rounded-full bg-[#000]/50 text-sm hover:bg-[#000]/80" title={label} aria-label={label} onclick={run}><i class="icon-{icon}"></i></button>{/snippet}

<section aria-label={label} class="flex min-h-0 flex-col {inside ? 'bg-[#0f172a] text-[#fff]' : 'border-b border-slate-200 bg-slate-50'} {open ? 'max-h-[65%] shrink-0' : ''}">
  <div class="flex items-center gap-2 px-3 py-2">
    <i class="icon-{stage ? 'megaphone' : 'volume-2'} text-lg" aria-hidden="true"></i>
    <div class="min-w-0 flex-1"><b class="block text-sm">{label}</b><p class="truncate text-xs opacity-80" title={summary}>{summary}</p></div>
    {#if inside}
      {#if !open}
        {#if g.canSpeak}{@render mic()}{/if}
        {@render btn('phone-off', 'Keluar ruang', () => void g.leave(), { end: true, disabled: g.busy })}
      {/if}
      {@render btn(open ? 'minimize-2' : 'maximize-2', open ? 'Kecilkan ruang' : 'Perbesar ruang', () => (g.expanded = !open))}
    {:else if entry === 'waiting'}<button type="button" class="shrink-0 rounded-lg border border-slate-300 px-4 py-2 text-sm font-semibold hover:bg-slate-100" onclick={() => void g.withdraw(conv.id)}>Batal minta</button>
    {:else}<button type="button" class="shrink-0 rounded-lg bg-primary-800 px-4 py-2 text-sm font-semibold text-[#fff] hover:opacity-90 disabled:opacity-40" disabled={g.busy || era.calls.busy} onclick={enter}>{g.busy ? 'Tunggu…' : entry === 'ask' ? 'Minta masuk' : 'Masuk'}</button>{/if}
  </div>

  {#if open}
    <div class="grid min-h-0 flex-1 auto-rows-max content-start grid-cols-[repeat(auto-fit,minmax(9rem,1fr))] gap-2 overflow-y-auto px-3 py-1">
      {#each g.tiles as t (t.id)}
        {@const p = byId.get(t.id)}{@const pref = prefs.of(t.id)}{@const picture = t.video && !pref.noVideo}
        <div data-video class="relative flex aspect-video items-center justify-center overflow-hidden rounded-xl bg-[#1e293b] ring-2 ring-inset {t.speaking ? 'ring-[#22c55e]' : 'ring-transparent'} {t.screen && picture ? 'col-span-full max-h-[45vh]' : 'w-full max-w-96 justify-self-center'}">
          {#if t.video && picture}<!-- svelte-ignore a11y_media_has_caption --><video class="h-full w-full {t.screen ? 'object-contain' : 'object-cover'}" autoplay playsinline muted use:track={t.video}></video>
          {:else}<ChatFace id={t.id} name={t.id === era.user?.id ? era.user.display_name : nameOf(t.id)} class="h-14 w-14 text-lg" />{/if}
          {#if t.speaking && picture}<span class="pointer-events-none absolute inset-0 rounded-xl ring-2 ring-inset ring-[#22c55e]"></span>{/if}
          {#if t.screen}<span class="absolute left-1.5 top-1.5 rounded bg-[#dc2626] px-1.5 text-[10px] font-bold leading-4">Berbagi layar</span>{/if}
          <span class="absolute bottom-1.5 left-1.5 flex max-w-[calc(100%-0.75rem)] items-center gap-1 rounded-full bg-[#000]/60 px-2 py-0.5 text-[11px]">
            {#if p?.muted}<i class="icon-mic-off text-[#fca5a5]" role="img" aria-label="Mic dimatikan admin" title="Mic dimatikan admin"></i>{:else if !t.mic}<i class="icon-mic-off" role="img" aria-label="Mic mati" title="Mic mati"></i>{/if}
            {#if p?.deafened}<i class="icon-headphone-off text-[#fca5a5]" role="img" aria-label="Ditulikan admin" title="Ditulikan admin"></i>{/if}
            <span class="truncate">{nameOf(t.id)}{pref.muted ? ' · dibisukan' : pref.volume < 1 ? ` · ${Math.round(pref.volume * 100)}%` : ''}</span>
          </span>
          <span class="absolute right-1.5 top-1.5 flex gap-1">
            {#if picture}{#if document.pictureInPictureEnabled}{@render small('picture-in-picture-2', 'Jendela mengambang', float)}{/if}{@render small('maximize', 'Layar penuh', full)}{/if}
            {#if t.id !== era.user?.id}{@render small('ellipsis', `Atur ${nameOf(t.id)}`, (e) => { const b = e.currentTarget.getBoundingClientRect(); menu = { id: t.id, x: b.right - 240, y: b.bottom + 4 }; })}{/if}
          </span>
        </div>
      {/each}
    </div>
    <p class="min-h-6 truncate px-3 pt-1 text-center text-xs opacity-80">{caption}</p>
    <div class="flex flex-wrap items-center justify-center gap-2 px-3 pb-3 pt-1">
      {#if g.canSpeak}
        {@render mic()}
        {@render btn(g.camOff ? 'video-off' : 'video', 'Matikan kamera', () => void g.toggleCamera(), { off: g.camOff, disabled: g.busy, title: g.camOff ? 'Nyalakan kamera' : 'Matikan kamera' })}
        {#if g.canShare}{@render btn('monitor-up', 'Bagikan layar', () => void g.toggleScreen(), { off: g.sharing, disabled: g.busy, title: g.sharing ? 'Berhenti membagikan layar' : 'Bagikan layar' })}{/if}
      {/if}
      {@render btn(voice.deafened ? 'headphone-off' : 'headphones', 'Matikan suara', () => era.toggleDeafen(), { off: voice.deafened, disabled: me?.deafened, title: voice.deafened ? 'Nyalakan suara' : 'Matikan suara' })}
      {@render btn('phone-off', 'Keluar ruang', () => void g.leave(), { end: true, disabled: g.busy })}
      {#if era.manages(conv)}<button type="button" class="h-10 rounded-full px-3 text-xs font-semibold text-[#fca5a5] hover:bg-[#fff]/10 disabled:opacity-40" disabled={g.busy} onclick={() => void g.end()}>Akhiri untuk semua</button>{/if}
    </div>
  {/if}

  {#if stage && (inside || (hands.length && era.manages(conv)))}
    <div class="flex max-h-40 shrink-0 flex-col gap-2 overflow-y-auto border-t px-3 py-2 text-xs {inside ? 'border-[#fff]/15' : 'border-slate-200'}">
      {#if inside}
        <div class="flex items-center gap-2">
          <p class="min-w-0 flex-1" role="status">{!g.canSpeak ? (hand ? 'Tangan Anda terangkat. Menunggu izin pemilik atau admin.' : 'Anda mendengarkan. Angkat tangan bila ingin bicara.') : voice.muted ? 'Anda boleh bicara. Nyalakan mic untuk mulai.' : 'Mic menyala. Semua di panggung mendengar Anda.'}</p>
          {#if !g.canSpeak}<button type="button" class="flex shrink-0 items-center gap-1.5 rounded-full px-3 py-2 font-semibold disabled:opacity-40 {hand ? 'bg-[#fff] text-[#111827]' : 'bg-[#fff]/15 hover:bg-[#fff]/25'}" aria-pressed={hand} disabled={g.busy} onclick={() => void g.raiseHand(!hand)}><i class="icon-hand" aria-hidden="true"></i>Angkat tangan</button>
          {:else if !era.manages(conv)}<button type="button" class="shrink-0 rounded-full bg-[#fff]/15 px-3 py-2 font-semibold hover:bg-[#fff]/25" onclick={() => void g.setSpeaker(conv.id, era.user!.id, false)}>Berhenti jadi pembicara</button>{/if}
        </div>
      {/if}
      {#if era.manages(conv)}
        <ul class="flex flex-col gap-1.5" aria-label="Izin bicara">
          {#each hands as p (p.user_id)}<li class="flex items-center gap-2"><i class="icon-hand" aria-hidden="true"></i><span class="min-w-0 flex-1 truncate">{p.display_name}</span><button type="button" class="rounded-full bg-[#15803d] px-3 py-1.5 font-semibold text-[#fff] hover:bg-[#166534]" aria-label="Izinkan bicara: {p.display_name}" onclick={() => void g.setSpeaker(conv.id, p.user_id, true)}>Izinkan bicara</button></li>{/each}
          {#each speakers.filter((p) => isMember(p.user_id)) as p (p.user_id)}<li class="flex items-center gap-2"><i class="icon-mic" aria-hidden="true"></i><span class="min-w-0 flex-1 truncate">{p.display_name}</span><button type="button" class="rounded-full border border-current px-3 py-1.5 font-semibold hover:opacity-80" aria-label="Jadikan pendengar: {p.display_name}" onclick={() => void g.setSpeaker(conv.id, p.user_id, false)}>Jadikan pendengar</button></li>{/each}
        </ul>
      {/if}
    </div>
  {/if}
</section>
{#if menu}{#key menu}<ChatPerson {...menu} name={nameOf(menu.id)} onclose={() => (menu = null)} />{/key}{/if}
