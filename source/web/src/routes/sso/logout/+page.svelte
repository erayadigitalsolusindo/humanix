<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { auth } from '#lib/auth.svelte';
  import { API_BASE } from '#lib/tokens';

  // Keluar dari IAS → HR ikut keluar. Alamat kembali diperiksa server, bukan halaman ini.
  onMount(async () => {
    const to = new URLSearchParams(location.search).get('post_logout_redirect_uri');
    await auth.logout();
    sessionStorage.removeItem('wins');
    if (to) location.replace(`${API_BASE}/api/oidc/oauth/logout?done=1&post_logout_redirect_uri=${encodeURIComponent(to)}`);
    else await goto('/login', { replaceState: true });
  });
</script>

<div class="grid min-h-screen place-items-center text-sm text-muted" role="status">Mengeluarkan akun…</div>
