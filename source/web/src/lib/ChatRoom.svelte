<script lang="ts">
  import { onMount, tick, untrack } from 'svelte';
  import { ask } from '#lib/alerts.svelte.ts';
  import { chat, type ChatSpot } from '#lib/chat.svelte.ts';
  import ChatFace from '#lib/ChatFace.svelte';
  import ChatMessage from '#lib/ChatMessage.svelte';
  import ChatVoice from '#lib/ChatVoice.svelte';
  import { describe } from '#lib/erachat/callhistory';
  import { hasRoom, MAIN, roomLabel } from '#lib/erachat/channels';
  import { ALLOWED, checkFile, fmtSize, uploadFile } from '#lib/erachat/media';
  import { typingTag } from '#lib/erachat/mention';
  import { chat as era } from '#lib/erachat/store.svelte';
  import type { LogCall, Message } from '#lib/erachat/types';
  import { ago, presenceLabel } from '#lib/erachat/ui';

  // Satu percakapan. Dipasang ulang ({#key}) saat percakapan lain dibuka.
  let { id, url }: { id: string; url: string } = $props();
  const conv = $derived(era.convs.find((c) => c.id === id));
  const parent = $derived(conv && era.parentOf(conv));
  const title = $derived(!conv ? '' : conv.type === 'group' && !conv.parent_id ? MAIN : era.convName(conv));
  const msgs = $derived((era.msgs[id] ?? []).filter((m) => era.live(m)));
  const may = $derived(era.may(conv));
  const secret = $derived(!!conv?.e2ee || !!parent?.e2ee); // kuncinya ada di EraChat, bukan di HR
  const canSend = $derived(!!conv && may.send && !secret && !conv.blocked_by_me);

  let now = $state(Date.now());
  onMount(() => { const t = setInterval(() => (now = Date.now()), 1000); return () => clearInterval(t); });
  const typing = $derived((era.typing[id] ?? 0) > now);
  const sub = $derived(!conv ? '' : typing ? 'sedang mengetik…' : conv.type === 'group' ? `${parent ? `${era.convName(parent)} · ` : ''}${conv.member_count} orang`
    : conv.peer?.online ? (conv.peer.status === 'idle' ? 'Tidak aktif' : presenceLabel(conv.peer)) : conv.peer?.last_seen ? `Terlihat ${ago(conv.peer.last_seen, now)}` : 'Offline');

  // ---- Isi: pesan dan panggilan, urut waktu, dengan pembatas hari ----
  type Row = { key: string; at: string; m?: Message; c?: LogCall; day: string; first: boolean; fresh: boolean };
  const readBefore = untrack(() => (conv?.unread ? conv.my_last_read_seq : 0)); // yang belum dibaca saat percakapan ini dibuka
  const rows = $derived.by(() => {
    const all: { at: string; m?: Message; c?: LogCall }[] = [...msgs.map((m) => ({ at: m.created_at, m })), ...(era.callLog[id] ?? []).filter((c) => !msgs[0] || c.ended_at >= msgs[0].created_at).map((c) => ({ at: c.ended_at, c }))];
    all.sort((a, b) => Date.parse(a.at) - Date.parse(b.at)); // stabil: pesan tetap menurut urutan server
    let day = '', fresh = !readBefore;
    return all.map((x, i): Row => {
      const d = new Date(x.at).toDateString(), prev = all[i - 1]?.m;
      const row = { ...x, key: x.m ? x.m.client_message_id || x.m.id : x.c!.id, day: d === day ? '' : dayLabel(new Date(x.at)), fresh: false,
        first: d !== day || !prev || prev.sender_id !== x.m?.sender_id || Date.parse(x.at) - Date.parse(prev.created_at) > 5 * 60_000 };
      if (!fresh && x.m && x.m.seq > readBefore && x.m.sender_id !== era.user?.id) row.fresh = fresh = true;
      day = d;
      return row;
    });
  });
  function dayLabel(d: Date) {
    const y = new Date(); y.setDate(y.getDate() - 1);
    return d.toDateString() === new Date().toDateString() ? 'Hari ini' : d.toDateString() === y.toDateString() ? 'Kemarin' : d.toLocaleDateString('id-ID', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' });
  }

  // ---- Gulir: tetap di bawah kecuali pengguna sedang membaca ke atas ----
  let box = $state<HTMLDivElement>();
  let atBottom = $state(true), loadingOld = $state(false), allLoaded = $state(false);
  const down = () => tick().then(() => box?.scrollTo({ top: box.scrollHeight }));
  let newest = '';
  $effect(() => {
    const last = msgs.at(-1), sent = !!last && last.client_message_id !== newest && last.sender_id === era.user?.id;
    void era.callLog[id]?.length;
    newest = last?.client_message_id ?? '';
    if (untrack(() => atBottom) || sent) void down();
  });
  $effect(() => { // gambar yang baru termuat atau panel yang berubah lebar menggeser isi
    const inner = box?.firstElementChild;
    if (!inner) return;
    const o = new ResizeObserver(() => { if (atBottom) box?.scrollTo({ top: box.scrollHeight }); });
    o.observe(inner);
    return () => o.disconnect();
  });
  let back: ChatSpot | null = untrack(() => (chat.spot?.conv === id ? chat.spot : null)); // tempat membaca sebelum halaman dimuat ulang
  if (!back) chat.spot = null;
  function noteSpot() {
    if (back || !box) return;
    const edge = box.getBoundingClientRect().top;
    const el = atBottom ? undefined : [...box.querySelectorAll<HTMLElement>('[data-id]')].find((x) => x.getBoundingClientRect().bottom > edge);
    const m = el && msgs.find((x) => x.id === el.dataset.id && !x.pending);
    chat.spot = m ? { conv: id, id: m.id, seq: m.seq, top: el!.getBoundingClientRect().top - edge } : null;
  }
  let returning = false;
  $effect(() => { if (back && box && msgs.length) void untrack(() => returnTo(back!)); });
  async function returnTo(s: ChatSpot) {
    if (returning) return;
    returning = true; atBottom = false;
    await era.loadBack(id, s.seq).catch(() => {}); // terlalu lama atau putus: tetap di paling bawah
    await tick();
    const el = box?.querySelector<HTMLElement>(`[data-id="${CSS.escape(s.id)}"]`);
    if (el && box) box.scrollTop += el.getBoundingClientRect().top - box.getBoundingClientRect().top - s.top;
    else { atBottom = true; void down(); }
    back = null; returning = false;
  }
  const oldest = () => Math.min(...msgs.filter((m) => m.seq).map((m) => m.seq));
  async function onscroll() {
    if (!box || returning) return;
    atBottom = box.scrollHeight - box.scrollTop - box.clientHeight < 80;
    noteSpot();
    if (box.scrollTop > 150 || loadingOld || allLoaded || !msgs.length) return;
    const was = oldest();
    if (!Number.isFinite(was) || was <= (conv?.history_seq ?? 0) + 1) { allLoaded = true; return; }
    loadingOld = true;
    const height = box.scrollHeight, top = box.scrollTop;
    try {
      await era.loadBack(id, Math.max(1, was - 30));
      if (oldest() === was) allLoaded = true;
      await tick();
      box?.scrollTo({ top: box.scrollHeight - height + top });
    } catch { say('Pesan lama gagal dimuat. Gulir lagi untuk mencoba.'); }
    loadingOld = false;
  }
  async function jump(to: string) {
    const el = box?.querySelector<HTMLElement>(`[data-id="${CSS.escape(to)}"]`);
    if (!el) return say('Pesan itu belum dimuat. Gulir ke atas untuk mencarinya.');
    el.scrollIntoView({ block: 'center', behavior: 'smooth' });
    el.classList.add('hit');
    setTimeout(() => el.classList.remove('hit'), 1600);
  }

  // ---- Menulis ----
  let ta = $state<HTMLTextAreaElement>(), picker = $state<HTMLInputElement>();
  let text = $state(untrack(() => chat.drafts[id] ?? ''));
  let file = $state<File | null>(null), replyTo = $state<Message | null>(null), editing = $state<Message | null>(null);
  let busy = $state(false), dragging = $state(false), error = $state('');
  const say = (s: string) => { error = s; };
  $effect(() => { if (!editing) chat.drafts[id] = text; });
  onMount(() => { if (matchMedia('(pointer: fine)').matches) ta?.focus({ preventScroll: true }); });
  $effect(() => { void text; if (ta) { ta.style.height = 'auto'; ta.style.height = `${Math.min(ta.scrollHeight, 160)}px`; } });

  let lastTyping = 0;
  function oninput() {
    error = '';
    if (!editing && Date.now() - lastTyping > 3000) { lastTyping = Date.now(); era.typingStart(id); }
    suggest();
  }
  function pick(f?: File | null) {
    if (!f) return;
    if (editing || !canSend) return;
    if (!may.attach) return say('Anda tidak bisa melampirkan berkas di sini.');
    const bad = checkFile(f);
    if (bad) return say(bad);
    file = f; error = '';
    ta?.focus({ preventScroll: true });
  }
  function reply(m: Message) { stopEdit(); replyTo = m; ta?.focus({ preventScroll: true }); }
  function edit(m: Message) { if (!editing) chat.drafts[id] = text; editing = m; replyTo = null; file = null; text = m.content; void tick().then(() => ta?.focus({ preventScroll: true })); }
  function stopEdit() { if (editing) { editing = null; text = chat.drafts[id] ?? ''; } }
  async function remove(m: Message) {
    if (!(await ask('Hapus pesan ini untuk semua orang?', 'danger'))) return;
    try { await era.deleteMessage(m); if (editing?.id === m.id) stopEdit(); } catch { say('Gagal menghapus pesan. Coba lagi.'); }
  }

  async function send() {
    const t = text.trim();
    if (busy) return;
    error = ''; found = [];
    if (editing) {
      const m = editing;
      if (!t && !m.media) return;
      busy = true;
      try { if (t !== m.content) await era.editMessage(m, t); stopEdit(); } catch { say('Gagal menyimpan perubahan. Coba lagi.'); } finally { busy = false; }
      return;
    }
    if (!t && !file) return;
    lastTyping = 0;
    era.typingStop(id);
    const quoted = replyTo ? era.preview(replyTo) : undefined;
    let mediaId: string | undefined;
    if (file) {
      busy = true;
      try { mediaId = await uploadFile(file); } // gagal: teks dan berkas tetap ada untuk dicoba lagi
      catch { return say('Berkas gagal diunggah. Coba lagi.'); }
      finally { busy = false; }
    }
    file = null; replyTo = null; text = '';
    void era.send(id, t, mediaId, undefined, quoted);
  }

  // ---- @sebut di grup ----
  let found = $state<{ username: string; display_name: string; user_id: string }[]>([]), at = $state(0);
  function suggest() {
    const tag = ta && conv?.type === 'group' ? typingTag(text, ta.selectionStart) : null;
    found = !tag ? [] : (era.members[conv!.parent_id ?? id] ?? []).filter((p) => p.user_id !== era.user?.id && `${p.username} ${p.display_name}`.toLowerCase().includes(tag.q)).slice(0, 6);
    at = 0;
  }
  async function mention(username: string) {
    const caret = ta!.selectionStart, tag = typingTag(text, caret);
    if (!tag) return;
    const head = `${text.slice(0, tag.from)}@${username} `;
    text = head + text.slice(caret);
    found = [];
    await tick();
    ta?.focus({ preventScroll: true });
    ta?.setSelectionRange(head.length, head.length);
  }
  function onkeydown(e: KeyboardEvent) {
    if (e.isComposing) return;
    if (found.length) {
      const step = e.key === 'ArrowDown' ? 1 : e.key === 'ArrowUp' ? -1 : 0;
      if (step) { e.preventDefault(); at = (at + step + found.length) % found.length; return; }
      if (e.key === 'Enter' || e.key === 'Tab') { e.preventDefault(); void mention(found[at].username); return; }
      if (e.key === 'Escape') { e.stopPropagation(); found = []; return; }
    }
    if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); void send(); }
    else if (e.key === 'Escape' && (editing || replyTo || file)) { e.stopPropagation(); if (editing) stopEdit(); else if (file) file = null; else replyTo = null; }
  }
  /** Ke Sampah EraChat, bukan langsung permanen. Servernya memeriksa lagi haknya. */
  async function removeChannel() {
    const c = conv!, inside = era.groupCall.people(id).length;
    if (!(await ask(`Hapus channel ${title} untuk semua orang?\n\nPesan dan filenya ikut hilang.${inside ? ` ${inside} orang di ruangnya langsung keluar.` : ''} Selama 7 hari masih bisa dipulihkan dari Sampah di EraChat, setelah itu dihapus permanen.`, 'danger'))) return;
    try { await era.deleteChannel(c); era.active = ''; } catch { say('Gagal menghapus channel. Coba lagi.'); }
  }
  async function toggleApproval() {
    const on = !conv!.room_approval;
    if (!(await ask(on ? 'Wajibkan izin untuk masuk ruang ini? Anggota harus disetujui pemilik atau admin dulu. Yang sudah di dalam tetap di dalam, dan obrolan teksnya tetap terbuka.' : 'Buka ruang ini? Semua yang bisa melihat channel ini langsung bisa masuk.'))) return;
    try { await era.setRoomApproval(conv!.parent_id!, id, on); } catch { say('Gagal mengubah izin masuk ruang. Coba lagi.'); }
  }
  async function toggleMute() { try { await era.mute(id, !conv?.muted); } catch { say('Gagal menyimpan. Coba lagi.'); } }
