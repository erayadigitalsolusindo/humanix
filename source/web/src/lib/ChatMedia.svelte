<script lang="ts">
  import { downloadUrl, fmtSize, isInline } from '#lib/erachat/media';
  import type { Message } from '#lib/erachat/types';
  import { webUrl } from '#lib/next';

  // Lampiran sebuah pesan. Alamat unduhnya hanya berlaku semenit, jadi diminta saat ditampilkan (gambar, video, audio) atau saat diklik.
  let { media }: { media: NonNullable<Message['media']> } = $props();
  const id = $derived(media.id), mime = $derived(media.mime_type); // pesan yang diperbarui adalah objek baru: berkas yang sama jangan dimuat ulang
  let src = $state(''), failed = $state(false), big = $state(false);
  $effect(() => {
    if (isInline(mime)) downloadUrl(id).then((u) => (src = u), () => (failed = true));
  });
  async function download() {
    const tab = window.open('', '_blank'); // sebelum menunggu server; setelah itu peramban memblokirnya
    if (tab) tab.opener = null;
    try { const u = webUrl(await downloadUrl(id)); if (!u) throw new Error('alamat berkas tidak sah'); if (tab) tab.location.href = u; } catch { tab?.close(); failed = true; }
  }
</script>

{#if failed}<em class="text-xs opacity-75">Lampiran tidak dapat dimuat.</em>
{:else if !isInline(mime)}
  <button type="button" class="flex max-w-full items-center gap-2.5 rounded-lg border border-current/20 bg-current/5 px-3 py-2 text-left hover:bg-current/10" onclick={download}>
    <i class="icon-file-text text-xl" aria-hidden="true"></i><span class="min-w-0"><span class="block truncate text-[13px] font-semibold">{media.filename || 'Berkas'}</span><span class="text-[11px] opacity-75">{fmtSize(media.size_bytes)}</span></span><i class="icon-download" aria-hidden="true"></i>
  </button>
{:else if !src}<span class="flex h-32 w-52 max-w-full items-center justify-center rounded-lg bg-current/5 text-xs">Memuat…</span>
{:else if mime.startsWith('image/')}
  <button type="button" class="block max-w-full cursor-zoom-in" aria-label="Perbesar gambar {media.filename}" onclick={() => (big = true)}><img {src} alt={media.filename} class="max-h-72 max-w-full rounded-lg" onerror={() => (failed = true)} /></button>
{:else if mime.startsWith('video/')}
  <!-- svelte-ignore a11y_media_has_caption -->
  <video {src} controls preload="metadata" class="max-h-72 max-w-full rounded-lg"></video>
{:else}<audio {src} controls preload="metadata" class="h-10 w-64 max-w-full"></audio>{/if}

{#if big}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions (Escape berbuat sama) -->
  <dialog class="m-0 flex h-dvh max-h-none w-screen max-w-none items-center justify-center bg-[#000]/85 p-6" aria-label="Gambar {media.filename}" {@attach (el: HTMLDialogElement) => el.showModal()} onclose={() => (big = false)} onclick={(e) => e.currentTarget.close()} onkeydown={(e) => e.stopPropagation()}>
    <img {src} alt={media.filename} class="max-h-full max-w-full object-contain" />
    <button type="button" class="absolute right-4 top-4 flex h-10 w-10 items-center justify-center rounded-full bg-[#fff]/15 text-xl text-[#fff] hover:bg-[#fff]/25" aria-label="Tutup gambar"><i class="icon-x"></i></button>
  </dialog>
{/if}
