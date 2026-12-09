<script lang="ts">
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Tabs from '#lib/components/ui/tabs/index.js';
	import DeviceCheck from '#lib/components/voice/DeviceCheck.svelte';
	import AccountTab from './AccountTab.svelte';
	import AdminTab from './AdminTab.svelte';
	import AppearanceTab from './AppearanceTab.svelte';
	import KeysTab from './KeysTab.svelte';
	import { session } from '#lib/stores/session.svelte.js';

	// account：显示账号页（成员）；房间页的访客只有前三页
	let { open = $bindable(false), account = true }: { open?: boolean; account?: boolean } = $props();

	const user = $derived(account ? session.user : null);
	const admin = $derived(user?.site_role === 'owner' || user?.site_role === 'admin');
	let tab = $state('voice');
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="flex h-[min(640px,90vh)] flex-col gap-0 p-0 sm:max-w-[640px]">
		<Dialog.Title class="sr-only">设置</Dialog.Title>
		<Tabs.Root bind:value={tab} class="flex min-h-0 flex-1 flex-col gap-0">
			<Tabs.List class="m-4 mb-0 self-start">
				<Tabs.Trigger value="voice">语音</Tabs.Trigger>
				<Tabs.Trigger value="look">外观</Tabs.Trigger>
				<Tabs.Trigger value="keys">按键</Tabs.Trigger>
				{#if user}<Tabs.Trigger value="account">账号</Tabs.Trigger>{/if}
				{#if admin}<Tabs.Trigger value="admin">管理</Tabs.Trigger>{/if}
			</Tabs.List>
			<div class="min-h-0 flex-1 overflow-y-auto px-6 py-3">
				<Tabs.Content value="voice" class="-mx-6"><DeviceCheck /></Tabs.Content>
				<Tabs.Content value="look"><AppearanceTab /></Tabs.Content>
				<Tabs.Content value="keys"><KeysTab /></Tabs.Content>
				{#if user}<Tabs.Content value="account"><AccountTab /></Tabs.Content>{/if}
				{#if admin}<Tabs.Content value="admin"><AdminTab /></Tabs.Content>{/if}
			</div>
		</Tabs.Root>
	</Dialog.Content>
</Dialog.Root>
