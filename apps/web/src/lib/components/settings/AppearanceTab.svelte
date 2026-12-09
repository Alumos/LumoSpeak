<script lang="ts">
	import { Check } from '@lucide/svelte';
	import * as ToggleGroup from '#lib/components/ui/toggle-group/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import Row from './Row.svelte';
	import {
		ACCENTS,
		appearance,
		applyAppearance,
		type Theme
	} from '#lib/stores/appearance.svelte.js';

	const set = (patch: Partial<typeof appearance>) => {
		Object.assign(appearance, patch);
		applyAppearance(true);
	};
</script>

<Row label="主题">
	<ToggleGroup.Root
		type="single"
		variant="outline"
		value={appearance.theme}
		onValueChange={(v: string) => v && set({ theme: v as Theme })}
	>
		<ToggleGroup.Item
			value="dark"
			class="px-3 data-[state=on]:bg-brand/20 data-[state=on]:text-text-1"
		>
			深色
		</ToggleGroup.Item>
		<ToggleGroup.Item
			value="light"
			class="px-3 data-[state=on]:bg-brand/20 data-[state=on]:text-text-1"
		>
			浅色
		</ToggleGroup.Item>
	</ToggleGroup.Root>
</Row>
<Row label="主色">
	{#each ACCENTS as c (c)}
		<button
			class="grid size-7 place-items-center rounded-full text-white ring-offset-2 ring-offset-bg-1 data-[on]:ring-2 data-[on]:ring-text-2"
			style:background={c}
			data-on={appearance.accent === c || undefined}
			aria-label={c}
			onclick={() => set({ accent: c })}
		>
			{#if appearance.accent === c}<Check class="size-3.5" />{/if}
		</button>
	{/each}
</Row>
<Row label="紧凑模式" hint="频道列表和聊天排得更密">
	<Switch checked={appearance.compact} onCheckedChange={(v: boolean) => set({ compact: v })} />
</Row>
