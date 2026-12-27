<script lang="ts">
	import type { Snippet } from 'svelte';
	import {
		AudioWaveform,
		Headphones,
		HeadphoneOff,
		Mic,
		MicOff,
		MonitorUp,
		PhoneOff
	} from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import IconButton from '#lib/components/shell/IconButton.svelte';
	import ReactButton from './ReactButton.svelte';
	import SoundBoard from './SoundBoard.svelte';
	import ReplayButton from './ReplayButton.svelte';
	import MusicButton from '#lib/components/music/MusicButton.svelte';
	import PlayBar from '#lib/components/music/PlayBar.svelte';
	import VoiceNotice from './VoiceNotice.svelte';
	import { denoise, prefs, savePrefs } from '#lib/audio/prefs.svelte.js';
	import { voice } from '#lib/rtc/session.svelte.js';

	let { extra, canManage = false }: { extra?: Snippet; canManage?: boolean } = $props();
	const inRoom = $derived(voice.phase !== 'idle');
	const micFailed = $derived(inRoom && voice.canSpeak && voice.micProblem !== null);
	const micIdle = $derived(voice.micMuted || !voice.canSpeak || (inRoom && !voice.micOn));
	// 开关的“开着”状态：整块染色，不只是图标变色
	const on = {
		danger: 'bg-danger/15 text-danger hover:bg-danger/25 hover:text-danger',
		speak: 'bg-speak/15 text-speak hover:bg-speak/25 hover:text-speak'
	};

	async function toggleNoise() {
		prefs.noiseSuppression = !prefs.noiseSuppression;
		savePrefs();
		await voice.mic?.useDevice(prefs.micId || undefined, denoise());
	}
</script>

<PlayBar />
<VoiceNotice />
<footer class="flex shrink-0 justify-center px-3 pt-2 pb-3 max-[639px]:p-0">
	<div
		class="flex w-full max-w-[880px] items-center justify-between gap-2 rounded-[20px] bg-glass-1 p-2 shadow-[0_18px_40px_-20px_rgb(0_0_0/0.7)] ring-1 ring-line glass max-[639px]:rounded-none max-[639px]:shadow-none"
	>
		<div
			class="flex min-w-0 items-center gap-1 overflow-x-auto max-[639px]:flex-1 max-[639px]:justify-between max-[639px]:gap-0 max-[639px]:[&>button]:size-9"
		>
			<IconButton
				label={micFailed ? '重试麦克风' : voice.micMuted ? '打开麦克风' : '关闭麦克风'}
				class={micFailed || voice.micMuted ? on.danger : ''}
				disabled={!inRoom || !voice.canSpeak}
				onclick={() => void (micFailed ? voice.retryMic() : voice.toggleMic())}
			>
				{#if micIdle}<MicOff />{:else}<Mic />{/if}
			</IconButton>
			<IconButton
				label={voice.deafened ? '打开声音' : '关闭声音'}
				class={voice.deafened ? on.danger : ''}
				disabled={!inRoom}
				onclick={() => void voice.toggleDeafen()}
			>
				{#if voice.deafened}<HeadphoneOff />{:else}<Headphones />{/if}
			</IconButton>
			<IconButton
				label={prefs.noiseSuppression ? '关闭降噪' : '打开降噪'}
				class={prefs.noiseSuppression ? on.speak : ''}
				onclick={toggleNoise}
			>
				<AudioWaveform />
			</IconButton>
			<ReactButton />
			<SoundBoard {canManage} />
			<MusicButton />
			<IconButton
				label={voice.sharing ? '停止共享' : '共享屏幕'}
				class={['max-[639px]:hidden', voice.sharing && on.speak]}
				disabled={!inRoom || !voice.canShare}
				onclick={() => void voice.toggleShare().catch(() => toast.error('无法共享屏幕'))}
			>
				<MonitorUp />
			</IconButton>
			<ReplayButton />
			{@render extra?.()}
		</div>
		<IconButton
			label="断开"
			class="w-14 shrink-0 bg-danger text-white hover:bg-danger/85 hover:text-white max-[639px]:w-11"
			disabled={!inRoom}
			onclick={() => void voice.leave()}
		>
			<PhoneOff />
		</IconButton>
	</div>
</footer>
