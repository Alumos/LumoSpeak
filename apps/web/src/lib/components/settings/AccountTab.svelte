<script lang="ts">
	import { LogOut } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import Row from './Row.svelte';
	import { device, when as ago } from '#lib/admin/format.js';
	import { api, ApiError } from '#lib/api/client.js';

	interface Device {
		id: string;
		ua: string;
		ip: string;
		last_seen_at: number;
		current: boolean;
	}

	const fail = (e: unknown, msg: string) => toast.error(e instanceof ApiError ? e.message : msg);

	let oldPw = $state('');
	let newPw = $state('');
	let devices = $state<Device[]>([]);

	const loadDevices = () =>
		api<Device[]>('GET', '/me/sessions')
			.then((d) => (devices = d))
			.catch((e: unknown) => fail(e, '设备列表加载失败'));
	void loadDevices();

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
</script>

<form
	class="flex items-center gap-2 border-b border-line py-3 max-[639px]:flex-wrap"
	onsubmit={changePassword}
>
	<Input
		class="min-w-0 flex-1 max-[639px]:basis-full"
		type="password"
		autocomplete="current-password"
		placeholder="当前密码"
		bind:value={oldPw}
	/>
	<Input
		class="min-w-0 flex-1 max-[639px]:basis-full"
		type="password"
		autocomplete="new-password"
		placeholder="新密码，至少 8 位"
		bind:value={newPw}
	/>
	<Button
		type="submit"
		variant="outline"
		class="max-[639px]:ml-auto"
		disabled={!oldPw || newPw.length < 8}
	>
		改密码
	</Button>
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
