<script lang="ts">
	import { Drum, Upload, Volume2, VolumeX, X } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import * as Popover from '#lib/components/ui/popover/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Slider } from '#lib/components/ui/slider/index.js';
	import { ApiError } from '#lib/api/client.js';
	import { prefs, savePrefs } from '#lib/audio/prefs.svelte.js';
	import { soundboard, type Clip } from '#lib/audio/soundboard.svelte.js';
	import { prepareClip } from '#lib/audio/wav.js';
	import { voice } from '#lib/rtc/session.svelte.js';

	// canManage：社区或站点管理员可以删除别人的音效
	let { canManage = false }: { canManage?: boolean } = $props();

	let picker = $state<HTMLInputElement>();
	let draft = $state<{ blob: Blob; name: string } | null>(null);
	let busy = $state(false);
	let now = $state(0);

	const fail = (e: unknown, msg: string) =>
		toast.error(
			e instanceof ApiError ? e.message : e instanceof Error && e.message ? e.message : msg
		);

	// 冷却期间每帧刷新一次进度
	$effect(() => {
		if (soundboard.coolingUntil <= performance.now()) return;
		let raf = 0;
		const tick = () => {
			now = performance.now();
			if (now < soundboard.coolingUntil) raf = requestAnimationFrame(tick);
		};
		tick();
		return () => cancelAnimationFrame(raf);
	});
	const cooling = $derived(now < soundboard.coolingUntil);

	async function pick(e: Event) {
		const file = (e.currentTarget as HTMLInputElement).files?.[0];
		(e.currentTarget as HTMLInputElement).value = '';
		if (!file) return;
		busy = true;
		try {
			const { blob } = await prepareClip(file);
			draft = { blob, name: file.name.replace(/\.[^.]+$/, '').slice(0, 20) };
		} catch (err) {
			fail(err, '这个文件读不出来，换一个 mp3、ogg 或 wav 试试');
		} finally {
			busy = false;
		}
	}

	async function upload(e: SubmitEvent) {
		e.preventDefault();
		if (!draft) return;
		busy = true;
		try {
			await soundboard.upload(draft.blob, draft.name.trim());
			draft = null;
		} catch (err) {
			fail(err, '没传上去');
		} finally {
			busy = false;
		}
	}

	const remove = (c: Clip) => soundboard.remove(c.id).catch((e: unknown) => fail(e, '没能删除'));

	function setVolume(v: number) {
		prefs.sfxVolume = v;
		savePrefs();
		soundboard.setVolume(v);
	}
</script>

<Popover.Root>
	<Popover.Trigger
		class="grid size-10 place-items-center rounded-icon text-text-2 transition-colors hover:bg-bg-3 hover:text-text-1 disabled:pointer-events-none disabled:opacity-40 [&_svg]:size-5"
		disabled={!soundboard.spaceId}
		aria-label="音效板"
	>
		<Drum />
	</Popover.Trigger>
	<Popover.Content class="w-80 p-3" side="top">
		<div class="mb-3 flex items-center gap-3">
			<button
				class="text-text-3 hover:text-text-1"
				aria-label={prefs.sfxVolume > 0 ? '关闭音效声音' : '打开音效声音'}
				onclick={() => setVolume(prefs.sfxVolume > 0 ? 0 : 0.8)}
			>
				{#if prefs.sfxVolume > 0}<Volume2 class="size-4" />{:else}<VolumeX class="size-4" />{/if}
			</button>
			<Slider
				type="single"
				min={0}
				max={1}
				step={0.05}
				value={prefs.sfxVolume}
				onValueChange={setVolume}
				aria-label="音效音量"
			/>
		</div>

		{#if soundboard.clips.length}
			<div class="grid max-h-64 grid-cols-3 gap-1.5 overflow-y-auto">
				{#each soundboard.clips as c, i (c.id)}
					<div class="group relative">
						<button
							class="flex h-10 w-full items-center gap-1.5 rounded-md border border-line bg-bg-2 px-2 text-left text-[13px] hover:border-line-strong hover:bg-bg-3 disabled:opacity-50"
							disabled={voice.phase !== 'connected' || cooling}
							onclick={() => soundboard.trigger(c.id)}
						>
							{#if i < 9 && prefs.sfxKeys}<span class="text-[11px] text-text-3 tabular-nums">
									{i + 1}
								</span>{/if}
							<span class="truncate">{c.name}</span>
						</button>
						{#if c.mine || canManage}
							<button
								class="absolute -top-1.5 -right-1.5 hidden size-5 place-items-center rounded-full border border-line bg-bg-1 text-text-3 group-hover:grid hover:text-danger"
								aria-label="删除音效"
								onclick={() => void remove(c)}
							>
								<X class="size-3" />
							</button>
						{/if}
					</div>
				{/each}
			</div>
		{/if}

		<input bind:this={picker} type="file" accept="audio/*" class="hidden" onchange={pick} />
		{#if draft}
			<form class="mt-3 flex gap-2" onsubmit={upload}>
				<Input class="h-8 flex-1" maxlength={20} bind:value={draft.name} aria-label="音效名字" />
				<Button type="submit" size="sm" disabled={busy || !draft.name.trim()}>上传</Button>
				<Button type="button" variant="ghost" size="sm" onclick={() => (draft = null)}>取消</Button>
			</form>
		{:else}
			<Button
				variant="ghost"
				size="sm"
				class="mt-2 w-full text-text-3"
				disabled={busy}
				onclick={() => picker?.click()}
			>
				<Upload />{busy ? '处理中…' : '上传音效'}
			</Button>
		{/if}
	</Popover.Content>
</Popover.Root>
