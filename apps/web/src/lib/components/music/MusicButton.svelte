<script lang="ts">
	import { Disc3 } from '@lucide/svelte';
	import * as Popover from '#lib/components/ui/popover/index.js';
	import { music } from '#lib/music/dj.svelte.js';
	import { voice } from '#lib/rtc/session.svelte.js';
	import MusicPanel from './MusicPanel.svelte';

	$effect(() => {
		if (voice.phase === 'connected') void music.probe(voice.roomName);
		else if (voice.phase === 'idle') music.reset();
	});
	const present = $derived(!!voice.dj?.present);
</script>

{#if music.available && (music.control || present)}
	<Popover.Root bind:open={music.open}>
		<Popover.Trigger
			class={[
				'grid size-10 place-items-center rounded-icon transition-colors disabled:pointer-events-none disabled:opacity-40 [&_svg]:size-5',
				present || music.open
					? 'bg-music/15 text-music hover:bg-music/25'
					: 'text-text-2 hover:bg-bg-3 hover:text-text-1'
			]}
			disabled={voice.phase !== 'connected'}
			aria-label="音乐"
		>
			<Disc3
				class={voice.dj?.now && !voice.dj.paused ? 'animate-spin [animation-duration:3s]' : ''}
			/>
		</Popover.Trigger>
		<Popover.Content
			class="w-auto overflow-hidden rounded-card p-0"
			side="top"
			align="start"
			sideOffset={12}
			collisionPadding={12}
		>
			<MusicPanel />
		</Popover.Content>
	</Popover.Root>
{/if}
