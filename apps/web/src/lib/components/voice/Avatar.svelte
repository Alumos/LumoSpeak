<script lang="ts">
	import { cn } from '#lib/utils.js';

	let {
		name,
		src = '',
		class: className
	}: { name: string; src?: string; class?: string } = $props();
	const initial = $derived([...name][0]?.toUpperCase() ?? '?');
	// 按名字取色相，同一个人每次颜色一样
	const hue = $derived([...name].reduce((h, c) => (h * 31 + c.codePointAt(0)!) % 360, 7));
</script>

{#if src}
	<img
		{src}
		alt=""
		class={cn('shrink-0 rounded-full bg-bg-3 object-cover select-none', className)}
		draggable="false"
	/>
{:else}
	<span
		class={cn(
			'grid shrink-0 place-items-center rounded-full font-medium text-white select-none',
			className
		)}
		style:background="oklch(0.55 0.09 {hue})"
		aria-hidden="true"
	>
		{initial}
	</span>
{/if}
