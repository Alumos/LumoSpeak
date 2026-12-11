<script lang="ts">
	import type { Snippet } from 'svelte';
	import { Eye, EyeOff } from '@lucide/svelte';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { cn } from '#lib/utils.js';
	import type { HTMLInputAttributes } from 'svelte/elements';

	let {
		label,
		id,
		value = $bindable(''),
		type = 'text',
		below,
		class: className,
		...rest
	}: {
		label: string;
		id: string;
		value?: string;
		type?: 'text' | 'password';
		/** 输入框下方的附加内容，例如密码长度条 */
		below?: Snippet;
		class?: string;
	} & Omit<HTMLInputAttributes, 'type' | 'value' | 'files' | 'id' | 'class'> = $props();

	let reveal = $state(false);
</script>

<div class="flex flex-col gap-2">
	<Label for={id} class="text-sm font-normal text-text-2">{label}</Label>
	<div class="relative">
		<Input
			{id}
			type={type === 'password' && !reveal ? 'password' : 'text'}
			bind:value
			class={cn(
				'h-11 rounded-md bg-bg-0/40 px-3.5 text-base md:text-base',
				type === 'password' && 'pr-11',
				className
			)}
			{...rest}
		/>
		{#if type === 'password'}
			<button
				type="button"
				tabindex="-1"
				aria-label={reveal ? '隐藏密码' : '显示密码'}
				class="absolute inset-y-0 right-0 grid w-11 place-items-center text-text-3 transition-colors hover:text-text-1"
				onclick={() => (reveal = !reveal)}
			>
				{#if reveal}<EyeOff class="size-[18px]" />{:else}<Eye class="size-[18px]" />{/if}
			</button>
		{/if}
	</div>
	{@render below?.()}
</div>
