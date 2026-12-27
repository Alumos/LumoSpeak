<script lang="ts">
	import { onDestroy } from 'svelte';
	import { Activity, Play, Square } from '@lucide/svelte';
	import * as Select from '#lib/components/ui/select/index.js';
	import Segmented from '#lib/components/shell/Segmented.svelte';
	import { Slider } from '#lib/components/ui/slider/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { listDevices, micProblem, micProblemText } from '#lib/audio/mic.js';
	import { flag, level } from '#lib/audio/level.js';
	import {
		denoise,
		prefs,
		savePrefs,
		type Denoise,
		type SpeakMode
	} from '#lib/audio/prefs.svelte.js';
	import { voice } from '#lib/rtc/session.svelte.js';
	import { echoTest, type EchoResult } from '#lib/rtc/echo.js';
	import { session } from '#lib/stores/session.svelte.js';

	let echo = $state<EchoResult | null>(null);
	let echoProgress = $state(-1); // -1 = 没在测
	let echoError = $state('');

	async function measure() {
		echo = null;
		echoError = '';
		echoProgress = 0;
		try {
			echo = await echoTest((d, n) => (echoProgress = d / n));
		} catch {
			echoError = '没测成，语音连接不通';
		} finally {
			echoProgress = -1;
		}
	}

	let inputs = $state<MediaDeviceInfo[]>([]);
	let outputs = $state<MediaDeviceInfo[]>([]);
	let error = $state('');
	let ready = $state(false);
	let recState = $state<'idle' | 'rec' | 'play'>('idle');
	let player: HTMLAudioElement | null = null;

	const modes: { value: SpeakMode; label: string }[] = [
		{ value: 'vad', label: '自动' },
		{ value: 'ptt', label: '按键' },
		{ value: 'open', label: '常开' }
	];
	const denoises: { value: Denoise; label: string }[] = [
		{ value: 'off', label: '关闭' },
		{ value: 'browser', label: '基础' },
		{ value: 'rnnoise', label: '增强' }
	];
	const keyName = $derived(
		prefs.pttKey === 'Space' ? '空格' : prefs.pttKey.replace(/^Key|^Digit/, '')
	);
	const label = (list: MediaDeviceInfo[], id: string) =>
		list.find((d) => d.deviceId === id)?.label || list[0]?.label || '默认';

	async function init() {
		error = '';
		try {
			const mic = await voice.ensureMic();
			({ inputs, outputs } = await listDevices());
			prefs.micId ||= mic.deviceId;
			ready = true;
		} catch (e) {
			error = micProblemText[micProblem(e)];
		}
	}
	// 显示期间持有麦克风；页面转到后台 30 秒后放手（不在语音里时麦克风随之关闭），回到前台再拿
	let release: (() => void) | null = voice.holdMic();
	let hideTimer: ReturnType<typeof setTimeout> | undefined;
	function onVisibility() {
		clearTimeout(hideTimer);
		if (document.hidden) {
			hideTimer = setTimeout(() => {
				release?.();
				release = null;
			}, 30_000);
		} else if (!release) {
			release = voice.holdMic();
			void init();
		}
	}
	document.addEventListener('visibilitychange', onVisibility);
	void init();

	async function setMic(id: string) {
		prefs.micId = id;
		savePrefs();
		await voice.mic?.useDevice(id, denoise());
	}

	async function setSpeaker(id: string) {
		prefs.speakerId = id;
		savePrefs();
		await voice.setSpeaker(id);
	}

	async function setDenoise(d: Denoise) {
		prefs.noiseSuppression = d !== 'off';
		if (d !== 'off') prefs.denoiseEngine = d;
		savePrefs();
		await voice.mic?.useDevice(prefs.micId || undefined, denoise());
	}

	function setMode(m: SpeakMode) {
		prefs.mode = m;
		savePrefs();
		voice.mic?.set({ mode: prefs.mode });
	}

	function setThreshold(v: number) {
		prefs.threshold = v;
		savePrefs();
		voice.mic?.set({ threshold: v });
	}

	let capturingKey = $state(false);
	function captureKey(e: KeyboardEvent) {
		if (!capturingKey) return;
		e.preventDefault();
		if (e.code !== 'Escape') {
			prefs.pttKey = e.code;
			savePrefs();
		}
		capturingKey = false;
	}

	// 录 3 秒再回放：录的是门限之后的声音，也就是别人实际听到的
	function test() {
		if (recState !== 'idle') {
			player?.pause();
			recState = 'idle';
			return;
		}
		const mic = voice.mic;
		if (!mic) return;
		const rec = new MediaRecorder(new MediaStream([mic.track]));
		const chunks: Blob[] = [];
		rec.ondataavailable = (e) => chunks.push(e.data);
		rec.onstop = () => {
			if (recState !== 'rec') return;
			player = new Audio(URL.createObjectURL(new Blob(chunks, { type: rec.mimeType })));
			if (prefs.speakerId) void player.setSinkId?.(prefs.speakerId);
			player.onended = () => (recState = 'idle');
			recState = 'play';
			void player.play();
		};
		rec.start();
		recState = 'rec';
		setTimeout(() => rec.state === 'recording' && rec.stop(), 3000);
	}

	onDestroy(() => {
		player?.pause();
		document.removeEventListener('visibilitychange', onVisibility);
		clearTimeout(hideTimer);
		release?.();
	});
