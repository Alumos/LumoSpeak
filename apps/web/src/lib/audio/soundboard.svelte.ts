// 音效板：点一下经 LiveKit 可靠 data（topic=sfx）广播 {clip_id}，所有人从缓存本地播放（docs/02 §7）。
import { api } from '#lib/api/client.js';
import { prefs } from '#lib/audio/prefs.svelte.js';
import { voice } from '#lib/rtc/session.svelte.js';

export interface Clip {
	id: string;
	name: string;
	duration_ms: number;
	mine: boolean;
}

const COOLDOWN_MS = 2000; // 同一个人 2 秒内只能触发一次
const ID_RE = /^[0-9A-HJKMNP-TV-Z]{26}$/;
const CACHE_MAX = 60;

class SoundBoard {
	clips = $state<Clip[]>([]);
	spaceId = $state<string | null>(null);
	/** 自己上次触发的时间，界面用来显示冷却 */
	coolingUntil = $state(0);

	private ctx: AudioContext | null = null;
	private gain: GainNode | null = null;
	private cache = new Map<string, Promise<AudioBuffer>>();
	private last = new Map<string, number>();

	async load(spaceId: string | null) {
		this.spaceId = spaceId;
		this.clips = spaceId ? await api<Clip[]>('GET', `/spaces/${spaceId}/sounds`) : [];
	}

	async upload(blob: Blob, name: string) {
		if (!this.spaceId) return;
		const fd = new FormData();
		fd.set('name', name);
		fd.set('file', blob, 'clip.wav');
		const c = await api<Clip>('POST', `/spaces/${this.spaceId}/sounds`, fd);
		this.clips = [...this.clips, c];
	}

	async remove(id: string) {
		await api('DELETE', `/sounds/${id}`);
		this.clips = this.clips.filter((c) => c.id !== id);
		this.cache.delete(id);
	}

	/** 触发一个音效：自己立即听到，同时广播给房间里的人。 */
	trigger(id: string): boolean {
		const now = performance.now();
		if (voice.phase !== 'connected' || now < this.coolingUntil) return false;
		this.coolingUntil = now + COOLDOWN_MS;
		void this.play(id);
		void voice.sendData('sfx', { clip_id: id }, true);
		return true;
	}

	/** 收到别人触发的音效。 */
	receive(msg: unknown, from: string) {
		const id = (msg as { clip_id?: unknown }).clip_id;
		if (typeof id !== 'string' || !ID_RE.test(id)) return;
		const now = performance.now();
		const prev = this.last.get(from);
		if (prev !== undefined && now - prev < COOLDOWN_MS) return; // 别人改了客户端也刷不了屏
		this.last.set(from, now);
		void this.play(id);
	}

	setVolume(v: number) {
		if (this.gain) this.gain.gain.value = v;
	}

	private output(): { ctx: AudioContext; gain: GainNode } {
		if (!this.ctx || !this.gain) {
			this.ctx = new AudioContext({ latencyHint: 'interactive' });
			this.gain = new GainNode(this.ctx, { gain: prefs.sfxVolume });
			this.gain.connect(this.ctx.destination);
		}
		// 跟随选择的扬声器（浏览器支持时）
		const sink = (this.ctx as AudioContext & { setSinkId?: (id: string) => Promise<void> })
			.setSinkId;
		if (sink && prefs.speakerId) void sink.call(this.ctx, prefs.speakerId).catch(() => {});
		return { ctx: this.ctx, gain: this.gain };
	}

	private buffer(ctx: AudioContext, id: string): Promise<AudioBuffer> {
		let p = this.cache.get(id);
		if (!p) {
			p = fetch(`/api/sounds/${id}.wav`)
				.then((r) => (r.ok ? r.arrayBuffer() : Promise.reject(new Error(String(r.status)))))
				.then((b) => ctx.decodeAudioData(b));
			p.catch(() => this.cache.delete(id));
			this.cache.set(id, p);
			if (this.cache.size > CACHE_MAX) this.cache.delete(this.cache.keys().next().value!);
		}
		return p;
	}

	private async play(id: string) {
		if (voice.deafened || prefs.sfxVolume <= 0) return;
		const { ctx, gain } = this.output();
		if (ctx.state === 'suspended') await ctx.resume().catch(() => {});
		try {
			const src = new AudioBufferSourceNode(ctx, { buffer: await this.buffer(ctx, id) });
			src.connect(gain);
			src.start();
		} catch {
			/* 文件已删除或解码失败：静默忽略 */
		}
	}
}

export const soundboard = new SoundBoard();

voice.onPeerData('sfx', (msg, from) => soundboard.receive(msg, from));
