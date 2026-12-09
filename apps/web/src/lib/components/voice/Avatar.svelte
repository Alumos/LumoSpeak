<script lang="ts">
	import { cn } from '#lib/utils.js';

	let { name, class: className }: { name: string; class?: string } = $props();
	const initial = $derived([...name][0]?.toUpperCase() ?? '?');
	// 按名字取色相，同一个人每次颜色一样
	const hue = $derived([...name].reduce((h, c) => (h * 31 + c.codePointAt(0)!) % 360, 7));
</script>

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
