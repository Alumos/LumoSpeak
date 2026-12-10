<script lang="ts">
	import { Disc3 } from '@lucide/svelte';
	import * as Popover from '#lib/components/ui/popover/index.js';
	import { music } from '#lib/music/dj.svelte.js';
	import { voice } from '#lib/rtc/session.svelte.js';
	import MusicPicker from './MusicPicker.svelte';

	$effect(() => {
		if (voice.phase === 'connected') void music.probe(voice.roomName);
		else if (voice.phase === 'idle') music.reset();
	});
</script>

{#if music.available && music.control}
	<Popover.Root>
		<Popover.Trigger
			class="grid size-10 place-items-center rounded-icon text-text-2 transition-colors hover:bg-bg-3 hover:text-text-1 disabled:pointer-events-none disabled:opacity-40 [&_svg]:size-5 {voice
				.dj?.present
				? 'text-music hover:text-music'
				: ''}"
			disabled={voice.phase !== 'connected'}
			aria-label="点歌"
		>
			<Disc3 />
		</Popover.Trigger>
		<Popover.Content class="w-80 p-3" side="top">
			<MusicPicker />
		</Popover.Content>
	</Popover.Root>
{/if}
