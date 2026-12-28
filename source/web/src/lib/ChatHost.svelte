<script lang="ts">
  // Satu-satunya panel Chat, di kerangka terluar: berpindah antara portal dan HR tidak melepasnya, jadi panggilan jalan terus.
  // Letaknya mengikuti ChatSlot halaman yang tampil. Dimuat terpisah: halaman tanpa chat tidak ikut mengunduhnya.
  import { chat } from '#lib/chat.svelte.ts';
</script>

{#if chat.session}
  <div class="pointer-events-none fixed inset-x-0 z-40 overflow-hidden sm:z-20 {chat.area ? '' : 'invisible'}" style="top:{chat.area?.top ?? 0}px;bottom:{chat.area?.bottom ?? 0}px">
    {#key chat.session}{#await import('#lib/ChatPanel.svelte') then { default: ChatPanel }}<ChatPanel session={chat.session} />{:catch}{#if chat.open}<p id="chat-panel" class="pointer-events-auto absolute inset-x-0 bottom-0 bg-white p-4 text-center text-sm text-slate-700 shadow-2xl" role="alert">Chat gagal dimuat. Muat ulang halaman ini.</p>{/if}{/await}{/key}
  </div>
{/if}
