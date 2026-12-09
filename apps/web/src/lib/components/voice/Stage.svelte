<script lang="ts">
	import { MicOff } from '@lucide/svelte';
	import Avatar from './Avatar.svelte';
	import { voice } from '#lib/rtc/session.svelte.js';
	import { level } from '#lib/audio/level.js';

	const n = $derived(voice.peers.length);
	const cols = $derived(n <= 1 ? 1 : n <= 4 ? 2 : n <= 9 ? 3 : 4);
</script>

<div
	class="grid h-full content-center gap-3 overflow-y-auto p-6"
	style:grid-template-columns="repeat({cols}, minmax(0, 1fr))"
>
	{#each voice.peers as p (p.identity)}
		<div
			class="relative mx-auto flex aspect-[4/3] w-full max-w-[360px] flex-col items-center justify-center gap-3 rounded-card border border-line bg-bg-1 transition-colors duration-75 data-[speaking]:border-speak"
			{@attach level(() => voice.levelOf(p.identity, p.isLocal))}
		>
			<span
				class="rounded-full"
				style="box-shadow: 0 0 0 calc(var(--lvl, 0) * 10px) color-mix(in oklab, var(--speak) 35%, transparent)"
			>
				<Avatar name={p.name} class="size-16 text-[22px]" />
			</span>
			<span class="flex max-w-[90%] items-center gap-1.5 text-[13px]">
				<span class="truncate">{p.name}</span>
				{#if p.micMuted}<MicOff class="size-3.5 shrink-0 text-danger" />{/if}
			</span>
		</div>
	{/each}
</div>
