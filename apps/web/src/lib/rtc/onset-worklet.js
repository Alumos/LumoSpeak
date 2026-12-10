// @ts-nocheck -- 运行在 AudioWorkletGlobalScope，TS 的 DOM 类型库不包含这些全局名
/* global AudioWorkletProcessor, registerProcessor, sampleRate, currentTime */
// 回声测试的收端：安静 200 ms 之后第一个超过门限的采样，按采样精度报告它的时间。

const THRESHOLD = 0.05;
const QUIET = 0.2;

class LumoOnset extends AudioWorkletProcessor {
	constructor() {
		super();
		this.lastLoud = -1;
	}

	process(inputs) {
		const input = inputs[0]?.[0];
		if (!input) return true;
		for (let i = 0; i < input.length; i++) {
			if (Math.abs(input[i]) < THRESHOLD) continue;
			const t = currentTime + i / sampleRate;
			if (t - this.lastLoud > QUIET) this.port.postMessage(t);
			this.lastLoud = t;
		}
		return true;
	}
}

registerProcessor('lumo-onset', LumoOnset);
