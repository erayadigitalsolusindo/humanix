<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { auth } from '#lib/auth.svelte';
  import { safeNext } from '#lib/next';

  onMount(async () => {
    await auth.init(); // server sudah menaruh sesinya di cookie
    await goto(auth.me ? safeNext(new URLSearchParams(location.search).get('next')) || auth.home : '/login', { replaceState: true });
  });
</script>

<div class="grid min-h-screen place-items-center text-sm text-muted">Menyelesaikan masuk…</div>
