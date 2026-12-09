<script lang="ts">
	import { onDestroy, untrack } from 'svelte';
	import { ArrowLeft, ChevronDown, Hash, Link, LogOut, Plus, Settings2 } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import IconButton from '#lib/components/shell/IconButton.svelte';
	import SettingsDialog from '#lib/components/settings/SettingsDialog.svelte';
	import Hotkeys from '#lib/components/voice/Hotkeys.svelte';
	import ChatPanel from '#lib/components/chat/ChatPanel.svelte';
	import ChatToggle from '#lib/components/chat/ChatToggle.svelte';
	import RoomChat from '#lib/components/chat/RoomChat.svelte';
	import { chatSelf, conversation } from '#lib/chat/conversation.svelte.js';
	import { soundboard } from '#lib/audio/soundboard.svelte.js';
	import NetworkBadge from '#lib/components/voice/NetworkBadge.svelte';
	import Avatar from '#lib/components/voice/Avatar.svelte';
	import ChannelTree from '#lib/components/voice/ChannelTree.svelte';
	import ControlBar from '#lib/components/voice/ControlBar.svelte';
	import RoomDialog from '#lib/components/voice/RoomDialog.svelte';
	import DeviceCheck from '#lib/components/voice/DeviceCheck.svelte';
	import Stage from '#lib/components/voice/Stage.svelte';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { api, ApiError } from '#lib/api/client.js';
	import type { Channel, Invite } from '#lib/api/types.js';
	import { session } from '#lib/stores/session.svelte.js';
	import { spaces } from '#lib/stores/spaces.svelte.js';
	import { voice } from '#lib/rtc/session.svelte.js';

	const me = $derived(session.user!);
	const inRoom = $derived(voice.phase !== 'idle');
	const isAdmin = $derived(
		me.site_role === 'owner' || me.site_role === 'admin' || spaces.current?.role === 'admin'
	);
	const here = $derived(spaces.channel(voice.channelId));
	let settingsOpen = $state(false);
	let chatOpen = $state(false);
	// 主区域显示的文字频道；null 表示显示语音舞台
	let textId = $state<string | null>(null);
	const textChannel = $derived(spaces.channel(textId));
	const mainVisible = $derived(inRoom || !!textChannel);
	const selfId = $derived(`u:${me.id}`);
	const myName = $derived(me.display_name || me.username);

	$effect(() => {
		chatSelf.id = selfId;
		chatSelf.name = myName;
		chatSelf.onMention = (m) =>
			toast(`${m.author_name} 提到了你`, { description: m.body.slice(0, 80) });
	});

	$effect(() => {
		soundboard.load(spaces.currentId).catch(() => toast.error('音效板加载失败'));
	});

	// 房间聊天和文字频道不同时显示：打开房间聊天就回到舞台
	$effect(() => {
		if (chatOpen) untrack(() => (textId = null));
	});

	// 宽屏默认打开第一个文字频道；手机上先看频道列表
	let picked = false;
	$effect(() => {
		const first = spaces.channels.find((c) => c.kind === 'text');
		if (picked || !first) return;
		picked = true;
		if (!inRoom && matchMedia('(min-width: 640px)').matches) textId = first.id;
	});
	let roomDialog = $state(false);
	let roomTarget = $state<{ id: string; name: string } | null>(null);
	const openRoom = (target: { id: string; name: string } | null) => {
		roomTarget = target;
		roomDialog = true;
	};

	spaces.start().catch(() => toast.error('社区列表加载失败，刷新一下'));
	const role = session.user?.site_role; // 只在进入页面时提示一次
	if (role === 'owner' || role === 'admin') {
		api<{ disk_low: boolean }>('GET', '/admin/notices')
			.then((n) => n.disk_low && toast.warning('服务器磁盘剩余不到 10%，去设置里的存储看看'))
			.catch(() => {});
	}
	onDestroy(() => {
		spaces.stop();
		void voice.leave();
	});

	$effect(() => {
		if (voice.error) toast.error(voice.error);
	});

	async function logout() {
		await voice.leave();
		spaces.stop();
		await session.logout();
	}

	async function invite() {
		try {
			const inv = await api<Invite>('POST', '/invites', { max_uses: 0, expires_hours: 24 * 7 });
			const url = `${location.origin}/register?invite=${inv.code}`;
			await navigator.clipboard.writeText(url);
			toast.success('邀请链接已复制，7 天内有效', { description: url });
		} catch (e) {
			toast.error(e instanceof ApiError ? e.message : '没能生成邀请链接');
		}
	}
</script>

<Hotkeys />

<div
	class="grid h-full grid-cols-[52px_240px_1fr] bg-bg-0 max-[959px]:grid-cols-[240px_1fr] max-[639px]:grid-cols-[1fr]"
