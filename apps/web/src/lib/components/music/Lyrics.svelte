<script lang="ts">
	import { prefersReducedMotion } from 'svelte/motion';
	import { fail } from '#lib/fail.js';
	import { music, position } from '#lib/music/dj.svelte.js';
	import { lineAt, type Lyrics } from '#lib/music/lyrics.js';
	import type { DjState } from '#lib/rtc/session.svelte.js';

	let { dj, lyrics }: { dj: DjState; lyrics: Lyrics } = $props();

	const HOLD_MS = 4000; // 手动滚动后多久恢复跟随

	let box = $state<HTMLElement>();
	let height = $state(0); // 手机旋转后要重新居中
	let cur = $state(-1);
	let held = $state(false);
	let holdTimer: ReturnType<typeof setTimeout> | undefined;
	let placed = false; // 第一次定位直接跳过去，不从头滚

	// 当前行：算好下一行的时刻再醒来，不用高频轮询
	$effect(() => {
		const { lines, synced } = lyrics;
		if (!synced) return;
		let timer: ReturnType<typeof setTimeout> | undefined;
		const step = () => {
			const pos = position(dj, performance.now());
			const i = lineAt(lines, pos);
			cur = i;
			if (i + 1 < lines.length && !dj.paused && !dj.loading)
				timer = setTimeout(step, Math.max(20, lines[i + 1].t - pos));
		};
		step();
		return () => clearTimeout(timer);
	});

	// 当前行居中
	$effect(() => {
		if (!box || !height || held || !lyrics.synced) return;
		const el = box.querySelectorAll<HTMLElement>('[data-line]')[Math.max(cur, 0)];
		if (!el) return;
		box.scrollTo({
			top: el.offsetTop - (height - el.offsetHeight) / 2,
			behavior: placed && !prefersReducedMotion.current ? 'smooth' : 'instant'
		});
		placed = true;
	});

	function hold() {
		held = true;
		clearTimeout(holdTimer);
		holdTimer = setTimeout(() => (held = false), HOLD_MS);
	}
	function release() {
		clearTimeout(holdTimer);
		held = false;
	}

	// 只有用户自己的操作才算手动滚动；之后的惯性滚动和拖滚动条会续时
	$effect(() => {
		const el = box;
		if (!el) return;
		const off = new AbortController();
		const opts = { passive: true, signal: off.signal };
		for (const type of ['wheel', 'touchmove', 'keydown'] as const)
			el.addEventListener(type, hold, opts);
		el.addEventListener('pointerdown', (e) => e.target === el && hold(), opts); // 滚动条
		el.addEventListener('scroll', () => held && hold(), opts);
		return () => {
			off.abort();
			clearTimeout(holdTimer);
		};
	});

	function seek(ms: number) {
		release();
		music.cmd('seek', { ms }).catch((e: unknown) => fail(e, '操作失败'));
	}
</script>

{#snippet text(line: Lyrics['lines'][number])}
	<span class="block text-md leading-snug font-medium">{line.text}</span>
	{#if line.tr}<span class="mt-0.5 block text-sm leading-snug">{line.tr}</span>{/if}
{/snippet}

<div
	bind:this={box}
	bind:clientHeight={height}
	class={[
		'relative h-full [scrollbar-width:none] overflow-y-auto overscroll-contain [mask-image:linear-gradient(transparent,black_18%,black_82%,transparent)] px-4 text-center [&::-webkit-scrollbar]:hidden',
		lyrics.synced ? 'py-[45%]' : 'py-12'
	]}
>
	{#each lyrics.lines as line, i (i)}
		{@const look = [
			'block w-full rounded-lg px-2 py-2 text-balance break-words transition-colors duration-300',
			!lyrics.synced ? 'text-text-2' : i === cur ? 'text-text-1' : 'text-text-3'
		]}
		{#if music.control && lyrics.synced}
			<button
				data-line
				aria-current={i === cur || undefined}
				class={[
					look,
					'outline-none hover:text-text-1 focus-visible:ring-2 focus-visible:ring-music/60'
				]}
				onclick={() => seek(line.t)}
			>
				{@render text(line)}
			</button>
		{:else}
			<p data-line aria-current={i === cur || undefined} class={look}>{@render text(line)}</p>
		{/if}
	{/each}
</div>
