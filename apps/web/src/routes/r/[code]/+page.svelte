<script lang="ts">
	import { onDestroy } from 'svelte';
	import { ArrowLeft, Copy, Settings2, X } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import AuthCard from '#lib/components/shell/AuthCard.svelte';
	import Field from '#lib/components/shell/Field.svelte';
	import IconButton from '#lib/components/shell/IconButton.svelte';
	import Backdrop from '#lib/components/shell/Backdrop.svelte';
	import Hitokoto from '#lib/components/shell/Hitokoto.svelte';
	import ControlBar from '#lib/components/voice/ControlBar.svelte';
	import ChatToggle from '#lib/components/chat/ChatToggle.svelte';
	import RoomChat from '#lib/components/chat/RoomChat.svelte';
	import { chatSelf } from '#lib/chat/conversation.svelte.js';
	import { soundboard } from '#lib/audio/soundboard.svelte.js';
	import type { Space } from '#lib/api/types.js';
	import DeviceCheck from '#lib/components/voice/DeviceCheck.svelte';
	import NetworkBadge from '#lib/components/voice/NetworkBadge.svelte';
	import Stage from '#lib/components/voice/Stage.svelte';
	import Hotkeys from '#lib/components/voice/Hotkeys.svelte';
	import SettingsDialog from '#lib/components/settings/SettingsDialog.svelte';
	import UpgradeDialog from '#lib/components/voice/UpgradeDialog.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { api, ApiError } from '#lib/api/client.js';
	import { formatCode, normalizeCode, roomUrl } from '#lib/api/code.js';
	import type { GuestInfo, JoinInfo } from '#lib/api/types.js';
	import { session } from '#lib/stores/session.svelte.js';
	import { voice, type Peer } from '#lib/rtc/session.svelte.js';

	const NICK = 'lumo.nickname';
	const code = $derived(normalizeCode(page.params.code ?? ''));

	let info = $state<JoinInfo | null>(null);
	let missing = $state(false);
	let guest = $state<GuestInfo | null>(null);
	let password = $state('');
	let nickname = $state(localStorage.getItem(NICK) ?? '');
	let busy = $state(false);
	let error = $state('');
	let settingsOpen = $state(false);
	let upgrading = $state(false);
	let chatOpen = $state(false);

	const mode = $derived(session.user ? 'member' : guest?.code === info?.code ? 'guest' : 'form');
	const key = $derived(`code:${code}`);
	const inRoom = $derived(voice.channelId === key && voice.phase !== 'idle');
	const selfId = $derived(session.user ? `u:${session.user.id}` : `guest:${guest?.id ?? ''}`);
	const myName = $derived(
		session.user ? session.user.display_name || session.user.username : (guest?.nickname ?? '')
	);
	// 成员在临时房间里用自己第一个社区的音效板；访客只听别人触发的
	$effect(() => {
		if (!session.user) {
			void soundboard.load(null);
			return;
		}
		api<Space[]>('GET', '/spaces')
			.then((list) => soundboard.load(list[0]?.id ?? null))
			.catch(() => {});
	});
	$effect(() => {
		chatSelf.id = selfId;
		chatSelf.name = myName;
	});

	async function load() {
		try {
			info = await api<JoinInfo>('GET', `/join/${code}`);
		} catch {
			missing = true;
			return;
		}
		if (!session.user) guest = await api<GuestInfo>('GET', '/guest/session').catch(() => null);
	}
	void load();

	onDestroy(() => void voice.leave());

	$effect(() => {
		if (voice.error) toast.error(voice.error);
	});

	async function joinAsGuest() {
		busy = true;
		error = '';
		try {
			guest = await api<GuestInfo>('POST', '/guest/join', { code, password, nickname });
			localStorage.setItem(NICK, guest.nickname);
		} catch (e) {
			error = e instanceof ApiError ? e.message : '出了点问题，稍后再试';
			if (e instanceof ApiError && e.status === 404) missing = true;
		} finally {
			busy = false;
		}
	}

	function enter() {
		void voice.connect(key, mode === 'member' ? `/join/${code}/rtc-token` : '/guest/rtc-token');
	}

	async function copyLink() {
		await navigator.clipboard.writeText(roomUrl(code)).catch(() => {});
		toast.success('链接已复制');
	}

	async function close() {
		try {
			await api('DELETE', `/join-codes/${code}`);
			await voice.leave();
			toast.success(info?.kind === 'temp' ? '房间已关闭' : '访客链接已作废');
			void goto(resolve('/'));
		} catch (e) {
			toast.error(e instanceof ApiError ? e.message : '没能关闭');
		}
	}

	// 成员可以踢访客；能管理这个口令的人可以踢所有人（后端会再校验）
	const canKick = (p: Peer) => mode === 'member' && (p.kind === 'guest' || !!info?.can_manage);
