<script lang="ts">
	import { Hash, MicOff, UserPlus, Volume2 } from '@lucide/svelte';
	import { conversation } from '#lib/chat/conversation.svelte.js';
	import type { Channel } from '#lib/api/types.js';
	import Avatar from './Avatar.svelte';
	import PeerMenu from './PeerMenu.svelte';
	import { spaces } from '#lib/stores/spaces.svelte.js';
	import { voice } from '#lib/rtc/session.svelte.js';
	import { level } from '#lib/audio/level.js';

	// 社区管理员可以为语音频道生成访客链接
	let {
		textId = null,
		onText,
		onVoice,
		onInvite
	}: {
		textId?: string | null;
		onText?: (ch: Channel) => void;
		onVoice?: (ch: Channel) => void;
		onInvite?: (ch: Channel) => void;
	} = $props();

	const unread = (id: string) => id !== textId && conversation({ kind: 'channel', id }).unread > 0;

	const inRoom = (channelId: string) => voice.channelId === channelId && voice.phase !== 'idle';
	const mutedIn = (identity: string) => voice.peers.find((p) => p.identity === identity)?.micMuted;
</script>

<ul class="flex flex-col gap-0.5">
	{#each spaces.channels.filter((c) => c.kind === 'text') as ch (ch.id)}
		<li>
			<button
				class="flex h-8 w-full items-center gap-2 rounded-md px-2 text-left text-text-2 hover:bg-bg-3 hover:text-text-1 data-[here]:bg-bg-3 data-[here]:text-text-1 data-[unread]:text-text-1 compact:h-7"
				data-here={ch.id === textId || undefined}
				data-unread={unread(ch.id) || undefined}
				onclick={() => onText?.(ch)}
			>
				<Hash class="size-4 shrink-0 text-text-3" />
				<span class="flex-1 truncate">{ch.name}</span>
				{#if unread(ch.id)}<span class="size-2 rounded-full bg-text-1"></span>{/if}
			</button>
		</li>
	{/each}
	{#each spaces.channels.filter((c) => c.kind === 'voice') as ch (ch.id)}
		{@const here = inRoom(ch.id)}
		{@const people = ch.participants ?? []}
		<li>
			<div class="group relative">
				<button
					class="group flex h-8 w-full items-center gap-2 rounded-md px-2 text-left text-text-2 hover:bg-bg-3 hover:text-text-1 data-[here]:bg-bg-3 data-[here]:text-text-1 compact:h-7"
					data-here={here || undefined}
					onclick={() => {
						onVoice?.(ch);
						if (!here) void voice.join(ch.id);
					}}
				>
					<Volume2 class="size-4 shrink-0 text-text-3" />
					<span class="flex-1 truncate">{ch.name}</span>
					{#if ch.user_limit > 0}
						<span class="text-[12px] text-text-3 tabular-nums">
							{people.length}/{ch.user_limit}
						</span>
					{/if}
				</button>
				{#if onInvite}
					<button
						class="absolute top-1 right-1 grid size-6 place-items-center rounded text-text-3 opacity-0 group-hover:opacity-100 hover:bg-bg-2 hover:text-text-1 focus-visible:opacity-100"
						aria-label="邀请访客"
						onclick={() => onInvite(ch)}
					>
						<UserPlus class="size-3.5" />
					</button>
				{/if}
			</div>
			{#if people.length}
				<ul class="mb-1 flex flex-col">
					{#each people as m (m.identity)}
						<PeerMenu
							identity={m.identity}
							name={m.name}
							enabled={here && m.identity !== voice.selfId}
						>
							<li class="flex h-7 items-center gap-2 pr-2 pl-8 text-[13px] text-text-2 compact:h-6">
								<span
									class="rounded-full ring-0 ring-speak transition-[box-shadow] duration-75 data-[speaking]:ring-2"
									{@attach level(() =>
										here ? voice.levelOf(m.identity, m.identity === voice.selfId) : 0
									)}
								>
									<Avatar name={m.name} class="size-5 text-[10px]" />
								</span>
								<span class="flex-1 truncate">{m.name}</span>
								{#if here && mutedIn(m.identity)}
									<MicOff class="size-3.5 text-danger" />
								{/if}
							</li>
						</PeerMenu>
					{/each}
				</ul>
			{/if}
		</li>
	{/each}
</ul>