</script>

<svelte:window onkeydown={captureKey} />

<div class="mx-auto flex w-full max-w-[420px] flex-col gap-6 p-6">
	{#if error}
		<div class="flex items-center justify-between gap-3">
			<p class="text-text-2">{error}</p>
			<button
				class="h-9 shrink-0 rounded-md bg-bg-3 px-3 text-sm hover:bg-line-strong"
				onclick={() => void init()}
			>
				重试
			</button>
		</div>
	{:else}
		{#if voice.askMic}
			<p class="text-text-2">请在浏览器弹窗里允许麦克风</p>
		{/if}
		<div class="grid gap-2">
			<Label>麦克风</Label>
			<Select.Root type="single" value={prefs.micId} onValueChange={setMic} disabled={!ready}>
				<Select.Trigger class="w-full">{label(inputs, prefs.micId)}</Select.Trigger>
				<Select.Content>
					{#each inputs as d (d.deviceId)}
						<Select.Item value={d.deviceId}>{d.label || '麦克风'}</Select.Item>
					{/each}
				</Select.Content>
			</Select.Root>
		</div>

		{#if outputs.length}
			<div class="grid gap-2">
				<Label>扬声器</Label>
				<Select.Root type="single" value={prefs.speakerId} onValueChange={setSpeaker}>
					<Select.Trigger class="w-full">{label(outputs, prefs.speakerId)}</Select.Trigger>
					<Select.Content>
						{#each outputs as d (d.deviceId)}
							<Select.Item value={d.deviceId}>{d.label || '扬声器'}</Select.Item>
						{/each}
					</Select.Content>
				</Select.Root>
			</div>
		{/if}

		<div class="flex items-center justify-between">
			<Label>降噪</Label>
			<Segmented label="降噪" options={denoises} value={denoise()} onchange={setDenoise} />
		</div>

		<div class="grid gap-3">
			<div class="flex items-center justify-between">
				<Label>发言方式</Label>
				<Segmented label="发言方式" options={modes} value={prefs.mode} onchange={setMode} />
			</div>

			<!-- 电平条：竖线是门限，绿色表示此刻会被发出去 -->
			<div
				class="relative h-2 overflow-hidden rounded-full bg-bg-3"
				{@attach level(() => voice.mic?.level ?? 0)}
			>
				<div
					class="h-full origin-left bg-text-3 data-[open]:bg-speak"
					style="transform: scaleX(var(--lvl, 0))"
					{@attach flag('data-open', () => !!voice.mic?.open)}
				></div>
				{#if prefs.mode === 'vad'}
					<span class="absolute inset-y-0 w-0.5 bg-text-1" style:left="{prefs.threshold * 100}%"
					></span>
				{/if}
			</div>

			{#if prefs.mode === 'vad'}
				<Slider
					type="single"
					min={0.05}
					max={0.95}
					step={0.01}
					value={prefs.threshold}
					onValueChange={setThreshold}
					aria-label="灵敏度"
				/>
			{:else if prefs.mode === 'ptt'}
				<button
					class="h-9 rounded-md border border-line text-sm text-text-2 hover:bg-bg-3 hover:text-text-1"
					onclick={() => (capturingKey = true)}
				>
					{capturingKey ? '按下新的按键…' : `按住 ${keyName} 说话`}
				</button>
			{/if}
		</div>

		<button
			class="flex h-9 items-center justify-center gap-2 rounded-md bg-bg-3 text-sm hover:bg-line-strong disabled:opacity-40"
			disabled={!ready}
			onclick={test}
		>
			{#if recState === 'idle'}
				<Play class="size-4" /> 录 3 秒听听
			{:else if recState === 'rec'}
				<span class="size-2 animate-pulse rounded-full bg-danger"></span> 正在录音
			{:else}
				<Square class="size-3.5" /> 正在回放
			{/if}
		</button>

		{#if session.user}
			<div class="flex items-center justify-between gap-3 text-sm">
				<button
					class="relative flex h-9 items-center gap-2 overflow-hidden rounded-md border border-line px-3 text-text-2 hover:bg-bg-3 hover:text-text-1 disabled:pointer-events-none"
					disabled={echoProgress >= 0}
					onclick={measure}
				>
					<span
						class="absolute inset-y-0 left-0 bg-brand/15 transition-[width]"
						style:width="{Math.max(0, echoProgress) * 100}%"
					></span>
					<Activity class="relative size-4" />
					<span class="relative">{echoProgress >= 0 ? '测量中…' : '测语音延迟'}</span>
				</button>
				{#if echo}
					<span class="tabular-nums">
						{echo.median} ms
						<span class="text-text-3">
							{echo.min}–{echo.max}{#if echo.lost}
								· 丢 {echo.lost}{/if}
						</span>
					</span>
				{:else if echoError}
					<span class="text-text-3">{echoError}</span>
				{/if}
			</div>
		{/if}
	{/if}
</div>
