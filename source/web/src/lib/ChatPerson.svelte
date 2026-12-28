<script lang="ts">
  import { people } from '#lib/erachat/people.svelte';
  import { chat as era } from '#lib/erachat/store.svelte';

  // Atur satu peserta ruang: volumenya untuk saya sendiri, dan (pemilik/admin) mic-nya untuk semua orang.
  let { id, name, x, y, onclose }: { id: string; name: string; x: number; y: number; onclose: () => void } = $props();
  const g = $derived(era.groupCall);
  const pref = $derived(people.of(id));
  const them = $derived(g.people(g.convId).find((p) => p.user_id === id));
  const rules = $derived(g.outranks(era.convs.find((c) => c.id === g.convId), id));
  const set = (change: Parameters<typeof people.set>[1]) => { people.set(id, change); g.applyPeople(); };

  function show(el: HTMLElement) {
    el.showPopover();
    el.style.left = `${Math.max(8, Math.min(x, innerWidth - el.offsetWidth - 8))}px`;
    el.style.top = `${Math.max(8, Math.min(y, innerHeight - el.offsetHeight - 8))}px`;
    el.querySelector('input')?.focus();
  }
</script>

{#snippet item(icon: string, label: string, run: () => void, on?: boolean)}<button type="button" class="flex w-full items-center gap-2.5 rounded-lg px-2 py-2 text-left hover:bg-slate-100" aria-pressed={on} onclick={run}><i class="icon-{icon} text-base" aria-hidden="true"></i>{label}</button>{/snippet}

<!-- id sudah hilang setelah onclose berjalan: kerjakan dulu, baru tutup. Escape hanya menutup menu ini, bukan panel Chat. -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div popover="auto" role="group" aria-label="Pengaturan {name}" class="fixed m-0 w-60 rounded-xl border border-slate-200 bg-white p-2 text-sm text-slate-800 shadow-2xl" use:show
  ontoggle={(e) => { if (e.newState === 'closed') onclose(); }} onkeydown={(e) => { if (e.key === 'Escape') e.stopPropagation(); }}>
  <b class="block truncate px-2 py-1">{name}</b>
  <label class="block px-2 pb-2 text-xs"><span class="flex justify-between"><span>Volume</span><span class="tabular-nums text-slate-500">{Math.round(pref.volume * 100)}%</span></span>
    <input class="mt-1 w-full" type="range" aria-label="Volume" min="0" max="1" step="0.05" value={pref.volume} oninput={(e) => set({ volume: +e.currentTarget.value, muted: false })} /></label>
  {@render item(pref.muted ? 'volume-2' : 'volume-x', pref.muted ? 'Dengarkan lagi' : 'Bisukan untuk saya', () => set({ muted: !pref.muted }), pref.muted)}
  {@render item(pref.noVideo ? 'video' : 'video-off', pref.noVideo ? 'Tampilkan video' : 'Sembunyikan video', () => set({ noVideo: !pref.noVideo }), pref.noVideo)}
  {@render item('message-circle', 'Kirim pesan', () => { era.startChat(id).catch(() => (g.error = 'Percakapan tidak bisa dibuka. Coba lagi.')); onclose(); })}
  {#if rules && them}
    <p class="mt-1 border-t border-slate-200 px-2 pb-1 pt-2 text-xs text-slate-500">Berlaku untuk semua di ruang</p>
    <div class="text-red-700">
      {@render item(them.muted ? 'mic' : 'mic-off', them.muted ? 'Buka mic-nya' : 'Matikan mic-nya', () => void g.restrict(id, 'mute', !them.muted), them.muted)}
      {@render item(them.deafened ? 'headphones' : 'headphone-off', them.deafened ? 'Buka pendengarannya' : 'Tulikan', () => void g.restrict(id, 'deafen', !them.deafened), them.deafened)}
      {@render item('log-out', 'Keluarkan dari ruang', () => { void g.kick(id); onclose(); })}
    </div>
  {/if}
</div>
