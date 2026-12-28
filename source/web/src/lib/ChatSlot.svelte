<script lang="ts">
  // Menandai tempat panel Chat di halaman ini; induknya harus "relative". full = panel memenuhi halaman (/chat).
  import { onMount } from 'svelte';
  import { chat } from '#lib/chat.svelte.ts';

  let { full = false }: { full?: boolean } = $props();
  let el: HTMLDivElement;
  onMount(() => {
    const measure = () => { const r = el.getBoundingClientRect(); chat.area = { top: r.top, bottom: innerHeight - r.bottom, full }; };
    const o = new ResizeObserver(measure);
    o.observe(el);
    window.addEventListener('resize', measure);
    measure();
    return () => { o.disconnect(); window.removeEventListener('resize', measure); chat.area = null; };
  });
</script>

<div bind:this={el} class="pointer-events-none absolute inset-0" aria-hidden="true"></div>
