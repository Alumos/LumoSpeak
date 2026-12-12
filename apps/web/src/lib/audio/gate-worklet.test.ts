import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { beforeAll, describe, expect, it } from 'vitest';

// 在 node 里模拟 AudioWorkletGlobalScope，加载真实的 gate-worklet.js 和 rnnoise.wasm。
type Rn = { process(frame: Float32Array): number };
type Gate = {
	mode: string;
	threshold: number;
	rnnoise: boolean;
	rn: Rn | null;
	open: boolean;
	reset(): void;
	process(inputs: Float32Array[][], outputs: Float32Array[][]): boolean;
};
type WorkletModule = { loadRnnoise(bytes: Uint8Array): Promise<Rn> };

const g = globalThis as Record<string, unknown>;
let Processor: new () => Gate;
let mod: WorkletModule;
const wasm = readFileSync(
	createRequire(import.meta.url).resolve('@jitsi/rnnoise-wasm/dist/rnnoise.wasm')
);

beforeAll(async () => {
	g.sampleRate = 48000;
	g.currentTime = 0;
	g.AudioWorkletProcessor = class {
		port = { onmessage: null, postMessage() {} };
	};
	g.registerProcessor = (_: string, c: new () => Gate) => (Processor = c);
	const path = './gate-worklet.js';
	mod = (await import(/* @vite-ignore */ path)) as WorkletModule;
});

/** 以 128 样本为一个量子跑完整段信号，返回输出。 */
function run(p: Gate, signal: Float32Array): Float32Array {
	const out = new Float32Array(signal.length);
	for (let i = 0; i + 128 <= signal.length; i += 128) {
		const o = new Float32Array(128);
		p.process([[signal.slice(i, i + 128)]], [[o]]);
		out.set(o, i);
		g.currentTime = (g.currentTime as number) + 128 / 48000;
	}
	return out;
}

const rms = (x: Float32Array) => Math.sqrt(x.reduce((s, v) => s + v * v, 0) / x.length);

describe('rnnoise.wasm', () => {
	// 校验压缩后的导出名没接错：噪声被压低、人声概率低
	it('attenuates white noise and reports low voice probability', async () => {
		const rn = await mod.loadRnnoise(wasm);
		let seed = 1;
		const rand = () => ((seed = (seed * 1103515245 + 12345) & 0x7fffffff) / 0x7fffffff) * 2 - 1;
		let inE = 0;
		let outE = 0;
		let vad = 0;
		for (let f = 0; f < 200; f++) {
			const frame = Float32Array.from({ length: 480 }, () => rand() * 0.1);
			const before = rms(frame);
			const v = rn.process(frame);
			if (f < 100) continue; // 前 1 秒让模型收敛
			vad = Math.max(vad, v);
			inE += before;
			outE += rms(frame);
		}
		expect(20 * Math.log10(outE / inE)).toBeLessThan(-1);
		expect(vad).toBeLessThan(0.5);
	});
});

describe('lumo-gate with rnnoise', () => {
	it('delays by exactly 448 samples without underrun', () => {
		const p = new Processor();
		p.mode = 'open';
		p.rnnoise = true;
		p.rn = { process: () => 1 };
		p.reset();
		const n = 128 * 60;
		const input = Float32Array.from({ length: n }, (_, i) => ((i % 997) + 1) / 1000);
		const out = run(p, input);
		// 前 5 ms 是增益渐入，之后逐样本相等
		for (let i = 448 + 240; i < n; i++) expect(out[i]).toBeCloseTo(input[i - 448], 6);
	});

	it('keeps the gate shut for loud non-speech, opens for speech', () => {
		const loud = new Float32Array(128 * 40).fill(0.5);
		const p = new Processor();
		p.mode = 'vad';
		p.threshold = 0.3;
		p.rnnoise = true;
		p.rn = { process: () => 0.1 };
		p.reset();
		run(p, loud);
		expect(p.open).toBe(false);
		p.rn = { process: () => 0.9 };
		run(p, loud);
		expect(p.open).toBe(true);
	});

	it('opens on sustained weak voice (fricative onset) but not on short bursts', () => {
		const loud = new Float32Array(480 * 30).fill(0.5);
		const p = new Processor();
		p.mode = 'vad';
		p.threshold = 0.3;
		p.rnnoise = true;
		let n = 0;
		p.rn = { process: () => (n++ % 6 < 3 ? 0.2 : 0) }; // 像键盘：连续 3 帧
		p.reset();
		run(p, loud);
		expect(p.open).toBe(false);
		p.rn = { process: () => 0.2 }; // 像擦音：持续
		run(p, loud);
		expect(p.open).toBe(true);
	});

	it('passes through untouched when rnnoise is off', () => {
		const p = new Processor();
		p.mode = 'open';
		const input = new Float32Array(128 * 10).fill(0.25);
		const out = run(p, input);
		expect(out[out.length - 1]).toBeCloseTo(0.25, 6);
	});
});

describe('gate skips RNNoise while closed', () => {
	it('does not run the model when muted or PTT is released', () => {
		const p = new Processor() as Gate & { muted: boolean; ptt: boolean };
		let calls = 0;
		p.rn = { process: () => (calls++, 0) };
		p.rnnoise = true;
		const sig = new Float32Array(4800).fill(0.1);
		p.muted = true;
		run(p, sig);
		p.muted = false;
		p.mode = 'ptt';
		p.ptt = false;
		run(p, sig);
		expect(calls).toBe(0);
		p.ptt = true;
		run(p, sig);
		expect(calls).toBeGreaterThan(0);
	});
});
