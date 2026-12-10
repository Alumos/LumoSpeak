<script lang="ts">
	import { ImagePlus } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import Avatar from '#lib/components/voice/Avatar.svelte';
	import { pickImage, prepareIcon } from '#lib/media/icon.js';
	import { cn } from '#lib/utils.js';

	// 点图标换图：选好的图片先压缩，交给 onPick 上传；onClear 为空时不显示“移除”
	let {
		name,
		src,
		class: className,
		onPick,
		onClear
	}: {
		name: string;
		src: string;
		class?: string;
		onPick: (b: Blob) => void;
		onClear?: () => void;
	} = $props();

	async function choose() {
		const f = await pickImage();
		if (!f) return;
		try {
			onPick(await prepareIcon(f));
		} catch (e) {
			toast.error(e instanceof Error ? e.message : '读不出这张图片');
		}
	}
</script>

<div class="flex flex-col items-center gap-2">
	<button
		type="button"
		class="group relative rounded-[inherit] focus-visible:ring-2 focus-visible:ring-ring"
		aria-label="换一张图"
		onclick={choose}
	>
		<Avatar {name} {src} class={cn('size-20 text-[30px]', className)} />
		<span
			class={cn(
				'absolute inset-0 grid place-items-center rounded-full bg-black/50 text-white opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100',
				className
			)}
		>
			<ImagePlus class="size-6" />
		</span>
	</button>
	{#if src && onClear}
		<button type="button" class="text-[12px] text-text-3 hover:text-text-1" onclick={onClear}>
			移除图片
		</button>
	{/if}
</div>
