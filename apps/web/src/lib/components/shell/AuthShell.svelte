<script lang="ts">
	// 登录、注册、初始化、访客进房共用的页面外壳：壁纸 + 品牌 + 居中一张卡 + 备案号
	import type { Snippet } from 'svelte';
	import Backdrop from './Backdrop.svelte';
	import BrandMark from './BrandMark.svelte';
	import { session } from '#lib/stores/session.svelte.js';

	let {
		children,
		title = 'LumoSpeak',
		backdrop = true
	}: { children: Snippet; title?: string; backdrop?: boolean } = $props();
</script>

{#if backdrop}<Backdrop key="auth" live />{/if}

<main class="flex min-h-full flex-col items-center px-4">
	<div class="flex w-full max-w-[400px] flex-1 flex-col justify-center gap-8 py-12">
		<header class="rise flex flex-col items-center gap-4">
			<BrandMark size={64} loop />
			<h1 class="text-2xl font-medium tracking-tight">{title}</h1>
		</header>
		<div class="rise [animation-delay:80ms]">{@render children()}</div>
	</div>
	{#if session.icp}
		<a
			href="https://beian.miit.gov.cn/"
			target="_blank"
			rel="noopener noreferrer"
			class="pb-4 text-xs text-text-2 hover:text-text-1"
		>
			{session.icp}
		</a>
	{/if}
</main>

<style>
	.rise {
		animation: rise 600ms cubic-bezier(0.2, 0.8, 0.2, 1) both;
	}
	@keyframes rise {
		from {
			opacity: 0;
			transform: translateY(16px) scale(0.98);
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.rise {
			animation: none;
		}
	}
</style>
