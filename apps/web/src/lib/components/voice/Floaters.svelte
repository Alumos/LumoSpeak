<script lang="ts">
	import { done, floaters } from '#lib/fx/floaters.svelte.js';
</script>

<div class="pointer-events-none absolute inset-0 overflow-hidden" aria-hidden="true">
	{#each floaters as f (f.id)}
		<span
			class="floater absolute bottom-4 text-[32px]"
			style:left="{f.x * 100}%"
			style:--sway="{f.sway * 40}px"
			onanimationend={() => done(f.id)}
		>
			{f.emoji}
		</span>
	{/each}
</div>

<style>
	.floater {
		animation: float 2.4s cubic-bezier(0.2, 0.6, 0.4, 1) forwards;
	}
	@keyframes float {
		0% {
			opacity: 0;
			transform: translate(-50%, 0) scale(0.6);
		}
		10% {
			opacity: 1;
			transform: translate(-50%, -20px) scale(1.1);
		}
		60% {
			transform: translate(calc(-50% + var(--sway)), -35vh) scale(1);
		}
		100% {
			opacity: 0;
			transform: translate(-50%, -60vh) scale(0.9);
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.floater {
			animation-duration: 1.2s;
		}
	}
</style>
