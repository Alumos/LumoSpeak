<script lang="ts">
	import { X } from '@lucide/svelte';
	import IconButton from '#lib/components/shell/IconButton.svelte';
	import ChatPanel from './ChatPanel.svelte';
	import { forgetRooms, roomConversation } from '#lib/chat/conversation.svelte.js';
	import { voice } from '#lib/rtc/session.svelte.js';

	// 语音房间的侧边聊天：桌面在舞台右侧占一列，手机上铺满
	let {
		open = $bindable(false),
		selfId,
		myName,
		guest = false,
		canModerate = false,
		canChat = true
	}: {
		open?: boolean;
		selfId: string;
		myName: string;
		guest?: boolean;
		canModerate?: boolean;
		canChat?: boolean;
	} = $props();

	const conv = $derived(roomConversation(guest));

	$effect(() => {
		if (!voice.roomName) {
			forgetRooms();
			open = false;
		}
	});
</script>

{#if open && conv}
	<aside
		class="flex w-[340px] shrink-0 flex-col border-l border-line bg-glass-1 glass max-[639px]:absolute max-[639px]:inset-0 max-[639px]:z-10 max-[639px]:w-auto max-[639px]:border-l-0"
	>
		<header class="flex h-14 shrink-0 items-center justify-between border-b border-line pr-2 pl-4">
			<span class="text-md font-medium">房间聊天</span>
			<IconButton label="收起" class="size-8 [&_svg]:size-4" onclick={() => (open = false)}>
				<X />
			</IconButton>
		</header>
		<div class="min-h-0 flex-1">
			<ChatPanel {conv} {selfId} {myName} {canModerate} canDelete={!guest} readonly={!canChat} />
		</div>
	</aside>
{/if}