</script>

<Backdrop key={`code:${code}`} live={!info || mode === 'form' || missing} />

{#if missing}
	<main class="grid h-full place-items-center p-4 text-center">
		<div
			class="flex flex-col items-center gap-4 rounded-card bg-glass-1 px-8 py-6 ring-1 ring-line glass"
		>
			<p class="text-md text-text-1">房间不存在或已经关闭</p>
			<a href={resolve('/')} class="text-sm text-text-3 hover:text-text-1">回到首页</a>
		</div>
	</main>
{:else if info && mode === 'form'}
	<AuthCard
		title={info.title}
		action="进入房间"
		submit={joinAsGuest}
		{busy}
		{error}
		backdrop={false}
	>
		{#if info.needs_password}
			<Field
				id="room-password"
				label="房间密码"
				type="password"
				bind:value={password}
				autocomplete="off"
				required
			/>
		{/if}
		<Field id="nickname" label="昵称" bind:value={nickname} maxlength={24} required />
	</AuthCard>
{:else if info}
	<div class="flex h-full flex-col">
		<header
			class="flex h-14 shrink-0 items-center gap-2 border-b border-line bg-glass-1 px-3 glass"
		>
			{#if mode === 'member'}
				<IconButton
					label="回到社区"
					class="size-9 [&_svg]:size-[18px]"
					onclick={() => goto(resolve('/'))}
				>
					<ArrowLeft />
				</IconButton>
			{/if}
			<span class="truncate text-md font-medium">{info.title}</span>
			<button
				class="flex items-center gap-1.5 rounded-md px-1.5 py-0.5 font-mono text-sm text-text-3 hover:bg-bg-3 hover:text-text-1"
				aria-label="复制房间链接"
				onclick={copyLink}
			>
				{formatCode(code)}
				<Copy class="size-3.5" />
			</button>
			<span class="flex-1"></span>
			{#if inRoom}<NetworkBadge />{/if}
			{#if mode === 'guest' && session.registration !== 'closed'}
				<Button variant="ghost" size="sm" onclick={() => (upgrading = true)}>注册并保留</Button>
			{/if}
			{#if info.can_manage}
				<IconButton
					label={info.kind === 'temp' ? '关闭房间' : '作废访客链接'}
					class="size-9 hover:text-danger [&_svg]:size-[18px]"
					onclick={close}
				>
					<X />
				</IconButton>
			{/if}
		</header>

		<main class="flex min-h-0 flex-1 flex-col bg-glass-2">
			<section class="relative flex min-h-0 flex-1">
				{#if inRoom}
					<div class="flex min-w-0 flex-1 flex-col">
						<div class="flex shrink-0 justify-center px-4 pt-5">
							<Hitokoto key={code} />
						</div>
						<div class="min-h-0 flex-1"><Stage {canKick} /></div>
					</div>
					<RoomChat
						bind:open={chatOpen}
						{selfId}
						{myName}
						guest={mode === 'guest'}
						canModerate={!!info.can_manage}
						canChat={mode !== 'guest' || !!guest?.perms.chat}
					/>
				{:else}
					<div class="flex flex-1 flex-col items-center justify-center gap-6 overflow-y-auto p-4">
						<Hitokoto key={code} />
						<div
							class="flex w-full max-w-[460px] flex-col rounded-card bg-glass-1 pb-6 ring-1 ring-line glass"
						>
							<DeviceCheck />
							<Button
								class="mx-6 h-11 text-md"
								disabled={voice.phase === 'connecting'}
								onclick={enter}
							>
								{voice.phase === 'connecting' ? '正在进入…' : '进入语音'}
							</Button>
						</div>
					</div>
				{/if}
			</section>
			<ControlBar
				canManage={session.user?.site_role === 'owner' || session.user?.site_role === 'admin'}
			>
				{#snippet extra()}
					<ChatToggle bind:open={chatOpen} guest={mode === 'guest'} />
					{#if inRoom}
						<IconButton label="设置" onclick={() => (settingsOpen = true)}>
							<Settings2 />
						</IconButton>
					{/if}
				{/snippet}
			</ControlBar>
		</main>
	</div>
	{#if guest}
		<UpgradeDialog
			bind:open={upgrading}
			nickname={guest.nickname}
			done={() => {
				guest = null;
				toast.success('注册好了，下次直接登录');
			}}
		/>
	{/if}
	<Hotkeys />
	<SettingsDialog bind:open={settingsOpen} account={false} />
{/if}
