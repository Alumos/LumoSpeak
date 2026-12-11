<script lang="ts" generics="T extends string">
	// 分段开关：全站唯一的“几选一 / 几选几”控件。
	// 单选：主色滑块跟着选中项滑动；多选（values）：每个选中项各自亮主色。
	import { cn } from '#lib/utils.js';

	type Props = {
		options: readonly { value: T; label: string }[];
		label?: string;
		size?: 'sm' | 'md';
		disabled?: boolean;
		class?: string;
	} & (
		| { value: T; onchange: (v: T) => void; values?: never; onvalues?: never }
		| { values: readonly T[]; onvalues: (v: T[]) => void; value?: never; onchange?: never }
	);

	let props: Props = $props();
	const multi = $derived(props.values !== undefined);
	const index = $derived(multi ? -1 : props.options.findIndex((o) => o.value === props.value));
	const on = (v: T) => (multi ? !!props.values?.includes(v) : props.value === v);

	let root = $state<HTMLElement>();

	function pick(v: T) {
		if (props.values !== undefined) {
			const cur = props.values;
			props.onvalues(cur.includes(v) ? cur.filter((x) => x !== v) : [...cur, v]);
		} else if (props.value !== v) props.onchange(v);
	}

	// 单选时左右方向键切换并移动焦点（radiogroup 的标准键盘行为）
	function keydown(e: KeyboardEvent) {
		if (multi) return;
		const d = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key];
		if (!d) return;
		e.preventDefault();
		const n = props.options.length;
		const i = (Math.max(index, 0) + d + n) % n;
		pick(props.options[i].value);
		root?.querySelectorAll<HTMLButtonElement>('button')[i]?.focus();
	}
</script>

<div
	bind:this={root}
	role={multi ? 'group' : 'radiogroup'}
	aria-label={props.label}
	tabindex="-1"
	class={cn(
		'relative inline-grid shrink-0 auto-cols-fr grid-flow-col rounded-[calc(var(--radius)+4px)] bg-bg-3 p-1 ring-1 ring-line ring-inset',
		props.disabled && 'opacity-60',
		props.class
	)}
	style:--n={props.options.length}
	style:--i={index}
	onkeydown={keydown}
>
	{#if index >= 0}
		<span
			aria-hidden="true"
			class="seg-thumb absolute inset-y-1 left-1 rounded-md bg-brand shadow-[0_4px_14px_-4px] shadow-brand/60"
		></span>
	{/if}
	{#each props.options as o (o.value)}
		{@const active = on(o.value)}
		<button
			type="button"
			role={multi ? undefined : 'radio'}
			aria-checked={multi ? undefined : active}
			aria-pressed={multi ? active : undefined}
			tabindex={multi || active || (index < 0 && o === props.options[0]) ? 0 : -1}
			data-on={active || undefined}
			disabled={props.disabled}
			class={[
				'relative rounded-md font-medium whitespace-nowrap text-text-2 transition-colors duration-200 outline-none hover:text-text-1 focus-visible:ring-2 focus-visible:ring-brand/60 disabled:pointer-events-none data-[on]:text-white',
				multi && 'data-[on]:bg-brand',
				props.size === 'sm' ? 'h-7 px-3 text-xs' : 'h-8 px-4 text-sm'
			]}
			onclick={() => pick(o.value)}
		>
			{o.label}
		</button>
	{/each}
</div>

<style>
	.seg-thumb {
		width: calc((100% - 0.5rem) / var(--n));
		transform: translateX(calc(var(--i) * 100%));
		transition: transform 260ms cubic-bezier(0.3, 1.3, 0.5, 1);
	}
</style>
