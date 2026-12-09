<script lang="ts">
	import { PartyPopper } from '@lucide/svelte';
	import * as Popover from '#lib/components/ui/popover/index.js';
	import { FLOAT_EMOJIS, react } from '#lib/fx/floaters.svelte.js';
	import { voice } from '#lib/rtc/session.svelte.js';
</script>

<Popover.Root>
	<Popover.Trigger
		class="grid size-10 place-items-center rounded-icon text-text-2 transition-colors hover:bg-bg-3 hover:text-text-1 disabled:pointer-events-none disabled:opacity-40 [&_svg]:size-5"
		disabled={voice.phase !== 'connected'}
		aria-label="飘屏表情"
	>
		<PartyPopper />
	</Popover.Trigger>
	<Popover.Content class="grid w-auto grid-cols-4 gap-0.5 p-1" side="top">
		{#each FLOAT_EMOJIS as e (e)}
			<button
				class="grid size-10 place-items-center rounded text-[22px] hover:bg-bg-3"
				onclick={() => react(e)}
			>
				{e}
			</button>
		{/each}
	</Popover.Content>
</Popover.Root>
