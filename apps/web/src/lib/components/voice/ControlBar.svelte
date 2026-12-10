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
	import { prefs, savePrefs } from '#lib/audio/prefs.svelte.js';
	import { voice } from '#lib/rtc/session.svelte.js';

	let { extra, canManage = false }: { extra?: Snippet; canManage?: boolean } = $props();
	const inRoom = $derived(voice.phase !== 'idle');

	async function toggleNoise() {
		prefs.noiseSuppression = !prefs.noiseSuppression;
		savePrefs();
		await voice.mic?.useDevice(prefs.micId || undefined, prefs.noiseSuppression);
	}
</script>

<PlayBar />
<footer class="flex h-16 items-center justify-between border-t border-line bg-bg-1 px-4">
	<div class="flex items-center gap-1">
		<IconButton
			label={voice.micMuted ? '打开麦克风' : '关闭麦克风'}
			class={voice.micMuted ? 'text-danger hover:text-danger' : ''}
			disabled={!inRoom || !voice.canSpeak}
			onclick={() => void voice.toggleMic()}
		>
			{#if voice.micMuted || !voice.canSpeak}<MicOff />{:else}<Mic />{/if}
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
		<ReactButton />
		<SoundBoard {canManage} />
		<MusicButton />
		<IconButton
			label={voice.sharing ? '停止共享' : '共享屏幕'}
			class={['max-[639px]:hidden', voice.sharing && 'text-speak hover:text-speak']}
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
		class="bg-danger/15 text-danger hover:bg-danger/25 hover:text-danger"
		disabled={!inRoom}
		onclick={() => void voice.leave()}
	>
		<PhoneOff />
	</IconButton>
</footer>
