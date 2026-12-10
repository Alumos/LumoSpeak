<script lang="ts">
	import { Hash, Pencil, Plus, Settings2, Volume2 } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import { Button } from '#lib/components/ui/button/index.js';
	import Avatar from '#lib/components/voice/Avatar.svelte';
	import SpaceDialog from '#lib/components/space/SpaceDialog.svelte';
	import ChannelDialog from '#lib/components/space/ChannelDialog.svelte';
	import { api, ApiError } from '#lib/api/client.js';
	import type { Channel, Space } from '#lib/api/types.js';
	import { remaining } from '#lib/api/remaining.js';

	let rooms = $state<{ space: Space; channels: Channel[] }[]>([]);
	let now = $state(Date.now());

	async function load() {
		try {
			const list = await api<Space[]>('GET', '/spaces');
			rooms = await Promise.all(
				list.map(async (space) => ({
					space,
					channels: await api<Channel[]>('GET', `/spaces/${space.id}/channels`)
				}))
			);
			now = Date.now();
		} catch (e) {
			toast.error(e instanceof ApiError ? e.message : '加载失败');
		}
	}
	void load();

	let spaceOpen = $state(false);
	let spaceEditing = $state<Space | null>(null);
	let channelOpen = $state(false);
	let channelEditing = $state<Channel | null>(null);
	let channelSpace = $state<string | null>(null);
	let channelKind = $state<Channel['kind']>('text');

	const editSpace = (s: Space | null) => {
		spaceEditing = s;
		spaceOpen = true;
	};
	const newChannel = (spaceId: string, kind: Channel['kind']) => {
		channelEditing = null;
		channelSpace = spaceId;
		channelKind = kind;
		channelOpen = true;
	};
	const editChannel = (c: Channel) => {
		channelEditing = c;
		channelOpen = true;
	};
	const tool =
		'grid size-7 place-items-center rounded text-text-3 hover:bg-bg-3 hover:text-text-1 [&_svg]:size-3.5';
</script>

<div class="mb-5 flex items-center">
	<h1 class="flex-1 text-[18px] font-medium">房间与频道</h1>
	<Button variant="outline" class="h-9" onclick={() => editSpace(null)}><Plus />新建房间</Button>
</div>

<div class="flex flex-col gap-4">
	{#each rooms as r (r.space.id)}
		<section class="rounded-card border border-line bg-bg-2">
			<header class="flex items-center gap-3 border-b border-line px-3 py-2.5">
				<Avatar name={r.space.name} src={r.space.icon} class="size-9 rounded-[12px] text-[15px]" />
				<span class="min-w-0 flex-1 truncate font-medium">{r.space.name}</span>
				<button
					class={tool}
					aria-label="新建文字频道"
					onclick={() => newChannel(r.space.id, 'text')}
				>
					<Hash />
				</button>
				<button
					class={tool}
					aria-label="新建语音频道"
					onclick={() => newChannel(r.space.id, 'voice')}
				>
					<Volume2 />
				</button>
				<button class={tool} aria-label="编辑房间" onclick={() => editSpace(r.space)}>
					<Pencil />
				</button>
			</header>
			<ul class="p-1.5 text-[13px]">
				{#each r.channels as c (c.id)}
					<li class="group flex items-center gap-2.5 rounded-md px-2 py-1.5 hover:bg-bg-3">
						{#if c.kind === 'voice'}<Volume2 class="size-4 text-text-3" />{:else}<Hash
								class="size-4 text-text-3"
							/>{/if}
						<span class="min-w-0 flex-1 truncate">{c.name}</span>
						{#if c.kind === 'voice' && (c.participants?.length ?? 0) > 0}
							<span class="text-[12px] text-speak">{c.participants?.length} 人在线</span>
						{/if}
						{#if c.creator_name}<span class="text-[12px] text-text-3">{c.creator_name}</span>{/if}
						<span class="w-16 text-right text-[12px] text-text-3">
							{c.expires_at ? remaining(c.expires_at, now) : '永久'}
						</span>
						<button class={tool} aria-label="编辑频道" onclick={() => editChannel(c)}>
							<Settings2 />
						</button>
					</li>
				{/each}
			</ul>
		</section>
	{/each}
</div>

<SpaceDialog bind:open={spaceOpen} space={spaceEditing} onSaved={load} />
<ChannelDialog
	bind:open={channelOpen}
	kind={channelKind}
	channel={channelEditing}
	spaceId={channelSpace}
	admin
	onSaved={load}
/>
