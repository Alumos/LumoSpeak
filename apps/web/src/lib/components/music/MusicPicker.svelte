<script lang="ts">
	import { Link, ListStart, Loader2, Music2, Search } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import Segmented from '#lib/components/shell/Segmented.svelte';
	import { ApiError } from '#lib/api/client.js';
	import {
		clock,
		isNetease,
		isURL,
		music,
		type LibItem,
		type NcmSong,
		type Source
	} from '#lib/music/dj.svelte.js';
	import Cover from './Cover.svelte';

	let { class: className }: { class?: string } = $props();

	let q = $state('');
	let lib = $state<LibItem[]>([]);
	let ncm = $state<NcmSong[]>([]);
	let searching = $state(false);
	let failed = $state('');
	let busy = $state<string | null>(null); // 正在点的那一项
	let seq = 0;

	const sources = [
		{ value: 'ncm', label: '网易云' },
		{ value: 'lib', label: '曲库' }
	] as const;
	const link = $derived(isNetease(q) ? 'ncm' : isURL(q) ? 'url' : null);

	// 输入停顿后搜索；链接不搜。网易云空关键词不搜，曲库空关键词列出全部
	$effect(() => {
		const text = q.trim();
		const src = music.source;
		failed = '';
		if (link || (src === 'ncm' && !text)) {
			searching = false;
			if (src === 'ncm') ncm = [];
			return;
		}
		const id = ++seq;
		const t = setTimeout(() => void find(id, src, text), src === 'ncm' ? 400 : 200);
		return () => clearTimeout(t);
	});

	async function find(id: number, src: Source, text: string) {
		searching = true;
		try {
			if (src === 'ncm') {
				const r = await music.searchNetease(text);
				if (id === seq) ncm = r;
			} else {
				const r = await music.search(text);
				if (id === seq) lib = r;
			}
		} catch (e) {
			if (id !== seq) return;
			failed = e instanceof ApiError ? e.message : '搜索失败，稍后再试';
			if (src === 'ncm') ncm = [];
			else lib = [];
		} finally {
			if (id === seq) searching = false;
		}
	}

	async function play(
		kind: 'lib' | 'url' | 'ncm',
		ref: string,
		key: string,
		title: string,
		next = false
	) {
		if (busy) return;
		busy = key;
		try {
			const r = await music.cmd('play', { kind, ref, next });
			toast.success(r.note || (next ? `《${title}》下一首播放` : `已点《${title}》`));
			if (kind !== 'lib' && link) q = '';
		} catch (e) {
			toast.error(e instanceof ApiError ? e.message : '没点上，稍后再试');
		} finally {
			busy = null;
		}
	}

	function submit() {
		if (link) void play(link, q.trim(), 'link', link === 'ncm' ? '网易云链接' : '链接');
		else if (music.source === 'ncm' && ncm[0]) void play('ncm', ncm[0].id, ncm[0].id, ncm[0].title);
		else if (music.source === 'lib' && lib[0]) void play('lib', lib[0].id, lib[0].id, lib[0].title);
	}

	const row =
		'group flex w-full items-center gap-2.5 rounded-lg px-2 py-1.5 text-left transition-colors hover:bg-bg-3 disabled:opacity-50';
	const nextBtn =
		'hidden size-7 shrink-0 place-items-center rounded-md text-text-3 group-hover:grid hover:bg-bg-3 hover:text-text-1 [&_svg]:size-4';
</script>

