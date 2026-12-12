<script lang="ts">
	import { onDestroy, untrack } from 'svelte';
	import {
		ArrowLeft,
		ChevronDown,
		Hash,
		Link,
		List,
		LogOut,
		Pencil,
		Settings2,
		ShieldCheck
	} from '@lucide/svelte';
	import { resolve } from '$app/paths';
	import { toast } from 'svelte-sonner';
	import IconButton from '#lib/components/shell/IconButton.svelte';
	import Backdrop from '#lib/components/shell/Backdrop.svelte';
	import Hitokoto from '#lib/components/shell/Hitokoto.svelte';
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
	import RoomRail from '#lib/components/space/RoomRail.svelte';
	import SpaceDialog from '#lib/components/space/SpaceDialog.svelte';
	import ChannelDialog from '#lib/components/space/ChannelDialog.svelte';
	import ProfileDialog from '#lib/components/space/ProfileDialog.svelte';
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
	const siteAdmin = $derived(me.site_role === 'owner' || me.site_role === 'admin');
	const isAdmin = $derived(siteAdmin || spaces.current?.role === 'admin');
	const here = $derived(spaces.channel(voice.channelId));
	let settingsOpen = $state(false);
	let chatOpen = $state(false);
	// 主区域显示的文字频道；null 表示显示语音舞台
	let textId = $state<string | null>(null);
	const textChannel = $derived(spaces.channel(textId));
	// 手机上语音中也能回频道列表看看（不断开），点任一频道再回到主区
	let browsing = $state(false);
	const mainVisible = $derived((inRoom && !browsing) || !!textChannel);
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

	// 每进一个房间，宽屏默认打开它的第一个文字频道；手机上先看频道列表
	let pickedFor: string | null = null;
	$effect(() => {
		const sid = spaces.channelsOf;
		if (!sid || sid === pickedFor) return;
		pickedFor = sid;
		const first = spaces.channels.find((c) => c.kind === 'text');
		untrack(() => {
			textId = first && !inRoom && matchMedia('(min-width: 640px)').matches ? first.id : null;
		});
	});
	let roomDialog = $state(false);
	let roomTarget = $state<{ id: string; name: string } | null>(null);
	const openRoom = (target: { id: string; name: string }) => {
		roomTarget = target;
		roomDialog = true;
	};
	let profileOpen = $state(false);
	let spaceDialog = $state(false);
	let spaceEditing = $state(false); // false = 新建
	let channelDialog = $state(false);
	let channelKind = $state<Channel['kind']>('text');
	let channelEditing = $state<Channel | null>(null);

	spaces.start().catch(() => toast.error('房间列表加载失败，刷新一下'));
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

	async function move(identity: string, channelId: string) {
		try {
			await api('POST', '/admin/move', { identity, channel_id: channelId });
		} catch (e) {
			toast.error(e instanceof ApiError ? e.message : '没移动成');
		}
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
<Backdrop key={spaces.currentId ?? 'home'} />

<div
	class={[
		'grid h-full grid-cols-[80px_272px_minmax(0,1fr)]',
		mainVisible
			? 'max-[639px]:grid-cols-[minmax(0,1fr)]'
			: 'max-[639px]:grid-cols-[72px_minmax(0,1fr)]'
	]}
>
	<div class={['flex min-h-0 flex-col bg-glass-0', mainVisible && 'max-[639px]:hidden']}>
		<RoomRail
			onCreate={siteAdmin
				? () => {
						spaceEditing = false;
						spaceDialog = true;
					}
				: undefined}
		/>
	</div>

	<aside
		class={[
			'flex min-h-0 flex-col rounded-tl-card border-t border-l border-line bg-glass-1 glass',
			mainVisible && 'max-[639px]:hidden'
		]}
	>
		{#if isAdmin}
			<DropdownMenu.Root>
				<DropdownMenu.Trigger
					class="flex h-14 shrink-0 items-center justify-between gap-2 border-b border-line px-4 transition-colors hover:bg-bg-3"
				>
					<span class="truncate text-md font-medium">{spaces.current?.name ?? ''}</span>
					<ChevronDown class="size-4 shrink-0 text-text-3" />
				</DropdownMenu.Trigger>
				<DropdownMenu.Content class="w-52" align="start">
					{#if siteAdmin}
						<DropdownMenu.Item
							onSelect={() => {
								spaceEditing = true;
								spaceDialog = true;
							}}
						>
							<Pencil />编辑房间
						</DropdownMenu.Item>
					{/if}
					<DropdownMenu.Item onSelect={invite}><Link />复制注册邀请链接</DropdownMenu.Item>
				</DropdownMenu.Content>
			</DropdownMenu.Root>
		{:else}
			<h1 class="flex h-14 shrink-0 items-center border-b border-line px-4 text-md font-medium">
				<span class="truncate">{spaces.current?.name ?? ''}</span>
			</h1>
		{/if}

		<div class="flex-1 overflow-y-auto p-2">
			<ChannelTree
				{textId}
				onText={(ch: Channel) => {
					textId = ch.id;
					chatOpen = false;
					browsing = false;
				}}
				onVoice={() => {
					textId = null;
					browsing = false;
				}}
				onInvite={isAdmin ? (ch: Channel) => openRoom(ch) : undefined}
				onCreate={(kind: Channel['kind']) => {
					channelEditing = null;
					channelKind = kind;
					channelDialog = true;
				}}
				onEdit={(ch: Channel) => {
					channelEditing = ch;
					channelDialog = true;
				}}
				onMove={siteAdmin ? move : undefined}
			/>
		</div>

		<footer class="flex h-16 shrink-0 items-center gap-0.5 border-t border-line px-2">
			<button
				class="flex min-w-0 flex-1 items-center gap-2.5 rounded-md p-1.5 text-left transition-colors hover:bg-bg-3"
				aria-label="个人资料"
				onclick={() => (profileOpen = true)}
			>
				<Avatar name={myName} src={me.avatar_url} class="size-9 text-sm" />
				<span class="min-w-0 flex-1">
					<span class="block truncate text-sm font-medium">{myName}</span>
					<span class="flex items-center gap-1.5 text-xs text-text-3">
						<NetworkBadge />
						{#if inRoom}
							<span class="truncate" class:text-warn={voice.phase === 'connecting'}>
								{voice.phase === 'connecting' ? '连接中…' : (here?.name ?? '语音中')}
							</span>
						{/if}
					</span>
				</span>
			</button>
			{#if siteAdmin}
				<a
					href={resolve('/admin')}
					aria-label="管理后台"
					title="管理后台"
					class="grid size-9 place-items-center rounded-icon text-text-2 transition-colors hover:bg-bg-3 hover:text-text-1"
				>
					<ShieldCheck class="size-[18px]" />
				</a>
			{/if}
			<IconButton
				label="设置"
				class="size-9 [&_svg]:size-[18px]"
				onclick={() => (settingsOpen = true)}
			>
				<Settings2 />
			</IconButton>
			<IconButton label="退出登录" class="size-9 [&_svg]:size-[18px]" onclick={logout}>
				<LogOut />
			</IconButton>
		</footer>
	</aside>

	<main
		class={[
			'flex min-h-0 flex-col border-t border-line bg-glass-2',
			!mainVisible && 'max-[639px]:hidden'
		]}
	>
		<section class="relative flex min-h-0 flex-1">
			{#if textChannel}
				<div class="flex min-w-0 flex-1 flex-col bg-glass-1 glass">
					<header class="flex h-14 shrink-0 items-center gap-2 border-b border-line px-4">
						<IconButton
							label="返回"
							class="-ml-2 size-8 min-[640px]:hidden [&_svg]:size-4"
							onclick={() => (textId = null)}
						>
							<ArrowLeft />
						</IconButton>
						<Hash class="size-[18px] text-text-3" />
						<span class="text-md font-medium">{textChannel.name}</span>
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
				<div class="flex min-w-0 flex-1 flex-col">
					<div class="flex shrink-0 justify-center px-4 pt-5 empty:hidden">
						<Hitokoto key={voice.channelId ?? ''} />
					</div>
					<div class="min-h-0 flex-1"><Stage /></div>
				</div>
			{:else}
				<div class="flex flex-1 flex-col items-center justify-center gap-6 overflow-y-auto p-4">
					<Hitokoto key={spaces.currentId ?? ''} />
					<div class="w-full max-w-[460px] rounded-card bg-glass-1 ring-1 ring-line glass">
						<DeviceCheck />
					</div>
				</div>
			{/if}
			{#if inRoom && !textChannel}
				<RoomChat bind:open={chatOpen} {selfId} {myName} canModerate={isAdmin} />
			{/if}
		</section>
		<ControlBar canManage={isAdmin}>
			{#snippet extra()}
				<ChatToggle bind:open={chatOpen} />
				<IconButton
					label="频道"
					class="min-[640px]:hidden"
					onclick={() => {
						textId = null;
						browsing = true;
					}}
				>
					<List />
				</IconButton>
			{/snippet}
		</ControlBar>
	</main>
</div>

{#if roomTarget}<RoomDialog bind:open={roomDialog} target={roomTarget} />{/if}
<SpaceDialog bind:open={spaceDialog} space={spaceEditing ? spaces.current : null} />
<ChannelDialog
	bind:open={channelDialog}
	kind={channelKind}
	channel={channelEditing}
	admin={siteAdmin}
/>
<ProfileDialog bind:open={profileOpen} />
<SettingsDialog bind:open={settingsOpen} />
