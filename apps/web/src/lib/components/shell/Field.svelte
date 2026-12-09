<script lang="ts">
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import type { HTMLInputAttributes } from 'svelte/elements';

	let {
		label,
		id,
		value = $bindable(''),
		type = 'text',
		...rest
	}: {
		label: string;
		id: string;
		value?: string;
		type?: 'text' | 'password';
	} & Omit<HTMLInputAttributes, 'type' | 'value' | 'files' | 'id'> = $props();
</script>

<div class="flex flex-col gap-1.5">
	<Label for={id} class="text-[13px] font-normal text-text-2">{label}</Label>
	<Input {id} {type} bind:value class="h-10 bg-bg-2" {...rest} />
</div>
