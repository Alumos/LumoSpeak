// @ts-nocheck -- 运行在 AudioWorkletGlobalScope，TS 的 DOM 类型库不包含这些全局名
/* global AudioWorkletProcessor, registerProcessor, sampleRate */
// 30 秒回放的环形缓冲（docs/02 §5.4）：单声道 16 位，48 kHz 下约 2.9 MB。
// 收到 'dump' 时按时间顺序复制一份发回主线程，缓冲本身继续录。
const SECONDS = 30;

class LumoReplay extends AudioWorkletProcessor {
	constructor() {
		super();
		this.buf = new Int16Array(sampleRate * SECONDS);
		this.pos = 0;
		this.full = false;
		this.port.onmessage = (e) => {
			if (e.data !== 'dump') return;
			const n = this.full ? this.buf.length : this.pos;
			const out = new Int16Array(n);
			if (this.full) {
				out.set(this.buf.subarray(this.pos));
				out.set(this.buf.subarray(0, this.pos), this.buf.length - this.pos);
			} else {
				out.set(this.buf.subarray(0, n));
			}
			this.port.postMessage(out, [out.buffer]);
		};
	}

	process(inputs) {
		const ch = inputs[0] && inputs[0][0];
		const n = ch ? ch.length : 128;
		for (let i = 0; i < n; i++) {
			const x = ch ? Math.max(-1, Math.min(1, ch[i])) : 0;
			this.buf[this.pos] = x < 0 ? x * 0x8000 : x * 0x7fff;
			if (++this.pos === this.buf.length) {
				this.pos = 0;
				this.full = true;
			}
		}
		return true;
	}
}

registerProcessor('lumo-replay', LumoReplay);
