<script lang="ts">
	import { Copy } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import Field from '#lib/components/shell/Field.svelte';
	import { api, ApiError } from '#lib/api/client.js';
	import { formatCode, roomUrl } from '#lib/api/code.js';
	import type { JoinCode } from '#lib/api/types.js';

	// target 为空：开临时房间；否则为常驻语音频道生成访客口令
	let {
		open = $bindable(false),
		target = null
	}: { open?: boolean; target?: { id: string; name: string } | null } = $props();

	let title = $state('');
	let password = $state('');
	let busy = $state(false);
	let error = $state('');
	let result = $state<JoinCode | null>(null);

	$effect(() => {
		if (open) {
			title = '';
			password = '';
			error = '';
			result = null;
		}
	});

	async function create() {
		busy = true;
		error = '';
		try {
			result = target
				? await api<JoinCode>('POST', `/channels/${target.id}/join-codes`, { password })
				: await api<JoinCode>('POST', '/rooms', { title, password });
			await copy();
		} catch (e) {
			error = e instanceof ApiError ? e.message : '出了点问题，稍后再试';
		} finally {
			busy = false;
		}
	}

	async function copy() {
		if (!result) return;
		await navigator.clipboard.writeText(roomUrl(result.code)).catch(() => {});
		toast.success('链接已复制');
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-[400px]">
		<Dialog.Header>
			<Dialog.Title>{target ? `邀请访客进「${target.name}」` : '开一个房间'}</Dialog.Title>
		</Dialog.Header>
		{#if result}
			<div class="flex flex-col items-center gap-2 py-2">
				<span class="font-mono text-3xl tracking-[0.2em]">{formatCode(result.code)}</span>
				<button
					class="flex max-w-full items-center gap-2 rounded-md px-2 py-1 text-[13px] text-text-2 hover:bg-bg-3 hover:text-text-1"
					onclick={copy}
				>
					<span class="truncate">{roomUrl(result.code)}</span>
					<Copy class="size-3.5 shrink-0" />
				</button>
			</div>
			{#if !target}
				<Button
					class="h-10"
					onclick={() => {
						open = false;
						void goto(resolve('/r/[code]', { code: result!.code }));
					}}
				>
					进入房间
				</Button>
			{/if}
		{:else}
			<form
				class="flex flex-col gap-4"
				onsubmit={(e) => {
					e.preventDefault();
					void create();
				}}
			>
				{#if !target}
					<Field id="room-title" label="房间名" bind:value={title} maxlength={32} />
				{/if}
				<Field
					id="room-password"
					label="密码"
					type="password"
					bind:value={password}
					autocomplete="new-password"
					minlength={4}
					maxlength={32}
				/>
				<Button type="submit" class="h-10" disabled={busy}>
					{target ? '生成访客链接' : '创建并复制链接'}
				</Button>
				{#if error}<p class="text-[13px] text-danger" role="alert">{error}</p>{/if}
			</form>
		{/if}
	</Dialog.Content>
</Dialog.Root>
