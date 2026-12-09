<script lang="ts">
	import {
		AudioWaveform,
		ChevronDown,
		Headphones,
		History,
		LogOut,
		Mic,
		MonitorUp,
		PhoneOff,
		Plus
	} from '@lucide/svelte';
	import IconButton from '#lib/components/shell/IconButton.svelte';
	import SignalBars from '#lib/components/shell/SignalBars.svelte';
	import { session } from '#lib/stores/session.svelte.js';

	const me = $derived(session.user!);
	const initial = $derived([...(me.display_name || me.username)][0]?.toUpperCase() ?? '?');
	const inRoom = false; // M1：进房后由 lib/rtc 驱动
</script>

<div class="grid h-full grid-cols-[52px_240px_1fr] bg-bg-0 max-[959px]:grid-cols-[1fr]">
	<!-- 服务器栏 -->
	<nav class="flex flex-col items-center gap-2 py-3 max-[959px]:hidden" aria-label="社区">
		<div class="relative">
			<span class="absolute top-2 -left-[10px] h-6 w-1 rounded-r bg-text-1"></span>
			<button
				class="grid size-10 place-items-center rounded-icon bg-brand font-medium text-white"
				aria-label="LumoSpeak"
			>
				L
			</button>
		</div>
		<span class="my-1 h-px w-6 bg-line-strong"></span>
		<IconButton label="新建社区" class="text-speak hover:text-speak" disabled>
			<Plus />
		</IconButton>
	</nav>

	<!-- 频道栏 -->
	<aside
		class="flex min-h-0 flex-col rounded-tl-card border-t border-l border-line bg-bg-1 max-[959px]:hidden"
	>
		<header class="flex h-12 items-center justify-between border-b border-line px-4">
			<span class="truncate font-medium">LumoSpeak</span>
			<ChevronDown class="size-4 text-text-3" />
		</header>
		<div class="flex-1 overflow-y-auto p-2"></div>
		<footer class="flex h-16 items-center gap-2.5 border-t border-line px-3">
			<span
				class="grid size-8 shrink-0 place-items-center rounded-full bg-bg-3 text-[13px] font-medium"
			>
				{initial}
			</span>
			<div class="min-w-0 flex-1">
				<div class="truncate text-[13px] font-medium">{me.display_name}</div>
				<div class="flex items-center gap-1.5 text-[12px] text-text-3">
					<SignalBars />
				</div>
			</div>
			<IconButton label="退出登录" class="size-8 [&_svg]:size-4" onclick={() => session.logout()}>
				<LogOut />
			</IconButton>
		</footer>
	</aside>

	<!-- 语音舞台 + 控制条 -->
	<main class="flex min-h-0 flex-col border-t border-line bg-bg-2">
		<section class="flex-1"></section>
		<footer class="flex h-16 items-center justify-between border-t border-line bg-bg-1 px-4">
			<div class="flex items-center gap-1">
				<IconButton label="麦克风" disabled={!inRoom}><Mic /></IconButton>
				<IconButton label="耳机" disabled={!inRoom}><Headphones /></IconButton>
				<IconButton label="降噪" disabled={!inRoom}><AudioWaveform /></IconButton>
				<IconButton label="屏幕共享" disabled={!inRoom}><MonitorUp /></IconButton>
				<IconButton label="30 秒回放" disabled={!inRoom}><History /></IconButton>
			</div>
			<IconButton
				label="断开"
				class="bg-danger/15 text-danger hover:bg-danger/25 hover:text-danger"
				disabled={!inRoom}
			>
				<PhoneOff />
			</IconButton>
		</footer>
	</main>
</div>
