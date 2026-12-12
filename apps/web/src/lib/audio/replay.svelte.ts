// 30 秒回放（docs/02 §5.4）：把自己听到的房间混音持续缓存在内存里，点保存才编码下载。
// 服务器零存储；开启期间名字旁会向所有人显示标记（由服务器写进 attributes）。
import workletUrl from './replay-worklet.js?url';
import { encodeWav } from './wav.js';
import { muxOpus, type OpusPacket } from './ogg.js';
import { addWorklet, audioCtx } from './context.js';
import { voice } from '#lib/rtc/session.svelte.js';

const RATE = 48000;

/** 用 WebCodecs 编成 Opus 并封装成 .ogg；浏览器不支持时抛错，由调用方退回 WAV。 */
export async function encodeOgg(pcm: Int16Array<ArrayBuffer>): Promise<Blob> {
	const cfg = { codec: 'opus', sampleRate: RATE, numberOfChannels: 1, bitrate: 64_000 };
	if (typeof AudioEncoder === 'undefined' || !(await AudioEncoder.isConfigSupported(cfg)).supported)
		throw new Error('opus encoder unavailable');
	const packets: OpusPacket[] = [];
	let preSkip = 312;
	let failed: unknown = null;
	const enc = new AudioEncoder({
		output: (chunk, meta) => {
			const d = new Uint8Array(chunk.byteLength);
			chunk.copyTo(d);
			packets.push({ data: d, samples: Math.round(((chunk.duration ?? 20_000) * RATE) / 1e6) });
			const head = meta?.decoderConfig?.description;
			if (head && head.byteLength >= 12) {
				const b = ArrayBuffer.isView(head)
					? new DataView(head.buffer, head.byteOffset, head.byteLength)
					: new DataView(head);
				preSkip = b.getUint16(10, true);
			}
		},
		error: (e) => (failed = e)
	});
	enc.configure(cfg);
	const step = RATE; // 每次喂 1 秒
	for (let i = 0; i < pcm.length; i += step) {
		const part = pcm.subarray(i, i + step);
		const ad = new AudioData({
			format: 's16',
			sampleRate: RATE,
			numberOfChannels: 1,
			numberOfFrames: part.length,
			timestamp: Math.round((i / RATE) * 1e6),
			data: part
		});
		enc.encode(ad);
		ad.close();
	}
	await enc.flush();
	enc.close();
	if (failed) throw failed instanceof Error ? failed : new Error('encode failed');
	const file = muxOpus(packets, { channels: 1, rate: RATE, preSkip, totalSamples: pcm.length });
	return new Blob([file.buffer as ArrayBuffer], { type: 'audio/ogg' });
}

function toWav(pcm: Int16Array): Blob {
	const f = new Float32Array(pcm.length);
	for (let i = 0; i < pcm.length; i++) f[i] = pcm[i] / 0x8000;
	return new Blob([encodeWav(f, RATE)], { type: 'audio/wav' });
}

function download(blob: Blob, name: string) {
	const a = document.createElement('a');
	a.href = URL.createObjectURL(blob);
	a.download = name;
	a.click();
	setTimeout(() => URL.revokeObjectURL(a.href), 10_000);
}

class Replay {
	active = $state(false);
	saving = $state(false);

	private ctx: AudioContext | null = null;
	private node: AudioWorkletNode | null = null;
	private remote: GainNode | null = null;
	private local: GainNode | null = null;
	private srcs = new Map<string, MediaStreamAudioSourceNode>();
	private untap: (() => void) | null = null;

	async start() {
		if (this.ctx) return;
		const ctx = audioCtx(); // 全页共用，固定 48 kHz（= RATE）
		this.ctx = ctx;
		await addWorklet(workletUrl);
		if (this.ctx !== ctx) return; // 加载期间已经关掉
		const node = new AudioWorkletNode(ctx, 'lumo-replay', {
			channelCount: 1,
			channelCountMode: 'explicit'
		});
		// 接一个静音的出口，保证 worklet 一直被调度
		node.connect(new GainNode(ctx, { gain: 0 })).connect(ctx.destination);
		this.remote = new GainNode(ctx, { gain: voice.deafened ? 0 : 1 });
		this.local = new GainNode(ctx);
		this.remote.connect(node);
		this.local.connect(node);
		this.node = node;
		this.untap = voice.tap({
			add: (key, track, remote) => {
				this.srcs.get(key)?.disconnect();
				const src = ctx.createMediaStreamSource(new MediaStream([track]));
				src.connect(remote ? this.remote! : this.local!);
				this.srcs.set(key, src);
			},
			remove: (key) => {
				this.srcs.get(key)?.disconnect();
				this.srcs.delete(key);
			}
		});
		this.active = true;
	}

	stop() {
		this.untap?.();
		this.untap = null;
		this.srcs.forEach((s) => s.disconnect());
		this.srcs.clear();
		this.node?.disconnect();
		this.remote?.disconnect();
		this.local?.disconnect();
		if (this.node) this.node.port.onmessage = null;
		this.ctx = this.node = this.remote = this.local = null;
		this.active = false;
	}

	/** 闭听时不录别人的声音。 */
	setDeafened(d: boolean) {
		if (this.remote) this.remote.gain.value = d ? 0 : 1;
	}

	async save() {
		const node = this.node;
		if (!node || this.saving) return;
		this.saving = true;
		try {
			const pcm = await new Promise<Int16Array<ArrayBuffer>>((resolve) => {
				node.port.onmessage = (e: MessageEvent<Int16Array<ArrayBuffer>>) => resolve(e.data);
				node.port.postMessage('dump');
			});
			const stamp = new Date().toISOString().slice(0, 19).replace(/[-:]/g, '').replace('T', '-');
			try {
				download(await encodeOgg(pcm), `lumo-${stamp}.ogg`);
			} catch {
				download(toWav(pcm), `lumo-${stamp}.wav`);
			}
		} finally {
			this.saving = false;
		}
	}
}

export const replay = new Replay();
