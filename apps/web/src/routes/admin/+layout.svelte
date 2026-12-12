<script lang="ts">
	import {
		ArrowLeft,
		Disc3,
		Gauge,
		KeyRound,
		LayoutGrid,
		ScrollText,
		SlidersHorizontal,
		Users
	} from '@lucide/svelte';
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import type { LayoutProps } from './$types';
	import Backdrop from '#lib/components/shell/Backdrop.svelte';

	let { children }: LayoutProps = $props();
	let nav = $state<HTMLElement>();

	// 窄屏上导航横向滚动：当前页滚到中间，免得停在边上只露半个
	$effect(() => {
		void page.url.pathname;
		nav
			?.querySelector('[aria-current=page]')
			?.scrollIntoView({ block: 'nearest', inline: 'center' });
	});

	const items = [
		{ href: '/admin', label: '概览', icon: Gauge },
		{ href: '/admin/users', label: '用户', icon: Users },
		{ href: '/admin/rooms', label: '房间与频道', icon: LayoutGrid },
		{ href: '/admin/codes', label: '访客口令', icon: KeyRound },
		{ href: '/admin/music', label: '音乐', icon: Disc3 },
		{ href: '/admin/settings', label: '站点设置', icon: SlidersHorizontal },
		{ href: '/admin/log', label: '操作记录', icon: ScrollText }
	] as const;

	const link =
		'flex h-10 shrink-0 items-center gap-2.5 rounded-md px-3 text-text-2 transition-colors hover:bg-bg-3 hover:text-text-1 aria-[current=page]:bg-brand/20 aria-[current=page]:text-text-1 [&_svg]:size-[18px]';
</script>

<Backdrop key="admin" />
<div
	class="grid h-full grid-cols-[224px_1fr] bg-glass-0 max-[767px]:grid-cols-1 max-[767px]:grid-rows-[auto_1fr]"
>
	<nav
		bind:this={nav}
		class="flex flex-col gap-0.5 p-3 max-[767px]:[scrollbar-width:none] max-[767px]:flex-row max-[767px]:overflow-x-auto"
		aria-label="管理后台"
	>
		<a href={resolve('/')} class={[link, 'mb-4 max-[767px]:mb-0']}>
			<ArrowLeft />返回
		</a>
		{#each items as it (it.href)}
			<a
				href={resolve(it.href)}
				class={link}
				aria-current={page.url.pathname === it.href ? 'page' : undefined}
			>
				<it.icon />{it.label}
			</a>
		{/each}
	</nav>
	<main
		class="min-h-0 overflow-y-auto rounded-tl-card border-t border-l border-line bg-glass-1 glass max-[767px]:rounded-none max-[767px]:border-l-0"
	>
		<div class="mx-auto max-w-[920px] px-6 py-6 max-[767px]:px-4">{@render children()}</div>
	</main>
</div>
