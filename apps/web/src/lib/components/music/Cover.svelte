<script lang="ts">
	import { Music2 } from '@lucide/svelte';
	import { thumb } from '#lib/music/dj.svelte.js';
	import { cn } from '#lib/utils.js';

	let { src, size, class: className }: { src?: string; size: number; class?: string } = $props();
	let failed = $state(false);
	$effect(() => {
		void src;
		failed = false;
	});
</script>

<div
	class={cn(
		'grid shrink-0 place-items-center overflow-hidden rounded-md bg-bg-3 text-text-3',
		className
	)}
	style:width="{size}px"
	style:height="{size}px"
>
	{#if src && !failed}
		<img
			src={thumb(src, size)}
			alt=""
			class="size-full object-cover"
			loading="lazy"
			referrerpolicy="no-referrer"
			onerror={() => (failed = true)}
		/>
	{:else}
		<Music2 style="width: {Math.round(size * 0.42)}px; height: {Math.round(size * 0.42)}px" />
	{/if}
</div>
