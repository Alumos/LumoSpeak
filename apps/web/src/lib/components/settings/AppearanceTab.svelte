<script lang="ts">
	import { Check } from '@lucide/svelte';
	import Segmented from '#lib/components/shell/Segmented.svelte';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import Row from './Row.svelte';
	import {
		ACCENTS,
		appearance,
		applyAppearance,
		type Theme
	} from '#lib/stores/appearance.svelte.js';

	const themes: { value: Theme; label: string }[] = [
		{ value: 'dark', label: '深色' },
		{ value: 'light', label: '浅色' }
	];

	const set = (patch: Partial<typeof appearance>) => {
		Object.assign(appearance, patch);
		applyAppearance(true);
	};
</script>

<Row label="主题">
	<Segmented
		label="主题"
		options={themes}
		value={appearance.theme}
		onchange={(v: Theme) => set({ theme: v })}
	/>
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
<Row label="房间壁纸">
	<Switch checked={appearance.wallpaper} onCheckedChange={(v: boolean) => set({ wallpaper: v })} />
</Row>
