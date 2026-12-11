<script lang="ts">
	import { onDestroy } from 'svelte';
	import { BadgeCheck, LogOut, QrCode, RefreshCw, Smartphone } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import { renderSVG } from 'uqr';
	import { Button } from '#lib/components/ui/button/index.js';
	import { api, ApiError } from '#lib/api/client.js';

	interface Account {
		logged_in: boolean;
		nickname?: string;
		avatar?: string;
		vip: boolean;
	}
	type Phase = 'waiting' | 'scanned' | 'expired';

	let account = $state<Account | null>(null);
	let unavailable = $state('');
	let qr = $state<{ key: string; svg: string } | null>(null);
	let phase = $state<Phase>('waiting');
	let busy = $state(false);
	let timer: ReturnType<typeof setTimeout> | undefined;

	const fail = (e: unknown, fallback: string) =>
		toast.error(e instanceof ApiError ? e.message : fallback);

	async function load() {
		try {
			account = await api<Account>('GET', '/admin/netease');
			unavailable = '';
		} catch (e) {
			unavailable = e instanceof ApiError ? e.message : '加载失败';
		}
	}
	void load();

	function stop() {
		clearTimeout(timer);
		timer = undefined;
	}
	onDestroy(stop);

	async function start() {
		stop();
		busy = true;
		try {
			const r = await api<{ key: string; url: string }>('POST', '/admin/netease/qr');
			qr = { key: r.key, svg: renderSVG(r.url, { border: 2 }) };
			phase = 'waiting';
			poll(r.key);
		} catch (e) {
			fail(e, '没能生成二维码');
		} finally {
			busy = false;
		}
	}

	function poll(key: string) {
		timer = setTimeout(() => void check(key), 2000);
	}

	async function check(key: string) {
		if (qr?.key !== key) return;
		try {
			const r = await api<{ status: Phase | 'confirmed' }>(
				'GET',
				`/admin/netease/qr?key=${encodeURIComponent(key)}`
			);
			if (qr?.key !== key) return;
			if (r.status === 'confirmed') {
				qr = null;
				toast.success('网易云账号已登录');
				await load();
				return;
			}
			phase = r.status;
			if (r.status !== 'expired') poll(key);
		} catch (e) {
			fail(e, '查询扫码状态失败');
			phase = 'expired';
		}
	}

	async function logout() {
		busy = true;
		try {
			await api('DELETE', '/admin/netease');
			toast.success('已退出网易云账号');
			await load();
		} catch (e) {
			fail(e, '没能退出');
		} finally {
			busy = false;
		}
	}
</script>

<h1 class="mb-5 text-lg font-medium">网易云音乐</h1>

{#if unavailable}
	<p class="text-sm text-text-3">{unavailable}</p>
{:else if account}
	<section class="rounded-card bg-glass-2 p-5 ring-1 ring-line">
		{#if qr}
			<div class="flex flex-wrap items-center gap-6">
				<div class="relative size-48 shrink-0 overflow-hidden rounded-xl bg-white p-2">
					<!-- eslint-disable-next-line svelte/no-at-html-tags -- uqr 生成的 SVG，内容只有方块路径 -->
					<div class="size-full [&_svg]:size-full">{@html qr.svg}</div>
					{#if phase !== 'waiting'}
						<div
							class="absolute inset-0 grid place-items-center bg-white/85 text-center text-sm text-neutral-800"
						>
							{#if phase === 'scanned'}
								<span class="flex flex-col items-center gap-2">
									<Smartphone class="size-7 text-music" />在手机上确认登录
								</span>
							{:else}
								<button class="flex flex-col items-center gap-2" onclick={() => void start()}>
									<RefreshCw class="size-7 text-music" />二维码过期了，点击刷新
								</button>
							{/if}
						</div>
					{/if}
				</div>
				<div class="flex min-w-0 flex-col gap-3">
					<p class="text-md">打开网易云音乐 App，扫一扫登录</p>
					<p class="text-sm text-text-3">登录后全站点歌都用这个账号，会员歌曲也能播</p>
					<Button
						variant="ghost"
						class="self-start"
						onclick={() => {
							stop();
							qr = null;
						}}
					>
						取消
					</Button>
				</div>
			</div>
		{:else if account.logged_in}
			<div class="flex items-center gap-4">
				{#if account.avatar}
					<img
						src="{account.avatar}?param=96y96"
						alt=""
						class="size-12 rounded-full object-cover ring-1 ring-line"
						referrerpolicy="no-referrer"
					/>
				{/if}
				<div class="min-w-0 flex-1">
					<p class="flex items-center gap-2 text-md font-medium">
						<span class="truncate">{account.nickname}</span>
						{#if account.vip}
							<span
								class="flex items-center gap-1 rounded-full bg-music/15 px-2 py-0.5 text-2xs text-music"
							>
								<BadgeCheck class="size-3.5" />黑胶 VIP
							</span>
						{/if}
					</p>
					<p class="text-sm text-text-3">全站点歌正在使用这个账号</p>
				</div>
				<Button variant="ghost" disabled={busy} onclick={() => void start()}>
					<QrCode />换账号
				</Button>
				<Button
					variant="ghost"
					class="hover:text-danger"
					disabled={busy}
					onclick={() => void logout()}
				>
					<LogOut />退出
				</Button>
			</div>
		{:else}
			<div class="flex flex-wrap items-center gap-4">
				<div class="min-w-0 flex-1">
					<p class="text-md">未登录</p>
					<p class="text-sm text-text-3">免费歌曲可以直接点；登录会员账号后才能播会员歌曲</p>
				</div>
				<Button disabled={busy} onclick={() => void start()}><QrCode />扫码登录</Button>
			</div>
		{/if}
	</section>
{/if}
