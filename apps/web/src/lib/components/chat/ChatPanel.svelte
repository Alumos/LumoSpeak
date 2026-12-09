<script lang="ts">
	import { tick } from 'svelte';
	import { SendHorizontal, SmilePlus, Trash2 } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import * as Popover from '#lib/components/ui/popover/index.js';
	import Avatar from '#lib/components/voice/Avatar.svelte';
	import { ApiError } from '#lib/api/client.js';
	import { EMOJIS, type Conversation, type Message } from '#lib/chat/conversation.svelte.js';
	import { render } from '#lib/chat/markdown.js';

	let {
		conv,
		selfId,
		myName,
		canModerate = false,
		canDelete = true,
		readonly = false,
		placeholder = '发消息'
	}: {
		conv: Conversation;
		selfId: string;
		myName: string;
		canModerate?: boolean;
		canDelete?: boolean;
		readonly?: boolean;
		placeholder?: string;
	} = $props();

	let list = $state<HTMLDivElement>();
	let draft = $state('');
	let sending = $state(false);
	let loadingMore = false;

	const fail = (e: unknown, msg: string) => toast.error(e instanceof ApiError ? e.message : msg);

	$effect(() => {
		const c = conv;
		c.open = true;
		c.unread = 0;
		c.load()
			.then(() => scrollToEnd(true))
			.catch((e: unknown) => fail(e, '消息加载失败'));
		return () => {
			c.open = false;
		};
	});

	// 新消息到达：如果本来就在底部附近，就跟到底部
	let lastId = '';
	$effect(() => {
		const last = conv.messages.at(-1)?.id ?? '';
		if (last === lastId) return;
		lastId = last;
		conv.unread = 0;
		void scrollToEnd(false);
	});

	async function scrollToEnd(force: boolean) {
		const el = list;
		if (!el) return;
		const near = el.scrollHeight - el.scrollTop - el.clientHeight < 120;
		await tick();
		if (force || near) el.scrollTop = el.scrollHeight;
	}

	async function onScroll() {
		const el = list;
		if (!el || el.scrollTop > 40 || loadingMore || !conv.hasMore || !conv.loaded) return;
		loadingMore = true;
		const before = el.scrollHeight;
		try {
			await conv.more();
			await tick();
			el.scrollTop += el.scrollHeight - before;
		} catch (e) {
			fail(e, '更早的消息加载失败');
		} finally {
			loadingMore = false;
		}
	}

	async function send() {
		const body = draft.trim();
		if (!body || sending) return;
		sending = true;
		try {
			await conv.send(body);
			draft = '';
			await scrollToEnd(true);
		} catch (e) {
			fail(e, '没发出去，再试一次');
		} finally {
			sending = false;
		}
	}

	function onKey(e: KeyboardEvent) {
		if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
			e.preventDefault();
			void send();
		}
	}

	const mine = (m: Message, emoji: string) => m.reactions[emoji]?.includes(selfId) ?? false;
	const react = (m: Message, emoji: string) =>
		conv.react(m.id, emoji, !mine(m, emoji)).catch((e: unknown) => fail(e, '没能加上表情'));
	const remove = (m: Message) => conv.remove(m.id).catch((e: unknown) => fail(e, '没能删除'));

	// 同一个人 5 分钟内的连续消息合并显示
	const head = (i: number) => {
		const m = conv.messages[i];
		const p = conv.messages[i - 1];
		return !p || p.author_id !== m.author_id || m.created_at - p.created_at > 5 * 60_000;
	};

	const time = (ms: number) => {
		const d = new Date(ms);
		const hm = d.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' });
		return d.toDateString() === new Date().toDateString()
			? hm
			: `${d.getMonth() + 1}/${d.getDate()} ${hm}`;
	};
</script>

