<script lang="ts">
  import ChatFace from '#lib/ChatFace.svelte';
  import ChatMedia from '#lib/ChatMedia.svelte';
  import { renderMarkdown } from '#lib/erachat/markdown';
  import { tags } from '#lib/erachat/mention';
  import { status } from '#lib/erachat/messages';
  import { chat as era } from '#lib/erachat/store.svelte';
  import type { Conversation, Message } from '#lib/erachat/types';

  let { m, conv, first, canSend, onreply, onedit, ondelete, onjump, onfail }: {
    m: Message; conv: Conversation; first: boolean; canSend: boolean; // first: pesan pertama dari rentetan pengirim yang sama
    onreply: () => void; onedit: () => void; ondelete: () => void; onjump: (id: string) => void; onfail: (text: string) => void;
  } = $props();
  const QUICK = ['👍', '❤️', '😂', '😮', '😢', '🙏'];
  const LABEL = { sending: 'Mengirim', failed: 'Gagal terkirim', sent: 'Terkirim', delivered: 'Sampai', read: 'Dibaca' };
  const ICON = { sending: 'clock', failed: 'circle-alert', sent: 'check', delivered: 'check-check', read: 'check-check' };

  const mine = $derived(m.sender_id === era.user?.id);
  const group = $derived(conv.type === 'group');
  const may = $derived(era.may(conv));
  const gone = $derived(m.type === 'deleted');
  const real = $derived(!m.pending && !m.failed && !gone);
  const quote = $derived(era.replyOf(m));
  const text = $derived(m.content && era.text(m));
  const st = $derived(!mine || gone ? null : m.pending || m.failed || !group ? status(m, conv.peer_last_delivered_seq, conv.peer_last_read_seq) : null);
  const name = $derived(era.senderName(conv.id, m.sender_id) || 'Seseorang');
  const reactions = $derived.by(() => {
    const by = new Map<string, { n: number; mine: boolean }>();
    for (const r of m.reactions ?? []) {
      const x = by.get(r.emoji) ?? { n: 0, mine: false };
      by.set(r.emoji, { n: x.n + 1, mine: x.mine || r.user_id === era.user?.id });
    }
    return [...by];
  });
  let picking = $state(false);

  async function react(emoji: string) {
    picking = false;
    try { await era.react(m, emoji); } catch { onfail('Reaksi gagal disimpan. Coba lagi.'); }
  }
  async function copy() {
    try { await navigator.clipboard.writeText(text); } catch { onfail('Teks tidak bisa disalin.'); }
  }
</script>

