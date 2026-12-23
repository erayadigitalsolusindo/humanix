<script lang="ts">
  // Area pilih/seret berkas. Input aslinya menutupi area (transparan), jadi klik, seret, dan keyboard bawaan peramban tetap jalan.
  let { id, label, hint, accept, name = '', required = false, onchange }: { id: string; label: string; hint: string; accept: string; name?: string; required?: boolean; onchange: (e: Event & { currentTarget: HTMLInputElement }) => void } = $props();
</script>

<div class="relative flex h-full min-h-28 flex-col items-center justify-center gap-1 rounded-xl border border-dashed p-4 text-center transition-colors focus-within:border-primary-600 hover:border-primary-600 {name ? 'border-primary-600 bg-primary-50' : 'border-slate-300 bg-slate-50'}">
  <i class="icon-{name ? 'file-text' : 'upload'} text-xl {name ? 'text-primary-700' : 'text-slate-400'}" aria-hidden="true"></i>
  <p class="max-w-full break-all text-sm font-medium">{name || label}</p>
  <p class="text-xs text-muted">{name ? 'Klik untuk mengganti berkas' : hint}</p>
  <input {id} type="file" {accept} {required} {onchange} aria-label="{label}. {hint}" title={name || label} class="absolute inset-0 h-full w-full cursor-pointer opacity-0" />
</div>
