<script lang="ts">
  import { profiles } from '#lib/erachat/profiles.svelte';
  import { avatarBg, initials } from '#lib/erachat/ui';

  // Foto profil EraChat seseorang; tanpa foto = inisial. Ukuran dan huruf diatur lewat class.
  let { id = '', name, online = false, class: cls = '' }: { id?: string; name: string; online?: boolean; class?: string } = $props();
  $effect(() => { if (id) profiles.want(id); });
  const pic = $derived(profiles.pic(id));
</script>

<span class="relative inline-flex shrink-0 {cls}" aria-hidden="true">
  {#if pic}<img src={pic} alt="" class="h-full w-full rounded-full object-cover" />
  {:else}<span class="flex h-full w-full items-center justify-center rounded-full font-bold text-[#fff]" style:background={avatarBg(name)}>{initials(name)}</span>{/if}
  {#if online}<span class="absolute bottom-0 right-0 h-2.5 w-2.5 rounded-full border-2 border-white bg-[#17a267]"></span>{/if}
</span>
