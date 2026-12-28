<script lang="ts">
  // Chat satu halaman penuh. Terutama ditampilkan IAS dalam iframe (panel samping di sana), dengan pesan singkat dua arah:
  // ke IAS { erachat, open, unread, wide, notice }, dari IAS { erachat, open, theme, desk, active, go }.
  // Hanya situs di frame-ancestors (header CSP di source/deploy) yang bisa menampilkan halaman ini.
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { auth } from '#lib/auth.svelte';
  import { chat, closeChat, resumeChat, syncChat } from '#lib/chat.svelte.ts';
  import ChatSlot from '#lib/ChatSlot.svelte';
  import ErachatCard from '#lib/ErachatCard.svelte';
  import { touchIdle } from '#lib/idle';
  import { applyTheme } from '#lib/theme.svelte.ts';
  import { framed } from '#lib/tokens';

  let ready = $state(false);
  let gone = () => {}; // tombol "Buka" pada pemberitahuan terakhir

  // Isi pesan hanya untuk alamat IAS yang diatur di server HR.
  const post = (msg: object) => { if (framed && auth.me?.ias_web_url) window.parent.postMessage({ erachat: true, ...msg }, new URL(auth.me.ias_web_url).origin); };

  async function start() {
    if (!auth.me) await auth.init();
    if (!auth.me) {
      if (!framed) return void goto('/login?next=/chat', { replaceState: true });
      window.parent.postMessage({ erachat: true }, '*'); // tanpa isi: IAS cukup tahu tombolnya boleh tampil
    } else {
      if (!chat.session) await resumeChat(auth.me.account.id);
      await syncChat(auth.me.account.id);
    }
    ready = true;
  }

  onMount(() => {
    chat.open = !framed;
    if (framed) chat.say = (text, run) => { gone = run; post({ notice: text }); };
    void start();
    // Baru masuk ke HR atau baru menghubungkan akun di tab lain.
    const back = () => { if (!document.hidden && !chat.session) void start(); };
    const onmessage = (e: MessageEvent) => {
      if (!framed || e.source !== window.parent || !e.data?.erachat) return;
      const m = e.data as { open?: boolean; dark?: boolean; desk?: boolean; active?: boolean; go?: boolean };
      if (m.go) gone();
      if (typeof m.open === 'boolean') chat.open = m.open;
      if (typeof m.dark === 'boolean') applyTheme(m.dark);
      if (typeof m.desk === 'boolean') chat.canWiden = m.desk;
      if (m.active && auth.me) touchIdle(); // bekerja di IAS = masih di depan komputer
    };
    document.addEventListener('visibilitychange', back);
    window.addEventListener('message', onmessage);
    return () => { document.removeEventListener('visibilitychange', back); window.removeEventListener('message', onmessage); chat.say = null; };
  });
  $effect(() => { if (ready && auth.me && chat.status?.enabled) post({ open: chat.open, unread: chat.unread, wide: chat.wide }); });
  $effect(() => { if (ready && !framed && chat.session && !chat.open) void goto(auth.home, { replaceState: true }); });
  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && !e.defaultPrevented && chat.open && !document.querySelector('dialog[open]')) closeChat();
  }
</script>

<svelte:window {onkeydown} />
<svelte:head><title>Chat</title></svelte:head>

<div class="relative h-dvh bg-white">
  <ChatSlot full />
  {#if ready && !chat.session}
    <button type="button" class="absolute right-3 top-2 flex h-9 w-9 items-center justify-center rounded-lg text-lg text-slate-500 hover:bg-slate-100" title="Tutup chat" aria-label="Tutup chat" onclick={() => (framed ? closeChat() : goto(auth.home))}><i class="icon-x"></i></button>
    <main class="mx-auto flex h-full max-w-xl flex-col justify-center gap-3 p-6 text-center text-sm text-slate-600">
      {#if !auth.me}
        <p>Chat memakai akun Eraya HR. Masuk dulu ke Eraya HR, lalu kembali ke sini.</p>
        <a class="font-semibold text-primary-900 hover:underline" href="/login" target="_blank" rel="noopener">Masuk ke Eraya HR</a>
      {:else if chat.status?.enabled}<div class="text-left"><ErachatCard /></div>
      {:else}<p>Chat belum bisa dipakai oleh akun ini. Hubungi admin HR.</p>{/if}
    </main>
  {:else if !ready}<p class="p-8 text-center text-sm text-slate-500" role="status">Memuat…</p>{/if}
</div>
