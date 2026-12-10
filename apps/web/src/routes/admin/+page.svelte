<script lang="ts">
	import { ArrowRightLeft, TriangleAlert, UserX, Volume2 } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import Avatar from '#lib/components/voice/Avatar.svelte';
	import { api, ApiError } from '#lib/api/client.js';
	import type { AdminOnline, Channel, Space, Storage } from '#lib/api/types.js';
	import { device, duration } from '#lib/admin/format.js';

	let online = $state<AdminOnline[]>([]);
	let storage = $state<Storage | null>(null);
	let users = $state(0);
	let diskLow = $state(false);
	let now = $state(Date.now());
	let confirmKick = $state<string | null>(null);
	// 移动的目标：所有房间的语音频道，打开菜单时才加载
	let targets = $state<{ space: Space; channels: Channel[] }[]>([]);

	const groups = $derived(
		Object.entries(
			Object.groupBy(online, (o) =>
				o.space_name ? `${o.space_name} / ${o.channel_name}` : (o.channel_name ?? o.room)
			)
		).map(([where, list]) => ({ where, list: list ?? [] }))
	);

	const fail = (e: unknown, msg: string) => toast.error(e instanceof ApiError ? e.message : msg);

	async function load() {
		try {
			[online, storage, { disk_low: diskLow }] = await Promise.all([
				api<AdminOnline[]>('GET', '/admin/online'),
				api<Storage>('GET', '/admin/storage'),
				api<{ disk_low: boolean }>('GET', '/admin/notices')
			]);
			users = storage.usage.users.count;
			now = Date.now();
		} catch (e) {
			fail(e, '加载失败');
		}
	}
	$effect(() => {
		void load();
		const t = setInterval(() => void load(), 5_000);
		return () => clearInterval(t);
	});

	async function loadTargets() {
		if (targets.length) return;
		const list = await api<Space[]>('GET', '/spaces');
		targets = await Promise.all(
			list.map(async (space) => ({
				space,
				channels: (await api<Channel[]>('GET', `/spaces/${space.id}/channels`)).filter(
					(c) => c.kind === 'voice'
				)
			}))
		);
	}

	async function kick(o: AdminOnline) {
		if (confirmKick !== o.identity) {
			confirmKick = o.identity;
			return;
		}
		confirmKick = null;
		try {
			await api('POST', '/admin/kick', { identity: o.identity });
			toast.success(`已把 ${o.name} 移出语音`);
			await load();
		} catch (e) {
			fail(e, '没移出');
		}
	}

	async function move(o: AdminOnline, channelId: string) {
		try {
			await api('POST', '/admin/move', { identity: o.identity, channel_id: channelId });
			toast.success(`已通知 ${o.name} 切过去`);
			setTimeout(() => void load(), 1500);
		} catch (e) {
			fail(e, '没移动成');
		}
	}

	const size = (b: number) =>
		b >= 1 << 30
			? `${(b / (1 << 30)).toFixed(1)} GB`
			: b >= 1 << 20
				? `${(b / (1 << 20)).toFixed(1)} MB`
				: `${Math.ceil(b / 1024)} KB`;
	const rttClass = (r: number | null) =>
		r === null ? 'text-text-3' : r < 80 ? 'text-speak' : r < 200 ? 'text-warn' : 'text-danger';
	const tool =
		'grid size-7 place-items-center rounded text-text-3 hover:bg-bg-3 hover:text-text-1 [&_svg]:size-3.5';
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
	<h2 class="mb-2 text-[13px] text-text-3">语音中 · {online.length} 人</h2>
	{#if groups.length}
		<div class="flex flex-col gap-3">
			{#each groups as g (g.where)}
				<div class="rounded-card border border-line bg-bg-2">
					<div
						class="flex items-center gap-2 border-b border-line px-3 py-2 text-[13px] text-text-2"
					>
						<Volume2 class="size-3.5 text-text-3" />{g.where}
					</div>
					<ul class="p-1.5 text-[13px]">
						{#each g.list as o (o.identity)}
							<li class="flex items-center gap-3 rounded-md px-2 py-1.5 hover:bg-bg-3">
								<Avatar name={o.name} src={o.avatar} class="size-7 text-[12px]" />
								<span class="min-w-0 flex-1">
									<span class="flex items-center gap-1.5 truncate">
										{o.name}
										{#if o.kind === 'guest'}<span class="text-[11px] text-text-3">访客</span>{/if}
									</span>
									<span class="block truncate text-[12px] text-text-3">
										{[duration(now - o.since), o.stats?.ip, o.stats && device(o.stats.ua)]
											.filter(Boolean)
											.join(' · ')}
									</span>
								</span>
								{#if o.stats}
									<span class="w-28 text-right text-[12px] tabular-nums max-[639px]:hidden">
										<span class={rttClass(o.stats.rtt)}>{o.stats.rtt ?? '—'} ms</span>
										<span class="text-text-3">· {o.stats.loss}%</span>
									</span>
									<span class="w-10 text-[12px] text-text-3 max-[639px]:hidden">
										{o.stats.transport}
									</span>
								{:else}
									<span class="w-[152px] max-[639px]:hidden"></span>
								{/if}
								{#if o.kind === 'user'}
									<DropdownMenu.Root onOpenChange={(v: boolean) => v && void loadTargets()}>
										<DropdownMenu.Trigger class={tool} aria-label="移动到…">
											<ArrowRightLeft />
										</DropdownMenu.Trigger>
										<DropdownMenu.Content align="end" class="max-h-80 w-56 overflow-y-auto">
											{#each targets as t (t.space.id)}
												<DropdownMenu.Label class="text-[12px] text-text-3">
													{t.space.name}
												</DropdownMenu.Label>
												{#each t.channels as c (c.id)}
													<DropdownMenu.Item
														disabled={c.id === o.channel_id}
														onSelect={() => move(o, c.id)}
													>
														<Volume2 />{c.name}
													</DropdownMenu.Item>
												{/each}
											{/each}
										</DropdownMenu.Content>
									</DropdownMenu.Root>
								{/if}
								<button
									class={[tool, confirmKick === o.identity && 'w-auto px-2 text-danger']}
									aria-label="移出语音"
									onclick={() => kick(o)}
								>
									{#if confirmKick === o.identity}<span class="text-[12px]">
											再点一次
										</span>{:else}<UserX />{/if}
								</button>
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
			<dd>{users}</dd>
			<dt class="text-text-2">数据目录</dt>
			<dd>{size(storage.data_bytes)}</dd>
			{#if storage.disk_total}
				<dt class="text-text-2">磁盘剩余</dt>
				<dd>{size(storage.disk_free)} / {size(storage.disk_total)}</dd>
			{/if}
		</dl>
	</section>
{/if}
