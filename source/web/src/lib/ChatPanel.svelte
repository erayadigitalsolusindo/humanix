<script lang="ts">
  // Panel Chat yang bergeser dari kanan. Iframe tetap hidup saat panel ditutup: percakapan, panggilan, dan angka belum dibaca jalan terus.
  import { onMount } from 'svelte';
  import { chat, fromChat } from '#lib/chat.svelte.ts';
  import { touchIdle } from '#lib/idle.ts';
  import { theme } from '#lib/theme.svelte.ts';

  let { onclose }: { onclose: () => void } = $props();
  let frame = $state<HTMLIFrameElement>();
  let failed = $state(!isSecureContext); // tanpa HTTPS peramban mematikan enkripsi dan mikrofon di dalam iframe
  let answered = false;
  let timer: ReturnType<typeof setTimeout>;

  const send = () => frame?.contentWindow?.postMessage({ erachat: 'panel', open: chat.open, light: !theme.dark }, new URL(chat.src).origin);
  $effect(() => { void [chat.open, theme.dark]; if (answered) send(); });
  $effect(() => { if (chat.open) frame?.focus(); });

  function loaded() {
    send();
    clearTimeout(timer);
    // Iframe yang diblokir juga "selesai dimuat", jadi hanya jawabannya yang membuktikan EraChat tampil.
    if (!answered) timer = setTimeout(() => (failed = true), 10_000);
  }
  onMount(() => {
    let ringing = false;
    const got = (e: MessageEvent) => {
      const m = fromChat(e, frame?.contentWindow, chat.src);
      if (!m) return;
      if (m.type === 'active') touchIdle();
      else if (m.type === 'close') onclose();
      else {
        answered = true;
        failed = false;
        clearTimeout(timer);
        chat.unread = m.unread;
        if (m.ringing && !ringing) chat.open = true; // berdering tanpa terlihat dari mana
        ringing = m.ringing;
      }
    };
    window.addEventListener('message', got);
    return () => { window.removeEventListener('message', got); clearTimeout(timer); };
  });
</script>

<aside id="chat-panel" aria-label="Chat" inert={!chat.open} class="fixed inset-0 z-40 flex flex-col border-slate-200 sm:absolute sm:left-auto sm:z-30 sm:border-l bg-white shadow-2xl transition-[translate] duration-200 motion-reduce:transition-none sm:w-[27rem] {chat.open ? '' : 'translate-x-full'}">
  <div class="flex items-center gap-2 border-b border-slate-200 px-3 py-2">
    <span class="flex h-6 w-6 items-center justify-center rounded-md bg-primary-800 text-sm text-white"><i class="icon-message-circle"></i></span>
    <h2 class="flex-1 text-sm font-semibold">Chat</h2>
    <button type="button" class="flex h-9 w-9 items-center justify-center rounded-lg text-lg text-slate-500 hover:bg-slate-100" title="Tutup chat" aria-label="Tutup chat" onclick={onclose}><i class="icon-x"></i></button>
  </div>
  {#if failed}
    <div class="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center text-sm" role="alert">
      <p>EraChat tidak bisa ditampilkan di sini. Coba muat ulang halaman, atau hubungi admin bila masih terjadi.</p>
      <a class="btn btn-outline btn-sm" href={new URL(chat.src).origin} target="_blank" rel="noopener">Buka EraChat di tab baru</a>
    </div>
  {/if}
  {#if isSecureContext}<iframe bind:this={frame} title="EraChat" src={chat.src} onload={loaded} class="min-h-0 w-full flex-1 border-0 {failed ? 'hidden' : ''}" allow="microphone; camera; display-capture; autoplay; clipboard-write; fullscreen"></iframe>{/if}
</aside>
