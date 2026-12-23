<script lang="ts">
  import { theme, toggleTheme } from '#lib/theme.svelte.ts';
</script>

<button class="flex h-10 w-10 items-center justify-center rounded-full text-lg {theme.dark ? 'bg-indigo-100 text-indigo-600' : 'bg-amber-100 text-amber-600'} hover:opacity-80" title={theme.dark ? 'Mode terang' : 'Mode gelap'} aria-label={theme.dark ? 'Mode terang' : 'Mode gelap'} onclick={toggleTheme}><i class={theme.dark ? 'icon-moon' : 'icon-sun'}></i></button>
