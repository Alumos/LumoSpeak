<script lang="ts">
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as ToggleGroup from '#lib/components/ui/toggle-group/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import Field from '#lib/components/shell/Field.svelte';
	import { api, ApiError } from '#lib/api/client.js';
	import type { Channel } from '#lib/api/types.js';
	import { spaces } from '#lib/stores/spaces.svelte.js';

	// channel 为空：在当前房间新建一个 kind 频道；否则编辑它
	let {
		open = $bindable(false),
		kind = 'text',
		channel = null,
		admin = false,
		spaceId = null,
		onSaved
	}: {
		open?: boolean;
		kind?: Channel['kind'];
		channel?: Channel | null;
		admin?: boolean;
		spaceId?: string | null; // 新建时放在哪个房间，默认当前房间
		onSaved?: () => Promise<void>;
	} = $props();

	const saved = () => (onSaved ? onSaved() : spaces.refreshChannels());

	// 时效选项：小时数；'keep' 表示编辑时不改
	const lifetimes = [
		{ v: '0', label: '永久' },
		{ v: '24', label: '1 天' },
		{ v: '168', label: '7 天' },
		{ v: '720', label: '30 天' }
	];

	let name = $state('');
	let hours = $state('0');
	let limit = $state('0');
	let hd = $state(false);
	let busy = $state(false);
	let error = $state('');
	let confirmDelete = $state(false);
	const k = $derived(channel?.kind ?? kind);

	$effect(() => {
		if (!open) return;
		name = channel?.name ?? '';
		hours = channel ? 'keep' : '0';
		limit = String(channel?.user_limit ?? 0);
		hd = channel?.voice_quality === 'hd';
		error = '';
		confirmDelete = false;
	});

	async function save() {
		busy = true;
		error = '';
		const body: Record<string, unknown> = { name };
		if (admin) {
			if (hours !== 'keep') body.hours = Number(hours);
			if (k === 'voice') {
				body.user_limit = Math.max(0, Math.min(99, Math.trunc(Number(limit) || 0)));
				body.voice_quality = hd ? 'hd' : 'standard';
			}
		}
		try {
			if (channel) await api('PATCH', `/channels/${channel.id}`, body);
			else
				await api('POST', `/spaces/${spaceId ?? spaces.currentId}/channels`, { kind: k, ...body });
			await saved();
			open = false;
		} catch (e) {
			error = e instanceof ApiError ? e.message : '出了点问题，稍后再试';
		} finally {
			busy = false;
		}
	}

	async function remove() {
		if (!channel) return;
		if (!confirmDelete) {
			confirmDelete = true;
			return;
		}
		busy = true;
		try {
			await api('DELETE', `/channels/${channel.id}`);
			await saved();
			open = false;
		} catch (e) {
			error = e instanceof ApiError ? e.message : '没删掉，稍后再试';
		} finally {
			busy = false;
		}
	}

	const toggle = 'px-3 data-[state=on]:bg-brand/20 data-[state=on]:text-text-1';
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-[400px]">
		<Dialog.Header>
			<Dialog.Title>
				{channel ? '编辑频道' : k === 'voice' ? '新建语音频道' : '新建文字频道'}
			</Dialog.Title>
			{#if !admin && !channel}
				<Dialog.Description>临时频道，到时间会自动删除</Dialog.Description>
			{/if}
		</Dialog.Header>
		<form
			class="flex flex-col gap-5"
			onsubmit={(e) => {
				e.preventDefault();
				void save();
			}}
		>
			<Field id="channel-name" label="名称" bind:value={name} maxlength={32} required />
			{#if admin}
				<div class="flex flex-col gap-1.5">
					<Label class="text-[13px] font-normal text-text-2">保留</Label>
					<ToggleGroup.Root
						type="single"
						variant="outline"
						value={hours}
						onValueChange={(v: string) => v && (hours = v)}
						class="w-full"
					>
						{#if channel}
							<ToggleGroup.Item value="keep" class={toggle}>不变</ToggleGroup.Item>
						{/if}
						{#each lifetimes as l (l.v)}
							<ToggleGroup.Item value={l.v} class={toggle}>{l.label}</ToggleGroup.Item>
						{/each}
					</ToggleGroup.Root>
				</div>
				{#if k === 'voice'}
					<div class="grid grid-cols-2 gap-3">
						<div class="flex flex-col gap-1.5">
							<Label for="channel-limit" class="text-[13px] font-normal text-text-2">
								人数上限
							</Label>
							<Input
								id="channel-limit"
								type="number"
								min="0"
								max="99"
								bind:value={limit}
								class="h-10 bg-bg-2"
							/>
						</div>
						<div class="flex flex-col gap-1.5">
							<Label class="text-[13px] font-normal text-text-2">音质</Label>
							<ToggleGroup.Root
								type="single"
								variant="outline"
								value={hd ? 'hd' : 'standard'}
								onValueChange={(v: string) => v && (hd = v === 'hd')}
								class="w-full"
							>
								<ToggleGroup.Item value="standard" class={toggle}>标准</ToggleGroup.Item>
								<ToggleGroup.Item value="hd" class={toggle}>高清</ToggleGroup.Item>
							</ToggleGroup.Root>
						</div>
					</div>
				{/if}
			{/if}
			<div class="flex items-center gap-2">
				{#if channel}
					<Button
						type="button"
						variant="ghost"
						class="text-danger hover:bg-danger/10 hover:text-danger"
						disabled={busy}
						onclick={remove}
					>
						{confirmDelete ? '再点一次删除' : '删除频道'}
					</Button>
				{/if}
				<Button type="submit" class="ml-auto h-10 px-6" disabled={busy}>
					{channel ? '保存' : '创建'}
				</Button>
			</div>
			{#if error}<p class="text-[13px] text-danger" role="alert">{error}</p>{/if}
		</form>
	</Dialog.Content>
</Dialog.Root>
