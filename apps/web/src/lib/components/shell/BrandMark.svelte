<script lang="ts">
	// 品牌标志：一枚主色圆角方块，进页面时向外扩散两圈声波，只播放一次
	let { size = 56 }: { size?: number } = $props();
</script>

<span class="relative grid place-items-center" style:width="{size}px" style:height="{size}px">
	<span class="wave absolute inset-0 rounded-[30%] border-2 border-brand"></span>
	<span class="wave absolute inset-0 rounded-[30%] border-2 border-brand [animation-delay:220ms]"
	></span>
	<span
		class="relative grid size-full place-items-center rounded-[30%] bg-brand font-medium text-white"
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
	@keyframes wave {
		from {
			opacity: 0.7;
			transform: scale(1);
		}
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