<div class="flex h-full min-h-0 flex-col">
	<div class="min-h-0 flex-1 overflow-y-auto py-3" bind:this={list} onscroll={onScroll}>
		{#each conv.messages as m, i (m.id)}
			{@const first = head(i)}
			<article
				class={[
					'group relative flex gap-3 px-4 py-0.5 hover:bg-bg-3/40',
					first && i > 0 && 'mt-3 compact:mt-1'
				]}
			>
				<div class="w-8 shrink-0">
					{#if first}<Avatar name={m.author_name} class="size-8 text-[13px]" />{/if}
				</div>
				<div class="min-w-0 flex-1">
					{#if first}
						<div class="flex items-baseline gap-2">
							<span class="truncate text-[13px] font-medium">{m.author_name}</span>
							{#if m.author_id.startsWith('guest:')}
								<span class="rounded bg-bg-3 px-1 text-[11px] text-text-3">访客</span>
							{/if}
							<time class="shrink-0 text-[11px] text-text-3">{time(m.created_at)}</time>
						</div>
					{/if}
					<div class="chat-body text-[14px] leading-relaxed break-words">
						<!-- eslint-disable-next-line svelte/no-at-html-tags -- render() 先整体转义，只输出自己生成的标签 -->
						{@html render(m.body, myName)}
					</div>
					{#if Object.keys(m.reactions).length}
						<div class="mt-1 flex flex-wrap gap-1">
							{#each Object.entries(m.reactions) as [emoji, who] (emoji)}
								<button
									class={[
										'flex h-6 items-center gap-1 rounded-full border px-2 text-[12px] tabular-nums',
										mine(m, emoji)
											? 'border-brand/60 bg-brand/15'
											: 'border-line bg-bg-1 hover:border-line-strong'
									]}
									onclick={() => void react(m, emoji)}
								>
									{emoji}<span>{who.length}</span>
								</button>
							{/each}
						</div>
					{/if}
				</div>
				<div
					class="absolute -top-3 right-4 hidden items-center rounded-md border border-line bg-bg-1 shadow-sm group-hover:flex has-[[data-state=open]]:flex"
				>
					<Popover.Root>
						<Popover.Trigger
							class="grid size-7 place-items-center text-text-3 hover:text-text-1"
							aria-label="表情"
						>
							<SmilePlus class="size-4" />
						</Popover.Trigger>
						<Popover.Content class="flex w-auto gap-0.5 p-1" side="top" align="end">
							{#each EMOJIS as emoji (emoji)}
								<button
									class="grid size-8 place-items-center rounded text-[18px] hover:bg-bg-3"
									onclick={() => void react(m, emoji)}
								>
									{emoji}
								</button>
							{/each}
						</Popover.Content>
					</Popover.Root>
					{#if canDelete && (m.author_id === selfId || canModerate)}
						<button
							class="grid size-7 place-items-center text-text-3 hover:text-danger"
							aria-label="删除"
							onclick={() => void remove(m)}
						>
							<Trash2 class="size-4" />
						</button>
					{/if}
				</div>
			</article>
		{/each}
	</div>
	{#if !readonly}
		<form
			class="m-3 mt-0 flex items-end gap-2 rounded-card border border-line bg-bg-1 p-2 focus-within:border-line-strong"
			onsubmit={(e) => {
				e.preventDefault();
				void send();
			}}
		>
			<textarea
				class="[field-sizing:content] max-h-40 min-h-6 flex-1 resize-none bg-transparent px-1 py-0.5 text-[14px] outline-none placeholder:text-text-3"
				rows="1"
				maxlength="2000"
				{placeholder}
				bind:value={draft}
				onkeydown={onKey}></textarea>
			<button
				class="grid size-7 shrink-0 place-items-center rounded text-text-3 hover:text-text-1 disabled:opacity-40"
				aria-label="发送"
				disabled={!draft.trim() || sending}
			>
				<SendHorizontal class="size-4" />
			</button>
		</form>
	{/if}
</div>

<style>
	.chat-body :global(code) {
		border-radius: 4px;
		background: var(--bg-3);
		padding: 0 4px;
		font-size: 0.9em;
	}
	.chat-body :global(a) {
		color: var(--brand);
		text-decoration: underline;
		text-underline-offset: 2px;
	}
	.chat-body :global(.mention) {
		border-radius: 4px;
		background: color-mix(in oklab, var(--brand) 18%, transparent);
		padding: 0 2px;
		color: var(--text-1);
	}
	.chat-body :global(.mention-me) {
		background: color-mix(in oklab, var(--warn) 25%, transparent);
	}
</style>
