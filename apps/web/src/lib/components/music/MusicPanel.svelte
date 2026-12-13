<script lang="ts">
	import { AudioLines, Disc3, ListX, Loader2, Power } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import Segmented from '#lib/components/shell/Segmented.svelte';
	import IconButton from '#lib/components/shell/IconButton.svelte';
	import { ApiError } from '#lib/api/client.js';
	import { prefs, savePrefs } from '#lib/audio/prefs.svelte.js';
	import { music } from '#lib/music/dj.svelte.js';
	import { voice } from '#lib/rtc/session.svelte.js';
	import NowPlaying from './NowPlaying.svelte';
	import QueueList from './QueueList.svelte';
	import MusicPicker from './MusicPicker.svelte';

	const dj = $derived(voice.dj);
	const present = $derived(!!dj?.present);
	let tab = $state<'queue' | 'pick'>('queue');
	let switching = $state(false);

	// 队列空的时候直接打开点歌页
	$effect(() => {
		if (present && dj && !dj.now && !dj.queue.length) tab = 'pick';
	});

	async function power() {
		switching = true;
		try {
			await music.cmd(present ? 'leave' : 'join');
		} catch (e) {
			toast.error(e instanceof ApiError ? e.message : '操作失败');
		} finally {
			switching = false;
		}
	}

	async function clear() {
		try {
			await music.cmd('clear');
		} catch (e) {
			toast.error(e instanceof ApiError ? e.message : '操作失败');
		}
	}
</script>

<div class="flex w-[400px] max-w-[calc(100vw-1.5rem)] flex-col">
	<header class="flex items-center gap-2.5 px-4 pt-3 pb-2">
		<Disc3
			class={[
				'size-5 shrink-0',
				present ? 'text-music' : 'text-text-3',
				dj?.now && !dj.paused && 'animate-spin [animation-duration:3s]'
			]}
		/>
		<h2 class="flex-1 text-md font-medium">Lumo DJ</h2>
		<IconButton
			label={prefs.duck ? '说话时压低音乐：开' : '说话时压低音乐：关'}
			class={['size-9', prefs.duck && 'text-music hover:text-music']}
			aria-pressed={prefs.duck}
			onclick={() => {
				prefs.duck = !prefs.duck;
				savePrefs();
				voice.syncDuck();
			}}
		>
			<AudioLines />
		</IconButton>
		{#if music.control && present}
			<IconButton
				label="让 DJ 离开"
				class="size-9 bg-music/15 text-music hover:bg-danger/15 hover:text-danger"
				disabled={switching}
				onclick={() => void power()}
			>
				{#if switching}<Loader2 class="animate-spin" />{:else}<Power />{/if}
			</IconButton>
		{/if}
	</header>

	{#if present && dj}
		<section class="px-4 pb-3">
			<NowPlaying {dj} />
		</section>
		<div class="flex items-center gap-2 border-t border-line px-4 pt-3">
			<Segmented
				size="sm"
				label="音乐面板"
				class="flex-1"
				options={[
					{ value: 'queue', label: dj.queue.length ? `队列 ${dj.queue.length}` : '队列' },
					...(music.control ? [{ value: 'pick' as const, label: '点歌' }] : [])
				]}
				value={tab}
				onchange={(v: 'queue' | 'pick') => (tab = v)}
			/>
			{#if tab === 'queue' && music.control && dj.queue.length}
				<IconButton label="清空队列" class="size-8 hover:text-danger" onclick={() => void clear()}>
					<ListX />
				</IconButton>
			{/if}
		</div>
		<div class="flex h-[min(340px,42vh)] flex-col pt-2 pb-2">
			{#if tab === 'queue' || !music.control}
				<div class="min-h-0 flex-1 overflow-y-auto px-2"><QueueList queue={dj.queue} /></div>
			{:else}
				<MusicPicker class="flex-1 px-4" />
			{/if}
		</div>
	{:else if music.control}
		<div class="flex flex-col items-center gap-3 px-4 pt-4 pb-5">
			<button
				class="group grid size-20 place-items-center rounded-full bg-music/12 text-music ring-1 ring-music/30 transition hover:bg-music hover:text-white hover:shadow-[0_10px_30px_-8px_var(--music)] disabled:opacity-50"
				aria-label="召唤 DJ"
				disabled={switching}
				onclick={() => void power()}
			>
				{#if switching}<Loader2 class="size-8 animate-spin" />{:else}<Power class="size-8" />{/if}
			</button>
			<span class="text-sm text-text-2">召唤 DJ</span>
		</div>
		<div class="flex h-[min(320px,40vh)] flex-col border-t border-line pt-3 pb-3">
			<MusicPicker class="flex-1 px-4" />
		</div>
	{:else}
		<p class="px-4 pt-2 pb-5 text-sm text-text-3">DJ 不在房间里</p>
	{/if}
</div>
