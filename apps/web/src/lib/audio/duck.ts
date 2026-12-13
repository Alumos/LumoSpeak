// 音乐闪避（docs/02 §8）：有人说话时 Bot 音量压到 25%，停止说话 800 ms 后恢复。
// 说话检测和压低都在音频线程（duck-worklet.js），主线程只负责连线：
// 不经过定时器轮询，也不走 LiveKit setVolume（它的增益时间常数是 100 ms），压低在几十毫秒内完成。
// Bot 的声音额外延后 MUSIC_DELAY 播放（音乐不需要和谁对齐），压低基本和人声同时到达耳朵。
import workletUrl from './duck-worklet.js?url';
import { addWorklet, audioCtx, wakeAudio } from './context.js';

export const MUSIC_DELAY = 0.03;

type Voice = {
	who: string;
	track: MediaStreamTrack;
	src?: MediaStreamAudioSourceNode;
	det?: AudioWorkletNode;
	linked: boolean;
};

export class MusicDucker {
	private voices = new Map<string, Voice>();
	private bots = new Map<string, { delay: DelayNode; gain: GainNode }>();
	private mix: AudioWorkletNode | null = null;
	private loading = false;
	private enabled = true;
	private skip: (who: string) => boolean = () => false;

	/** Bot 音轨的 webAudioPlugins：延迟 + 闪避增益。 */
	addBot(key: string): AudioNode[] {
		this.removeBot(key);
		const ctx = audioCtx();
		const delay = new DelayNode(ctx, { delayTime: MUSIC_DELAY, maxDelayTime: MUSIC_DELAY });
		const gain = new GainNode(ctx, { gain: 1 });
		this.bots.set(key, { delay, gain });
		if (this.mix) this.link(gain);
		else void this.start();
		return [delay, gain];
	}

	removeBot(key: string) {
		const b = this.bots.get(key);
		if (!b) return;
		this.bots.delete(key);
		b.delay.disconnect();
		b.gain.disconnect();
		if (this.mix) {
			try {
				this.mix.disconnect(b.gain.gain);
			} catch {
				// 还没连上
			}
		}
		if (this.bots.size === 0) this.stop();
	}

	/** 一路人声；Bot 不在时只登记，不建节点。 */
	addVoice(key: string, who: string, track: MediaStreamTrack) {
		this.removeVoice(key);
		const v: Voice = { who, track, linked: false };
		this.voices.set(key, v);
		if (this.mix) this.detect(v);
	}

	removeVoice(key: string) {
		const v = this.voices.get(key);
		if (v) this.undetect(v);
		this.voices.delete(key);
	}

	/** enabled：本人开着闪避且没闭听；skip 返回 true 的人（比如被自己静音的）不算。 */
	update(enabled: boolean, skip: (who: string) => boolean) {
		this.enabled = enabled;
		this.skip = skip;
		if (!this.mix) return;
		this.mix.port.postMessage({ enabled });
		this.voices.forEach((v) => this.relink(v));
	}

	close() {
		[...this.bots.keys()].forEach((k) => this.removeBot(k));
		this.voices.clear();
	}

	private async start() {
		if (this.loading) return;
		this.loading = true;
		void wakeAudio();
		try {
			await addWorklet(workletUrl);
		} catch {
			return; // 加载失败就不闪避，音乐保持原音量
		} finally {
			this.loading = false;
		}
		if (this.mix || this.bots.size === 0) return;
		const mix = new AudioWorkletNode(audioCtx(), 'lumo-duck', {
			numberOfInputs: 1,
			numberOfOutputs: 1,
			outputChannelCount: [1],
			channelCount: 1,
			channelCountMode: 'explicit'
		});
		mix.port.postMessage({ enabled: this.enabled });
		this.mix = mix;
		this.bots.forEach((b) => this.link(b.gain));
		this.voices.forEach((v) => this.detect(v));
	}

	private stop() {
		this.voices.forEach((v) => this.undetect(v));
		this.mix?.port.postMessage('stop');
		this.mix?.disconnect();
		this.mix = null;
	}

	private link(gain: GainNode) {
		gain.gain.value = 0; // 增益完全由 lumo-duck 的输出决定
		this.mix!.connect(gain.gain);
	}

	private detect(v: Voice) {
		const ctx = audioCtx();
		v.src = ctx.createMediaStreamSource(new MediaStream([v.track]));
		v.det = new AudioWorkletNode(ctx, 'lumo-duck-detect', {
			numberOfInputs: 1,
			numberOfOutputs: 1,
			outputChannelCount: [1],
			channelCount: 1,
			channelCountMode: 'explicit'
		});
		v.src.connect(v.det);
		this.relink(v);
	}

	private relink(v: Voice) {
		if (!v.det || !this.mix) return;
		const want = !this.skip(v.who);
		if (want === v.linked) return;
		if (want) v.det.connect(this.mix);
		else v.det.disconnect();
		v.linked = want;
	}

	private undetect(v: Voice) {
		v.src?.disconnect();
		v.det?.port.postMessage('stop');
		v.det?.disconnect();
		v.src = v.det = undefined;
		v.linked = false;
	}
}
