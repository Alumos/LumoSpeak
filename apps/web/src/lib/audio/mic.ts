// 麦克风音频图：getUserMedia → lumo-gate（AudioWorklet）→ MediaStreamDestination。
// 发布到 LiveKit 的是 destination 的音轨；电平用普通字段保存，供 rAF 直接读取。
import gateUrl from './gate-worklet.js?url';
import type { SpeakMode } from './prefs.svelte.js';

export interface MicOptions {
	deviceId?: string;
	noiseSuppression: boolean;
	mode: SpeakMode;
	threshold: number;
}

export class MicGraph {
	level = 0;
	open = false;
	onOpenChange?: (open: boolean) => void;

	private raw?: MediaStream;
	private source?: MediaStreamAudioSourceNode;

	private constructor(
		readonly ctx: AudioContext,
		private readonly node: AudioWorkletNode,
		private readonly dest: MediaStreamAudioDestinationNode
	) {
		node.port.onmessage = (e: MessageEvent<{ level?: number; open?: boolean }>) => {
			if (e.data.level !== undefined) this.level = e.data.level;
			if (e.data.open !== undefined) {
				this.open = e.data.open;
				this.onOpenChange?.(e.data.open);
			}
		};
	}

	static async create(opts: MicOptions): Promise<MicGraph> {
		const ctx = new AudioContext({ latencyHint: 'interactive', sampleRate: 48000 });
		await ctx.audioWorklet.addModule(gateUrl);
		const node = new AudioWorkletNode(ctx, 'lumo-gate', {
			numberOfInputs: 1,
			numberOfOutputs: 1,
			outputChannelCount: [1]
		});
		const dest = ctx.createMediaStreamDestination();
		node.connect(dest);
		const g = new MicGraph(ctx, node, dest);
		g.set({ mode: opts.mode, threshold: opts.threshold });
		await g.useDevice(opts.deviceId, opts.noiseSuppression);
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

	/** 切换输入设备或降噪设置：重新采集并接入音频图，已发布的音轨不变。 */
	async useDevice(deviceId: string | undefined, noiseSuppression: boolean) {
		const stream = await navigator.mediaDevices.getUserMedia({
			audio: {
				deviceId: deviceId ? { exact: deviceId } : undefined,
				echoCancellation: true,
				noiseSuppression,
				autoGainControl: true,
				channelCount: 1
			}
		});
		this.source?.disconnect();
		this.raw?.getTracks().forEach((t) => t.stop());
		this.raw = stream;
		this.source = this.ctx.createMediaStreamSource(stream);
		this.source.connect(this.node);
		if (this.ctx.state === 'suspended') await this.ctx.resume();
	}

	async close() {
		this.source?.disconnect();
		this.raw?.getTracks().forEach((t) => t.stop());
		this.track?.stop();
		await this.ctx.close();
	}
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
