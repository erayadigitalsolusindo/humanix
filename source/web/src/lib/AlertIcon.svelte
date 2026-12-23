<script lang="ts">
	import type { Kind } from '#lib/alerts.svelte.ts';
	let { kind, size = 34 }: { kind: Kind; size?: number } = $props();
	const mark: Record<Kind, string> = { info: 'M12 11v5.5M12 7.6v.1', success: 'm7.5 12.4 3 3 6-6.4', warning: 'M12 7v6M12 16.4v.1', danger: 'm8.5 8.5 7 7M15.5 8.5l-7 7' };
</script>

<span class="ic {kind}" style="width:{size}px;height:{size}px" aria-hidden="true">
	<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10" pathLength="1" /><path d={mark[kind]} pathLength="1" /></svg>
</span>

<style>
	.ic { position: relative; display: inline-grid; flex: none; place-items: center; border-radius: 50%; color: var(--c); background: color-mix(in srgb, var(--c) 14%, transparent); }
	.ic::after { content: ''; position: absolute; inset: 0; border-radius: 50%; border: 2px solid var(--c); opacity: 0; animation: ring 0.9s 0.25s ease-out; }
	svg { width: 70%; height: 70%; }
	circle, path { stroke-dasharray: 1; animation: draw 0.45s ease-out both; }
	path { animation-delay: 0.3s; }
	.info { --c: #2f7fd1; } .success { --c: #17a267; } .warning { --c: #e08a00; } .danger { --c: #dc3545; }
	.info svg { animation: bob 1.8s 0.8s ease-in-out infinite; }
	.warning svg { animation: shake 0.6s 0.75s ease-in-out 2; }
	.danger { animation: beat 0.5s 0.7s ease-in-out 2; }
	.success svg { animation: pop 0.4s 0.6s ease-out; }
	@keyframes draw { from { stroke-dashoffset: 1; } to { stroke-dashoffset: 0; } }
	@keyframes ring { from { transform: scale(1); opacity: 0.6; } to { transform: scale(1.7); opacity: 0; } }
	@keyframes bob { 50% { transform: translateY(-1.5px); } }
	@keyframes shake { 20%, 60% { transform: rotate(-14deg); } 40%, 80% { transform: rotate(14deg); } }
	@keyframes beat { 50% { transform: scale(1.12); } }
	@keyframes pop { 50% { transform: scale(1.22); } }
	@media (prefers-reduced-motion: reduce) { .ic, .ic::after, svg, circle, path { animation: none !important; } }
</style>
