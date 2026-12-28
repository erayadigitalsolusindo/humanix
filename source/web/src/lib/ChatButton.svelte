<script lang="ts">
  // Tombol Chat di bilah atas (kerangka HR dan portal). Juga yang menghidupkan chatnya; panelnya digambar ChatHost.
  import { onMount } from 'svelte';
  import { notify } from '#lib/alerts.svelte.ts';
  import { auth } from '#lib/auth.svelte';
  import { chat, closeChat, resumeChat, syncChat } from '#lib/chat.svelte.ts';

  // onlink: buka tempat menghubungkan akun.
  let { onlink, onopen }: { onlink: () => void; onopen?: () => void } = $props();

  const sync = async () => { if (auth.me) await syncChat(auth.me.account.id); };
  onMount(() => {
    void resumeChat(auth.me!.account.id).then(sync); // sisa akun lain diakhiri dulu
    const retry = setInterval(() => { if (!chat.status) void sync(); }, 60_000);
    return () => clearInterval(retry);
  });

  export async function toggle() {
    if (chat.open) return closeChat();
    if (!chat.status?.linked) await sync(); // mungkin baru saja dihubungkan
    if (!chat.status?.linked || !chat.status.url) {
      onlink();
      return notify('info', auth.hr ? 'Hubungkan dulu akun EraChat Anda di Profil Saya, bagian EraChat.' : 'Hubungkan dulu akun EraChat Anda.', undefined, 8000);
    }
    onopen?.();
    chat.open = true;
  }
</script>

{#if chat.status?.enabled}<button id="chat-button" class="relative flex h-10 w-10 items-center justify-center rounded-full text-lg {chat.open ? 'bg-primary-800 text-[#fff]' : 'bg-primary-100 text-primary-900'} hover:opacity-80" title="Chat" aria-label="Chat{chat.unread > 0 ? `, ${chat.unread} belum dibaca` : ''}" aria-expanded={chat.open} aria-controls="chat-panel" onclick={toggle}><i class="icon-message-circle"></i>{#if chat.unread > 0}<span class="absolute -right-1 -top-1 min-w-4 rounded-full bg-red-600 px-1 text-center text-[10px] font-bold leading-4 text-[#fff]">{chat.unread > 99 ? '99+' : chat.unread}</span>{/if}</button>{/if}
