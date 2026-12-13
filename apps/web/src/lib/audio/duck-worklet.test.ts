import { beforeAll, describe, expect, it } from 'vitest';

// 在 node 里模拟 AudioWorkletGlobalScope，加载真实的 duck-worklet.js。
type Proc = {
	port: { onmessage: ((e: { data: unknown }) => void) | null };
	factor: number;
	process(inputs: Float32Array[][], outputs: Float32Array[][]): boolean;
};
type Mod = { DUCK_LEVEL: number; HOLD_SECONDS: number; UP_SECONDS: number };

const g = globalThis as Record<string, unknown>;
const procs: Record<string, new () => Proc> = {};
let mod: Mod;
const SR = 48000;
const Q = 128;

beforeAll(async () => {
	g.sampleRate = SR;
	g.AudioWorkletProcessor = class {
		port = { onmessage: null, postMessage() {} };
	};
	g.registerProcessor = (name: string, c: new () => Proc) => (procs[name] = c);
	const path = './duck-worklet.js';
	mod = (await import(/* @vite-ignore */ path)) as Mod;
});

/** 一个人声检测器接一个汇总器；voice(t) 给出 t 秒时该量子的振幅（正弦）。 */
function rig() {
	const det = new procs['lumo-duck-detect']();
	const mix = new procs['lumo-duck']();
	let n = 0;
	return {
		mix,
		/** 跑 seconds 秒，返回每个量子最后一个样本的系数。 */
		run(seconds: number, amp: number) {
			const out: number[] = [];
			for (let k = 0; k < Math.round((seconds * SR) / Q); k++, n++) {
				const x = new Float32Array(Q).map(
					(_, i) => amp * Math.sin((2 * Math.PI * 220 * (n * Q + i)) / SR)
				);
				const s = new Float32Array(Q);
				det.process([[x]], [[s]]);
				const f = new Float32Array(Q);
				mix.process([[s]], [[f]]);
				out.push(f[Q - 1]);
			}
			return out;
		}
	};
}

describe('duck worklet', () => {
	it('ducks within 50 ms of speech, holds, then restores', () => {
		const r = rig();
		expect(r.run(0.2, 0).at(-1)).toBe(1);
		const down = r.run(0.05, 0.1);
		expect(down.at(-1)).toBe(mod.DUCK_LEVEL);
		r.run(0.5, 0.1); // 持续说话
		const hold = r.run(mod.HOLD_SECONDS - 0.05, 0);
		expect(Math.max(...hold)).toBe(mod.DUCK_LEVEL);
		expect(r.run(mod.UP_SECONDS + 0.1, 0).at(-1)).toBe(1);
	});

	it('ignores silence-level noise', () => {
		const r = rig();
		expect(Math.min(...r.run(1, 0.005))).toBe(1);
	});

	it('does nothing when disabled', () => {
		const r = rig();
		r.mix.port.onmessage!({ data: { enabled: false } });
		expect(Math.min(...r.run(0.5, 0.1))).toBe(1);
	});
});
