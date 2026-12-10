<script lang="ts">
	import AuthCard from '#lib/components/shell/AuthCard.svelte';
	import Field from '#lib/components/shell/Field.svelte';
	import { session } from '#lib/stores/session.svelte.js';
	import { ApiError } from '#lib/api/client.js';
	import { resolve } from '$app/paths';
	import { goto } from '$app/navigation';
	import { normalizeCode } from '#lib/api/code.js';

	let roomCode = $state('');
	let roomError = $state('');
	function joinRoom() {
		const code = normalizeCode(roomCode);
		if (code.length !== 6) {
			roomError = '房间号是 6 位';
			return;
		}
		void goto(resolve('/r/[code]', { code }));
	}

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

<main
	class="relative flex min-h-full flex-wrap content-center items-start justify-center gap-4 bg-bg-0 p-4 pb-12"
>
	<AuthCard title="加入房间" action="下一步" submit={joinRoom} error={roomError} standalone={false}>
		<Field
			id="room-code"
			label="房间号"
			bind:value={roomCode}
			autocomplete="off"
			spellcheck="false"
			placeholder="K7Q-2MX"
			required
		/>
	</AuthCard>
	<AuthCard title="登录" action="登录" {submit} {busy} {error} standalone={false}>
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
				<a
					href={resolve('/register')}
					class="text-center text-[13px] text-text-3 hover:text-text-1"
				>
					没有账号？注册
				</a>
			{/if}
		{/snippet}
	</AuthCard>
	{#if session.icp}
		<a
			href="https://beian.miit.gov.cn/"
			target="_blank"
			rel="noopener noreferrer"
			class="absolute inset-x-0 bottom-4 text-center text-[12px] text-text-3 hover:text-text-2"
		>
			{session.icp}
		</a>
	{/if}
</main>
