<script lang="ts">
	import { TriangleAlert } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import Avatar from '#lib/components/voice/Avatar.svelte';
	import { api, ApiError } from '#lib/api/client.js';
	import type { AdminUser, Storage } from '#lib/api/types.js';

	let users = $state<AdminUser[]>([]);
	let storage = $state<Storage | null>(null);
	let diskLow = $state(false);

	const live = $derived(users.filter((u) => u.voice));
	// 按房间 / 频道分组
	const groups = $derived(
		Object.entries(
			Object.groupBy(live, (u) => `${u.voice!.space_name} / ${u.voice!.channel_name}`)
		).map(([where, list]) => ({ where, list: list ?? [] }))
	);

	async function load() {
		try {
			[users, storage, { disk_low: diskLow }] = await Promise.all([
				api<AdminUser[]>('GET', '/admin/users'),
				api<Storage>('GET', '/admin/storage'),
				api<{ disk_low: boolean }>('GET', '/admin/notices')
			]);
		} catch (e) {
			toast.error(e instanceof ApiError ? e.message : '加载失败');
		}
	}
	$effect(() => {
		void load();
		const t = setInterval(() => void load(), 15_000);
		return () => clearInterval(t);
	});

	const size = (b: number) =>
		b >= 1 << 30
			? `${(b / (1 << 30)).toFixed(1)} GB`
			: b >= 1 << 20
				? `${(b / (1 << 20)).toFixed(1)} MB`
				: `${Math.ceil(b / 1024)} KB`;
</script>

<h1 class="mb-5 text-[18px] font-medium">概览</h1>

{#if diskLow}
	<p
		class="mb-5 flex items-center gap-2 rounded-md border border-warn/30 bg-warn/10 px-3 py-2 text-[13px] text-warn"
	>
		<TriangleAlert class="size-4" />服务器磁盘剩余不到 10%
	</p>
{/if}

<section class="mb-8">
	<h2 class="mb-2 text-[13px] text-text-3">语音中 · {live.length} 人</h2>
	{#if groups.length}
		<div class="flex flex-col gap-3">
			{#each groups as g (g.where)}
				<div class="rounded-card border border-line bg-bg-2 p-3">
					<div class="mb-2 text-[13px] text-text-2">{g.where}</div>
					<ul class="flex flex-wrap gap-x-5 gap-y-2">
						{#each g.list as u (u.id)}
							<li class="flex items-center gap-2 text-[13px]">
								<Avatar name={u.display_name} src={u.avatar_url} class="size-6 text-[11px]" />
								{u.display_name}
							</li>
						{/each}
					</ul>
				</div>
			{/each}
		</div>
	{:else}
		<p class="text-[13px] text-text-3">现在没人在语音里</p>
	{/if}
</section>

{#if storage}
	<section>
		<h2 class="mb-2 text-[13px] text-text-3">存储</h2>
		<dl class="grid grid-cols-[auto_1fr] gap-x-6 gap-y-1.5 text-[13px]">
			<dt class="text-text-2">用户</dt>
			<dd>{users.length}</dd>
			<dt class="text-text-2">数据目录</dt>
			<dd>{size(storage.data_bytes)}</dd>
			{#if storage.disk_total}
				<dt class="text-text-2">磁盘剩余</dt>
				<dd>{size(storage.disk_free)} / {size(storage.disk_total)}</dd>
			{/if}
		</dl>
	</section>
{/if}
