<script lang="ts">
	import type { Snippet } from 'svelte';
	import { UserX, VolumeX } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import * as ContextMenu from '#lib/components/ui/context-menu/index.js';
	import { Slider } from '#lib/components/ui/slider/index.js';
	import { ApiError } from '#lib/api/client.js';
	import { volumeOf } from '#lib/audio/volumes.svelte.js';
	import { voice } from '#lib/rtc/session.svelte.js';

	// 右键（触屏长按）呼出：本地音量 0–200%、左右位置、本地静音、移出房间
	let {
		identity,
		name,
		enabled = true,
		canKick = false,
		children
	}: {
		identity: string;
		name: string;
		enabled?: boolean;
		canKick?: boolean;
		children: Snippet;
	} = $props();

	const pv = $derived(volumeOf(identity));

	async function kick() {
		try {
			await voice.kick(identity);
		} catch (e) {
			toast.error(e instanceof ApiError ? e.message : '没能移出');
		}
	}
</script>

{#if enabled}
	<ContextMenu.Root>
		<ContextMenu.Trigger class="contents">{@render children()}</ContextMenu.Trigger>
		<ContextMenu.Content class="w-56">
			<ContextMenu.Label class="truncate">{name}</ContextMenu.Label>
			<div class="flex items-center gap-3 px-2 py-2">
				<Slider
					type="single"
					min={0}
					max={2}
					step={0.05}
					value={pv.v}
					disabled={pv.muted}
					onValueChange={(v: number) => voice.setPeerVolume(identity, { v })}
					aria-label="音量"
				/>
				<span class="w-10 shrink-0 text-right text-[12px] text-text-2 tabular-nums">
					{Math.round(pv.v * 100)}%
				</span>
			</div>
			<div class="flex items-center gap-2 px-2 pb-2 text-[12px] text-text-3">
				<span>左</span>
				<Slider
					type="single"
					min={-1}
					max={1}
					step={0.1}
					value={pv.p ?? 0}
					disabled={pv.muted}
					onValueChange={(p: number) => voice.setPeerVolume(identity, { p })}
					aria-label="左右位置"
				/>
				<span>右</span>
			</div>
			<ContextMenu.CheckboxItem
				checked={pv.muted}
				onCheckedChange={(muted: boolean) => voice.setPeerVolume(identity, { muted })}
			>
				<VolumeX />本地静音
			</ContextMenu.CheckboxItem>
			{#if canKick}
				<ContextMenu.Separator />
				<ContextMenu.Item variant="destructive" onSelect={kick}><UserX />移出房间</ContextMenu.Item>
			{/if}
		</ContextMenu.Content>
	</ContextMenu.Root>
{:else}
	{@render children()}
{/if}
