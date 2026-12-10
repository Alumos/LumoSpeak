<script lang="ts">
	import { toast } from 'svelte-sonner';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import Field from '#lib/components/shell/Field.svelte';
	import IconPicker from './IconPicker.svelte';
	import { api, ApiError } from '#lib/api/client.js';
	import type { Space } from '#lib/api/types.js';
	import { spaces } from '#lib/stores/spaces.svelte.js';

	// space 为空：新建房间；否则编辑它。onSaved 默认刷新主界面的房间列表
	let {
		open = $bindable(false),
		space = null,
		onSaved
	}: {
		open?: boolean;
		space?: Space | null;
		onSaved?: (id: string | null) => Promise<void>;
	} = $props();

	async function saved(id: string | null) {
		if (onSaved) return onSaved(id);
		await spaces.refreshList();
		if (id && !space) await spaces.select(id);
	}

	let name = $state('');
	let icon = $state(''); // 预览地址
	let blob: Blob | null = null; // 待上传的新图
	let clear = false; // 待移除旧图
	let busy = $state(false);
	let error = $state('');
	let confirmDelete = $state(false);

	$effect(() => {
		if (!open) return;
		name = space?.name ?? '';
		icon = space?.icon ?? '';
		blob = null;
		clear = false;
		error = '';
		confirmDelete = false;
	});

	const fail = (e: unknown) => (error = e instanceof ApiError ? e.message : '出了点问题，稍后再试');

	async function save() {
		busy = true;
		error = '';
		try {
			let id = space?.id;
			if (id) await api('PATCH', `/spaces/${id}`, { name });
			else id = (await api<Space>('POST', '/spaces', { name })).id;
			if (blob) await api('PUT', `/spaces/${id}/icon`, blob);
			else if (clear && space?.icon) await api('DELETE', `/spaces/${id}/icon`);
			await saved(id);
			open = false;
		} catch (e) {
			fail(e);
		} finally {
			busy = false;
		}
	}

	async function remove() {
		if (!space) return;
		if (!confirmDelete) {
			confirmDelete = true;
			return;
		}
		busy = true;
		try {
			await api('DELETE', `/spaces/${space.id}`);
			await saved(null);
			toast.success(`已删除「${space.name}」`);
			open = false;
		} catch (e) {
			fail(e);
		} finally {
			busy = false;
		}
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-[380px]">
		<Dialog.Header>
			<Dialog.Title>{space ? '编辑房间' : '新建房间'}</Dialog.Title>
		</Dialog.Header>
		<form
			class="flex flex-col gap-5"
			onsubmit={(e) => {
				e.preventDefault();
				void save();
			}}
		>
			<IconPicker
				name={name || '房'}
				src={icon}
				class="rounded-[22px]"
				onPick={(b: Blob) => {
					blob = b;
					clear = false;
					icon = URL.createObjectURL(b);
				}}
				onClear={() => {
					blob = null;
					clear = true;
					icon = '';
				}}
			/>
			<Field id="space-name" label="房间名" bind:value={name} maxlength={24} required />
			<div class="flex items-center gap-2">
				{#if space}
					<Button
						type="button"
						variant="ghost"
						class="text-danger hover:bg-danger/10 hover:text-danger"
						disabled={busy}
						onclick={remove}
					>
						{confirmDelete ? '再点一次删除' : '删除房间'}
					</Button>
				{/if}
				<Button type="submit" class="ml-auto h-10 px-6" disabled={busy}>
					{space ? '保存' : '创建'}
				</Button>
			</div>
			{#if confirmDelete}
				<p class="text-[13px] text-text-2">
					房间里的频道和聊天记录会一起删除，语音里的人会被断开。
				</p>
			{/if}
			{#if error}<p class="text-[13px] text-danger" role="alert">{error}</p>{/if}
		</form>
	</Dialog.Content>
</Dialog.Root>
