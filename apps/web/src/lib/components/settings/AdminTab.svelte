<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import Segmented from '#lib/components/shell/Segmented.svelte';
	import { DEFAULT_WALLPAPER } from '#lib/components/shell/Backdrop.svelte';
	import Row from './Row.svelte';
	import LookSlider from './LookSlider.svelte';
	import {
		BLUR_RANGE,
		OPACITY_RANGE,
		applyAppearance,
		site
	} from '#lib/stores/appearance.svelte.js';
	import { when } from '#lib/admin/format.js';
	import { api, ApiError } from '#lib/api/client.js';
	import type { CleanupPreview, SiteLook, SiteSettings, Storage } from '#lib/api/types.js';

	const fail = (e: unknown, msg: string) => toast.error(e instanceof ApiError ? e.message : msg);

	let storage = $state<Storage | null>(null);
	let draft = $state<SiteSettings | null>(null);
	let pending = $state<CleanupPreview | null>(null); // 等待确认的删除量
	let busy = $state(false);

	async function load() {
		try {
			const s = await api<Storage>('GET', '/admin/storage');
			storage = s;
			draft = structuredClone(s.settings);
		} catch (e) {
			fail(e, '设置加载失败');
		}
	}
	void load();

	// 外观项边调边看：草稿值临时当作站点默认值，离开页面时换回已保存的。
	// 背景图地址不跟着输入走（每敲一个字就会请求一次），保存后才换图。
	const lookOf = (v: SiteSettings, saved: SiteSettings): SiteLook => ({
		wallpaper: v.wallpaper,
		wallpaper_url: saved.wallpaper_url,
		glass_blur: v.glass_blur,
		glass_opacity: v.glass_opacity
	});
	$effect(() => {
		if (!draft || !storage) return;
		Object.assign(site, lookOf(draft, storage.settings));
		applyAppearance();
	});
	$effect(() => () => {
		if (!storage) return;
		Object.assign(site, lookOf(storage.settings, storage.settings));
		applyAppearance();
	});

	const dirty = $derived(
		!!storage && !!draft && JSON.stringify(draft) !== JSON.stringify(storage.settings)
	);

	async function save(token?: string) {
		if (!draft) return;
		draft.icp = draft.icp.trim();
		draft.wallpaper_url = draft.wallpaper_url.trim();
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

	type Perm = keyof SiteSettings['guest_default_perms'];
	const perms = $derived(
		draft
			? (Object.entries(draft.guest_default_perms) as [Perm, boolean][])
					.filter(([, on]) => on)
					.map(([k]) => k)
			: []
	);
	const regModes: { value: SiteSettings['registration_mode']; label: string }[] = [
		{ value: 'invite', label: '邀请制' },
		{ value: 'open', label: '开放' },
		{ value: 'closed', label: '关闭' }
	];
	const permOptions: { value: Perm; label: string }[] = [
		{ value: 'speak', label: '说话' },
		{ value: 'chat', label: '聊天' },
		{ value: 'music', label: '点歌' }
	];
	const botModes: { value: SiteSettings['bot_control']; label: string }[] = [
		{ value: 'members', label: '所有成员' },
		{ value: 'admins', label: '仅管理员' }
	];
</script>

{#if storage && draft}
	{@const u = storage.usage}
	<Row label="注册方式">
		<Segmented
			label="注册方式"
			options={regModes}
			value={draft.registration_mode}
			onchange={(v: SiteSettings['registration_mode']) => draft && (draft.registration_mode = v)}
		/>
	</Row>
	<Row label="备案号" hint="显示在登录页底部，留空不显示">
		<Input class="w-56" maxlength={64} placeholder="京ICP备00000000号" bind:value={draft.icp} />
	</Row>
	<Row label="访客默认权限">
		<Segmented
			label="访客默认权限"
			options={permOptions}
			values={perms}
			onvalues={(v: Perm[]) =>
				draft &&
				(draft.guest_default_perms = {
					speak: v.includes('speak'),
					chat: v.includes('chat'),
					music: v.includes('music')
				})}
		/>
	</Row>
	<Row label="谁能点歌">
		<Segmented
			label="谁能点歌"
			options={botModes}
			value={draft.bot_control}
			onchange={(v: SiteSettings['bot_control']) => draft && (draft.bot_control = v)}
		/>
	</Row>

	<h3 class="mt-5 mb-1 text-xs font-medium text-text-3">外观</h3>
	<Row label="房间背景图">
		{#if draft.wallpaper}
			<Input
				type="url"
				class="w-72 max-[639px]:w-44"
				maxlength={512}
				placeholder={DEFAULT_WALLPAPER}
				aria-label="背景图接口"
				bind:value={draft.wallpaper_url}
			/>
		{/if}
		<Switch
			checked={draft.wallpaper}
			onCheckedChange={(v: boolean) => draft && (draft.wallpaper = v)}
			aria-label="房间背景图"
		/>
	</Row>
	<Row label="毛玻璃模糊">
		<LookSlider
			label="毛玻璃模糊"
			value={draft.glass_blur}
			range={BLUR_RANGE}
			unit="px"
			onchange={(v: number) => draft && (draft.glass_blur = v)}
		/>
	</Row>
	<Row label="面板不透明度">
		<LookSlider
			label="面板不透明度"
			value={draft.glass_opacity}
			range={OPACITY_RANGE}
			unit="%"
			onchange={(v: number) => draft && (draft.glass_opacity = v)}
		/>
	</Row>

	<h3 class="mt-5 mb-1 text-xs font-medium text-text-3">存储</h3>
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
		<span class="w-8 text-sm text-text-3">天</span>
	</Row>
	<Row label="聊天图片" hint={`${num(u.images.count)} 张 · ${size(u.images.bytes)} · 0 天为永久`}>
		<Input
			type="number"
			class="w-20 text-right"
			min="0"
			max="365"
			bind:value={draft.image_retention_days}
		/>
		<span class="w-8 text-sm text-text-3">天</span>
	</Row>
	<Row label="图片总量" hint="超出时先删最旧的">
		<Input
			type="number"
			class="w-20 text-right"
			min="100"
			max="51200"
			bind:value={draft.media_quota_mb}
		/>
		<span class="w-8 text-sm text-text-3">MB</span>
	</Row>
	<Row label="单张图片" hint="浏览器上传前压缩到这个大小以内">
		<Input
			type="number"
			class="w-20 text-right"
			min="100"
			max="2048"
			bind:value={draft.image_max_kb}
		/>
		<span class="w-8 text-sm text-text-3">KB</span>
	</Row>
	<Row label="临时频道" hint="成员建的频道多久后自动删除">
		<Input
			type="number"
			class="w-20 text-right"
			min="1"
			max="720"
			bind:value={draft.temp_channel_hours}
		/>
		<span class="w-8 text-sm text-text-3">小时</span>
	</Row>
	<Row label="登录会话" hint={`${num(u.sessions.count)} 个 · 多久不用即过期`}>
		<Input
			type="number"
			class="w-20 text-right"
			min="1"
			max="365"
			bind:value={draft.session_ttl_days}
		/>
		<span class="w-8 text-sm text-text-3">天</span>
	</Row>
	<Row label="音效" hint={`${num(u.sounds.count)} 个 · ${size(u.sounds.bytes)} · 每个社区的上限`}>
		<Input
			type="number"
			class="w-20 text-right"
			min="10"
			max="500"
			bind:value={draft.sound_limit}
		/>
		<span class="w-8 text-sm text-text-3">个</span>
	</Row>
	<Row
		label="数据库备份"
		hint={`${u.backups.count} 份 · ${size(u.backups.bytes)}${u.backups.latest ? ` · 最近 ${when(u.backups.latest)}` : ''} · 0 为关闭`}
	>
		<Input type="number" class="w-20 text-right" min="0" max="60" bind:value={draft.backup_keep} />
		<span class="w-8 text-sm text-text-3">份</span>
	</Row>

	{#if dirty || pending}
		<div
			class={[
				'sticky bottom-0 mt-3 flex items-center gap-3 rounded-card border p-3 text-sm',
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

	<div class="mt-4 flex items-center justify-between text-xs text-text-3">
		<span>
			数据目录 {size(storage.data_bytes)}
			{#if storage.disk_total}
				· 磁盘剩余 {size(storage.disk_free)} / {size(storage.disk_total)}
			{/if}
		</span>
		<Button variant="outline" size="sm" onclick={cleanupNow}>立即清理</Button>
	</div>
{/if}
