<script lang="ts">
	import { onDestroy } from 'svelte';
	import {
		AudioWaveform,
		ChevronDown,
		Headphones,
		HeadphoneOff,
		History,
		Link,
		LogOut,
		Mic,
		MicOff,
		MonitorUp,
		PhoneOff,
		Plus,
		Settings2
	} from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import IconButton from '#lib/components/shell/IconButton.svelte';
	import SignalBars from '#lib/components/shell/SignalBars.svelte';
	import Avatar from '#lib/components/voice/Avatar.svelte';
	import ChannelTree from '#lib/components/voice/ChannelTree.svelte';
	import DeviceCheck from '#lib/components/voice/DeviceCheck.svelte';
	import Stage from '#lib/components/voice/Stage.svelte';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { api, ApiError } from '#lib/api/client.js';
	import type { Invite } from '#lib/api/types.js';
	import { prefs, savePrefs } from '#lib/audio/prefs.svelte.js';
	import { session } from '#lib/stores/session.svelte.js';
	import { spaces } from '#lib/stores/spaces.svelte.js';
	import { voice } from '#lib/rtc/session.svelte.js';

	const me = $derived(session.user!);
	const inRoom = $derived(voice.phase !== 'idle');
	const isAdmin = $derived(
		me.site_role === 'owner' || me.site_role === 'admin' || spaces.current?.role === 'admin'
	);
	const here = $derived(spaces.channel(voice.channelId));
	let showSettings = $state(false);

	spaces.start().catch(() => toast.error('社区列表加载失败，刷新一下'));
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

	async function toggleNoise() {
		prefs.noiseSuppression = !prefs.noiseSuppression;
		savePrefs();
		await voice.mic?.useDevice(prefs.micId || undefined, prefs.noiseSuppression);
	}

	// 按键说话：输入框里打字时不触发
	const typing = (e: KeyboardEvent) =>
		e.target instanceof HTMLElement &&
		(e.target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName));
	function onKey(e: KeyboardEvent, down: boolean) {
		if (prefs.mode !== 'ptt' || e.code !== prefs.pttKey || typing(e) || e.repeat) return;
		e.preventDefault();
		voice.setPtt(down);
	}
</script>

<svelte:window
	onkeydown={(e: KeyboardEvent) => onKey(e, true)}
	onkeyup={(e: KeyboardEvent) => onKey(e, false)}
	onblur={() => voice.setPtt(false)}
/>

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
		<IconButton label="新建社区" class="text-speak hover:text-speak" disabled>
			<Plus />
		</IconButton>
	</nav>

	<aside
		class={[
			'flex min-h-0 flex-col rounded-tl-card border-t border-l border-line bg-bg-1 max-[959px]:rounded-none max-[959px]:border-l-0',
			(inRoom || showSettings) && 'max-[639px]:hidden'
		]}
	>
		<DropdownMenu.Root>
			<DropdownMenu.Trigger
				class="flex h-12 items-center justify-between border-b border-line px-4 hover:bg-bg-2"
				disabled={!isAdmin}
			>
				<span class="truncate font-medium">{spaces.current?.name ?? ''}</span>
				{#if isAdmin}<ChevronDown class="size-4 text-text-3" />{/if}
			</DropdownMenu.Trigger>
			<DropdownMenu.Content class="w-56" align="start">
				<DropdownMenu.Item onSelect={invite}><Link />复制邀请链接</DropdownMenu.Item>
			</DropdownMenu.Content>
		</DropdownMenu.Root>

		<div class="flex-1 overflow-y-auto p-2">
			<ChannelTree />
		</div>

		<footer class="flex h-16 items-center gap-2.5 border-t border-line px-3">
			<Avatar name={me.display_name || me.username} class="size-8 text-[13px]" />
			<div class="min-w-0 flex-1">
				<div class="truncate text-[13px] font-medium">{me.display_name}</div>
				<div class="flex items-center gap-1.5 text-[12px] text-text-3">
					<SignalBars rtt={voice.phase === 'connected' ? voice.rtt : null} loss={voice.loss} />
					{#if here && inRoom}
						<span class="truncate" class:text-warn={voice.phase !== 'connected'}>
							{voice.phase === 'connected' ? here.name : '连接中…'}
						</span>
					{/if}
				</div>
			</div>
			<IconButton
				label="语音设置"
				class="size-8 [&_svg]:size-4"
				onclick={() => (showSettings = !showSettings)}
			>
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
			!inRoom && !showSettings && 'max-[639px]:hidden'
		]}
	>
		<section class="min-h-0 flex-1">
			{#if inRoom && !showSettings}
				<Stage />
			{:else}
				<div class="grid h-full place-items-center overflow-y-auto"><DeviceCheck /></div>
			{/if}
		</section>
		<footer class="flex h-16 items-center justify-between border-t border-line bg-bg-1 px-4">
			<div class="flex items-center gap-1">
				<IconButton
					label={voice.micMuted ? '打开麦克风' : '关闭麦克风'}
					class={voice.micMuted ? 'text-danger hover:text-danger' : ''}
					disabled={!inRoom}
					onclick={() => void voice.toggleMic()}
				>
					{#if voice.micMuted}<MicOff />{:else}<Mic />{/if}
				</IconButton>
				<IconButton
					label={voice.deafened ? '打开声音' : '关闭声音'}
					class={voice.deafened ? 'text-danger hover:text-danger' : ''}
					disabled={!inRoom}
					onclick={() => void voice.toggleDeafen()}
				>
					{#if voice.deafened}<HeadphoneOff />{:else}<Headphones />{/if}
				</IconButton>
				<IconButton
					label={prefs.noiseSuppression ? '关闭降噪' : '打开降噪'}
					class={prefs.noiseSuppression ? 'text-speak hover:text-speak' : ''}
					onclick={toggleNoise}
				>
					<AudioWaveform />
				</IconButton>
				<IconButton label="屏幕共享" disabled><MonitorUp /></IconButton>
				<IconButton label="30 秒回放" disabled><History /></IconButton>
				<IconButton
					label="语音设置"
					class="min-[640px]:hidden"
					onclick={() => (showSettings = !showSettings)}
				>
					<Settings2 />
				</IconButton>
			</div>
			<IconButton
				label="断开"
				class="bg-danger/15 text-danger hover:bg-danger/25 hover:text-danger"
				disabled={!inRoom}
				onclick={() => void voice.leave()}
			>
				<PhoneOff />
			</IconButton>
		</footer>
	</main>
</div>
