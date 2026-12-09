<script lang="ts">
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import Field from '#lib/components/shell/Field.svelte';
	import { api, ApiError } from '#lib/api/client.js';
	import { session } from '#lib/stores/session.svelte.js';

	let {
		open = $bindable(false),
		nickname,
		done
	}: { open?: boolean; nickname: string; done: () => void } = $props();

	let username = $state('');
	let password = $state('');
	let invite = $state('');
	let busy = $state(false);
	let error = $state('');

	async function submit() {
		busy = true;
		error = '';
		try {
			await api('POST', '/guest/upgrade', { username, display_name: nickname, password, invite });
			await session.refresh();
			open = false;
			done();
		} catch (e) {
			error = e instanceof ApiError ? e.message : '出了点问题，稍后再试';
		} finally {
			busy = false;
		}
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-[360px]">
		<Dialog.Header>
			<Dialog.Title>注册并保留</Dialog.Title>
		</Dialog.Header>
		<form
			class="flex flex-col gap-4"
			onsubmit={(e) => {
				e.preventDefault();
				void submit();
			}}
		>
			{#if session.registration === 'invite'}
				<Field id="up-invite" label="邀请码" bind:value={invite} autocomplete="off" required />
			{/if}
			<Field
				id="up-username"
				label="用户名"
				bind:value={username}
				autocomplete="username"
				minlength={3}
				maxlength={20}
				required
			/>
			<Field
				id="up-password"
				label="密码"
				type="password"
				bind:value={password}
				autocomplete="new-password"
				minlength={8}
				required
			/>
			<Button type="submit" class="h-10" disabled={busy}>注册，留在房间里</Button>
			{#if error}<p class="text-[13px] text-danger" role="alert">{error}</p>{/if}
		</form>
	</Dialog.Content>
</Dialog.Root>