<div class={['flex min-h-0 flex-col', className]}>
	<div class="flex shrink-0 items-center gap-2">
		<Segmented
			size="sm"
			label="音源"
			options={sources}
			value={music.source}
			onchange={(v: Source) => (music.source = v)}
		/>
		<form
			class="relative min-w-0 flex-1"
			onsubmit={(e) => {
				e.preventDefault();
				submit();
			}}
		>
			<Search
				class="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-text-3"
			/>
			<input
				class="h-9 w-full rounded-[calc(var(--radius)+4px)] bg-bg-3 pr-8 pl-8 text-sm ring-1 ring-line outline-none ring-inset placeholder:text-text-3 focus:ring-music/60"
				placeholder={music.source === 'ncm' ? '歌名、歌手或网易云链接' : '搜索曲库或粘贴直链'}
				aria-label="点歌"
				bind:value={q}
			/>
			{#if searching}
				<Loader2
					class="absolute top-1/2 right-2.5 size-4 -translate-y-1/2 animate-spin text-text-3"
				/>
			{/if}
		</form>
	</div>

	<div class="-mx-2 mt-2 flex min-h-0 flex-1 flex-col gap-px overflow-y-auto px-2">
		{#if link}
			<button
				class={row}
				disabled={!!busy}
				onclick={() => void play(link, q.trim(), 'link', link === 'ncm' ? '网易云链接' : '链接')}
			>
				<div class="grid size-9 shrink-0 place-items-center rounded-md bg-music/15 text-music">
					{#if busy === 'link'}<Loader2 class="size-4 animate-spin" />{:else}<Link
							class="size-4"
						/>{/if}
				</div>
				<div class="min-w-0 flex-1">
					<p class="text-sm">{link === 'ncm' ? '网易云链接' : '直链'}</p>
					<p class="truncate text-2xs text-text-3">{q.trim()}</p>
				</div>
			</button>
		{:else if failed}
			<p class="py-6 text-center text-sm text-text-3">{failed}</p>
		{:else if music.source === 'ncm'}
			{#each ncm as s (s.id)}
				<div class={row}>
					<button
						class="flex min-w-0 flex-1 items-center gap-2.5 text-left"
						disabled={!!busy}
						onclick={() => void play('ncm', s.id, s.id, s.title)}
					>
						<Cover src={s.cover} size={36} />
						<span class="min-w-0 flex-1">
							<span class="flex items-center gap-1.5">
								<span class="truncate text-sm">{s.title}</span>
								{#if s.tag}
									<span
										class="shrink-0 rounded px-1 text-3xs leading-4 ring-1 ring-inset {s.tag ===
										'VIP'
											? 'text-warn ring-warn/40'
											: 'text-text-3 ring-line-strong'}"
									>
										{s.tag}
									</span>
								{/if}
							</span>
							<span class="block truncate text-2xs text-text-3">
								{s.artist}{s.album ? ` · ${s.album}` : ''}
							</span>
						</span>
					</button>
					{#if busy === s.id}
						<Loader2 class="size-4 shrink-0 animate-spin text-text-3" />
					{:else}
						<span class="text-2xs text-text-3 tabular-nums group-hover:hidden">
							{clock(s.dur_ms)}
						</span>
						<button
							class={nextBtn}
							aria-label="下一首播放"
							title="下一首播放"
							disabled={!!busy}
							onclick={() => void play('ncm', s.id, s.id, s.title, true)}
						>
							<ListStart />
						</button>
					{/if}
				</div>
			{/each}
		{:else}
			{#each lib as it (it.id)}
				<div class={row}>
					<button
						class="flex min-w-0 flex-1 items-center gap-2.5 text-left"
						disabled={!!busy}
						title={it.id}
						onclick={() => void play('lib', it.id, it.id, it.title)}
					>
						<div class="grid size-9 shrink-0 place-items-center rounded-md bg-bg-3 text-text-3">
							<Music2 class="size-4" />
						</div>
						<span class="truncate text-sm">{it.title}</span>
					</button>
					{#if busy === it.id}
						<Loader2 class="size-4 shrink-0 animate-spin text-text-3" />
					{:else}
						<button
							class={nextBtn}
							aria-label="下一首播放"
							title="下一首播放"
							disabled={!!busy}
							onclick={() => void play('lib', it.id, it.id, it.title, true)}
						>
							<ListStart />
						</button>
					{/if}
				</div>
			{:else}
				<p class="py-6 text-center text-sm text-text-3">曲库里没有找到</p>
			{/each}
		{/if}
	</div>
</div>
