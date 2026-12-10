<script lang="ts">
	import { Plus } from '@lucide/svelte';
	import Avatar from '#lib/components/voice/Avatar.svelte';
	import { spaces } from '#lib/stores/spaces.svelte.js';
	import { voice } from '#lib/rtc/session.svelte.js';
	import { dragsMember } from '#lib/admin/drag.js';

	// 拖着成员悬停在房间图标上半秒，切到那个房间，好把人拖进它的频道
	let hover: ReturnType<typeof setTimeout> | undefined;
	const dragEnter = (e: DragEvent, id: string) => {
		if (!dragsMember(e) || id === spaces.currentId) return;
		clearTimeout(hover);
		hover = setTimeout(() => void spaces.select(id), 500);
	};

	let { onCreate }: { onCreate?: () => void } = $props();

	// 正在通话的房间在图标右下角亮一个绿点，切走了也知道自己还在哪
	const voiceSpace = $derived(voice.phase === 'idle' ? null : voice.spaceId);
</script>

<nav class="flex min-h-0 flex-col items-center gap-1 overflow-y-auto py-3" aria-label="房间">
	{#each spaces.list as s (s.id)}
		{@const current = s.id === spaces.currentId}
		<button
			class="group flex w-full flex-col items-center gap-1.5 px-1.5 py-1.5"
			aria-current={current || undefined}
			onclick={() => void spaces.select(s.id)}
			ondragenter={(e) => dragEnter(e, s.id)}
			ondragleave={() => clearTimeout(hover)}
		>
			<span class="relative">
				<Avatar
					name={s.name}
					src={s.icon}
					class={[
						'size-12 rounded-[16px] text-[18px] ring-offset-2 ring-offset-bg-0 transition-[border-radius,box-shadow] duration-150',
						current ? 'rounded-[14px] ring-2 ring-brand' : 'group-hover:rounded-[14px]'
					].join(' ')}
				/>
				{#if voiceSpace === s.id}
					<span
						class="absolute -right-0.5 -bottom-0.5 size-3.5 rounded-full border-[3px] border-bg-0 bg-speak"
					></span>
				{/if}
			</span>
			<span
				class={[
					'w-full truncate text-center text-[12px] leading-tight',
					current ? 'text-text-1' : 'text-text-3 group-hover:text-text-2'
				]}
			>
				{s.name}
			</span>
		</button>
	{/each}
	{#if onCreate}
		<button
			class="mt-1 grid size-12 shrink-0 place-items-center rounded-[16px] border border-dashed border-line-strong text-text-3 transition-colors hover:border-brand hover:text-brand"
			aria-label="新建房间"
			onclick={onCreate}
		>
			<Plus class="size-5" />
		</button>
	{/if}
</nav>
