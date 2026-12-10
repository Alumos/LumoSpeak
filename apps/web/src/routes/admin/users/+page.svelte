<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { Input } from '#lib/components/ui/input/index.js';
	import Avatar from '#lib/components/voice/Avatar.svelte';
	import UserDialog from '#lib/components/admin/UserDialog.svelte';
	import { api, ApiError } from '#lib/api/client.js';
	import type { AdminUser } from '#lib/api/types.js';
	import { roleName, when } from '#lib/admin/format.js';

	let users = $state<AdminUser[]>([]);
	let q = $state('');
	let openId = $state<string | null>(null);
	let open = $state(false);

	const shown = $derived.by(() => {
		const k = q.trim().toLowerCase();
		return k
			? users.filter(
					(u) => u.username.toLowerCase().includes(k) || u.display_name.toLowerCase().includes(k)
				)
			: users;
	});

	const load = () =>
		api<AdminUser[]>('GET', '/admin/users')
			.then((u) => (users = u))
			.catch((e: unknown) => toast.error(e instanceof ApiError ? e.message : '加载失败'));
	void load();
</script>

<div class="mb-5 flex items-center gap-4">
	<h1 class="flex-1 text-[18px] font-medium">用户</h1>
	<Input bind:value={q} placeholder="搜索名字" aria-label="搜索用户" class="h-9 w-48 bg-bg-2" />
</div>

<ul class="text-[13px]">
	{#each shown as u (u.id)}
		<li>
			<button
				class="flex w-full items-center gap-3 rounded-md px-2 py-2 text-left hover:bg-bg-3"
				onclick={() => {
					openId = u.id;
					open = true;
				}}
			>
				<span class="relative">
					<Avatar name={u.display_name} src={u.avatar_url} class="size-8 text-[13px]" />
					{#if u.voice}
						<span
							class="absolute -right-0.5 -bottom-0.5 size-3 rounded-full border-2 border-bg-1 bg-speak"
						></span>
					{/if}
				</span>
				<span class="min-w-0 flex-1">
					<span class="block truncate" class:text-text-3={!!u.disabled_at}>{u.display_name}</span>
					<span class="block truncate text-[12px] text-text-3">@{u.username}</span>
				</span>
				{#if u.disabled_at}<span class="text-[12px] text-danger">已停用</span>{/if}
				<span
					class={[
						'w-14 text-right text-[12px]',
						u.site_role === 'member' ? 'text-text-3' : 'text-brand'
					]}
				>
					{roleName[u.site_role]}
				</span>
				<span class="w-28 text-right text-[12px] text-text-3 tabular-nums max-[639px]:hidden">
					{u.last_seen_at ? when(u.last_seen_at) : '—'}
				</span>
			</button>
		</li>
	{/each}
</ul>

<UserDialog bind:open userId={openId} onChanged={() => void load()} />