>
	<nav class="flex flex-col items-center gap-2 py-3 max-[959px]:hidden" aria-label="社区">
		{#each spaces.list as s (s.id)}
			<div class="relative">
				{#if s.id === spaces.currentId}
					<span class="absolute top-2 -left-[10px] h-6 w-1 rounded-r bg-text-1"></span>
				{/if}
				<button
					class="grid size-10 place-items-center rounded-icon bg-brand font-medium text-white"
					aria-label={s.name}
					onclick={() => void spaces.select(s.id)}
				>
					{s.icon || [...s.name][0]}
				</button>
			</div>
		{/each}
		<span class="my-1 h-px w-6 bg-line-strong"></span>
		<IconButton
			label="开一个房间"
			class="text-speak hover:text-speak"
			onclick={() => openRoom(null)}
		>
			<Plus />
		</IconButton>
	</nav>

	<aside
		class={[
			'flex min-h-0 flex-col rounded-tl-card border-t border-l border-line bg-bg-1 max-[959px]:rounded-none max-[959px]:border-l-0',
			mainVisible && 'max-[639px]:hidden'
		]}
	>
		<DropdownMenu.Root>
			<DropdownMenu.Trigger
				class="flex h-12 items-center justify-between border-b border-line px-4 hover:bg-bg-2"
			>
				<span class="truncate font-medium">{spaces.current?.name ?? ''}</span>
				<ChevronDown class="size-4 text-text-3" />
			</DropdownMenu.Trigger>
			<DropdownMenu.Content class="w-56" align="start">
				<DropdownMenu.Item onSelect={() => openRoom(null)}><Plus />开一个房间</DropdownMenu.Item>
				{#if isAdmin}
					<DropdownMenu.Item onSelect={invite}><Link />复制邀请链接</DropdownMenu.Item>
				{/if}
			</DropdownMenu.Content>
		</DropdownMenu.Root>

		<div class="flex-1 overflow-y-auto p-2">
			<ChannelTree
				{textId}
				onText={(ch: Channel) => {
					textId = ch.id;
					chatOpen = false;
				}}
				onVoice={() => (textId = null)}
				onInvite={isAdmin ? (ch: Channel) => openRoom(ch) : undefined}
			/>
		</div>

		<footer class="flex h-16 items-center gap-2.5 border-t border-line px-3">
			<Avatar name={myName} class="size-8 text-[13px]" />
			<div class="min-w-0 flex-1">
				<div class="truncate text-[13px] font-medium">{me.display_name}</div>
				<div class="flex items-center gap-1.5 text-[12px] text-text-3">
					<NetworkBadge />
					{#if here && inRoom}
						<span class="truncate" class:text-warn={voice.phase === 'connecting'}>
							{voice.phase === 'connecting' ? '连接中…' : here.name}
						</span>
					{/if}
				</div>
			</div>
			<IconButton label="设置" class="size-8 [&_svg]:size-4" onclick={() => (settingsOpen = true)}>
				<Settings2 />
			</IconButton>
			<IconButton label="退出登录" class="size-8 [&_svg]:size-4" onclick={logout}>
				<LogOut />
			</IconButton>
		</footer>
	</aside>

	<main
		class={[
			'flex min-h-0 flex-col border-t border-line bg-bg-2',
			!mainVisible && 'max-[639px]:hidden'
		]}
	>
		<section class="relative flex min-h-0 flex-1">
			{#if textChannel}
				<div class="flex min-w-0 flex-1 flex-col">
					<header class="flex h-12 shrink-0 items-center gap-2 border-b border-line px-4">
						<IconButton
							label="返回"
							class="-ml-2 size-8 min-[640px]:hidden [&_svg]:size-4"
							onclick={() => (textId = null)}
						>
							<ArrowLeft />
						</IconButton>
						<Hash class="size-4 text-text-3" />
						<span class="font-medium">{textChannel.name}</span>
					</header>
					<div class="min-h-0 flex-1">
						{#key textChannel.id}
							<ChatPanel
								conv={conversation({ kind: 'channel', id: textChannel.id })}
								{selfId}
								{myName}
								canModerate={isAdmin}
								placeholder={`发消息到 #${textChannel.name}`}
							/>
						{/key}
					</div>
				</div>
			{:else if inRoom}
				<div class="min-w-0 flex-1"><Stage /></div>
			{:else}
				<div class="grid flex-1 place-items-center overflow-y-auto"><DeviceCheck /></div>
			{/if}
			{#if inRoom && !textChannel}
				<RoomChat bind:open={chatOpen} {selfId} {myName} canModerate={isAdmin} />
			{/if}
		</section>
		<ControlBar canManage={isAdmin}>
			{#snippet extra()}
				<ChatToggle bind:open={chatOpen} />
				<IconButton label="设置" class="min-[640px]:hidden" onclick={() => (settingsOpen = true)}>
					<Settings2 />
				</IconButton>
			{/snippet}
		</ControlBar>
	</main>
</div>

<RoomDialog bind:open={roomDialog} target={roomTarget} />
<SettingsDialog bind:open={settingsOpen} />
