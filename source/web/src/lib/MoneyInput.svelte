<script lang="ts">
  import type { HTMLInputAttributes } from 'svelte/elements';

  // Input rupiah berformat ribuan id-ID (1.250.000); nilai yang di-bind tetap number bulat.
  let { value = $bindable(0), ...rest }: { value?: number | null } & Omit<HTMLInputAttributes, 'value' | 'type'> = $props();

  const fmt = (n: number | null | undefined) => (n == null || Number.isNaN(n) ? '' : Math.trunc(n).toLocaleString('id-ID'));

  function onInput(e: Event & { currentTarget: HTMLInputElement }) {
    const el = e.currentTarget;
    // Pertahankan posisi kursor: hitung digit di kiri kursor sebelum dan sesudah diformat ulang.
    const digitsBefore = el.value.slice(0, el.selectionStart ?? el.value.length).replace(/\D/g, '').length;
    const digits = el.value.replace(/\D/g, '').replace(/^0+(?=\d)/, '');
    value = digits ? Number(digits) : 0;
    el.value = digits ? fmt(value) : '';
    let pos = 0;
    for (let seen = 0; pos < el.value.length && seen < digitsBefore; pos++) if (/\d/.test(el.value[pos])) seen++;
    el.setSelectionRange(pos, pos);
  }
</script>

<input {...rest} type="text" inputmode="numeric" autocomplete="off" value={fmt(value)} oninput={onInput} />
