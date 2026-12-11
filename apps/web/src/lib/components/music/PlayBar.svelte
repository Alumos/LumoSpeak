<script lang="ts">
	import { Pause, Play, SkipBack, SkipForward } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import IconButton from '#lib/components/shell/IconButton.svelte';
	import { ApiError } from '#lib/api/client.js';
	import { clock, music, position } from '#lib/music/dj.svelte.js';
	import { voice } from '#lib/rtc/session.svelte.js';
	import Cover from './Cover.svelte';

	const dj = $derived(voice.dj);
	let tick = $state(performance.now());

	$effect(() => {
		tick = performance.now();
		if (!dj?.now || dj.paused) return;
		const t = setInterval(() => (tick = performance.now()), 500);
		return () => clearInterval(t);
	});
	const pos = $derived(dj ? position(dj, tick) : 0);
	const dur = $derived(dj?.now?.dur_ms ?? 0);

	// Bot 的提示（比如某首播放失败被跳过）：进房时已经存在的那条不弹
	let primed = false;
	let seen: string | undefined;
	$effect(() => {
		const d = voice.dj;
		if (!d) {
			primed = false;
			return;
		}
		const n = d.notice;
		if (!primed) {
			primed = true;
			seen = n?.id;
		} else if (n && n.id !== seen) {
			seen = n.id;
			toast.warning(n.text);
		}
	});

	const run = (action: string) =>
		music
			.cmd(action)
			.catch((e: unknown) => toast.error(e instanceof ApiError ? e.message : '操作失败'));
</script>

{#if dj?.present}
	<div
		class="relative mx-auto mt-2 flex h-14 w-[calc(100%-1.5rem)] max-w-[880px] shrink-0 items-center gap-2 overflow-hidden rounded-card bg-glass-1 px-1.5 ring-1 ring-line glass max-[639px]:mt-0 max-[639px]:w-full max-[639px]:rounded-none"
	>
		<button
			class="flex min-w-0 flex-1 items-center gap-3 rounded-[12px] p-1 text-left transition-colors hover:bg-bg-3"
			aria-label="打开音乐面板"
			onclick={() => (music.open = true)}
		>
			<Cover
				src={dj.now?.cover}
				size={40}
				class={dj.now && !dj.paused ? 'ring-1 ring-music/50' : ''}
			/>
			<span class="min-w-0">
				{#if dj.now}
					<span class="block truncate text-sm font-medium">{dj.now.title}</span>
					<span class="block truncate text-2xs text-text-3">
						{dj.now.artist ? `${dj.now.artist} · ` : ''}{dj.now.by}
					</span>
				{:else}
					<span class="block text-sm text-text-3">队列空了</span>
				{/if}
			</span>
		</button>
		{#if dj.now}
			<span class="shrink-0 text-2xs text-text-3 tabular-nums max-sm:hidden">
				{clock(pos)} / {dur ? clock(dur) : '--:--'}
			</span>
		{/if}
		{#if music.control}
			<div class="flex shrink-0 items-center">
				<IconButton
					label="上一首"
					class="max-sm:hidden"
					disabled={!dj.can_prev}
					onclick={() => void run('prev')}
				>
					<SkipBack />
				</IconButton>
				<IconButton
					label={dj.paused ? '继续' : '暂停'}
					disabled={!dj.now}
					onclick={() => void run(dj.paused ? 'play' : 'pause')}
				>
					{#if dj.paused}<Play class="fill-current" />{:else}<Pause class="fill-current" />{/if}
				</IconButton>
				<IconButton label="下一首" disabled={!dj.now} onclick={() => void run('skip')}>
					<SkipForward />
				</IconButton>
			</div>
		{/if}
		{#if dur}
			<span
				class="pointer-events-none absolute bottom-0 left-0 h-[2px] bg-music transition-[width] duration-500 ease-linear"
				style="width: {Math.min(100, (pos / dur) * 100)}%"
			></span>
		{/if}
	</div>
{/if}
