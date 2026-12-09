<script lang="ts">
	import type { Snippet } from 'svelte';

	// 设置项的一行：左边名称（可带一行灰字），右边控件
	let { label, hint, children }: { label: string; hint?: string; children: Snippet } = $props();
</script>

<div
	class="flex min-h-12 items-center justify-between gap-4 border-b border-line py-2 last:border-b-0"
>
	<div class="min-w-0">
		<div class="text-[13px]">{label}</div>
		{#if hint}<div class="truncate text-[12px] text-text-3">{hint}</div>{/if}
	</div>
	<div class="flex shrink-0 items-center gap-2">{@render children()}</div>
</div>
