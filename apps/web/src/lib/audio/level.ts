// 高频电平不进响应式状态：rAF 直接写 CSS 变量 --lvl（0..1）和 data-speaking（AGENTS.md 约定）。
import type { Attachment } from 'svelte/attachments';

export function level(get: () => number, speakingAt = 0.08): Attachment<HTMLElement> {
	return (el) => {
		let id = 0;
		let shown = 0;
		const tick = () => {
			const v = get();
			shown = v > shown ? v : shown * 0.85; // 上升立即，下降平滑
			el.style.setProperty('--lvl', shown.toFixed(3));
			el.toggleAttribute('data-speaking', shown >= speakingAt);
			id = requestAnimationFrame(tick);
		};
		id = requestAnimationFrame(tick);
		return () => cancelAnimationFrame(id);
	};
}

/** 每帧把 get() 的布尔结果写到元素的某个 data 属性上。 */
export function flag(name: string, get: () => boolean): Attachment<HTMLElement> {
	return (el) => {
		let id = 0;
		const tick = () => {
			el.toggleAttribute(name, get());
			id = requestAnimationFrame(tick);
		};
		id = requestAnimationFrame(tick);
		return () => cancelAnimationFrame(id);
	};
}
