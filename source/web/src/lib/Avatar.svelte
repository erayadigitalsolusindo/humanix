<script lang="ts">
  import { auth } from '#lib/auth.svelte';

  // Foto akun yang sedang masuk, diambil dari data karyawannya; tanpa foto = inisial nama. Ukuran dan huruf diatur lewat class.
  let { class: cls = '' } = $props();
</script>

{#if auth.employee?.photo}
  <img src={auth.employee.photo} alt="" class="shrink-0 rounded-full object-cover {cls}" />
{:else}
  <span class="flex shrink-0 items-center justify-center rounded-full bg-primary-800 font-bold text-[#fff] {cls}" aria-hidden="true">{auth.initials}</span>
{/if}
