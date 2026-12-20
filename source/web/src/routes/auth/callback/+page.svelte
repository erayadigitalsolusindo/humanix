<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { auth } from '#lib/auth.svelte';
  import { consumeHashTokens, getAccessToken } from '#lib/tokens';

  onMount(async () => {
    consumeHashTokens();
    if (getAccessToken()) await auth.init();
    await goto(auth.me ? '/' : '/login', { replaceState: true });
  });
</script>

<div class="grid min-h-screen place-items-center text-sm text-muted">Menyelesaikan masuk…</div>
