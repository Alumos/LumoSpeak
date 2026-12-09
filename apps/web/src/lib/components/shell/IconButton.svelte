<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLButtonAttributes } from 'svelte/elements';
	import * as Tooltip from '#lib/components/ui/tooltip/index.js';
	import { cn } from '#lib/utils.js';

	let {
		label,
		class: className,
		children,
		...rest
	}: { label: string; children: Snippet } & HTMLButtonAttributes = $props();
</script>

<Tooltip.Root>
	<Tooltip.Trigger>
		{#snippet child({ props }: { props: Record<string, unknown> })}
			<button
				{...props}
				{...rest}
				aria-label={label}
				class={cn(
					'grid size-10 place-items-center rounded-icon text-text-2 transition-colors hover:bg-bg-3 hover:text-text-1 disabled:pointer-events-none disabled:opacity-40 [&_svg]:size-5',
					className
				)}
			>
				{@render children()}
			</button>
		{/snippet}
	</Tooltip.Trigger>
	<Tooltip.Content>{label}</Tooltip.Content>
</Tooltip.Root>
