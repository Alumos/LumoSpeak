<script lang="ts">
	import { Volume2 } from '@lucide/svelte';
	import { micProblemText } from '#lib/audio/mic.js';
	import { voice } from '#lib/rtc/session.svelte.js';

	// 控制条上方的一行提示：先解决听不到，再解决说不了
	const text = $derived(
		voice.phase === 'idle' || !voice.canSpeak
			? ''
			: voice.askMic
				? '请在浏览器弹窗里允许麦克风'
				: voice.micProblem
					? micProblemText[voice.micProblem]
					: ''
	);
	const pill =
		'mx-auto mt-2 flex min-h-10 max-w-[calc(100%-1.5rem)] shrink-0 items-center gap-2 rounded-[20px] bg-glass-1 px-4 text-sm ring-1 ring-line glass max-[639px]:mb-2';
</script>

{#if voice.audioBlocked}
	<button class="{pill} font-medium hover:bg-bg-3" onclick={() => void voice.playAudio()}>
		<Volume2 class="size-4" />点击开启声音
	</button>
{:else if text}
	<div class={pill} role="status">
		<span>{text}</span>
		{#if voice.micProblem}
			<button
				class="-mr-2 h-8 shrink-0 rounded-md px-2 font-medium text-brand hover:bg-bg-3"
				onclick={() => void voice.retryMic()}
			>
				重试
			</button>
		{/if}
	</div>
{/if}
