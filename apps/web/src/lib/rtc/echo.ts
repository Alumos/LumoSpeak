// 回声测试（docs/07 §6）：同一个页面以“发”“收”两个身份进自己的回声房间。
// 发端在 AudioContext 时钟的已知时刻发 40 ms 提示音，收端在同一个时钟上记下听到的时刻，
// 两者之差就是编码 → 上行 → 服务器转发 → 下行 → 抖动缓冲 → 解码的全程延迟。
import { Room, RoomEvent, Track, type RemoteTrack } from 'livekit-client';
import { api } from '#lib/api/client.js';
import onsetUrl from './onset-worklet.js?url';

export interface EchoResult {
	median: number; // ms
	min: number;
	max: number;
	lost: number; // 没收到的提示音个数
}

const BEEPS = 12;
const WARMUP = 2; // 前两个提示音用来让抖动缓冲稳定，不计入
const GAP = 0.7; // s
const BEEP = 0.04; // s

export function summarize(lat: number[], lost: number): EchoResult {
	const s = [...lat].sort((a, b) => a - b);
	const mid = s.length
		? s.length % 2
			? s[(s.length - 1) / 2]
			: (s[s.length / 2 - 1] + s[s.length / 2]) / 2
		: 0;
	return {
		median: Math.round(mid),
		min: Math.round(s[0] ?? 0),
		max: Math.round(s.at(-1) ?? 0),
		lost
	};
}

/** 必须在点击事件里调用：AudioContext 要靠这次点击启动。 */
export async function echoTest(
	onProgress?: (done: number, total: number) => void
): Promise<EchoResult> {
	const ctx = new AudioContext({ latencyHint: 'interactive' });
	void ctx.resume();
	const tx = new Room();
	const rx = new Room();
	const sink = new Audio();
	try {
		const [tok] = await Promise.all([
			api<{ send: string; recv: string }>('POST', '/rtc/echo-token'),
			ctx.audioWorklet.addModule(onsetUrl)
		]);
		const url = `${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}`;
		const subscribed = new Promise<MediaStreamTrack>((resolve) =>
			rx.on(RoomEvent.TrackSubscribed, (t: RemoteTrack) => resolve(t.mediaStreamTrack))
		);
		const opts = { maxRetries: 0, peerConnectionTimeout: 8000 }; // 测试而已，连不上就早点说
		await Promise.all([rx.connect(url, tok.recv, opts), tx.connect(url, tok.send, opts)]);

		const osc = ctx.createOscillator();
		osc.frequency.value = 1000;
		const gate = ctx.createGain();
		gate.gain.value = 0;
		const out = ctx.createMediaStreamDestination();
		osc.connect(gate).connect(out);
		osc.start();
		await tx.localParticipant.publishTrack(out.stream.getAudioTracks()[0], {
			source: Track.Source.Microphone,
			dtx: false,
			red: false
		});
		const track = await Promise.race([
			subscribed,
			new Promise<never>((_, reject) => setTimeout(() => reject(new Error('echo: no track')), 8000))
		]);

		// Chrome 的远端音轨要挂在媒体元素上才会流进 Web Audio
		sink.muted = true;
		sink.srcObject = new MediaStream([track]);
		void sink.play().catch(() => {});
		const det = new AudioWorkletNode(ctx, 'lumo-onset');
		const silent = ctx.createGain();
		silent.gain.value = 0;
		ctx
			.createMediaStreamSource(new MediaStream([track]))
			.connect(det)
			.connect(silent)
			.connect(ctx.destination);
		const heard: number[] = [];
		det.port.onmessage = (e: MessageEvent<number>) => heard.push(e.data);

		const start = ctx.currentTime + 0.3;
		const sent = Array.from({ length: BEEPS }, (_, i) => start + i * GAP);
		for (const t of sent) {
			gate.gain.setValueAtTime(0.5, t);
			gate.gain.setValueAtTime(0, t + BEEP);
		}
		for (let i = 1; i <= BEEPS; i++) {
			await new Promise((r) => setTimeout(r, GAP * 1000));
			onProgress?.(i, BEEPS);
		}
		await new Promise((r) => setTimeout(r, GAP * 1000));

		const lat: number[] = [];
		let lost = 0;
		sent.slice(WARMUP).forEach((t) => {
			const h = heard.find((x) => x > t && x < t + GAP);
			if (h === undefined) lost++;
			else lat.push((h - t) * 1000);
		});
		if (!lat.length) throw new Error('echo: nothing heard');
		return summarize(lat, lost);
	} finally {
		sink.srcObject = null;
		await Promise.allSettled([tx.disconnect(), rx.disconnect()]);
		await ctx.close().catch(() => {});
	}
}
