<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import * as ToggleGroup from '#lib/components/ui/toggle-group/index.js';
	import Row from './Row.svelte';
	import { api, ApiError } from '#lib/api/client.js';
	import type { AuditEntry, CleanupPreview, SiteSettings, Storage } from '#lib/api/types.js';

	const fail = (e: unknown, msg: string) => toast.error(e instanceof ApiError ? e.message : msg);

	let storage = $state<Storage | null>(null);
	let audit = $state<AuditEntry[]>([]);
	let draft = $state<SiteSettings | null>(null);
	let pending = $state<CleanupPreview | null>(null); // 等待确认的删除量
	let busy = $state(false);

	async function load() {
		try {
			const [s, a] = await Promise.all([
				api<Storage>('GET', '/admin/storage'),
				api<AuditEntry[]>('GET', '/admin/settings/audit')
			]);
			storage = s;
			audit = a;
			draft = structuredClone(s.settings);
		} catch (e) {
			fail(e, '设置加载失败');
		}
	}
	void load();

	const dirty = $derived(
		!!storage && !!draft && JSON.stringify(draft) !== JSON.stringify(storage.settings)
	);

	async function save(token?: string) {
		if (!draft) return;
		draft.icp = draft.icp.trim();
		busy = true;
		try {
			if (!token) {
				const p = await api<CleanupPreview>('POST', '/admin/storage/preview', { settings: draft });
				if (p.confirm_token) {
					pending = p;
					return;
				}
			}
			await api('PATCH', '/admin/settings', { settings: draft, confirm_token: token });
			pending = null;
			toast.success('已保存');
			await load();
		} catch (e) {
			fail(e, '没保存成功');
		} finally {
			busy = false;
		}
	}

	async function cleanupNow() {
		try {
			const c = await api<{ messages: number; sessions: number; invites: number; backups: number }>(
				'POST',
				'/admin/storage/cleanup'
			);
			const n = c.messages + c.sessions + c.invites + c.backups;
			toast.success(n ? `清理了 ${n} 项过期数据` : '没有需要清理的数据');
			await load();
		} catch (e) {
			fail(e, '清理失败');
		}
	}

	function size(n = 0): string {
		const u = ['B', 'KB', 'MB', 'GB', 'TB'];
		let i = 0;
		while (n >= 1024 && i < u.length - 1) {
			n /= 1024;
			i++;
		}
		return `${i ? n.toFixed(1) : n} ${u[i]}`;
	}
	const num = (n: number) => n.toLocaleString('zh-CN');

	const pendingText = $derived.by(() => {
		const p = pending;
		if (!p) return '';
		const parts = [];
		if (p.messages) parts.push(`${num(p.messages)} 条消息（约 ${size(p.message_bytes)}）`);
		if (p.images) parts.push(`${num(p.images)} 张图片（${size(p.image_bytes)}）`);
		if (p.sessions) parts.push(`${num(p.sessions)} 个登录会话`);
		if (p.backups) parts.push(`${num(p.backups)} 份备份（${size(p.backup_bytes)}）`);
		return `将删除 ${parts.join('、')}`;
	});

	const LABELS: Record<string, string> = {
		registration_mode: '注册方式',
		anon_temp_rooms: '匿名开房间',
		guest_default_perms: '访客默认权限',
		message_retention_days: '消息保留天数',
		temp_room_idle_minutes: '临时房间空闲分钟',
		session_ttl_days: '会话有效天数',
		backup_keep: '备份份数',
		sound_limit: '音效上限',
		bot_control: '点歌权限',
		image_retention_days: '图片保留天数',
		media_quota_mb: '图片总量上限',
		image_max_kb: '单张图片上限',
		icp: '备案号'
	};
	const VALUES: Record<string, string> = {
		invite: '邀请制',
		open: '开放',
		closed: '关闭',
		members: '所有成员',
		admins: '仅管理员',
		true: '开',
		false: '关'
	};
	const show = (v: string) => {
		if (v in VALUES) return VALUES[v];
		if (v.startsWith('{')) {
			const p = JSON.parse(v) as { speak: boolean; chat: boolean; music?: boolean };
			return (
				[p.speak && '说话', p.chat && '聊天', p.music && '点歌'].filter(Boolean).join('、') || '无'
			);
		}
		return v;
	};
	const when = (ms: number) =>
		new Date(ms).toLocaleString('zh-CN', {
			month: 'numeric',
			day: 'numeric',
			hour: '2-digit',
			minute: '2-digit'
		});

	const perms = $derived(
		draft
			? Object.entries(draft.guest_default_perms)
					.filter(([, on]) => on)
					.map(([k]) => k)
			: []
	);
