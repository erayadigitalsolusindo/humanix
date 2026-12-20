<script lang="ts">
  import { icons } from './icons';

  let { name, class: className = '' }: { name: string; class?: string } = $props();
</script>

<span class="inline-flex size-5 shrink-0 items-center justify-center {className}" aria-hidden="true">
  {@html icons[name] ?? ''}
</span>
