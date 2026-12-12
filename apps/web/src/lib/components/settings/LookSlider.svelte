<script lang="ts">
	import { Slider } from '#lib/components/ui/slider/index.js';

	// 毛玻璃强度滑块：拖动时就回调，界面实时变化
	let {
		label,
		value,
		range,
		unit,
		onchange
	}: {
		label: string;
		value: number;
		range: readonly [number, number];
		unit: string;
		onchange: (v: number) => void;
	} = $props();
</script>

<Slider
	type="single"
	class="w-40 max-[639px]:w-24"
	min={range[0]}
	max={range[1]}
	step={1}
	{value}
	onValueChange={onchange}
	aria-label={label}
/>
<span class="w-11 text-right text-sm text-text-2 tabular-nums">{value}{unit}</span>
