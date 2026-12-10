<script lang="ts">
	import * as Popover from '#lib/components/ui/popover/index.js';
	import SignalBars from '#lib/components/shell/SignalBars.svelte';
	import { voice } from '#lib/rtc/session.svelte.js';

	const connected = $derived(voice.phase === 'connected');
	const n = $derived(voice.net);
	const rows = $derived([
		['延迟', n.rtt === null ? '—' : `${n.rtt} ms`],
		['丢包', `${n.loss}%`],
		['抖动', n.jitter === null ? '—' : `${n.jitter} ms`],
		['上行', `${n.sendKbps} kbps`],
		['下行', `${n.recvKbps} kbps`],
		['传输', n.transport || '—'],
		['进房', voice.joinMs === null ? '—' : `${voice.joinMs} ms`]
	]);
</script>

<Popover.Root>
	<Popover.Trigger
		class="flex items-center gap-1.5 rounded px-1 text-[12px] text-text-3 tabular-nums hover:bg-bg-3 hover:text-text-1 disabled:pointer-events-none"
		disabled={!connected}
		aria-label="网络详情"
	>
		<SignalBars rtt={connected ? voice.rtt : null} loss={voice.loss} />
		{#if connected && voice.rtt !== null}<span>{voice.rtt} ms</span>{/if}
		{#if voice.phase === 'reconnecting'}<span class="text-warn">重连中…</span>{/if}
	</Popover.Trigger>
	<Popover.Content class="w-52 p-3" align="start" side="top">
		<dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-[13px]">
			{#each rows as [k, v] (k)}
				<dt class="text-text-3">{k}</dt>
				<dd class="text-right tabular-nums">{v}</dd>
			{/each}
		</dl>
	</Popover.Content>
</Popover.Root>
