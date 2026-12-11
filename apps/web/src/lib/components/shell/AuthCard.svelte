<script lang="ts">
	// 玻璃表单卡：标题、字段、主按钮（忙时转圈）、错误（出现时卡片抖一下）
	import type { Snippet } from 'svelte';
	import { LoaderCircle } from '@lucide/svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import AuthShell from './AuthShell.svelte';

	let {
		title,
		submit,
		busy = false,
		error = '',
		action,
		children,
		footer,
		standalone = true,
		backdrop = true
	}: {
		title?: string;
		submit: () => void;
		busy?: boolean;
		error?: string;
		action: string;
		children: Snippet;
		footer?: Snippet;
		standalone?: boolean;
		backdrop?: boolean;
	} = $props();

	// 出现错误时卡片左右抖一下（同一条错误再出现也抖：busy 结束时检查）
	let form = $state<HTMLFormElement>();
	$effect(() => {
		if (busy || !error || !form) return;
		if (matchMedia('(prefers-reduced-motion: reduce)').matches) return;
		form.animate(
			[0, -6, 6, -6, 6, 0].map((x) => ({ transform: `translateX(${x}px)` })),
			{ duration: 420, easing: 'ease-in-out' }
		);
	});
</script>

{#snippet card()}
	<form
		bind:this={form}
		class="flex w-full flex-col gap-5 rounded-card bg-glass-1 p-7 shadow-[0_30px_80px_-30px_rgb(0_0_0/0.7)] ring-1 ring-line glass max-[420px]:p-5"
		onsubmit={(e) => {
			e.preventDefault();
			submit();
		}}
	>
		{#if title}<h2 class="text-lg font-medium">{title}</h2>{/if}
		{@render children()}
		<Button type="submit" class="mt-1 h-11 text-md" disabled={busy}>
			{#if busy}<LoaderCircle class="animate-spin" />{/if}
			{action}
		</Button>
		{#if error}
			<p class="-mt-1 text-sm text-danger" role="alert">{error}</p>
		{/if}
		{@render footer?.()}
	</form>
{/snippet}

{#if standalone}
	<AuthShell {backdrop}>{@render card()}</AuthShell>
{:else}
	{@render card()}
{/if}
