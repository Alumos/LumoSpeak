<script lang="ts">
	import { ListStart, X } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import { ApiError } from '#lib/api/client.js';
	import { clock, music } from '#lib/music/dj.svelte.js';
	import type { DjTrack } from '#lib/rtc/session.svelte.js';
	import Cover from './Cover.svelte';

	let { queue }: { queue: DjTrack[] } = $props();
	let dragging = $state<string | null>(null);
	let over = $state<number | null>(null);

	const run = (action: string, extra?: Record<string, unknown>) =>
		music
			.cmd(action, extra)
			.catch((e: unknown) => toast.error(e instanceof ApiError ? e.message : '操作失败'));

	function drop(to: number) {
		if (dragging) void run('reorder', { id: dragging, to });
		dragging = over = null;
	}
	const action =
		'grid size-7 place-items-center rounded-md text-text-3 hover:bg-bg-3 hover:text-text-1 [&_svg]:size-4';
</script>

{#if queue.length}
	<ol class="flex flex-col gap-px">
		{#each queue as t, i (t.id)}
			<li
				class={[
					'group flex items-center gap-2.5 rounded-lg px-2 py-1.5 transition-colors hover:bg-bg-3',
					dragging === t.id && 'opacity-40',
					over === i && dragging !== t.id && 'shadow-[inset_0_2px_0_var(--music)]'
				]}
				draggable={music.control}
				ondragstart={() => (dragging = t.id)}
				ondragend={() => (dragging = over = null)}
				ondragover={(e) => {
					e.preventDefault();
					over = i;
				}}
				ondrop={() => drop(i)}
			>
				<Cover src={t.cover} size={36} />
				<div class="min-w-0 flex-1">
					<p class="truncate text-sm">{t.title}</p>
					<p class="truncate text-2xs text-text-3">
						{t.artist ? `${t.artist} · ` : ''}{t.by}
					</p>
				</div>
				{#if t.dur_ms}
					<span class="text-2xs text-text-3 tabular-nums group-hover:hidden">
						{clock(t.dur_ms)}
					</span>
				{/if}
				{#if music.control}
					<div class="hidden items-center group-focus-within:flex group-hover:flex">
						{#if i > 0}
							<button
								class={action}
								aria-label="下一首播放"
								title="下一首播放"
								onclick={() => void run('reorder', { id: t.id, to: 0 })}
							>
								<ListStart />
							</button>
						{/if}
						<button
							class={[action, 'hover:text-danger']}
							aria-label="移出队列"
							title="移出队列"
							onclick={() => void run('remove', { id: t.id })}
						>
							<X />
						</button>
					</div>
				{/if}
			</li>
		{/each}
	</ol>
{:else}
	<p class="py-8 text-center text-sm text-text-3">队列是空的</p>
{/if}
