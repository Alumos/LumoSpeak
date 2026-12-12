// 高频电平不进响应式状态：rAF 直接写 CSS 变量 --lvl（0..1）和 data-speaking（AGENTS.md 约定）。
// 所有元素共用一个 rAF 循环；值按 1/50 量化，没变就不写，安静时不触发样式重算和重绘。
import type { Attachment } from 'svelte/attachments';

const jobs = new Set<() => void>();
let raf = 0;

function loop() {
	jobs.forEach((j) => j());
	raf = jobs.size ? requestAnimationFrame(loop) : 0;
}

function every(job: () => void): () => void {
	jobs.add(job);
	if (!raf) raf = requestAnimationFrame(loop);
	return () => jobs.delete(job);
}

export function level(get: () => number, speakingAt = 0.08): Attachment<HTMLElement> {
	return (el) => {
		let shown = 0;
		let written = -1;
		let speaking = false;
		return every(() => {
			const v = get();
			shown = v > shown ? v : shown * 0.85; // 上升立即，下降平滑
			const q = Math.round(shown * 50) / 50;
			if (q !== written) {
				written = q;
				el.style.setProperty('--lvl', String(q));
			}
			const s = shown >= speakingAt;
			if (s !== speaking) {
				speaking = s;
				el.toggleAttribute('data-speaking', s);
			}
		});
	};
}

/** 每帧把 get() 的布尔结果写到元素的某个 data 属性上（变了才写）。 */
export function flag(name: string, get: () => boolean): Attachment<HTMLElement> {
	return (el) => {
		let on: boolean | null = null;
		return every(() => {
			const v = get();
			if (v !== on) {
				on = v;
				el.toggleAttribute(name, v);
			}
		});
	};
}
