<script lang="ts">
	import { toast } from 'svelte-sonner';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import Field from '#lib/components/shell/Field.svelte';
	import IconPicker from './IconPicker.svelte';
	import { api, ApiError } from '#lib/api/client.js';
	import type { User } from '#lib/api/types.js';
	import { session } from '#lib/stores/session.svelte.js';

	let { open = $bindable(false) }: { open?: boolean } = $props();

	let name = $state('');
	let busy = $state(false);
	let error = $state('');
	const me = $derived(session.user!);

	$effect(() => {
		if (open) {
			name = session.user?.display_name ?? '';
			error = '';
		}
	});

	const fail = (e: unknown, msg: string) => toast.error(e instanceof ApiError ? e.message : msg);

	async function setAvatar(b: Blob | null) {
		try {
			const url = b
				? (await api<{ avatar_url: string }>('PUT', '/me/avatar', b)).avatar_url
				: (await api('DELETE', '/me/avatar'), '');
			if (session.user) session.user.avatar_url = url;
		} catch (e) {
			fail(e, '头像没换成');
		}
	}

	async function save() {
		busy = true;
		error = '';
		try {
			const res = await api<{ user: User }>('PATCH', '/me', { display_name: name });
			session.user = res.user;
			open = false;
		} catch (e) {
			error = e instanceof ApiError ? e.message : '没改成';
		} finally {
			busy = false;
		}
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-[340px]">
		<Dialog.Header class="sr-only">
			<Dialog.Title>个人资料</Dialog.Title>
		</Dialog.Header>
		<form
			class="flex flex-col gap-5 pt-2"
			onsubmit={(e) => {
				e.preventDefault();
				void save();
			}}
		>
			<IconPicker
				name={name || me.username}
				src={me.avatar_url}
				onPick={(b: Blob) => void setAvatar(b)}
				onClear={() => void setAvatar(null)}
			/>
			<p class="-mt-3 text-center text-[13px] text-text-3">@{me.username}</p>
			<Field id="profile-name" label="显示名" bind:value={name} maxlength={32} required />
			<Button type="submit" class="h-10" disabled={busy}>保存</Button>
			{#if error}<p class="text-[13px] text-danger" role="alert">{error}</p>{/if}
		</form>
	</Dialog.Content>
</Dialog.Root>
