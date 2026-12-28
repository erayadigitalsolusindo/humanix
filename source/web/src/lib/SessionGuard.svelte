<script lang="ts">
  // Kunci layar dan batas tidak aktif untuk semua halaman yang memakai akun (aturannya sama dengan IAS). Jendela (iframe) hanya melaporkan aktivitas.
  import { onMount, type Snippet } from 'svelte';
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { notify } from '#lib/alerts.svelte.ts';
  import { auth } from '#lib/auth.svelte';
  import { endChat } from '#lib/chat.svelte.ts';
  import { idleLeft, touchIdle } from '#lib/idle.ts';
  import LockScreen from '#lib/LockScreen.svelte';
  import { clearTokens, embedded, framed } from '#lib/tokens';

  let { children }: { children: Snippet } = $props();
  const PUBLIC = ['/login', '/invite', '/verify-email', '/developers', '/sso/logout'];
  const active = $derived(!embedded && !!auth.me && !PUBLIC.some((p) => page.url.pathname.startsWith(p)));
  const covered = $derived(active && !!auth.locked);

  async function out(idle: boolean) {
    if (framed) return auth.logout(idle).then(() => location.replace('/chat')); // panel di IAS bukan tempat halaman masuk
    const back = page.url.pathname + page.url.search;
    await auth.logout(idle);
    sessionStorage.removeItem('wins');
    // Keluar otomatis kembali ke tujuan semula setelah login, mis. saat IAS sedang meminta login lewat HR.
    await goto('/login' + (idle && back !== '/' ? `?next=${encodeURIComponent(back)}` : ''), { replaceState: true });
  }

  // Tanpa PIN layar tidak bisa dibuka lagi, jadi pilihan kunci layar pun berakhir keluar.
  let ending = false;
  async function tick() {
    if (!active || ending) return;
    auth.left = idleLeft();
    if (auth.left) return;
    const sec = auth.me?.security;
    if (sec?.idle_action !== 'logout' && sec?.has_pin) {
      if (!auth.locked) auth.lock('idle');
      return;
    }
    ending = true;
    await out(true);
    ending = false;
    notify('warning', 'Anda keluar otomatis karena tidak ada aktivitas.', undefined, 60000);
  }

  onMount(() => {
    const acts = ['pointermove', 'pointerdown', 'keydown', 'wheel'] as const;
    const act = () => { if (auth.me) touchIdle(); };
    for (const a of acts) window.addEventListener(a, act, { capture: true, passive: true });
    const timer = embedded ? 0 : setInterval(tick, 1000);
    const sync = (e: StorageEvent) => {
      if (embedded) return;
      if (e.key === 'locked') auth.locked = e.newValue ?? '';
      if (e.key === 'loggedOut' && auth.me) { // keluar di tab lain
        auth.me = null;
        clearTokens();
        sessionStorage.removeItem('wins');
        endChat().finally(() => (location.href = framed ? '/chat' : '/login'));
      }
    };
    window.addEventListener('storage', sync);
    return () => {
      for (const a of acts) window.removeEventListener(a, act, { capture: true });
      clearInterval(timer);
      window.removeEventListener('storage', sync);
    };
  });
</script>

<div inert={covered}>{@render children()}</div>
{#if covered}<LockScreen idle={auth.locked === 'idle'} onunlock={() => auth.unlock()} onlogout={() => out(false)} />{/if}