</script>

{#snippet head(icon: string, label: string, run: () => void, on = false)}<button type="button" class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg text-lg hover:bg-slate-100 disabled:opacity-40 {on ? 'text-primary-800' : 'text-slate-500'}" title={label} aria-label={label} aria-pressed={on || undefined} onclick={run}><i class="icon-{icon}"></i></button>{/snippet}

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="relative flex min-h-0 flex-1 flex-col" ondragover={(e) => { if (canSend && e.dataTransfer?.types.includes('Files')) { e.preventDefault(); dragging = true; } }} ondragleave={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node)) dragging = false; }} ondrop={(e) => { if (!dragging) return; e.preventDefault(); dragging = false; pick(e.dataTransfer?.files[0]); }}>
  <div class="flex items-center gap-2 border-b border-slate-200 px-2 py-2">
    {@render head('arrow-left', 'Kembali ke daftar', () => (era.active = ''))}
    {#if conv?.type === 'direct'}<ChatFace id={conv.peer?.id} name={title} online={conv.peer?.online} class="h-9 w-9 text-xs" />{:else}<span class="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-primary-100 text-lg text-primary-900"><i class="icon-{conv?.channel_type === 'voice' ? 'volume-2' : conv?.channel_type === 'stage' ? 'megaphone' : 'hash'}" aria-hidden="true"></i></span>{/if}
    <div class="min-w-0 flex-1"><h3 class="truncate text-sm font-semibold !leading-5 text-slate-900">{title}</h3><p class="truncate text-xs {typing ? 'text-primary-900' : 'text-slate-500'}" aria-live="polite">{sub}</p></div>
    {#if conv?.type === 'direct' && !conv.parent_id && !conv.blocked_by_me && !era.calls.busy && !era.groupCall.inCall}
      {@render head('phone', 'Panggilan suara', () => era.calls.invite(id, false, conv.peer!.id))}
      {@render head('video', 'Panggilan video', () => era.calls.invite(id, true, conv.peer!.id))}
    {/if}
    {#if conv && hasRoom(conv) && era.manages(conv)}{@render head(conv.room_approval ? 'lock' : 'lock-open', 'Masuk ruang perlu izin', toggleApproval, conv.room_approval)}{/if}
    {#if conv?.is_channel && parent?.my_role === 'owner'}{@render head('trash-2', 'Hapus channel', removeChannel)}{/if}
    {@render head(conv?.muted ? 'bell-off' : 'bell', conv?.muted ? 'Nyalakan notifikasi percakapan ini' : 'Bisukan percakapan ini', toggleMute, !!conv?.muted)}
  </div>

  {#if conv && hasRoom(conv) && era.groupCall.available}<ChatVoice {conv} />{/if}
  <div bind:this={box} class="min-h-0 flex-1 overflow-y-auto overscroll-contain" role="log" aria-label="Pesan" {onscroll}>
    <div class="flex min-h-full flex-col justify-end pb-3 pt-5">
      {#if loadingOld}<p class="py-2 text-center text-xs text-slate-500" role="status">Memuat pesan lama…</p>{/if}
      {#if !(id in era.msgs)}<p class="m-auto text-sm text-slate-500" role="status">Memuat…</p>
      {:else if !rows.length}<div class="m-auto p-6 text-center text-sm text-slate-500"><i class="icon-message-circle mb-2 block text-3xl text-slate-300" aria-hidden="true"></i>Belum ada pesan. Mulai percakapannya.</div>{/if}
      {#each rows as r (r.key)}
        {#if r.day}<div class="my-3 text-center"><span class="rounded-full bg-slate-100 px-3 py-1 text-[11px] font-semibold text-slate-500">{r.day}</span></div>{/if}
        {#if r.fresh}<div class="my-2 flex items-center gap-2 px-3 text-[11px] font-bold text-red-600 before:h-px before:flex-1 before:bg-red-200 after:h-px after:flex-1 after:bg-red-200">Pesan baru</div>{/if}
        {#if r.m && conv}{@const m = r.m}<ChatMessage {m} {conv} first={r.first} {canSend} onreply={() => reply(m)} onedit={() => edit(m)} ondelete={() => remove(m)} onjump={jump} onfail={say} />
        {:else if r.c}{@const c = r.c}{@const mine = c.caller_id === era.user?.id}
          <p class="my-2 flex items-center justify-center gap-2 px-3 text-xs {c.status === 'missed' && !mine ? 'text-red-600' : 'text-slate-500'}"><i class="icon-{c.call_type === 'video' ? 'video' : 'phone'}" aria-hidden="true"></i>{c.group ? `${roomLabel(conv)} selesai` : describe({ ...c, direction: mine ? 'outgoing' : 'incoming' })} · {new Date(c.ended_at).toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' })}</p>{/if}
      {/each}
    </div>
  </div>

  <div class="relative border-t border-slate-200 p-3">
    {#if !atBottom}<button type="button" class="absolute -top-12 right-4 flex h-9 w-9 items-center justify-center rounded-full border border-slate-200 bg-white text-lg text-slate-600 shadow-lg hover:bg-slate-100" title="Ke pesan terbaru" aria-label="Ke pesan terbaru" onclick={() => box?.scrollTo({ top: box.scrollHeight, behavior: 'smooth' })}><i class="icon-arrow-down"></i></button>{/if}
    {#if error}<p class="mb-2 flex items-start gap-2 rounded-lg bg-red-50 px-3 py-2 text-xs text-red-700" role="alert"><span class="flex-1">{error}</span><button type="button" aria-label="Tutup pesan galat" onclick={() => (error = '')}><i class="icon-x"></i></button></p>{/if}
    {#if secret}<p class="text-center text-sm text-slate-500"><i class="icon-lock" aria-hidden="true"></i> Percakapan ini terenkripsi ujung-ke-ujung dan hanya bisa dibaca di <a class="font-semibold text-primary-900 hover:underline" href={url} target="_blank" rel="noopener">EraChat</a>.</p>
    {:else if conv?.blocked_by_me}<p class="text-center text-sm text-slate-500">Anda memblokir kontak ini. <button type="button" class="font-semibold text-primary-900 hover:underline" onclick={() => era.block(conv.peer!.id, false).catch(() => say('Gagal membuka blokir. Coba lagi.'))}>Buka blokir</button></p>
    {:else if !canSend}<p class="text-center text-sm text-slate-500">Anda hanya bisa membaca di sini.</p>
    {:else}
      {#if found.length}
        <ul class="absolute inset-x-3 bottom-full z-10 mb-1 rounded-xl border border-slate-200 bg-white p-1 shadow-xl" aria-label="Sebut anggota">
          {#each found as p, i (p.user_id)}<li><button type="button" class="flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left text-sm {i === at ? 'bg-primary-100' : 'hover:bg-primary-50'}" onclick={() => mention(p.username)}><ChatFace id={p.user_id} name={p.display_name} class="h-7 w-7 text-[11px]" /><span class="min-w-0 flex-1 truncate">{p.display_name}</span><span class="text-xs text-slate-500">@{p.username}</span></button></li>{/each}
        </ul>
      {/if}
      {#if editing || replyTo}
        <div class="mb-2 flex items-center gap-2 rounded-lg border-l-[3px] border-primary-500 bg-primary-50 px-3 py-1.5 text-xs text-slate-600"><i class="icon-{editing ? 'pencil' : 'reply'} text-primary-900" aria-hidden="true"></i><span class="min-w-0 flex-1 truncate"><b class="text-primary-900">{editing ? 'Mengedit pesan' : replyTo!.sender_id === era.user?.id ? 'Membalas Anda' : `Membalas ${era.preview(replyTo!).sender_name}`}</b> {era.previewText(era.preview((editing ?? replyTo)!))}</span><button type="button" aria-label="Batal" onclick={() => { if (editing) stopEdit(); else replyTo = null; }}><i class="icon-x text-base"></i></button></div>
      {/if}
      {#if file}<div class="mb-2 flex items-center gap-2 rounded-lg bg-slate-100 px-3 py-2 text-xs text-slate-700"><i class="icon-paperclip" aria-hidden="true"></i><span class="min-w-0 flex-1 truncate">{file.name}</span><span class="text-slate-500">{busy ? 'Mengunggah…' : fmtSize(file.size)}</span>{#if !busy}<button type="button" aria-label="Batalkan lampiran" onclick={() => (file = null)}><i class="icon-x text-base"></i></button>{/if}</div>{/if}
      <form class="flex items-end gap-1.5" onsubmit={(e) => { e.preventDefault(); void send(); }}>
        {#if may.attach && !editing}<input bind:this={picker} type="file" class="hidden" accept={[...ALLOWED].join(',')} onchange={(e) => { pick(e.currentTarget.files?.[0]); e.currentTarget.value = ''; }} /><button type="button" class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-lg text-slate-500 hover:bg-slate-100" title="Lampirkan berkas" aria-label="Lampirkan berkas" onclick={() => picker?.click()}><i class="icon-paperclip"></i></button>{/if}
        <textarea bind:this={ta} bind:value={text} rows="1" maxlength="4000" placeholder="Tulis pesan" aria-label="Tulis pesan" class="input min-h-10 flex-1 resize-none" {oninput} {onkeydown} onpaste={(e) => { const f = e.clipboardData?.files[0]; if (f) { e.preventDefault(); pick(f); } }}></textarea>
        <button class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-primary-800 text-lg text-[#fff] hover:opacity-90 disabled:opacity-40" title={editing ? 'Simpan' : 'Kirim'} aria-label={editing ? 'Simpan' : 'Kirim'} disabled={busy || (!text.trim() && !file)}><i class="icon-{editing ? 'check' : 'send'}"></i></button>
      </form>
    {/if}
  </div>
  {#if dragging}<div class="pointer-events-none absolute inset-2 z-20 flex items-center justify-center rounded-xl border-2 border-dashed border-primary-500 bg-primary-50/90 text-sm font-semibold text-primary-900">Lepaskan untuk melampirkan</div>{/if}
</div>
