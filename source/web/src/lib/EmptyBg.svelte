<script lang="ts">
	// Latar meja kerja: gradasi CSS tampil seketika, scene Three.js menyusul. Tanpa WebGL, gradasinya tetap dipakai.
	import { onMount } from 'svelte';
	import { theme } from '#lib/theme.svelte.ts';

	let { paused = false }: { paused?: boolean } = $props();
	let canvas: HTMLCanvasElement;
	let ready = $state(false);

	onMount(() => {
		let stop: (() => void) | undefined, gone = false;
		import('#lib/scene.ts')
			.then(({ createScene }) => {
				if (gone) return;
				stop = createScene(canvas, { dark: () => theme.dark, paused: () => paused });
				ready = true;
			})
			.catch((e) => console.warn('latar 3D tidak tersedia', e));
		return () => { gone = true; stop?.(); };
	});
</script>

<div class="bg pointer-events-none absolute inset-0 overflow-hidden" aria-hidden="true">
	<canvas bind:this={canvas} class="block h-full w-full transition-opacity duration-700 {ready ? '' : 'opacity-0'}"></canvas>
</div>

<style>
	.bg { background: linear-gradient(#f3f4f6 62%, #c9b79a 63%); }
	:global(:root[data-theme='dark']) .bg { background: linear-gradient(#1c212b 62%, #2c3442 63%); }
</style>
