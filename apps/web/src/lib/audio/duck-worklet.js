// @ts-nocheck -- 运行在 AudioWorkletGlobalScope，TS 的 DOM 类型库不包含这些全局名
/* global AudioWorkletProcessor, registerProcessor, sampleRate */
// 音乐闪避（docs/02 §8）在音频线程里完成：每路人声一个 lumo-duck-detect，
// 输出 0/1（是否在说话），全部接到同一个 lumo-duck；lumo-duck 输出闪避系数，
// 直接驱动 Bot 音轨上 GainNode 的 gain。主线程定时器被节流也不受影响。

export const DUCK_LEVEL = 0.25;
export const HOLD_SECONDS = 0.8; // 停止说话 800 ms 后恢复
export const DOWN_SECONDS = 0.04; // 压低用时
export const UP_SECONDS = 0.4; // 恢复用时（慢一点听起来更自然）
const SPEECH_RMS = 0.015;
const ENV_SECONDS = 0.01; // 10 ms 均方包络

class LumoDuckDetect extends AudioWorkletProcessor {
	constructor() {
		super();
		this.env = 0;
		this.alive = true;
		this.port.onmessage = (e) => {
			if (e.data === 'stop') this.alive = false;
		};
	}

	process(inputs, outputs) {
		const x = inputs[0]?.[0];
		let ms = 0;
		if (x) {
			for (let i = 0; i < x.length; i++) ms += x[i] * x[i];
			ms /= x.length;
		}
		const a = 1 - Math.exp(-128 / (sampleRate * ENV_SECONDS));
		this.env += a * (ms - this.env);
		outputs[0][0].fill(this.env > SPEECH_RMS * SPEECH_RMS ? 1 : 0);
		return this.alive;
	}
}

class LumoDuck extends AudioWorkletProcessor {
	constructor() {
		super();
		this.factor = 1;
		this.t = 0;
		this.lastSpeech = -Infinity;
		this.enabled = true;
		this.alive = true;
		this.port.onmessage = (e) => {
			if (e.data === 'stop') this.alive = false;
			else if (typeof e.data?.enabled === 'boolean') this.enabled = e.data.enabled;
		};
	}

	process(inputs, outputs) {
		const out = outputs[0][0];
		// 检测器的输出在一个渲染量子内是常数，相加后 >0.5 就表示至少一个人在说话
		const s = inputs[0]?.[0];
		if (this.enabled && s && s[0] > 0.5) this.lastSpeech = this.t;
		const target = this.enabled && this.t - this.lastSpeech < HOLD_SECONDS ? DUCK_LEVEL : 1;
		const span = 1 - DUCK_LEVEL;
		const down = span / (DOWN_SECONDS * sampleRate);
		const up = span / (UP_SECONDS * sampleRate);
		let f = this.factor;
		for (let i = 0; i < out.length; i++) {
			if (f > target) f = Math.max(target, f - down);
			else if (f < target) f = Math.min(target, f + up);
			out[i] = f;
		}
		this.factor = f;
		this.t += out.length / sampleRate;
		return this.alive;
	}
}

registerProcessor('lumo-duck-detect', LumoDuckDetect);
registerProcessor('lumo-duck', LumoDuck);
