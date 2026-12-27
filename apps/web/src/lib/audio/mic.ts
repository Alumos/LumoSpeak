// 麦克风音频图：getUserMedia → lumo-gate（AudioWorklet，可选 RNNoise）→ MediaStreamDestination。
// 发布到 LiveKit 的是 destination 的音轨；电平用普通字段保存，供 rAF 直接读取。
import gateUrl from './gate-worklet.js?url';
import rnnoiseUrl from '@jitsi/rnnoise-wasm/dist/rnnoise.wasm?url';
import type { Denoise, SpeakMode } from './prefs.svelte.js';
import { addWorklet, audioCtx, wakeAudio } from './context.js';

export interface MicOptions {
	deviceId?: string;
	denoise: Denoise;
	mode: SpeakMode;
	threshold: number;
	/** 即将请求麦克风，浏览器可能弹出授权 */
	onAsk?: () => void;
}

export type MicProblem = 'denied' | 'missing' | 'busy' | 'failed';

export const micProblemText: Record<MicProblem, string> = {
	denied: '麦克风没有获得允许，在地址栏旁打开权限',
	missing: '没有找到麦克风',
	busy: '麦克风打不开，可能被其他程序占用',
	failed: '麦克风启动失败'
};

export function micProblem(e: unknown): MicProblem {
	switch ((e as { name?: string } | null)?.name) {
		case 'NotAllowedError':
		case 'SecurityError':
			return 'denied';
		case 'NotFoundError':
		case 'OverconstrainedError':
			return 'missing';
		case 'NotReadableError':
		case 'AbortError':
			return 'busy';
		default:
			return 'failed';
	}
}

/** 麦克风权限；查不到时返回 unknown。 */
export async function micPermission(): Promise<PermissionState | 'unknown'> {
	try {
		return (await navigator.permissions.query({ name: 'microphone' })).state;
	} catch {
		return 'unknown';
	}
}

export class MicGraph {
	level = 0;
	open = false;
	onOpenChange?: (open: boolean) => void;

	private raw?: MediaStream;
	private source?: MediaStreamAudioSourceNode;
	private wasmSent = false;
	private closed = false;

	private constructor(
		readonly ctx: AudioContext,
		private readonly node: AudioWorkletNode,
		private readonly dest: MediaStreamAudioDestinationNode
	) {
		node.port.onmessage = (
			e: MessageEvent<{ level?: number; open?: boolean; rnnoiseFailed?: boolean }>
		) => {
			if (e.data.rnnoiseFailed) console.warn('RNNoise 加载失败，已改为不降噪');
			if (e.data.level !== undefined) this.level = e.data.level;
			if (e.data.open !== undefined) {
				this.open = e.data.open;
				this.onOpenChange?.(e.data.open);
			}
		};
	}

	static async create(opts: MicOptions): Promise<MicGraph> {
		const ctx = audioCtx();
		await addWorklet(gateUrl);
		const node = new AudioWorkletNode(ctx, 'lumo-gate', {
			numberOfInputs: 1,
			numberOfOutputs: 1,
			outputChannelCount: [1]
		});
		const dest = ctx.createMediaStreamDestination();
		node.connect(dest);
		const g = new MicGraph(ctx, node, dest);
		g.set({ mode: opts.mode, threshold: opts.threshold });
		opts.onAsk?.();
		try {
			await g.useDevice(opts.deviceId, opts.denoise).catch((e: unknown) => {
				if (!opts.deviceId || micProblem(e) !== 'missing') throw e;
				return g.useDevice(undefined, opts.denoise); // 选过的设备拔掉了，退回默认设备
			});
		} catch (e) {
			g.close();
			throw e;
		}
		return g;
	}

	/** 处理后的音轨（发布到房间）。 */
	get track(): MediaStreamTrack {
		return this.dest.stream.getAudioTracks()[0];
	}

	/** 实际使用中的输入设备 ID。 */
	get deviceId(): string {
		return this.raw?.getAudioTracks()[0]?.getSettings().deviceId ?? '';
	}

	set(params: Partial<{ mode: SpeakMode; threshold: number; ptt: boolean; muted: boolean }>) {
		this.node.port.postMessage(params);
	}

	/**
	 * 切换输入设备或降噪设置：重新采集并接入音频图，已发布的音轨不变。
	 * 用 RNNoise 时关掉浏览器自带降噪，避免处理两遍。
	 */
	async useDevice(deviceId: string | undefined, denoise: Denoise) {
		if (denoise === 'rnnoise' && !this.wasmSent) {
			this.wasmSent = true;
			loadWasm().then(
				(wasm) => this.node.port.postMessage({ wasm }),
				() => (this.wasmSent = false)
			);
		}
		this.node.port.postMessage({ rnnoise: denoise === 'rnnoise' });
		const stream = await navigator.mediaDevices.getUserMedia({
			audio: {
				deviceId: deviceId ? { exact: deviceId } : undefined,
				echoCancellation: true,
				noiseSuppression: denoise === 'browser',
				autoGainControl: true,
				channelCount: 1
			}
		});
		if (this.closed) return stream.getTracks().forEach((t) => t.stop()); // 等授权期间已经释放
		this.source?.disconnect();
		this.raw?.getTracks().forEach((t) => t.stop());
		this.raw = stream;
		this.source = this.ctx.createMediaStreamSource(stream);
		this.source.connect(this.node);
		void wakeAudio(); // 被浏览器拦住时 resume 一直不返回，不能等
	}

	/** 释放麦克风；共用的 AudioContext 不关，只断开自己的节点。 */
	close() {
		this.closed = true;
		this.source?.disconnect();
		this.raw?.getTracks().forEach((t) => t.stop());
		this.raw = undefined;
		this.track?.stop();
		this.node.port.onmessage = null;
		this.node.disconnect();
	}
}

let wasm: Promise<ArrayBuffer> | undefined;
function loadWasm(): Promise<ArrayBuffer> {
	wasm ??= fetch(rnnoiseUrl)
		.then((r) => {
			if (!r.ok) throw new Error(`rnnoise.wasm ${r.status}`);
			return r.arrayBuffer();
		})
		.catch((e: unknown) => {
			wasm = undefined;
			throw e;
		});
	return wasm;
}

export async function listDevices(): Promise<{
	inputs: MediaDeviceInfo[];
	outputs: MediaDeviceInfo[];
}> {
	const all = await navigator.mediaDevices.enumerateDevices();
	return {
		inputs: all.filter((d) => d.kind === 'audioinput' && d.deviceId),
		outputs: all.filter((d) => d.kind === 'audiooutput' && d.deviceId)
	};
}