</script>

{#if storage && draft}
	{@const u = storage.usage}
	<Row label="注册方式">
		<ToggleGroup.Root
			type="single"
			variant="outline"
			value={draft.registration_mode}
			onValueChange={(v: string) =>
				v && draft && (draft.registration_mode = v as SiteSettings['registration_mode'])}
		>
			<ToggleGroup.Item
				value="invite"
				class="px-3 data-[state=on]:bg-brand/20 data-[state=on]:text-text-1"
			>
				邀请制
			</ToggleGroup.Item>
			<ToggleGroup.Item
				value="open"
				class="px-3 data-[state=on]:bg-brand/20 data-[state=on]:text-text-1"
			>
				开放
			</ToggleGroup.Item>
			<ToggleGroup.Item
				value="closed"
				class="px-3 data-[state=on]:bg-brand/20 data-[state=on]:text-text-1"
			>
				关闭
			</ToggleGroup.Item>
		</ToggleGroup.Root>
	</Row>
	<Row label="备案号" hint="显示在登录页底部，留空不显示">
		<Input class="w-56" maxlength={64} placeholder="京ICP备00000000号" bind:value={draft.icp} />
	</Row>
	<Row label="允许未登录的人开房间" hint="每个 IP 每小时 3 次，最长 24 小时">
		<Switch bind:checked={draft.anon_temp_rooms} />
	</Row>
	<Row label="访客默认权限">
		<ToggleGroup.Root
			type="multiple"
			variant="outline"
			value={perms}
			onValueChange={(v: string[]) =>
				draft &&
				(draft.guest_default_perms = {
					speak: v.includes('speak'),
					chat: v.includes('chat'),
					music: v.includes('music')
				})}
		>
			<ToggleGroup.Item
				value="speak"
				class="px-3 data-[state=on]:bg-brand/20 data-[state=on]:text-text-1"
			>
				说话
			</ToggleGroup.Item>
			<ToggleGroup.Item
				value="chat"
				class="px-3 data-[state=on]:bg-brand/20 data-[state=on]:text-text-1"
			>
				聊天
			</ToggleGroup.Item>
			<ToggleGroup.Item
				value="music"
				class="px-3 data-[state=on]:bg-brand/20 data-[state=on]:text-text-1"
			>
				点歌
			</ToggleGroup.Item>
		</ToggleGroup.Root>
	</Row>
	<Row label="谁能点歌">
		<ToggleGroup.Root
			type="single"
			variant="outline"
			value={draft.bot_control}
			onValueChange={(v: string) =>
				draft && (v === 'members' || v === 'admins') && (draft.bot_control = v)}
		>
			<ToggleGroup.Item
				value="members"
				class="px-3 data-[state=on]:bg-brand/20 data-[state=on]:text-text-1"
			>
				所有成员
			</ToggleGroup.Item>
			<ToggleGroup.Item
				value="admins"
				class="px-3 data-[state=on]:bg-brand/20 data-[state=on]:text-text-1"
			>
				仅管理员
			</ToggleGroup.Item>
		</ToggleGroup.Root>
	</Row>

	<h3 class="mt-5 mb-1 text-[12px] font-medium text-text-3">存储</h3>
	<Row
		label="文字消息"
		hint={`${num(u.messages.count)} 条 · ${size(u.messages.bytes)} · 0 天为永久`}
	>
		<Input
			type="number"
			class="w-20 text-right"
			min="0"
			max="3650"
			bind:value={draft.message_retention_days}
		/>
		<span class="w-8 text-[13px] text-text-3">天</span>
	</Row>
	<Row label="聊天图片" hint={`${num(u.images.count)} 张 · ${size(u.images.bytes)} · 0 天为永久`}>
		<Input
			type="number"
			class="w-20 text-right"
			min="0"
			max="365"
			bind:value={draft.image_retention_days}
		/>
		<span class="w-8 text-[13px] text-text-3">天</span>
	</Row>
	<Row label="图片总量" hint="超出时先删最旧的">
		<Input
			type="number"
			class="w-20 text-right"
			min="100"
			max="51200"
			bind:value={draft.media_quota_mb}
		/>
		<span class="w-8 text-[13px] text-text-3">MB</span>
	</Row>
	<Row label="单张图片" hint="浏览器上传前压缩到这个大小以内">
		<Input
			type="number"
			class="w-20 text-right"
			min="100"
			max="2048"
			bind:value={draft.image_max_kb}
		/>
		<span class="w-8 text-[13px] text-text-3">KB</span>
	</Row>
	<Row label="临时房间" hint="所有人离开后多久销毁">
		<Input
			type="number"
			class="w-20 text-right"
			min="5"
			max="1440"
			bind:value={draft.temp_room_idle_minutes}
		/>
		<span class="w-8 text-[13px] text-text-3">分钟</span>
	</Row>
	<Row label="登录会话" hint={`${num(u.sessions.count)} 个 · 多久不用即过期`}>
		<Input
			type="number"
			class="w-20 text-right"
			min="1"
			max="365"
			bind:value={draft.session_ttl_days}
		/>
		<span class="w-8 text-[13px] text-text-3">天</span>
	</Row>
	<Row label="音效" hint={`${num(u.sounds.count)} 个 · ${size(u.sounds.bytes)} · 每个社区的上限`}>
		<Input
			type="number"
			class="w-20 text-right"
			min="10"
			max="500"
			bind:value={draft.sound_limit}
		/>
		<span class="w-8 text-[13px] text-text-3">个</span>
	</Row>
	<Row
		label="数据库备份"
		hint={`${u.backups.count} 份 · ${size(u.backups.bytes)}${u.backups.latest ? ` · 最近 ${when(u.backups.latest)}` : ''} · 0 为关闭`}
	>
		<Input type="number" class="w-20 text-right" min="0" max="60" bind:value={draft.backup_keep} />
		<span class="w-8 text-[13px] text-text-3">份</span>
	</Row>

	{#if dirty || pending}
		<div
			class={[
				'sticky bottom-0 mt-3 flex items-center gap-3 rounded-card border p-3 text-[13px]',
				pending ? 'border-danger/40 bg-danger/10' : 'border-line bg-bg-2'
			]}
		>
			<span class="flex-1">{pending ? pendingText : '有未保存的修改'}</span>
			{#if pending}
				<Button variant="ghost" size="sm" onclick={() => (pending = null)}>取消</Button>
				<Button
					variant="destructive"
					size="sm"
					disabled={busy}
					onclick={() => void save(pending?.confirm_token)}
				>
					确认删除并保存
				</Button>
			{:else}
				<Button
					variant="ghost"
					size="sm"
					onclick={() => storage && (draft = structuredClone(storage.settings))}
				>
					还原
				</Button>
				<Button size="sm" disabled={busy} onclick={() => void save()}>保存</Button>
			{/if}
		</div>
	{/if}

	<div class="mt-4 flex items-center justify-between text-[12px] text-text-3">
		<span>
			数据目录 {size(storage.data_bytes)}
			{#if storage.disk_total}
				· 磁盘剩余 {size(storage.disk_free)} / {size(storage.disk_total)}
			{/if}
		</span>
		<Button variant="outline" size="sm" onclick={cleanupNow}>立即清理</Button>
	</div>

	{#if audit.length}
		<h3 class="mt-5 mb-1 text-[12px] font-medium text-text-3">修改记录</h3>
		<ul class="text-[12px] text-text-2">
			{#each audit as a (a.id)}
				<li class="flex gap-3 border-b border-line py-1.5 last:border-b-0">
					<span class="w-24 shrink-0 text-text-3 tabular-nums">{when(a.changed_at)}</span>
					<span class="w-16 shrink-0 truncate">{a.by || '—'}</span>
					<span class="min-w-0 flex-1 truncate">
						{LABELS[a.key] ?? a.key}：{show(a.old)} → {show(a.new)}
					</span>
				</li>
			{/each}
		</ul>
	{/if}
{/if}
