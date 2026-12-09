<script lang="ts">
	import { LogOut } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import Row from './Row.svelte';
	import { api, ApiError } from '#lib/api/client.js';
	import type { User } from '#lib/api/types.js';
	import { session } from '#lib/stores/session.svelte.js';

	interface Device {
		id: string;
		ua: string;
		ip: string;
		last_seen_at: number;
		current: boolean;
	}

	const fail = (e: unknown, msg: string) => toast.error(e instanceof ApiError ? e.message : msg);

	let name = $state(session.user?.display_name ?? '');
	let oldPw = $state('');
	let newPw = $state('');
	let devices = $state<Device[]>([]);

	const loadDevices = () =>
		api<Device[]>('GET', '/me/sessions')
			.then((d) => (devices = d))
			.catch((e: unknown) => fail(e, '设备列表加载失败'));
	void loadDevices();

	async function rename(e: SubmitEvent) {
		e.preventDefault();
		try {
			const res = await api<{ user: User }>('PATCH', '/me', { display_name: name });
			session.user = res.user;
			toast.success('显示名已更新');
		} catch (err) {
			fail(err, '没改成');
		}
	}

	async function changePassword(e: SubmitEvent) {
		e.preventDefault();
		try {
			await api('POST', '/me/password', { old_password: oldPw, new_password: newPw });
			oldPw = newPw = '';
			toast.success('密码已修改，其他设备已下线');
			void loadDevices();
		} catch (err) {
			fail(err, '没改成');
		}
	}

	async function kick(d: Device) {
		try {
			await api('DELETE', `/me/sessions/${d.id}`);
			devices = devices.filter((x) => x.id !== d.id);
		} catch (err) {
			fail(err, '没能让它下线');
		}
	}

	// 从 UA 里认出浏览器和系统，够区分设备就行
	function device(ua: string): string {
		const b = /Edg\//.test(ua)
			? 'Edge'
			: /Firefox\//.test(ua)
				? 'Firefox'
				: /Chrome\//.test(ua)
					? 'Chrome'
					: /Safari\//.test(ua)
						? 'Safari'
						: '浏览器';
		const os = /iPhone|iPad/.test(ua)
			? 'iOS'
			: /Android/.test(ua)
				? 'Android'
				: /Mac OS X/.test(ua)
					? 'macOS'
					: /Windows/.test(ua)
						? 'Windows'
						: /Linux/.test(ua)
							? 'Linux'
							: '';
		return os ? `${b} · ${os}` : b;
	}
	const ago = (ms: number) =>
		new Date(ms).toLocaleString('zh-CN', {
			month: 'numeric',
			day: 'numeric',
			hour: '2-digit',
			minute: '2-digit'
		});
</script>

<form class="flex items-center gap-2 border-b border-line py-3" onsubmit={rename}>
	<Input class="flex-1" maxlength={32} bind:value={name} aria-label="显示名" />
	<Button
		type="submit"
		variant="outline"
		disabled={!name.trim() || name.trim() === session.user?.display_name}
	>
		改显示名
	</Button>
</form>

<form class="flex items-center gap-2 border-b border-line py-3" onsubmit={changePassword}>
	<Input
		class="flex-1"
		type="password"
		autocomplete="current-password"
		placeholder="当前密码"
		bind:value={oldPw}
	/>
	<Input
		class="flex-1"
		type="password"
		autocomplete="new-password"
		placeholder="新密码，至少 8 位"
		bind:value={newPw}
	/>
	<Button type="submit" variant="outline" disabled={!oldPw || newPw.length < 8}>改密码</Button>
</form>

<div class="pt-2">
	{#each devices as d (d.id)}
		<Row label={device(d.ua)} hint={`${d.ip} · ${d.current ? '当前设备' : ago(d.last_seen_at)}`}>
			{#if !d.current}
				<Button variant="ghost" size="sm" onclick={() => void kick(d)}><LogOut />下线</Button>
			{/if}
		</Row>
	{/each}
</div>
