<script lang="ts">
	// 一言：每进一个房间 / 频道换一句，点一下再换。接口失败就什么都不显示。
	import { fly } from 'svelte/transition';
	import { cn } from '#lib/utils.js';

	interface Quote {
		id: number;
		hitokoto: string;
		from: string;
		from_who: string | null;
	}

	// c=游戏 a=动画 d=文学 i=诗词 k=哲学
	const API = 'https://v1.hitokoto.cn/?c=c&c=a&c=d&c=i&c=k&max_length=36';

	let { key, class: className }: { key: string; class?: string } = $props();
	let quote = $state<Quote | null>(null);
	let seq = 0;

	async function next() {
		const mine = ++seq;
		try {
			const r = await fetch(API, { referrerPolicy: 'no-referrer' });
			if (!r.ok) return;
			const q = (await r.json()) as Quote;
			if (mine === seq && q.hitokoto) quote = q;
		} catch {
			/* 离线或被墙：安静地不显示 */
		}
	}

	$effect(() => {
		void key;
		quote = null;
		void next();
	});

	const source = $derived(
		quote ? [quote.from_who, quote.from && `《${quote.from}》`].filter(Boolean).join(' ') : ''
	);
</script>

{#key quote?.id}
	{#if quote}
		<button
			class={cn(
				'group flex max-w-[min(560px,90%)] flex-col items-center gap-1 rounded-card bg-glass-1 px-5 py-2.5 text-center ring-1 ring-line glass transition-colors hover:ring-line-strong',
				className
			)}
			title="换一句"
			in:fly={{ y: -8, duration: 500, delay: 150 }}
			onclick={next}
		>
			<span class="text-sm leading-relaxed text-text-1">{quote.hitokoto}</span>
			{#if source}<span class="text-2xs text-text-3">— {source}</span>{/if}
		</button>
	{/if}
{/key}
