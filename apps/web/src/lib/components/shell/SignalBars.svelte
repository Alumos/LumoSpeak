<script lang="ts">
	// 信号格：rtt 为 null 表示未连接。阈值与 docs/03 一致：好 = speak、一般 = warn、差 = danger。
	let { rtt = null, loss = 0 }: { rtt?: number | null; loss?: number } = $props();

	const level = $derived(
		rtt === null ? 0 : rtt < 80 && loss < 2 ? 3 : rtt < 180 && loss < 8 ? 2 : 1
	);
	const color = $derived(
		level === 3
			? 'var(--speak)'
			: level === 2
				? 'var(--warn)'
				: level === 1
					? 'var(--danger)'
					: 'var(--text-3)'
	);
</script>

<span
	class="inline-flex h-3.5 items-end gap-[2px]"
	role="img"
	aria-label={rtt === null ? '未连接' : `延迟 ${rtt} 毫秒，丢包 ${loss}%`}
>
	{#each [1, 2, 3] as i (i)}
		<span
			class="w-[3px] rounded-[1px]"
			style:height="{i * 33}%"
			style:background={i <= level ? color : 'var(--line-strong)'}
		></span>
	{/each}
</span>
