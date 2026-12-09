<script lang="ts">
	import { MicOff, Volume2 } from '@lucide/svelte';
	import Avatar from './Avatar.svelte';
	import { spaces } from '#lib/stores/spaces.svelte.js';
	import { voice } from '#lib/rtc/session.svelte.js';
	import { level } from '#lib/audio/level.js';

	const inRoom = (channelId: string) => voice.channelId === channelId && voice.phase !== 'idle';
	const mutedIn = (identity: string) => voice.peers.find((p) => p.identity === identity)?.micMuted;
</script>

<ul class="flex flex-col gap-0.5">
	{#each spaces.channels.filter((c) => c.kind === 'voice') as ch (ch.id)}
		{@const here = inRoom(ch.id)}
		{@const people = ch.participants ?? []}
		<li>
			<button
				class="group flex h-8 w-full items-center gap-2 rounded-md px-2 text-left text-text-2 hover:bg-bg-3 hover:text-text-1 data-[here]:bg-bg-3 data-[here]:text-text-1"
				data-here={here || undefined}
				onclick={() => void voice.join(ch.id)}
			>
				<Volume2 class="size-4 shrink-0 text-text-3" />
				<span class="flex-1 truncate">{ch.name}</span>
				{#if ch.user_limit > 0}
					<span class="text-[12px] text-text-3 tabular-nums">{people.length}/{ch.user_limit}</span>
				{/if}
			</button>
			{#if people.length}
				<ul class="mb-1 flex flex-col">
					{#each people as m (m.identity)}
						<li class="flex h-7 items-center gap-2 pr-2 pl-8 text-[13px] text-text-2">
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
					{/each}
				</ul>
			{/if}
		</li>
	{/each}
</ul>
