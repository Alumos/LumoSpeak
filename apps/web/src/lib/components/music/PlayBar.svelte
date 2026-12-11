<script lang="ts">
	import { Disc3, ListMusic, LogOut, Pause, Play, SkipForward, Volume2, X } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import * as Popover from '#lib/components/ui/popover/index.js';
	import { Slider } from '#lib/components/ui/slider/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import IconButton from '#lib/components/shell/IconButton.svelte';
	import { ApiError } from '#lib/api/client.js';
	import { prefs, savePrefs } from '#lib/audio/prefs.svelte.js';
	import { clock, music, position } from '#lib/music/dj.svelte.js';
	import { voice } from '#lib/rtc/session.svelte.js';
	import MusicPicker from './MusicPicker.svelte';

	const dj = $derived(voice.dj);
	let tick = $state(performance.now());
	let dragging = $state<string | null>(null);

	// 播放中每 250 ms 刷新一次进度
	$effect(() => {
		tick = performance.now();
		if (!dj?.now || dj.paused) return;
		const t = setInterval(() => (tick = performance.now()), 250);
		return () => clearInterval(t);
	});
	const pos = $derived(dj ? position(dj, tick) : 0);
	const dur = $derived(dj?.now?.dur_ms ?? 0);

	const run = (action: string, extra?: Record<string, unknown>) =>
		music
			.cmd(action, extra)
			.catch((e: unknown) => toast.error(e instanceof ApiError ? e.message : '操作失败'));

	function seek(e: MouseEvent & { currentTarget: HTMLElement }) {
		const r = e.currentTarget.getBoundingClientRect();
		void run('seek', { ms: Math.round(((e.clientX - r.left) / r.width) * dur) });
	}

	function drop(to: number) {
		if (dragging) void run('reorder', { id: dragging, to });
		dragging = null;
	}
</script>

{#if dj?.present}
	<div
		class="mx-auto mt-2 flex h-12 w-[calc(100%-1.5rem)] max-w-[880px] shrink-0 items-center gap-3 rounded-card bg-glass-1 px-3 text-sm ring-1 ring-line glass max-[639px]:mt-0 max-[639px]:w-full max-[639px]:rounded-none"
	>
		<Disc3
			class="size-4 shrink-0 text-music {dj.now && !dj.paused
				? 'animate-spin [animation-duration:3s]'
				: ''}"
		/>
		<div class="w-48 min-w-0 truncate max-sm:flex-1">
			{#if dj.now}
				{dj.now.title}<span class="text-text-3"> · {dj.now.by}</span>
			{:else}
				<span class="text-text-3">队列空了</span>
			{/if}
		</div>
		<div class="flex flex-1 items-center gap-2 text-2xs text-text-3 tabular-nums max-sm:hidden">
			<span class="w-9 text-right">{clock(pos)}</span>
			<button
				class="relative h-1 flex-1 rounded-full bg-bg-3 enabled:cursor-pointer"
				disabled={!music.control || !dur}
				aria-label="跳转"
				onclick={seek}
			>
				<span
					class="absolute inset-y-0 left-0 rounded-full bg-music"
					style="width: {dur ? Math.min(100, (pos / dur) * 100) : 0}%"
				></span>
			</button>
			<span class="w-9">{dur ? clock(dur) : '--:--'}</span>
		</div>
		{#if music.control}
			<IconButton
				label={dj.paused ? '继续' : '暂停'}
				disabled={!dj.now}
				onclick={() => void run(dj.paused ? 'play' : 'pause')}
			>
				{#if dj.paused}<Play />{:else}<Pause />{/if}
			</IconButton>
			<IconButton label="下一首" disabled={!dj.now} onclick={() => void run('skip')}>
				<SkipForward />
			</IconButton>
		{/if}
		<Popover.Root>
			<Popover.Trigger
				class="relative grid size-10 place-items-center rounded-icon text-text-2 hover:bg-bg-3 hover:text-text-1 [&_svg]:size-5"
				aria-label="播放队列"
			>
				<ListMusic />
				{#if dj.queue.length}
					<span class="absolute top-1 right-1 text-3xs leading-none text-music tabular-nums">
						{dj.queue.length}
					</span>
				{/if}
			</Popover.Trigger>
			<Popover.Content class="w-80 p-3" side="top" align="end">
				<div class="mb-3 flex items-center gap-3 text-sm">
					<Volume2 class="size-4 shrink-0 text-text-3" />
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
				<label class="mb-3 flex items-center justify-between text-sm text-text-2">
					说话时压低音乐
					<Switch
						checked={prefs.duck}
						onCheckedChange={(v: boolean) => {
							prefs.duck = v;
							savePrefs();
						}}
					/>
				</label>

				{#if dj.queue.length}
					<ol class="mb-3 max-h-56 overflow-y-auto">
						{#each dj.queue as t, i (t.id)}
							<li
								class="group flex items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-bg-3 {dragging ===
								t.id
									? 'opacity-40'
									: ''}"
								draggable={music.control}
								ondragstart={() => (dragging = t.id)}
								ondragend={() => (dragging = null)}
								ondragover={(e) => e.preventDefault()}
								ondrop={() => drop(i)}
							>
								<span class="w-4 text-right text-2xs text-text-3 tabular-nums">{i + 1}</span>
								<span class="min-w-0 flex-1 truncate">{t.title}</span>
								<span class="max-w-20 truncate text-2xs text-text-3">{t.by}</span>
								{#if music.control}
									<button
										class="hidden text-text-3 group-hover:block hover:text-danger"
										aria-label="移出队列"
										onclick={() => void run('remove', { id: t.id })}
									>
										<X class="size-3.5" />
									</button>
								{/if}
							</li>
						{/each}
					</ol>
				{/if}

				{#if music.control}
					<MusicPicker />
					<button
						class="mt-2 flex w-full items-center justify-center gap-1.5 rounded-md py-1.5 text-xs text-text-3 hover:bg-bg-3 hover:text-danger"
						onclick={() => void run('leave')}
					>
						<LogOut class="size-3.5" />让 Bot 离开
					</button>
				{/if}
			</Popover.Content>
		</Popover.Root>
	</div>
{/if}
