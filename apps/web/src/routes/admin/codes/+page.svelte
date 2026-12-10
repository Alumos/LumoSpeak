<script lang="ts">
	import { Lock } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import { Button } from '#lib/components/ui/button/index.js';
	import { api, ApiError } from '#lib/api/client.js';
	import type { AdminCode } from '#lib/api/types.js';
	import { formatCode } from '#lib/api/code.js';
	import { remaining } from '#lib/api/remaining.js';

	let codes = $state<AdminCode[]>([]);
	let confirm = $state<string | null>(null);
	let now = $state(Date.now());

	const load = () =>
		api<AdminCode[]>('GET', '/admin/join-codes')
			.then((c) => {
				codes = c;
				now = Date.now();
			})
			.catch((e: unknown) => toast.error(e instanceof ApiError ? e.message : '加载失败'));
	void load();

	async function revoke(c: AdminCode) {
		if (confirm !== c.code) {
			confirm = c.code;
			return;
		}
		try {
			await api('DELETE', `/join-codes/${c.code}`);
			toast.success('口令已作废，凭它进来的访客已移出');
			confirm = null;
			await load();
		} catch (e) {
			toast.error(e instanceof ApiError ? e.message : '没作废成');
		}
	}
</script>

<h1 class="mb-5 text-[18px] font-medium">访客口令</h1>

{#if codes.length}
	<ul class="text-[13px]">
		{#each codes as c (c.code)}
			<li class="flex items-center gap-4 border-b border-line py-2.5 last:border-b-0">
				<span class="w-24 font-mono tracking-wider">{formatCode(c.code)}</span>
				<span class="min-w-0 flex-1">
					<span class="flex items-center gap-1.5 truncate">
						{c.space_name ? `${c.space_name} / ${c.channel_name}` : c.title}
						{#if c.needs_password}<Lock class="size-3 text-text-3" />{/if}
					</span>
					<span class="block text-[12px] text-text-3">
						{c.creator_name || '—'} 生成 · 剩 {remaining(c.expires_at, now)}
					</span>
				</span>
				<span class={['w-16 text-right text-[12px]', c.guests ? 'text-speak' : 'text-text-3']}>
					{c.guests} 位访客
				</span>
				<Button
					variant="ghost"
					size="sm"
					class="text-danger hover:bg-danger/10 hover:text-danger"
					onclick={() => revoke(c)}
				>
					{confirm === c.code ? '再点一次作废' : '作废'}
				</Button>
			</li>
		{/each}
	</ul>
{:else}
	<p class="text-[13px] text-text-3">没有有效的访客口令。在语音频道上点“邀请访客”生成。</p>
{/if}
