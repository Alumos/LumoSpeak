<script lang="ts">
	import { fail } from '#lib/fail.js';
	import {
		ListRestart,
		Pause,
		Play,
		Repeat,
		Repeat1,
		Shuffle,
		SkipBack,
		SkipForward,
		Volume1,
		Volume2,
		VolumeX
	} from '@lucide/svelte';
	import { Slider } from '#lib/components/ui/slider/index.js';
	import IconButton from '#lib/components/shell/IconButton.svelte';
	import { clock, music, nextMode, position } from '#lib/music/dj.svelte.js';
	import type { DjState } from '#lib/rtc/session.svelte.js';
	import Cover from './Cover.svelte';

	let {
		dj,
		hasLyrics = false,
		lyricsOpen = $bindable(false)
	}: { dj: DjState; hasLyrics?: boolean; lyricsOpen?: boolean } = $props();

	let tick = $state(performance.now());
	let scrub = $state<number | null>(null); // 拖动进度条时的预览位置

	// 播放中每 250 ms 刷新一次进度
	$effect(() => {
		tick = performance.now();
		if (!dj.now || dj.paused) return;
		const t = setInterval(() => (tick = performance.now()), 250);
		return () => clearInterval(t);
	});
	const dur = $derived(dj.now?.dur_ms ?? 0);
	const pos = $derived(scrub ?? position(dj, tick));
	const mode = $derived(dj.mode ?? 'off');
	const modeLabel = { off: '不循环', all: '列表循环', one: '单曲循环' } as const;

	const run = (action: string, extra?: Record<string, unknown>) =>
		music.cmd(action, extra).catch((e: unknown) => fail(e, '操作失败'));

	function at(e: PointerEvent & { currentTarget: HTMLElement }) {
		const r = e.currentTarget.getBoundingClientRect();
		return Math.round(Math.min(1, Math.max(0, (e.clientX - r.left) / r.width)) * dur);
	}
	const seekable = $derived(music.control && dur > 0);
</script>

{#snippet cover()}
	<Cover
		src={dj.now?.cover}
		size={64}
		class="rounded-lg shadow-[0_10px_24px_-10px_rgb(0_0_0/0.8)]"
	/>
{/snippet}

<div class="flex items-center gap-3.5">
	{#if hasLyrics}
		<button
			class="shrink-0 rounded-lg transition-transform outline-none hover:scale-105 focus-visible:ring-2 focus-visible:ring-music/60 active:scale-95"
			aria-label="歌词"
			aria-pressed={lyricsOpen}
			onclick={() => (lyricsOpen = !lyricsOpen)}
		>
			{@render cover()}
		</button>
	{:else}
		{@render cover()}
	{/if}
	<div class="min-w-0 flex-1">
		{#if dj.now}
			<p class="truncate text-md font-medium" title={dj.now.title}>{dj.now.title}</p>
			<p class="truncate text-sm text-text-2">
				{dj.now.artist || '未知歌手'}<span class="text-text-3"> · {dj.now.by}</span>
			</p>
		{:else}
			<p class="text-sm text-text-3">队列空了</p>
		{/if}
	</div>
</div>

<div class="mt-3.5">
	<div
		role="slider"
		tabindex={seekable ? 0 : -1}
		aria-label="播放进度"
		aria-valuemin={0}
		aria-valuemax={Math.round(dur / 1000)}
		aria-valuenow={Math.round(pos / 1000)}
		aria-valuetext={clock(pos)}
		aria-disabled={!seekable}
		class={['group relative flex h-4 items-center', seekable && 'cursor-pointer']}
		onpointerdown={(e) => {
			if (!seekable) return;
			e.currentTarget.setPointerCapture(e.pointerId);
			scrub = at(e);
		}}
		onpointermove={(e) => {
			if (scrub !== null) scrub = at(e);
		}}
		onpointerup={() => {
			if (scrub === null) return;
			const ms = scrub;
			scrub = null;
			void run('seek', { ms });
		}}
		onkeydown={(e) => {
			if (!seekable) return;
			const d = { ArrowRight: 5000, ArrowLeft: -5000 }[e.key];
			if (d) void run('seek', { ms: Math.max(0, pos + d) });
		}}
	>
		<span
			class="h-1 w-full overflow-hidden rounded-full bg-bg-3 transition-[height] group-hover:h-1.5"
		>
			<span
				class="block h-full rounded-full bg-music"
				style="width: {dur ? Math.min(100, (pos / dur) * 100) : 0}%"
			></span>
		</span>
		{#if seekable}
			<span
				class="pointer-events-none absolute size-3 -translate-x-1/2 rounded-full bg-white opacity-0 shadow transition-opacity group-hover:opacity-100"
				style="left: {Math.min(100, (pos / dur) * 100)}%"
			></span>
		{/if}
	</div>
	<div class="mt-0.5 flex justify-between text-2xs text-text-3 tabular-nums">
		<span>{clock(pos)}</span><span>{dur ? clock(dur) : '--:--'}</span>
	</div>
</div>

{#if music.control}
	<div class="mt-1 flex items-center justify-between px-2">
		<IconButton label="打乱队列" disabled={dj.queue.length < 2} onclick={() => void run('shuffle')}>
			<Shuffle />
		</IconButton>
		<IconButton
			label={dj.now && position(dj, tick) > 3000 ? '从头播放' : '上一首'}
			disabled={!dj.can_prev}
			onclick={() => void run('prev')}
		>
			{#if dj.now && position(dj, tick) > 3000}<ListRestart />{:else}<SkipBack />{/if}
		</IconButton>
		<button
			class="grid size-13 place-items-center rounded-full bg-music text-white shadow-[0_8px_22px_-8px_var(--music)] transition-transform hover:scale-105 active:scale-95 disabled:opacity-40 disabled:hover:scale-100 [&_svg]:size-6"
			aria-label={dj.paused ? '继续' : '暂停'}
			disabled={!dj.now}
			onclick={() => void run(dj.paused ? 'play' : 'pause')}
		>
			{#if dj.paused || !dj.now}<Play class="translate-x-px fill-current" />{:else}<Pause
					class="fill-current"
				/>{/if}
		</button>
		<IconButton label="下一首" disabled={!dj.now} onclick={() => void run('skip')}>
			<SkipForward />
		</IconButton>
		<IconButton
			label={modeLabel[mode]}
			class={mode !== 'off' ? 'text-music hover:text-music' : ''}
			onclick={() => void run('mode', { mode: nextMode(mode) })}
		>
			{#if mode === 'one'}<Repeat1 />{:else}<Repeat />{/if}
		</IconButton>
	</div>
{/if}

<div class="mt-2 flex items-center gap-3 px-1">
	{#if dj.volume === 0}<VolumeX
			class="size-4 shrink-0 text-text-3"
		/>{:else if dj.volume < 0.5}<Volume1 class="size-4 shrink-0 text-text-3" />{:else}<Volume2
			class="size-4 shrink-0 text-text-3"
		/>{/if}
	<Slider
		type="single"
		min={0}
		max={1}
		step={0.05}
		value={dj.volume}
		disabled={!music.control}
		onValueCommit={(v: number) => void run('volume', { volume: v })}
		aria-label="音乐音量（所有人）"
	/>
</div>
