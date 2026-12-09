<script lang="ts">
	import './layout.css';
	import favicon from '#lib/assets/favicon.svg';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { session, routeFor } from '#lib/stores/session.svelte.js';
	import * as Tooltip from '#lib/components/ui/tooltip/index.js';
	import { Toaster } from '#lib/components/ui/sonner/index.js';
	import type { LayoutProps } from './$types';
	import { appearance, applyAppearance } from '#lib/stores/appearance.svelte.js';

	applyAppearance();

	let { children }: LayoutProps = $props();
	let failed = $state(false);

	$effect(() => {
		session.refresh().catch(() => (failed = true));
	});

	const target = $derived(session.ready ? routeFor(page.url.pathname, session) : null);
	$effect(() => {
		if (target) void goto(resolve(target), { replaceState: true });
	});
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

<Tooltip.Provider delayDuration={300}>
	{#if session.ready && !target}
		{@render children()}
	{:else if failed}
		<div class="grid h-full place-items-center text-text-2">
			<button class="hover:text-text-1" onclick={() => location.reload()}>
				连不上服务器，点击重试
			</button>
		</div>
	{/if}
</Tooltip.Provider>
<Toaster theme={appearance.theme} position="top-center" />
