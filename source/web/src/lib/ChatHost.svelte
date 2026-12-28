<script lang="ts">
  // Tempat panel Chat; induknya harus "relative overflow-hidden". Dimuat terpisah: halaman tanpa chat tidak ikut mengunduhnya.
  import { chat, closeChat } from '#lib/chat.svelte.ts';
</script>

{#if chat.session}{#key chat.session}{#await import('#lib/ChatPanel.svelte') then { default: ChatPanel }}<ChatPanel session={chat.session} onclose={closeChat} />{:catch}{#if chat.open}<p id="chat-panel" class="absolute inset-x-0 bottom-0 z-30 bg-white p-4 text-center text-sm text-slate-700 shadow-2xl" role="alert">Chat gagal dimuat. Muat ulang halaman ini.</p>{/if}{/await}{/key}{/if}
