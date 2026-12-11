<script lang="ts">
	// 品牌标志：一枚主色圆角方块，进页面时向外扩散两圈声波；loop 时每隔几秒再扩散一次（登录类页面）
	let { size = 56, loop = false }: { size?: number; loop?: boolean } = $props();
</script>

<span
	class={['relative grid place-items-center', loop && 'loop']}
	style:width="{size}px"
	style:height="{size}px"
>
	<span class="wave absolute inset-0 rounded-[30%] border-2 border-brand"></span>
	<span class="wave absolute inset-0 rounded-[30%] border-2 border-brand [animation-delay:220ms]"
	></span>
	<span
		class="relative grid size-full place-items-center rounded-[30%] bg-brand font-medium text-white shadow-[0_10px_30px_-8px] shadow-brand/70"
		style:font-size="{size * 0.45}px"
	>
		L
	</span>
</span>

<style>
	.wave {
		opacity: 0;
		animation: wave 1100ms cubic-bezier(0.2, 0.6, 0.3, 1) 150ms 1 both;
	}
	.loop .wave {
		animation-duration: 3200ms;
		animation-iteration-count: infinite;
	}
	@keyframes wave {
		from {
			opacity: 0.7;
			transform: scale(1);
		}
		35%,
		to {
			opacity: 0;
			transform: scale(1.9);
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.wave {
			animation: none;
		}
	}
</style>