{#snippet tool(icon: string, label: string, run: () => void, danger = false)}<button type="button" class="flex h-7 w-7 items-center justify-center rounded-md text-sm {danger ? 'text-red-600 hover:bg-red-50' : 'text-slate-600 hover:bg-slate-100'}" title={label} aria-label={label} onclick={run}><i class="icon-{icon}"></i></button>{/snippet}

<div class="group/msg relative flex gap-2 px-3 {first ? 'mt-3' : 'mt-0.5'} {mine ? 'justify-end' : ''}" data-id={m.id}>
  {#if group && !mine}{#if first}<ChatFace id={m.sender_id} {name} class="mt-0.5 h-7 w-7 text-[11px]" />{:else}<span class="w-7 shrink-0"></span>{/if}{/if}
  <div class="flex min-w-0 max-w-[85%] flex-col {mine ? 'items-end' : 'items-start'}">
    <div class="bubble max-w-full rounded-2xl px-3 py-2 text-sm {mine ? 'mine rounded-br-md bg-primary-800 text-[#fff]' : `rounded-bl-md bg-slate-100 text-slate-800 ${tags(text, era.user?.username) ? 'ring-2 ring-primary-400' : ''}`}">
      {#if group && !mine && first}<b class="mb-0.5 block truncate text-xs text-primary-900">{name}</b>{/if}
      {#if quote}<button type="button" class="mb-1.5 block w-full rounded-md border-l-[3px] border-current/50 bg-current/10 px-2 py-1 text-left text-xs" onclick={() => onjump(quote.id)}><b class="block truncate">{quote.sender_id === era.user?.id ? 'Anda' : era.nick(quote.sender_id, quote.sender_name)}</b><span class="line-clamp-2 opacity-80">{era.previewText(quote)}</span></button>{/if}
      {#if gone}<em class="opacity-75">Pesan dihapus</em>{/if}
      {#if m.media && m.type !== 'e2ee'}<div class={m.content ? 'mb-1.5' : ''}><ChatMedia media={m.media} /></div>{/if}
      {#if text}<div class="md">{@html renderMarkdown(text)}</div>{/if}
      <span class="mt-0.5 flex items-center justify-end gap-1 text-[10.5px] leading-none opacity-75">
        {#if m.pinned_at}<i class="icon-pin" title="Dipin" role="img" aria-label="Dipin"></i>{/if}{#if m.edited_at}<span>diedit</span>{/if}
        <time datetime={m.created_at}>{new Date(m.created_at).toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' })}</time>
        {#if st}<i class="icon-{ICON[st]} text-xs {st === 'read' ? 'text-[#7dd3fc]' : ''}" role="img" title={LABEL[st]} aria-label={LABEL[st]}></i>{/if}
      </span>
    </div>
    {#if m.failed}<p class="mt-1 text-xs text-red-600" role="alert">Gagal terkirim. <button type="button" class="font-semibold underline" onclick={() => era.retry(m)}>Kirim ulang</button></p>{/if}
    {#if reactions.length}<div class="-mt-1 flex flex-wrap gap-1 px-1">{#each reactions as [e, r] (e)}<button type="button" class="rounded-full border px-1.5 py-0.5 text-xs shadow-sm {r.mine ? 'border-primary-400 bg-primary-100 text-primary-900' : 'border-slate-200 bg-white text-slate-700'}" aria-pressed={r.mine} aria-label="{e} {r.n}" disabled={!may.react && !r.mine} onclick={() => react(e)}>{e} {r.n}</button>{/each}</div>{/if}
  </div>
  {#if real}
    <!-- Muncul saat disentuh kursor, difokus lewat keyboard, atau (layar sentuh) saat pesan diketuk. -->
    <div class="tools absolute -top-4 z-10 flex items-center rounded-lg border border-slate-200 bg-white p-0.5 shadow-md {mine ? 'right-4' : group ? 'left-12' : 'left-4'} {picking ? 'open' : ''}" role="toolbar" aria-label="Pilihan pesan">
      {#if picking}{#each QUICK as e (e)}<button type="button" class="h-7 w-7 rounded-md text-base hover:bg-slate-100" aria-label="Reaksi {e}" onclick={() => react(e)}>{e}</button>{/each}{@render tool('x', 'Batal', () => (picking = false))}
      {:else}
        {#if may.react}{@render tool('smile-plus', 'Beri reaksi', () => (picking = true))}{/if}
        {#if canSend}{@render tool('reply', 'Balas', onreply)}{/if}
        {#if text}{@render tool('copy', 'Salin teks', copy)}{/if}
        {#if mine && canSend && m.type !== 'e2ee'}{@render tool('pencil', 'Edit', onedit)}{/if}
        {#if mine || may.moderate}{@render tool('trash-2', 'Hapus untuk semua orang', ondelete, true)}{/if}
      {/if}
    </div>
  {/if}
</div>

<style>
  .tools { opacity: 0; pointer-events: none; transition: opacity .1s; }
  :is([data-id]:hover, [data-id]:focus-within) > .tools, .tools.open { opacity: 1; pointer-events: auto; }
  :global([data-id].hit) .bubble { outline: 2px solid var(--color-primary-400); outline-offset: 2px; }
  /* Isi pesan (markdown yang sudah disaring): Tailwind menghapus gaya bawaan daftar, judul, dan tabel. */
  .md { overflow-wrap: anywhere; line-height: 1.45; }
  .md :global(:is(p, ul, ol, blockquote, pre, h1, h2, h3, table):not(:last-child)) { margin-bottom: .4em; }
  .md :global(:is(h1, h2, h3)) { font-weight: 700; font-size: 1.08em; }
  .md :global(ul) { list-style: disc; padding-left: 1.3em; }
  .md :global(ol) { list-style: decimal; padding-left: 1.5em; }
  .md :global(li:has(> input[type='checkbox'])) { list-style: none; margin-left: -1.2em; }
  .md :global(a) { color: var(--color-primary-600); text-decoration: underline; text-underline-offset: 2px; }
  .mine .md :global(a) { color: inherit; }
  .md :global(.mention) { border-radius: 4px; padding: 0 3px; background: color-mix(in srgb, currentColor 14%, transparent); font-weight: 600; }
  .md :global(blockquote) { border-left: 3px solid color-mix(in srgb, currentColor 45%, transparent); padding-left: .6em; opacity: .85; }
  .md :global(cite) { display: block; font-style: normal; font-weight: 600; }
  .md :global(code) { border-radius: 4px; padding: 1px 4px; background: color-mix(in srgb, currentColor 12%, transparent); font-size: .9em; }
  .md :global(pre) { overflow-x: auto; border-radius: 8px; padding: 8px 10px; background: #101828; color: #eceef2; }
  .md :global(pre code) { padding: 0; background: none; }
  .md :global(table) { display: block; overflow-x: auto; border-collapse: collapse; }
  .md :global(:is(th, td)) { border: 1px solid color-mix(in srgb, currentColor 30%, transparent); padding: 3px 8px; }
</style>
