<script lang="ts">
	import { MessageSquare } from '@lucide/svelte';
	import IconButton from '#lib/components/shell/IconButton.svelte';
	import { roomConversation } from '#lib/chat/conversation.svelte.js';

	let { open = $bindable(false), guest = false }: { open?: boolean; guest?: boolean } = $props();

	const conv = $derived(roomConversation(guest));
	const unread = $derived(!open && (conv?.unread ?? 0) > 0);
</script>

<IconButton
	label={open ? '收起聊天' : '房间聊天'}
	class={['relative', open && 'bg-bg-3 text-text-1']}
	disabled={!conv}
	onclick={() => (open = !open)}
>
	<MessageSquare />
	{#if unread}
		<span class="absolute top-2 right-2 size-2 rounded-full bg-danger ring-2 ring-bg-1/60"></span>
	{/if}
</IconButton>
