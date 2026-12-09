// 飘屏表情：经 LiveKit lossy data（topic=react）广播，每个人本地播放动画。
import { voice } from '#lib/rtc/session.svelte.js';

export const FLOAT_EMOJIS = ['👍', '😂', '🔥', '❤️', '😮', '🎉', '💀', '👏'];

const MAX_ON_SCREEN = 30;
const MIN_GAP_MS = 250; // 同一个人两次表情的最短间隔

export interface Floater {
	id: number;
	emoji: string;
	x: number; // 0..1，水平位置
	sway: number; // -1..1，左右摆动方向
}

export const floaters = $state<Floater[]>([]);

let seq = 0;
// eslint-disable-next-line svelte/prefer-svelte-reactivity -- 节流记录，不参与渲染
const last = new Map<string, number>();

function allow(who: string, now: number): boolean {
	const prev = last.get(who);
	if (prev !== undefined && now - prev < MIN_GAP_MS) return false;
	last.set(who, now);
	return true;
}

export function spawn(emoji: string) {
	if (!FLOAT_EMOJIS.includes(emoji) || floaters.length >= MAX_ON_SCREEN) return;
	floaters.push({ id: ++seq, emoji, x: 0.1 + Math.random() * 0.8, sway: Math.random() * 2 - 1 });
}

export function done(id: number) {
	const i = floaters.findIndex((f) => f.id === id);
	if (i >= 0) floaters.splice(i, 1);
}

/** 自己发一个表情：本地立即显示，同时广播。 */
export function react(emoji: string) {
	if (!allow('self', performance.now())) return;
	spawn(emoji);
	void voice.sendData('react', { emoji }, false);
}

voice.onPeerData('react', (msg, from) => {
	const emoji = (msg as { emoji?: unknown }).emoji;
	if (typeof emoji === 'string' && allow(from, performance.now())) spawn(emoji);
});
