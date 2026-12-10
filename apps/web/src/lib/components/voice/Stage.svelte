<script lang="ts">
	import { Maximize, MicOff, Minimize2, VolumeX } from '@lucide/svelte';
	import { volumeOf } from '#lib/audio/volumes.svelte.js';
	import Avatar from './Avatar.svelte';
	import PeerMenu from './PeerMenu.svelte';
	import Floaters from './Floaters.svelte';
	import { voice, type Peer, type ScreenQuality } from '#lib/rtc/session.svelte.js';
	import { level } from '#lib/audio/level.js';

	// canKick：当前用户能把谁移出房间（成员可踢访客，管理员可踢所有人）
	let { canKick = () => false }: { canKick?: (p: Peer) => boolean } = $props();

	const sharers = $derived(voice.peers.filter((p) => p.screen));
	const n = $derived(voice.peers.length + sharers.length);
	const cols = $derived(n <= 1 ? 1 : n <= 4 ? 2 : n <= 9 ? 3 : 4);
	const reconnecting = $derived(voice.phase === 'reconnecting');

	let focus = $state<string | null>(null);
	let quality = $state<ScreenQuality>('high');
	let stage = $state<HTMLVideoElement>();
	const focused = $derived(sharers.find((p) => p.identity === focus));

	// 小卡片只订阅低清层，放大后按所选层级；同一值不重复请求
	// eslint-disable-next-line svelte/prefer-svelte-reactivity -- 只用来去重请求，不参与渲染
	const asked = new Map<string, ScreenQuality>();
	$effect(() => {
		for (const p of sharers) {
			if (p.isLocal) continue;
			const q = p.identity === focused?.identity ? quality : 'low';
			if (asked.get(p.screen!.key) === q) continue;
			asked.set(p.screen!.key, q);
			voice.setScreenQuality(p.identity, q);
		}
	});

	const levels: [ScreenQuality, string][] = [
		['high', '高'],
		['medium', '中'],
		['low', '低']
	];
</script>

{#snippet badges(p: Peer)}
	{#if p.kind === 'guest'}
		<span class="shrink-0 rounded bg-bg-3 px-1 text-[11px] text-text-3">访客</span>
	{/if}
	{#if p.replay}
		<span
			class="size-1.5 shrink-0 rounded-full bg-danger"
			title="正在缓存最近 30 秒的声音"
			aria-label="正在缓存最近 30 秒的声音"
		></span>
	{/if}
	{#if p.micMuted}<MicOff class="size-3.5 shrink-0 text-danger" />{/if}
	{#if !p.isLocal && volumeOf(p.identity).muted}
		<VolumeX class="size-3.5 shrink-0 text-text-3" />
	{/if}
{/snippet}

<div
	class={[
		'relative h-full transition-[filter,opacity] duration-300',
		reconnecting && 'opacity-50 grayscale'
	]}
>
	{#if focused?.screen}
		<div class="flex h-full flex-col">
			<div class="group relative min-h-0 flex-1 p-3">
				<video
					bind:this={stage}
					class="size-full rounded-card bg-black object-contain"
					autoplay
					playsinline
					muted
					{@attach focused.screen.attach}
				></video>
				<div
					class="absolute top-5 right-5 flex items-center gap-1 rounded-card bg-bg-0/80 p-1 opacity-0 backdrop-blur transition-opacity group-hover:opacity-100 focus-within:opacity-100"
				>
					{#if !focused.isLocal}
						{#each levels as [q, label] (q)}
							<button
								class={[
									'h-7 rounded px-2 text-[12px]',
									quality === q ? 'bg-bg-3 text-text-1' : 'text-text-3 hover:text-text-1'
								]}
								aria-pressed={quality === q}
								onclick={() => (quality = q)}
							>
								{label}
							</button>
						{/each}
					{/if}
					<button
						class="grid size-7 place-items-center rounded text-text-3 hover:text-text-1"
						aria-label="全屏"
						onclick={() => void stage?.requestFullscreen()}
					>
						<Maximize class="size-4" />
					</button>
					<button
						class="grid size-7 place-items-center rounded text-text-3 hover:text-text-1"
						aria-label="收起"
						onclick={() => (focus = null)}
					>
						<Minimize2 class="size-4" />
					</button>
				</div>
			</div>
			<div class="flex shrink-0 gap-2 overflow-x-auto px-3 pb-3">
				{#each voice.peers as p (p.identity)}
					<PeerMenu identity={p.identity} name={p.name} enabled={!p.isLocal} canKick={canKick(p)}>
						<div
							class="flex h-10 shrink-0 items-center gap-2 rounded-card border border-line bg-bg-1 pr-3 pl-1.5 text-[13px] transition-colors duration-75 data-[speaking]:border-speak"
							{@attach level(() => voice.levelOf(p.identity, p.isLocal))}
						>
							<Avatar name={p.name} class="size-7 text-[12px]" />
							<span class="max-w-32 truncate">{p.name}</span>
							{@render badges(p)}
						</div>
					</PeerMenu>
				{/each}
			</div>
		</div>
	{:else}
		<div
			class="grid h-full content-center gap-3 overflow-y-auto p-6"
			style:grid-template-columns="repeat({cols}, minmax(0, 1fr))"
		>
			{#each sharers as p (p.screen!.key)}
				<button
					class="relative mx-auto aspect-[4/3] w-full max-w-[360px] overflow-hidden rounded-card border border-line bg-black"
					aria-label="放大 {p.name} 的屏幕"
					onclick={() => (focus = p.identity)}
				>
					<video
						class="size-full object-contain"
						autoplay
						playsinline
						muted
						{@attach p.screen!.attach}
					></video>
					<span
						class="absolute bottom-2 left-2 max-w-[80%] truncate rounded bg-bg-0/80 px-1.5 py-0.5 text-[12px]"
					>
						{p.name}
					</span>
				</button>
			{/each}
			{#each voice.peers as p (p.identity)}
				<PeerMenu identity={p.identity} name={p.name} enabled={!p.isLocal} canKick={canKick(p)}>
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
							{@render badges(p)}
						</span>
					</div>
				</PeerMenu>
			{/each}
		</div>
	{/if}
	<Floaters />
</div>
