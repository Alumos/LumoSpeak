// @ts-nocheck -- 运行在 AudioWorkletGlobalScope，TS 的 DOM 类型库不包含这些全局名
/* global AudioWorkletProcessor, registerProcessor, sampleRate, currentTime */
// 语音门限：在音频线程里计算电平并按发言模式开关增益。
// 页面在后台时主线程定时器会被节流，音频线程不会，所以门限放在这里。
// 门关闭时输出静音，Opus DTX 会停止发包；这与"闭麦"不同，不会向他人显示闭麦图标。

const HOLD_SECONDS = 0.3; // 结束说话后保持 300 ms 再关闭（docs/02 §5.1）
const RAMP_SECONDS = 0.005; // 5 ms 增益过渡，避免爆音
const POST_EVERY = 0.05; // 每 50 ms 向主线程报告一次电平

class LumoGate extends AudioWorkletProcessor {
	constructor() {
		super();
		this.mode = 'vad'; // vad | open | ptt
		this.threshold = 0.3; // 0..1，对应 -60..0 dBFS
		this.ptt = false;
		this.muted = false;
		this.open = false;
		this.gain = 0;
		this.level = 0;
		this.holdUntil = 0;
		this.lastPost = 0;
		this.port.onmessage = (e) => Object.assign(this, e.data);
	}

	process(inputs, outputs) {
		const input = inputs[0]?.[0];
		const output = outputs[0]?.[0];
		if (!output) return true;
		if (!input) {
			output.fill(0);
			return true;
		}

		let sum = 0;
		for (let i = 0; i < input.length; i++) sum += input[i] * input[i];
		const db = 20 * Math.log10(Math.sqrt(sum / input.length) + 1e-9);
		const lvl = Math.min(1, Math.max(0, (db + 60) / 60));
		this.level = Math.max(lvl, this.level * 0.9);

		let want;
		if (this.muted) want = false;
		else if (this.mode === 'open') want = true;
		else if (this.mode === 'ptt') want = this.ptt;
		else {
			if (lvl >= this.threshold) this.holdUntil = currentTime + HOLD_SECONDS;
			want = currentTime < this.holdUntil;
		}

		const target = want ? 1 : 0;
		const step = 1 / (RAMP_SECONDS * sampleRate);
		for (let i = 0; i < input.length; i++) {
			const d = target - this.gain;
			this.gain += d > step ? step : d < -step ? -step : d;
			output[i] = input[i] * this.gain;
		}

		if (want !== this.open) {
			this.open = want;
			this.port.postMessage({ open: want });
		}
		if (currentTime - this.lastPost >= POST_EVERY) {
			this.lastPost = currentTime;
			this.port.postMessage({ level: this.level });
		}
		return true;
	}
}

registerProcessor('lumo-gate', LumoGate);
