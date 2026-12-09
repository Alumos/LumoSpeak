<script lang="ts">
	import AuthCard from '#lib/components/shell/AuthCard.svelte';
	import Field from '#lib/components/shell/Field.svelte';
	import { session } from '#lib/stores/session.svelte.js';
	import { ApiError } from '#lib/api/client.js';

	let token = $state('');
	let username = $state('');
	let displayName = $state('');
	let password = $state('');
	let busy = $state(false);
	let error = $state('');

	async function submit() {
		busy = true;
		error = '';
		try {
			await session.setup({ token, username, display_name: displayName, password });
		} catch (e) {
			error = e instanceof ApiError ? e.message : '出了点问题，稍后再试';
		} finally {
			busy = false;
		}
	}
</script>

<AuthCard title="初始化站点" action="创建站长" {submit} {busy} {error}>
	<Field
		id="token"
		label="初始化令牌"
		bind:value={token}
		autocomplete="off"
		spellcheck="false"
		required
	/>
	<Field
		id="username"
		label="用户名"
		bind:value={username}
		autocomplete="username"
		minlength={3}
		maxlength={20}
		required
	/>
	<Field
		id="display"
		label="显示名"
		bind:value={displayName}
		placeholder={username}
		maxlength={32}
	/>
	<Field
		id="password"
		label="密码"
		type="password"
		bind:value={password}
		autocomplete="new-password"
		minlength={8}
		required
	/>
</AuthCard>
