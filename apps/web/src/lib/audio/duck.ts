// 音乐闪避（docs/02 §8）：有人说话时 Bot 音量平滑降到 25%，停止说话 800 ms 后恢复。
// 说话检测在本地做：LiveKit 服务端下发的 audioLevel 间隔太长，达不到 200 ms 内压低。
export const DUCK_LEVEL = 0.25;
export const DUCK_HOLD_MS = 800;
const DOWN_MS = 150; // 压低用时
const UP_MS = 400; // 恢复用时（慢一点听起来更自然）
const SPEECH_RMS = 0.015;

export class Ducker {
	factor = 1;
	private lastSpeech = -Infinity;
	private lastStep: number | null = null;

	/** 每个检测周期调用一次，返回当前应乘到 Bot 音量上的系数。 */
	step(now: number, speaking: boolean): number {
		const dt = this.lastStep === null ? 0 : now - this.lastStep;
		this.lastStep = now;
		if (speaking) this.lastSpeech = now;
		const target = now - this.lastSpeech < DUCK_HOLD_MS ? DUCK_LEVEL : 1;
		const span = 1 - DUCK_LEVEL;
		if (target < this.factor) this.factor = Math.max(target, this.factor - (span * dt) / DOWN_MS);
		else if (target > this.factor)
			this.factor = Math.min(target, this.factor + (span * dt) / UP_MS);
		return this.factor;
	}

	reset() {
		this.factor = 1;
		this.lastSpeech = -Infinity;
		this.lastStep = null;
	}
}

/** 给每条远端人声挂一个 AnalyserNode，共用一个 AudioContext。 */
export class SpeechMeter {
	private ctx: AudioContext | null = null;
	private nodes = new Map<
		string,
		{ src: MediaStreamAudioSourceNode; an: AnalyserNode; who: string }
	>();
	private buf = new Float32Array(512);

	add(key: string, who: string, track: MediaStreamTrack) {
		this.remove(key);
		this.ctx ??= new AudioContext();
		if (this.ctx.state === 'suspended') void this.ctx.resume().catch(() => {});
		const src = this.ctx.createMediaStreamSource(new MediaStream([track]));
		const an = new AnalyserNode(this.ctx, { fftSize: 512 });
		src.connect(an);
		this.nodes.set(key, { src, an, who });
	}

	remove(key: string) {
		this.nodes.get(key)?.src.disconnect();
		this.nodes.delete(key);
	}

	/** 是否有人在说话；skip 返回 true 的人（比如被自己静音的）不算。 */
	speaking(skip: (who: string) => boolean): boolean {
		for (const { an, who } of this.nodes.values()) {
			if (skip(who)) continue;
			an.getFloatTimeDomainData(this.buf);
			let sum = 0;
			for (const x of this.buf) sum += x * x;
			if (Math.sqrt(sum / this.buf.length) > SPEECH_RMS) return true;
		}
		return false;
	}

	close() {
		this.nodes.forEach((n) => n.src.disconnect());
		this.nodes.clear();
		void this.ctx?.close().catch(() => {});
		this.ctx = null;
	}
}
