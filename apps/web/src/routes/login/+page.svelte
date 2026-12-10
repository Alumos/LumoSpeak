<script lang="ts">
	import { slide } from 'svelte/transition';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import BrandMark from '#lib/components/shell/BrandMark.svelte';
	import Field from '#lib/components/shell/Field.svelte';
	import { session } from '#lib/stores/session.svelte.js';
	import { ApiError } from '#lib/api/client.js';
	import { resolve } from '$app/paths';
	import { goto } from '$app/navigation';
	import { normalizeCode } from '#lib/api/code.js';

	let username = $state('');
	let password = $state('');
	let busy = $state(false);
	let error = $state('');

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		try {
			await session.login({ username, password });
		} catch (err) {
			error = err instanceof ApiError ? err.message : '出了点问题，稍后再试';
		} finally {
			busy = false;
		}
	}

	let guest = $state(false);
	let code = $state('');
	let codeError = $state('');
	function enter(e: SubmitEvent) {
		e.preventDefault();
		const c = normalizeCode(code);
		if (c.length !== 6) {
			codeError = '口令是 6 位';
			return;
		}
		void goto(resolve('/r/[code]', { code: c }));
	}
</script>

<main class="flex min-h-full flex-col items-center bg-bg-0 px-4">
	<div class="flex w-full max-w-[340px] flex-1 flex-col justify-center gap-8 py-12">
		<header class="flex flex-col items-center gap-4">
			<BrandMark />
			<h1 class="text-[20px] font-medium tracking-tight">LumoSpeak</h1>
		</header>

		<form class="flex flex-col gap-4 rounded-card border border-line bg-bg-1 p-6" onsubmit={submit}>
			<Field id="username" label="用户名" bind:value={username} autocomplete="username" required />
			<Field
				id="password"
				label="密码"
				type="password"
				bind:value={password}
				autocomplete="current-password"
				required
			/>
			<Button type="submit" class="mt-1 h-10" disabled={busy}>登录</Button>
			{#if error}<p class="text-[13px] text-danger" role="alert">{error}</p>{/if}
		</form>

		<div class="flex flex-col items-center gap-3 text-[13px] text-text-3">
			<div class="flex items-center gap-4">
				{#if session.registration !== 'closed'}
					<a href={resolve('/register')} class="hover:text-text-1">注册账号</a>
				{/if}
				<button class="hover:text-text-1" aria-expanded={guest} onclick={() => (guest = !guest)}>
					有访客口令？
				</button>
			</div>
			{#if guest}
				<form
					class="flex w-full flex-col gap-2"
					onsubmit={enter}
					transition:slide={{ duration: 150 }}
				>
					<div class="flex gap-2">
						<Input
							bind:value={code}
							aria-label="访客口令"
							autocomplete="off"
							spellcheck="false"
							placeholder="K7Q-2MX"
							class="h-10 flex-1 bg-bg-1 text-center font-mono tracking-[0.2em] uppercase"
						/>
						<Button type="submit" variant="outline" class="h-10">进入</Button>
					</div>
					{#if codeError}<p class="text-danger" role="alert">{codeError}</p>{/if}
				</form>
			{/if}
		</div>
	</div>
	{#if session.icp}
		<a
			href="https://beian.miit.gov.cn/"
			target="_blank"
			rel="noopener noreferrer"
			class="pb-4 text-[12px] text-text-3 hover:text-text-2"
		>
			{session.icp}
		</a>
	{/if}
</main>
