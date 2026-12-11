<script lang="ts">
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import Segmented from '#lib/components/shell/Segmented.svelte';
	import DeviceCheck from '#lib/components/voice/DeviceCheck.svelte';
	import AccountTab from './AccountTab.svelte';
	import AppearanceTab from './AppearanceTab.svelte';
	import KeysTab from './KeysTab.svelte';
	import { session } from '#lib/stores/session.svelte.js';

	// account：显示账号页（成员）；房间页的访客只有前三页
	let { open = $bindable(false), account = true }: { open?: boolean; account?: boolean } = $props();

	const user = $derived(account ? session.user : null);
	type Tab = 'voice' | 'look' | 'keys' | 'account';
	let tab = $state<Tab>('voice');
	const tabs = $derived<{ value: Tab; label: string }[]>([
		{ value: 'voice', label: '语音' },
		{ value: 'look', label: '外观' },
		{ value: 'keys', label: '按键' },
		...(user ? [{ value: 'account' as const, label: '账号' }] : [])
	]);
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="flex h-[min(640px,90vh)] flex-col gap-0 p-0 sm:max-w-[640px]">
		<Dialog.Title class="sr-only">设置</Dialog.Title>
		<Segmented
			class="m-4 mb-1 self-start"
			label="设置"
			options={tabs}
			value={tab}
			onchange={(v: Tab) => (tab = v)}
		/>
		<div class="min-h-0 flex-1 overflow-y-auto px-6 py-3">
			{#if tab === 'voice'}
				<div class="-mx-6"><DeviceCheck /></div>
			{:else if tab === 'look'}
				<AppearanceTab />
			{:else if tab === 'keys'}
				<KeysTab />
			{:else if user}
				<AccountTab />
			{/if}
		</div>
	</Dialog.Content>
</Dialog.Root>
