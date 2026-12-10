<script lang="ts">
	import { LogOut, Volume2, Hash } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as ToggleGroup from '#lib/components/ui/toggle-group/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import IconPicker from '#lib/components/space/IconPicker.svelte';
	import { api, ApiError } from '#lib/api/client.js';
	import type { AdminUserDetail } from '#lib/api/types.js';
	import { remaining } from '#lib/api/remaining.js';
	import { device, roleName, when } from '#lib/admin/format.js';
	import { session } from '#lib/stores/session.svelte.js';

	let {
		open = $bindable(false),
		userId,
		onChanged
	}: { open?: boolean; userId: string | null; onChanged: () => void } = $props();

	let u = $state<AdminUserDetail | null>(null);
	let name = $state('');
	let password = $state('');
	let confirmDelete = $state(false);

	const me = $derived(session.user!);
	const self = $derived(u?.id === me.id);
	// 和服务端规则一致：站长管所有人，管理员只管成员
	const manage = $derived(!!u && (me.site_role === 'owner' || (u.site_role === 'member' && !self)));
	const lockRole = $derived(!u || self || u.site_role === 'owner');

	const fail = (e: unknown, msg: string) => toast.error(e instanceof ApiError ? e.message : msg);

	async function load() {
		if (!userId) return;
		try {
			u = await api<AdminUserDetail>('GET', `/admin/users/${userId}`);
			name = u.display_name;
			password = '';
		} catch (e) {
			fail(e, '加载失败');
		}
	}
	$effect(() => {
		confirmDelete = false;
		if (open) void load();
		else u = null;
	});

	async function remove() {
		if (!u) return;
		if (!confirmDelete) {
			confirmDelete = true;
			return;
		}
		try {
			await api('DELETE', `/admin/users/${u.id}`);
			toast.success(`已删除 ${u.display_name}`);
			open = false;
			onChanged();
		} catch (e) {
			fail(e, '没删掉');
		}
	}

	async function patch(body: Record<string, unknown>, done: string) {
		if (!u) return;
		try {
			await api('PATCH', `/admin/users/${u.id}`, body);
			toast.success(done);
			await load();
			onChanged();
		} catch (e) {
			fail(e, '没改成');
		}
	}

	async function avatar(b: Blob | null) {
		if (!u) return;
		try {
			if (b) await api('PUT', `/admin/users/${u.id}/avatar`, b);
			else await api('DELETE', `/admin/users/${u.id}/avatar`);
			await load();
			onChanged();
		} catch (e) {
			fail(e, '头像没换成');
		}
	}

	async function resetPassword(e: SubmitEvent) {
		e.preventDefault();
		if (!u) return;
		try {
			await api('POST', `/admin/users/${u.id}/password`, { password });
			password = '';
			toast.success('密码已重设，他的所有登录已下线');
			await load();
		} catch (err) {
			fail(err, '没改成');
		}
	}

	async function signOut(id: string) {
		if (!u) return;
		try {
			await api('DELETE', `/admin/users/${u.id}/sessions/${id}`);
			await load();
		} catch (e) {
			fail(e, '没能让它下线');
		}
	}

	const toggle = 'px-3 data-[state=on]:bg-brand/20 data-[state=on]:text-text-1';
	const h = 'mb-1.5 text-[12px] text-text-3';
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="max-h-[90vh] overflow-y-auto sm:max-w-[520px]">
		<Dialog.Title class="sr-only">用户详情</Dialog.Title>
		{#if u}
			<div class="flex items-start gap-4">
				{#if manage}
					<IconPicker
						name={u.display_name}
						src={u.avatar_url}
						class="size-16 text-[24px]"
						onPick={(b: Blob) => void avatar(b)}
						onClear={() => void avatar(null)}
					/>
				{/if}
				<div class="min-w-0 flex-1">
					<form
						class="flex gap-2"
						onsubmit={(e) => {
							e.preventDefault();
							void patch({ display_name: name }, '显示名已更新');
						}}
					>
						<Input
							bind:value={name}
							maxlength={32}
							aria-label="显示名"
							disabled={!manage}
							class="h-9 flex-1 bg-bg-2"
						/>
						{#if manage && name.trim() !== u.display_name}
							<Button type="submit" variant="outline" class="h-9">保存</Button>
						{/if}
					</form>
					<p class="mt-1.5 text-[13px] text-text-3">
						@{u.username} · 注册于 {when(u.created_at)}
						{#if u.disabled_at}<span class="text-danger"> · 已停用</span>{/if}
					</p>
				</div>
			</div>

			{#if u.voice}
				<p class="flex items-center gap-2 text-[13px] text-speak">
					<Volume2 class="size-4" />正在 {u.voice.space_name} / {u.voice.channel_name}
				</p>
			{/if}

			<section class="flex flex-wrap items-center gap-3">
				<ToggleGroup.Root
					type="single"
					variant="outline"
					value={u.site_role}
					disabled={lockRole || me.site_role !== 'owner'}
					onValueChange={(v: string) =>
						v && v !== u?.site_role && void patch({ site_role: v }, `已设为${roleName[v]}`)}
				>
					{#if u.site_role === 'owner'}
						<ToggleGroup.Item value="owner" class={toggle}>站长</ToggleGroup.Item>
					{:else}
						<ToggleGroup.Item value="admin" class={toggle}>管理员</ToggleGroup.Item>
						<ToggleGroup.Item value="member" class={toggle}>成员</ToggleGroup.Item>
					{/if}
				</ToggleGroup.Root>
				{#if manage && !lockRole}
					<Button
						variant="ghost"
						class={u.disabled_at ? '' : 'text-danger hover:bg-danger/10 hover:text-danger'}
						onclick={() =>
							patch(
								{ disabled: !u?.disabled_at },
								u?.disabled_at ? '已启用' : '已停用，他的登录和语音已断开'
							)}
					>
						{u.disabled_at ? '启用账号' : '停用账号'}
					</Button>
					<Button
						variant="ghost"
						class="text-danger hover:bg-danger/10 hover:text-danger"
						onclick={remove}
					>
						{confirmDelete ? '再点一次删除' : '删除账号'}
					</Button>
				{/if}
			</section>

			{#if confirmDelete}
				<p class="text-[13px] text-text-2">
					他会立刻下线并断开语音，账号删除后不能恢复；他发过的消息保留。
				</p>
			{/if}

			{#if manage && !self}
				<form class="flex gap-2" onsubmit={resetPassword}>
					<Input
						type="password"
						bind:value={password}
						autocomplete="new-password"
						placeholder="新密码，至少 8 位"
						aria-label="新密码"
						class="h-9 flex-1 bg-bg-2"
					/>
					<Button type="submit" variant="outline" class="h-9" disabled={password.length < 8}>
						重设密码
					</Button>
				</form>
			{/if}

			<section>
				<h3 class={h}>登录设备</h3>
				{#if u.sessions.length}
					<ul class="text-[13px]">
						{#each u.sessions as s (s.id)}
							<li class="flex items-center gap-3 border-b border-line py-1.5 last:border-b-0">
								<span class="min-w-0 flex-1 truncate">{device(s.ua)}</span>
								<span class="text-text-3 tabular-nums">{s.ip}</span>
								<span class="w-24 text-right text-text-3 tabular-nums">{when(s.last_seen_at)}</span>
								{#if manage}
									<button
										class="grid size-7 place-items-center rounded text-text-3 hover:bg-bg-3 hover:text-text-1"
										aria-label="让这个设备下线"
										onclick={() => signOut(s.id)}
									>
										<LogOut class="size-3.5" />
									</button>
								{/if}
							</li>
						{/each}
					</ul>
				{:else}
					<p class="text-[13px] text-text-3">没有登录中的设备</p>
				{/if}
			</section>

			{#if u.channels.length}
				<section>
					<h3 class={h}>建过的频道</h3>
					<ul class="text-[13px]">
						{#each u.channels as c (c.id)}
							<li class="flex items-center gap-2 border-b border-line py-1.5 last:border-b-0">
								{#if c.kind === 'voice'}<Volume2 class="size-3.5 text-text-3" />{:else}<Hash
										class="size-3.5 text-text-3"
									/>{/if}
								<span class="min-w-0 flex-1 truncate">{c.space_name} / {c.name}</span>
								<span class="text-text-3">
									{c.expires_at ? `剩 ${remaining(c.expires_at, Date.now())}` : '永久'}
								</span>
							</li>
						{/each}
					</ul>
				</section>
			{/if}
		{/if}
	</Dialog.Content>
</Dialog.Root>
