<script lang="ts">
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import AuthCard from '#lib/components/shell/AuthCard.svelte';
	import Field from '#lib/components/shell/Field.svelte';
	import { session } from '#lib/stores/session.svelte.js';
	import { ApiError } from '#lib/api/client.js';

	let invite = $state(page.url.searchParams.get('invite') ?? '');
	let username = $state('');
	let displayName = $state('');
	let password = $state('');
	let busy = $state(false);
	let error = $state('');

	async function submit() {
		busy = true;
		error = '';
		try {
			await session.register({ username, display_name: displayName, password, invite });
		} catch (e) {
			error = e instanceof ApiError ? e.message : '出了点问题，稍后再试';
		} finally {
			busy = false;
		}
	}
</script>

<AuthCard title="注册" action="注册并进入" {submit} {busy} {error}>
	{#if session.registration === 'closed'}
		<p class="text-[13px] text-text-2">站点暂时不开放注册，找站长要账号吧。</p>
	{:else}
		{#if session.registration === 'invite'}
			<Field
				id="invite"
				label="邀请码"
				bind:value={invite}
				autocomplete="off"
				spellcheck="false"
				required
			/>
		{/if}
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
	{/if}
	{#snippet footer()}
		<a href={resolve('/login')} class="text-center text-[13px] text-text-3 hover:text-text-1">
			已有账号，去登录
		</a>
	{/snippet}
</AuthCard>
