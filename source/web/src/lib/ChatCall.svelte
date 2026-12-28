<script lang="ts">
  import ChatFace from '#lib/ChatFace.svelte';
  import { startRing } from '#lib/erachat/ringtone';
  import { chat as era } from '#lib/erachat/store.svelte';
  import { clock, quality, stream } from '#lib/erachat/ui';
  import { voice } from '#lib/erachat/voice.svelte';

  // Panggilan berdua. small: hanya bilah di atas percakapan. Elemen video tetap terpasang karena juga memutar suaranya.
  let { small = $bindable() }: { small: boolean } = $props();
  const c = $derived(era.calls);
  const peerId = $derived(era.convs.find((x) => x.id === c.convId)?.peer?.id ?? '');
  const picture = $derived(c.phase === 'active' && (c.video || c.peerSharing));
  const canShare = !!navigator.mediaDevices?.getDisplayMedia;
  const collapsed = $derived(small && c.phase !== 'incoming');
  let now = $state(Date.now());

  $effect(() => (c.phase === 'incoming' && era.status !== 'dnd' ? startRing() : undefined));
  $effect(() => {
    if (c.phase !== 'active') return;
    const beat = () => { now = Date.now(); void c.measure(); };
    beat();
    const t = setInterval(beat, 1000);
    return () => clearInterval(t);
  });
  $effect(() => { if (!c.busy) small = false; }); // panggilan berikutnya mulai besar lagi
  function accept() {
    void era.groupCall.leave();
    void c.accept();
    void era.open(c.convId);
  }
</script>

{#snippet btn(icon: string, label: string, run: () => void, tone: 'plain' | 'off' | 'end' | 'ok' = 'plain')}
  <button type="button" class="flex w-16 flex-col items-center gap-1.5 text-[11px] text-[#fff]" aria-pressed={tone === 'off' || undefined} onclick={run}><span class="flex h-12 w-12 items-center justify-center rounded-full text-xl {tone === 'end' ? 'bg-[#dc2626] hover:bg-[#b91c1c]' : tone === 'ok' ? 'bg-[#15803d] hover:bg-[#166534]' : tone === 'off' ? 'bg-[#fff] text-[#111827]' : 'bg-[#fff]/15 hover:bg-[#fff]/25'}"><i class="icon-{icon}" aria-hidden="true"></i></span>{label}</button>
{/snippet}

{#if c.busy}
  <section aria-label="Panggilan" class={collapsed ? 'flex items-center gap-2 bg-[#15803d] px-3 py-1.5 text-sm text-[#fff]' : 'absolute inset-0 z-30 flex flex-col bg-[#0f172a] text-[#fff]'}>
    {#if c.phase === 'active' || c.video}
      <!-- svelte-ignore a11y_media_has_caption -->
      <video class={collapsed || !picture ? 'sr-only' : `absolute inset-0 h-full w-full ${c.peerSharing ? 'object-contain' : 'object-cover'}`} autoplay playsinline muted={voice.deafened} use:stream={c.remote}></video>
    {/if}
    {#if collapsed}
      <button type="button" class="flex min-w-0 flex-1 items-center gap-2 text-left" onclick={() => (small = false)}><i class="icon-phone" aria-hidden="true"></i><span class="min-w-0 flex-1 truncate font-semibold">{c.peerName}</span><span class="tabular-nums">{c.since ? clock(now - c.since) : c.info}</span><i class="icon-maximize-2" aria-hidden="true"></i><span class="sr-only">Tampilkan panggilan</span></button>
      <button type="button" class="flex h-7 w-7 items-center justify-center rounded-full bg-[#dc2626]" aria-label="Akhiri" title="Akhiri" onclick={() => c.hangup()}><i class="icon-phone-off"></i></button>
    {:else}
      <div class="relative z-10 flex items-start justify-between p-3 text-xs">
        <span class="rounded-full bg-[#000]/40 px-3 py-1.5 font-semibold">{c.video ? 'Panggilan video' : 'Panggilan suara'}{#if c.phase === 'active' && c.rtt !== null} · {quality(c.rtt).label}{/if}</span>
        {#if c.phase !== 'incoming'}<button type="button" class="flex h-8 w-8 items-center justify-center rounded-full bg-[#000]/40 text-base hover:bg-[#000]/60" title="Kecilkan panggilan" aria-label="Kecilkan panggilan" onclick={() => (small = true)}><i class="icon-minimize-2"></i></button>{/if}
      </div>
      <div class="relative z-10 flex flex-1 flex-col items-center text-center {picture ? 'justify-start' : 'justify-center'}">
        {#if !picture}<ChatFace id={peerId} name={c.peerName} class="mb-4 h-24 w-24 text-3xl" />{/if}
        <h3 class="text-lg font-bold !leading-7 !text-[#fff] {picture ? 'rounded-full bg-[#000]/40 px-3 text-sm' : ''}">{c.peerName}</h3>
        <p class="mt-1 text-sm {picture ? 'rounded-full bg-[#000]/40 px-3' : 'opacity-80'}" role="status">{c.info || (c.sharing ? 'Anda membagikan layar' : c.peerSharing ? 'Membagikan layar' : 'Tersambung')}</p>
        {#if c.since}<p class="mt-1 text-sm tabular-nums {picture ? 'rounded-full bg-[#000]/40 px-3' : 'opacity-80'}" role="timer" aria-label="Lama panggilan">{clock(now - c.since)}</p>{/if}
      </div>
      {#if c.video && c.local && c.phase !== 'incoming'}<video class="absolute bottom-32 right-3 z-10 h-32 w-24 rounded-xl border border-[#fff]/30 bg-[#000] object-cover {c.camOff ? 'opacity-0' : ''}" autoplay playsinline muted use:stream={c.local}></video>{/if}
      <div class="relative z-10 flex flex-wrap items-start justify-center gap-2 bg-gradient-to-t from-[#000]/60 p-4 pb-6">
        {#if c.phase === 'incoming'}
          {@render btn('phone-off', 'Tolak', () => c.reject(), 'end')}
          {@render btn(c.video ? 'video' : 'phone', 'Terima', accept, 'ok')}
        {:else}
          {@render btn(voice.muted ? 'mic-off' : 'mic', voice.muted ? 'Mic mati' : 'Mic', () => era.toggleMute(), voice.muted ? 'off' : 'plain')}
          {#if c.video}{@render btn(c.camOff ? 'video-off' : 'video', c.camOff ? 'Kamera mati' : 'Kamera', () => c.toggleCamera(), c.camOff ? 'off' : 'plain')}{/if}
          {#if c.video && c.cameraCount > 1 && !c.sharing}{@render btn('switch-camera', 'Ganti kamera', () => void c.switchCamera())}{/if}
          {#if canShare && c.phase === 'active'}{@render btn('monitor-up', c.sharing ? 'Berhenti berbagi' : 'Bagikan layar', () => void c.toggleShare(), c.sharing ? 'off' : 'plain')}{/if}
          {@render btn('phone-off', 'Akhiri', () => c.hangup(), 'end')}
        {/if}
      </div>
    {/if}
  </section>
{:else if c.info}
  <p class="flex items-center gap-2 bg-slate-100 px-3 py-2 text-sm text-slate-700" role="status"><i class="icon-phone-off" aria-hidden="true"></i><span class="flex-1">{c.info}</span><button type="button" aria-label="Tutup" onclick={() => (c.info = '')}><i class="icon-x"></i></button></p>
{/if}
