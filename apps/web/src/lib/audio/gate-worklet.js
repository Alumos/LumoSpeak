// @ts-nocheck -- 运行在 AudioWorkletGlobalScope，TS 的 DOM 类型库不包含这些全局名
/* global AudioWorkletProcessor, registerProcessor, sampleRate, currentTime */
// 语音门限：在音频线程里做可选的 RNNoise 降噪，再计算电平并按发言模式开关增益。
// 页面在后台时主线程定时器会被节流，音频线程不会，所以门限放在这里。
// 门关闭时输出静音，Opus DTX 会停止发包；这与"闭麦"不同，不会向他人显示闭麦图标。

const HOLD_SECONDS = 0.3; // 结束说话后保持 300 ms 再关闭（docs/02 §5.1）
const RAMP_SECONDS = 0.005; // 5 ms 增益过渡，避免爆音
const POST_EVERY = 0.05; // 每 50 ms 向主线程报告一次电平

// RNNoise 每帧 480 样本（48 kHz 下 10 ms），渲染量子是 128 样本。
// 输出队列预填 448 个零：128·n mod 480 的最大值是 448，这是不欠数据的最小值（9.3 ms）。
const FRAME = 480;
const PAD = 448;
// 用 RNNoise 时，电平过门限还要像人声才开门，键盘声、鼠标声打不开。
// 概率 ≥ 0.8 立即开；擦音开头（如"三"的 s）概率只有 0.15～0.25，
// 但会持续好几帧，而键盘咔哒声最多连续 3 帧，所以连续 5 帧（50 ms）也开。
const VAD_ON = 0.8;
const VAD_SOFT = 0.15;
const SOFT_FRAMES = 5;

// @jitsi/rnnoise-wasm 0.2.1 的 rnnoise.wasm（package.json 锁定精确版本）。
// 不用它的 emscripten 胶水代码：那段代码依赖 window/self，在音频线程里跑不起来。
// 导出名是压缩后的字母，对应关系见包内 rnnoise.js；gate-worklet.test.ts 用真 wasm 校验。
export async function loadRnnoise(bytes) {
	let mem;
	const { instance } = await WebAssembly.instantiate(bytes, {
		a: {
			a: (size) => {
				// emscripten_resize_heap
				const grow = Math.ceil(((size >>> 0) - mem.buffer.byteLength) / 65536);
				try {
					if (grow > 0) mem.grow(grow);
					return 1;
				} catch {
					return 0;
				}
			},
			b: (dest, src, num) => new Uint8Array(mem.buffer).copyWithin(dest, src, src + num) // emscripten_memcpy_big
		}
	});
	const x = instance.exports;
	mem = x.c;
	x.d(); // __wasm_call_ctors
	const state = x.f(0); // rnnoise_create(默认模型)
	const ptr = x.g(FRAME * 4); // malloc
	let heap = new Float32Array(mem.buffer, ptr, FRAME);
	return {
		/** 就地降噪一帧（-1..1 浮点），返回人声概率 0..1。 */
		process(frame) {
			if (heap.buffer !== mem.buffer) heap = new Float32Array(mem.buffer, ptr, FRAME);
			for (let i = 0; i < FRAME; i++) heap[i] = frame[i] * 32768;
			const vad = x.j(state, ptr, ptr); // rnnoise_process_frame(st, out, in)
			for (let i = 0; i < FRAME; i++) frame[i] = heap[i] / 32768;
			return vad;
		}
	};
}

/** 均方值 → 0..1 电平（-60..0 dBFS）。 */
function toLevel(meanSquare) {
	const db = 10 * Math.log10(meanSquare + 1e-18);
	return Math.min(1, Math.max(0, (db + 60) / 60));
}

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

		this.rnnoise = false; // 是否启用（主线程设置）
		this.rn = null; // wasm 实例，收到 wasm 字节后才有
		this.speechy = false; // 最近一帧是否像人声
		this.soft = 0; // 连续"弱人声"帧数
		this.frame = new Float32Array(FRAME);
		this.fill = 0;
		this.queue = new Float32Array(2048);
		this.buf = new Float32Array(128);
		this.reset();

		this.port.onmessage = (e) => {
			const { wasm, ...rest } = e.data;
			if (wasm)
				loadRnnoise(wasm).then(
					(rn) => {
						this.rn = rn;
						this.reset();
					},
					() => this.port.postMessage({ rnnoiseFailed: true })
				);
			if ('rnnoise' in rest && rest.rnnoise !== this.rnnoise) this.reset();
			Object.assign(this, rest);
		};
	}

	reset() {
		this.fill = 0;
		this.queue.fill(0);
		this.qr = 0;
		this.qw = PAD;
		this.speechy = false;
		this.soft = 0;
	}

	/** 输入一个量子，按帧降噪，从延迟队列取出同样长度的输出。 */
	denoise(input) {
		const q = this.queue;
		const mask = q.length - 1;
		let i = 0;
		while (i < input.length) {
			const n = Math.min(input.length - i, FRAME - this.fill);
			this.frame.set(input.subarray(i, i + n), this.fill);
			this.fill += n;
			i += n;
			if (this.fill === FRAME) {
				let sum = 0;
				for (let k = 0; k < FRAME; k++) sum += this.frame[k] * this.frame[k];
				const loud = toLevel(sum / FRAME) >= this.threshold;
				const vad = this.rn.process(this.frame);
				this.soft = loud && vad >= VAD_SOFT ? this.soft + 1 : 0;
				this.speechy = loud && (vad >= VAD_ON || this.soft >= SOFT_FRAMES);
				for (let k = 0; k < FRAME; k++) q[(this.qw + k) & mask] = this.frame[k];
				this.qw = (this.qw + FRAME) & mask;
				this.fill = 0;
			}
		}
		const out =
			this.buf.length === input.length ? this.buf : (this.buf = new Float32Array(input.length));
		for (let k = 0; k < out.length; k++) out[k] = q[(this.qr + k) & mask];
		this.qr = (this.qr + out.length) & mask;
		return out;
	}

	process(inputs, outputs) {
		let input = inputs[0]?.[0];
		const output = outputs[0]?.[0];
		if (!output) return true;
		if (!input) {
			output.fill(0);
			return true;
		}
		// 闭麦、按键说话没按下时门一定关着，RNNoise 白算：跳过，只算电平。
		// 重新开门时清掉延迟队列，免得把关门前的旧声音放出去（门有 RAMP 渐入，不会爆音）
		const gated = this.muted || (this.mode === 'ptt' && !this.ptt);
		const useRn = this.rnnoise && this.rn && !gated;
		if (useRn && !this.rnWarm) this.reset();
		this.rnWarm = useRn;
		if (useRn) input = this.denoise(input);

		let sum = 0;
		for (let i = 0; i < input.length; i++) sum += input[i] * input[i];
		const lvl = toLevel(sum / input.length);
		this.level = Math.max(lvl, this.level * 0.9);

		let want;
		if (this.muted) want = false;
		else if (this.mode === 'open') want = true;
		else if (this.mode === 'ptt') want = this.ptt;
		else {
			if (useRn ? this.speechy : lvl >= this.threshold) this.holdUntil = currentTime + HOLD_SECONDS;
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
