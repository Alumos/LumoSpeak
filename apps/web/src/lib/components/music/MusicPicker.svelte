<script lang="ts">
	import { Link, Music2 } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import { Input } from '#lib/components/ui/input/index.js';
	import { ApiError } from '#lib/api/client.js';
	import { isURL, music, type LibItem } from '#lib/music/dj.svelte.js';

	let q = $state('');
	let items = $state<LibItem[]>([]);
	let busy = $state(false);

	const fail = (e: unknown) => toast.error(e instanceof ApiError ? e.message : '没点上，稍后再试');

	// 输入停顿 250 ms 后搜索本地曲库；直链不搜
	$effect(() => {
		const text = q;
		if (isURL(text)) return;
		const t = setTimeout(() => {
			music
				.search(text)
				.then((r) => (items = r))
				.catch(() => (items = []));
		}, 250);
		return () => clearTimeout(t);
	});

	async function play(kind: 'lib' | 'url', ref: string) {
		busy = true;
		try {
			await music.cmd('play', { kind, ref });
			if (kind === 'url') q = '';
		} catch (e) {
			fail(e);
		} finally {
			busy = false;
		}
	}
</script>

<form
	onsubmit={(e) => {
		e.preventDefault();
		if (isURL(q)) void play('url', q.trim());
		else if (items[0]) void play('lib', items[0].id);
	}}
>
	<Input class="h-8" placeholder="搜索曲库或粘贴直链" bind:value={q} aria-label="点歌" />
</form>
<div class="mt-2 max-h-60 overflow-y-auto">
	{#if isURL(q)}
		<button
			class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-[13px] hover:bg-bg-3 disabled:opacity-50"
			disabled={busy}
			onclick={() => void play('url', q.trim())}
		>
			<Link class="size-3.5 shrink-0 text-music" /><span class="truncate">{q.trim()}</span>
		</button>
	{:else}
		{#each items as it (it.id)}
			<button
				class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-[13px] hover:bg-bg-3 disabled:opacity-50"
				disabled={busy}
				title={it.id}
				onclick={() => void play('lib', it.id)}
			>
				<Music2 class="size-3.5 shrink-0 text-text-3" /><span class="truncate">{it.title}</span>
			</button>
		{/each}
	{/if}
</div>
