<script lang="ts">
	// 登录 / 注册 / 访客口令 三合一。切换不重新挂载页面，只用浅路由同步 /login 与 /register。
	import { untrack } from 'svelte';
	import { fly } from 'svelte/transition';
	import { goto, replaceState } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { Input } from '#lib/components/ui/input/index.js';
	import AuthShell from './AuthShell.svelte';
	import AuthCard from './AuthCard.svelte';
	import Field from './Field.svelte';
	import Segmented from './Segmented.svelte';
	import { session } from '#lib/stores/session.svelte.js';
	import { ApiError } from '#lib/api/client.js';
	import { normalizeCode } from '#lib/api/code.js';

	type Tab = 'login' | 'register' | 'guest';
	let { initial }: { initial: Exclude<Tab, 'guest'> } = $props();

	const tabs = $derived<{ value: Tab; label: string }[]>([
		{ value: 'login', label: '登录' },
		...(session.registration === 'closed' ? [] : [{ value: 'register' as const, label: '注册' }]),
		{ value: 'guest', label: '访客口令' }
	]);
	let tab = $state<Tab>(
		untrack(() => (initial === 'register' && session.registration === 'closed' ? 'login' : initial))
	);
	let dir = $state(0); // 切换方向：内容从哪边滑进来

	let username = $state('');
	let password = $state('');
	let displayName = $state('');
	let invite = $state(page.url.searchParams.get('invite') ?? '');
	let code = $state('');
	let busy = $state(false);
	let error = $state('');

	const action = $derived({ login: '登录', register: '注册并进入', guest: '进入房间' }[tab]);

	function go(t: Tab) {
		const order = tabs.map((x) => x.value);
		dir = Math.sign(order.indexOf(t) - order.indexOf(tab));
		tab = t;
		error = '';
		if (t === 'login') void replaceState(resolve('/login'), {});
		else if (t === 'register') void replaceState(resolve('/register'), {});
	}

	async function submit() {
		if (tab === 'guest') return enterCode();
		busy = true;
		error = '';
		try {
			if (tab === 'login') await session.login({ username, password });
			else await session.register({ username, display_name: displayName, password, invite });
		} catch (e) {
			error = e instanceof ApiError ? e.message : '出了点问题，稍后再试';
		} finally {
			busy = false;
		}
	}

	// 口令边输边排成 K7Q-2MX，满 6 位直接进
	function typeCode(e: Event & { currentTarget: HTMLInputElement }) {
		const n = normalizeCode(e.currentTarget.value).slice(0, 6);
		code = n.length > 3 ? `${n.slice(0, 3)}-${n.slice(3)}` : n;
		e.currentTarget.value = code;
		error = '';
		if (n.length === 6) enterCode();
	}

	function enterCode() {
		const c = normalizeCode(code);
		if (c.length !== 6) {
			error = '口令是 6 位';
			return;
		}
		busy = true;
		void goto(resolve('/r/[code]', { code: c }));
	}

	// 切到哪一页就把光标放进第一个输入框（触屏上不抢键盘）
	const focusFirst = (el: HTMLElement) => {
		if (matchMedia('(pointer: fine)').matches) el.querySelector('input')?.focus();
	};
</script>

{#snippet meter()}
	<div class="h-1 overflow-hidden rounded-full bg-bg-3" aria-hidden="true">
		<div
			class="h-full rounded-full transition-[width,background-color] duration-300"
			style:width="{Math.min(password.length / 8, 1) * 100}%"
			style:background-color={password.length >= 8 ? 'var(--speak)' : 'var(--brand)'}
		></div>
	</div>
{/snippet}

<AuthShell>
	<AuthCard standalone={false} {action} {submit} {busy} {error}>
		<Segmented class="w-full" label="登录方式" options={tabs} value={tab} onchange={go} />
		{#key tab}
			<div
				class="flex flex-col gap-4"
				in:fly={{ x: dir * 24, duration: 280, opacity: 0 }}
				{@attach focusFirst}
			>
				{#if tab === 'login'}
					<Field
						id="username"
						label="用户名"
						bind:value={username}
						autocomplete="username"
						required
					/>
					<Field
						id="password"
						label="密码"
						type="password"
						bind:value={password}
						autocomplete="current-password"
						required
					/>
				{:else if tab === 'register'}
					{#if session.registration === 'invite'}
						<Field
							id="invite"
							label="邀请码"
							bind:value={invite}
							autocomplete="off"
							spellcheck="false"
							class="font-mono tracking-widest uppercase"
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
						below={meter}
					/>
				{:else}
					<Input
						value={code}
						oninput={typeCode}
						aria-label="访客口令"
						autocomplete="off"
						spellcheck="false"
						placeholder="K7Q-2MX"
						class="h-16 rounded-card bg-bg-0/40 text-center font-mono text-3xl tracking-[0.3em] uppercase placeholder:text-text-3/50 md:text-3xl"
					/>
				{/if}
			</div>
		{/key}
	</AuthCard>
</AuthShell>
