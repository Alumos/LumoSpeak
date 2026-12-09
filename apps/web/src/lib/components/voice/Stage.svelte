<script lang="ts">
	import { MicOff, UserX } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import Avatar from './Avatar.svelte';
	import { ApiError } from '#lib/api/client.js';
	import { voice, type Peer } from '#lib/rtc/session.svelte.js';
	import { level } from '#lib/audio/level.js';

	// canKick：当前用户能把谁移出房间（成员可踢访客，管理员可踢所有人）
	let { canKick = () => false }: { canKick?: (p: Peer) => boolean } = $props();

	const n = $derived(voice.peers.length);
	const cols = $derived(n <= 1 ? 1 : n <= 4 ? 2 : n <= 9 ? 3 : 4);

	async function kick(p: Peer) {
		try {
			await voice.kick(p.identity);
		} catch (e) {
			toast.error(e instanceof ApiError ? e.message : '没能移出');
		}
	}
</script>

<div
	class="grid h-full content-center gap-3 overflow-y-auto p-6"
	style:grid-template-columns="repeat({cols}, minmax(0, 1fr))"
>
	{#each voice.peers as p (p.identity)}
		<div
			class="group relative mx-auto flex aspect-[4/3] w-full max-w-[360px] flex-col items-center justify-center gap-3 rounded-card border border-line bg-bg-1 transition-colors duration-75 data-[speaking]:border-speak"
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
				{#if p.kind === 'guest'}
					<span class="shrink-0 rounded bg-bg-3 px-1 text-[11px] text-text-3">访客</span>
				{/if}
				{#if p.micMuted}<MicOff class="size-3.5 shrink-0 text-danger" />{/if}
			</span>
			{#if !p.isLocal && canKick(p)}
				<button
					class="absolute top-2 right-2 grid size-7 place-items-center rounded-md text-text-3 opacity-0 group-hover:opacity-100 hover:bg-bg-3 hover:text-danger focus-visible:opacity-100"
					aria-label="移出房间"
					onclick={() => void kick(p)}
				>
					<UserX class="size-4" />
				</button>
			{/if}
		</div>
	{/each}
</div>
