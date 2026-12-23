<script lang="ts">
  // Ikon Lucide dari template IAS (/template/dreams.css); nama lama HR dipetakan ke nama Lucide.
  const alias: Record<string, string> = {
    dashboard: 'layout-dashboard', shield: 'shield-check', logout: 'log-out', refresh: 'refresh-cw', eyeOff: 'eye-off',
    building: 'building-2', alert: 'triangle-alert', box: 'package'
  };
  let { name, class: className = '' }: { name: string; class?: string } = $props();
</script>

<i class="icon-{alias[name] ?? name} {className}" aria-hidden="true"></i>
