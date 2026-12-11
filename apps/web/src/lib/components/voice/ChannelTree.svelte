<script lang="ts">
	import { Hash, MicOff, Plus, Settings2, Timer, UserPlus, Volume2 } from '@lucide/svelte';
	import { conversation } from '#lib/chat/conversation.svelte.js';
	import type { Channel } from '#lib/api/types.js';
	import { remaining } from '#lib/api/remaining.js';
	import Avatar from './Avatar.svelte';
	import PeerMenu from './PeerMenu.svelte';
	import { spaces } from '#lib/stores/spaces.svelte.js';
	import { voice } from '#lib/rtc/session.svelte.js';
	import { level } from '#lib/audio/level.js';
	import { DRAG_MEMBER, dragsMember } from '#lib/admin/drag.js';

	let {
		textId = null,
		onText,
		onVoice,
		onInvite,
		onCreate,
		onEdit,
		onMove
	}: {
		textId?: string | null;
		onText?: (ch: Channel) => void;
		onVoice?: (ch: Channel) => void;
		onInvite?: (ch: Channel) => void; // 管理员为语音频道生成访客口令
		onCreate?: (kind: Channel['kind']) => void;
		onEdit?: (ch: Channel) => void;
		onMove?: (identity: string, channelId: string) => void; // 管理员拖动成员到另一个语音频道
	} = $props();

	let dropTarget = $state<string | null>(null);

	let now = $state(Date.now());
	$effect(() => {
		const t = setInterval(() => (now = Date.now()), 30_000);
		return () => clearInterval(t);
	});

	const unread = (id: string) => id !== textId && conversation({ kind: 'channel', id }).unread > 0;
	const inRoom = (channelId: string) => voice.channelId === channelId && voice.phase !== 'idle';
	const mutedIn = (identity: string) => voice.peers.find((p) => p.identity === identity)?.micMuted;
	const hasTools = (ch: Channel) =>
		(ch.kind === 'voice' && !!onInvite) || (!!ch.can_manage && !!onEdit);

	const groups = $derived([
		{
			kind: 'text' as const,
			title: '文字',
			list: spaces.channels.filter((c) => c.kind === 'text')
		},
		{
			kind: 'voice' as const,
			title: '语音',
			list: spaces.channels.filter((c) => c.kind === 'voice')
		}
	]);

	const row =
		'flex h-9 w-full items-center gap-2 rounded-md px-2.5 text-left text-text-2 transition-colors hover:bg-bg-3 hover:text-text-1 data-[here]:bg-brand/20 data-[here]:text-text-1 compact:h-7';
	const tool =
		'grid size-7 place-items-center rounded-md text-text-3 hover:bg-bg-3 hover:text-text-1 [&_svg]:size-4';
</script>

{#snippet tail(ch: Channel, count = '')}
	<span
		class={[
			'flex shrink-0 items-center gap-1 text-xs text-text-3 tabular-nums',
			hasTools(ch) &&
				'group-focus-within/row:invisible group-hover/row:invisible [@media(hover:none)]:invisible'
		]}
	>
		{#if ch.expires_at}
			<Timer class="size-3" />{remaining(ch.expires_at, now)}
		{:else if count}
			{count}
		{/if}
	</span>
{/snippet}

{#snippet tools(ch: Channel)}
	<span
		class="absolute top-1 right-1 hidden items-center group-focus-within/row:flex group-hover/row:flex [@media(hover:none)]:flex"
	>
		{#if ch.kind === 'voice' && onInvite}
			<button class={tool} aria-label="邀请访客" onclick={() => onInvite(ch)}><UserPlus /></button>
		{/if}
		{#if ch.can_manage && onEdit}
			<button class={tool} aria-label="编辑频道" onclick={() => onEdit(ch)}><Settings2 /></button>
		{/if}
	</span>
{/snippet}

<div class="flex flex-col gap-4">
	{#each groups as g (g.kind)}
		<section>
			<header class="flex h-7 items-center pr-1 pl-2 text-xs text-text-3">
				<h2 class="flex-1">{g.title}</h2>
				{#if onCreate}
					<button
						class="grid size-6 place-items-center rounded text-text-3 hover:bg-bg-3 hover:text-text-1"
						aria-label={g.kind === 'text' ? '新建文字频道' : '新建语音频道'}
						onclick={() => onCreate(g.kind)}
					>
						<Plus class="size-4" />
					</button>
				{/if}
			</header>
			<ul class="flex flex-col gap-0.5">
				{#each g.list as ch (ch.id)}
					{#if ch.kind === 'text'}
						<li class="group/row relative">
							<button
								class={row}
								data-here={ch.id === textId || undefined}
								data-unread={unread(ch.id) || undefined}
								onclick={() => onText?.(ch)}
							>
								<Hash class="size-4 shrink-0 text-text-3" />
								<span class="flex-1 truncate">{ch.name}</span>
								{#if unread(ch.id)}<span class="size-2 shrink-0 rounded-full bg-text-1"></span>{/if}
								{@render tail(ch)}
							</button>
							{@render tools(ch)}
						</li>
					{:else}
						{@const here = inRoom(ch.id)}
						{@const people = ch.participants ?? []}
						<li>
							<div
								class="group/row relative rounded-md data-[drop]:bg-brand/15 data-[drop]:ring-1 data-[drop]:ring-brand"
								data-drop={dropTarget === ch.id || undefined}
								role="group"
								ondragover={(e) => {
									if (!onMove || !dragsMember(e)) return;
									e.preventDefault();
									dropTarget = ch.id;
								}}
								ondragleave={() => {
									if (dropTarget === ch.id) dropTarget = null;
								}}
								ondrop={(e) => {
									const id = e.dataTransfer?.getData(DRAG_MEMBER);
									dropTarget = null;
									if (!onMove || !id) return;
									e.preventDefault();
									onMove(id, ch.id);
								}}
							>
								<button
									class={row}
									data-here={here || undefined}
									onpointerenter={() => ch.kind === 'voice' && !here && voice.prefetch(ch.id)}
									onclick={() => {
										onVoice?.(ch);
										if (!here) void voice.join(ch.id, spaces.currentId);
									}}
								>
									<Volume2 class="size-4 shrink-0 text-text-3" />
									<span class="flex-1 truncate">{ch.name}</span>
									{@render tail(ch, ch.user_limit > 0 ? `${people.length}/${ch.user_limit}` : '')}
								</button>
								{@render tools(ch)}
							</div>
							{#if people.length}
								<ul class="mb-1 flex flex-col">
									{#each people as m (m.identity)}
										<PeerMenu
											identity={m.identity}
											name={m.name}
											enabled={here && m.identity !== voice.selfId}
										>
											<li
												class="flex h-7 items-center gap-2 pr-2 pl-8 text-sm text-text-2 compact:h-6"
												class:cursor-grab={!!onMove && m.kind === 'user'}
												draggable={!!onMove && m.kind === 'user'}
												ondragstart={(e) => e.dataTransfer?.setData(DRAG_MEMBER, m.identity)}
											>
												<span
													class="rounded-full ring-0 ring-speak transition-[box-shadow] duration-75 data-[speaking]:ring-2"
													{@attach level(() =>
														here ? voice.levelOf(m.identity, m.identity === voice.selfId) : 0
													)}
												>
													<Avatar name={m.name} src={m.avatar} class="size-5 text-3xs" />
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
					{/if}
				{/each}
			</ul>
		</section>
	{/each}
</div>
