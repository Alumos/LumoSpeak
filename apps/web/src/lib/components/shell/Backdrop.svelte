<script lang="ts" module>
	// 壁纸接口每次请求随机 302 到一张图，图床不带 CORS，前端拿不到真实地址。
	// 所以每个房间在本次打开页面期间缓存一个已加载的 <img>，切回来还是同一张；刷新页面换新。
	// 站长可以在后台换成别的接口（只收 https），留空用这个。
	export const DEFAULT_WALLPAPER = 'https://api.paugram.com/wallpaper/';
	// eslint-disable-next-line svelte/prefer-svelte-reactivity -- 只是缓存，不参与渲染
	const cache = new Map<string, HTMLImageElement>();

	function imageFor(api: string, key: string) {
		const id = `${api}\n${key}`;
		let img = cache.get(id);
		if (!img) {
			img = new Image();
			img.alt = '';
			img.decoding = 'async';
			img.referrerPolicy = 'no-referrer';
			img.className = 'wp';
			// 随机参数避开接口的跳转缓存，否则相邻两个房间会拿到同一张
			let u: URL;
			try {
				u = new URL(api);
				if (u.protocol !== 'https:') throw new TypeError(api);
			} catch {
				u = new URL(DEFAULT_WALLPAPER);
			}
			u.searchParams.set('k', Math.random().toString(36).slice(2, 8));
			img.src = u.href;
			img.onerror = () => cache.delete(id);
			cache.set(id, img);
		}
		return img;
	}
</script>

<script lang="ts">
	import { appearance, site } from '#lib/stores/appearance.svelte.js';

	// key：哪个房间（社区 id、口令等）；同一个 key 始终显示同一张。live：底色光晕缓慢漂移（登录页用）
	let { key, live = false }: { key: string; live?: boolean } = $props();

	// 每个容器当前该显示哪张：key 很快连变两次（首屏 'home' → 社区 id）时，两张都会加载，
	// 只有最新那张加载完才淡入并移走旧的，否则两张会互相删掉
	const current = new WeakMap<HTMLElement, HTMLImageElement>();

	const show = (api: string, k: string) => (box: HTMLElement) => {
		const img = imageFor(api, k);
		current.set(box, img);
		const reveal = () => {
			if (img.parentElement !== box || current.get(box) !== img) return;
			img.classList.add('on');
			for (const old of box.querySelectorAll('img.wp')) {
				if (old !== img) setTimeout(() => old.isConnected && old.remove(), 900);
			}
		};
		img.classList.remove('on');
		box.append(img);
		if (img.complete && img.naturalWidth) requestAnimationFrame(reveal);
		else img.addEventListener('load', reveal, { once: true });
	};
</script>

<div class="pointer-events-none fixed inset-0 -z-10 overflow-hidden bg-bg-0" aria-hidden="true">
	<div class={['aurora absolute inset-0', live && 'live']}></div>
	{#if appearance.wallpaper && site.wallpaper}
		<div
			class="absolute inset-0"
			{@attach show(site.wallpaper_url || DEFAULT_WALLPAPER, key)}
		></div>
	{/if}
	<div class="absolute inset-0" style:background="var(--scrim)"></div>
</div>

<style>
	/* 没有壁纸或还在加载时的底：主色的两团慢慢漂移的光 */
	.aurora {
		background:
			radial-gradient(
				40% 50% at 20% 25%,
				color-mix(in oklab, var(--brand) 32%, transparent),
				transparent 70%
			),
			radial-gradient(
				45% 55% at 80% 80%,
				color-mix(in oklab, var(--speak) 18%, transparent),
				transparent 70%
			);
	}
	.live {
		animation: drift 18s ease-in-out infinite alternate;
	}
	@keyframes drift {
		to {
			transform: translate3d(3%, -2%, 0) scale(1.08);
		}
	}
	div :global(img.wp) {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
		object-fit: cover;
		opacity: 0;
		transform: scale(1.06);
		transition:
			opacity 800ms ease,
			transform 1600ms cubic-bezier(0.2, 0.7, 0.2, 1);
	}
	div :global(img.wp.on) {
		opacity: 1;
		transform: scale(1);
	}
	@media (prefers-reduced-motion: reduce) {
		.live {
			animation: none;
		}
	}
</style>
