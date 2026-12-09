<script lang="ts">
	import type { Snippet } from 'svelte';
	import { Button } from '#lib/components/ui/button/index.js';

	let {
		title,
		submit,
		busy = false,
		error = '',
		action,
		children,
		footer,
		standalone = true
	}: {
		title: string;
		submit: () => void;
		busy?: boolean;
		error?: string;
		action: string;
		children: Snippet;
		footer?: Snippet;
		standalone?: boolean;
	} = $props();
</script>

{#snippet card()}
	<form
		class="flex w-full max-w-[360px] flex-col gap-4 rounded-card border border-line bg-bg-1 p-6"
		onsubmit={(e) => {
			e.preventDefault();
			submit();
		}}
	>
		<header class="mb-1 flex items-center gap-3">
			<span
				class="grid size-9 place-items-center rounded-icon bg-brand text-base font-medium text-white"
			>
				L
			</span>
			<h1 class="text-base font-medium">{title}</h1>
		</header>
		{@render children()}
		<Button type="submit" class="mt-1 h-10" disabled={busy}>{action}</Button>
		{#if error}
			<p class="text-[13px] text-danger" role="alert">{error}</p>
		{/if}
		{@render footer?.()}
	</form>
{/snippet}

{#if standalone}
	<main class="grid min-h-full place-items-center bg-bg-0 p-4">{@render card()}</main>
{:else}
	{@render card()}
{/if}
