<script lang="ts">
  import { brand } from '#lib/brand.svelte.ts';

  // Nama aplikasi di samping logo; dikosongkan di Whitelabel = tidak tampil.
  let { class: cls = '' } = $props();
</script>

{#if brand.name}<span class="whitespace-pre-line font-bold leading-tight text-primary-900 {cls}">{brand.name}</span>{/if}
