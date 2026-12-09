<script lang="ts">
	import AuthCard from '#lib/components/shell/AuthCard.svelte';
	import Field from '#lib/components/shell/Field.svelte';
	import { session } from '#lib/stores/session.svelte.js';
	import { ApiError } from '#lib/api/client.js';
	import { resolve } from '$app/paths';

	let username = $state('');
	let password = $state('');
	let busy = $state(false);
	let error = $state('');

	async function submit() {
		busy = true;
		error = '';
		try {
			await session.login({ username, password });
		} catch (e) {
			error = e instanceof ApiError ? e.message : '出了点问题，稍后再试';
		} finally {
			busy = false;
		}
	}
</script>

<AuthCard title="登录" action="登录" {submit} {busy} {error}>
	<Field id="username" label="用户名" bind:value={username} autocomplete="username" required />
	<Field
		id="password"
		label="密码"
		type="password"
		bind:value={password}
		autocomplete="current-password"
		required
	/>
	{#snippet footer()}
		{#if session.registration !== 'closed'}
			<a href={resolve('/register')} class="text-center text-[13px] text-text-3 hover:text-text-1">
				没有账号？注册
			</a>
		{/if}
	{/snippet}
</AuthCard>
