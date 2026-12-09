// 语音会话：全项目唯一直接引用 livekit-client 的地方（AGENTS.md 约定），以后换实现只改这一层。
import {
	ConnectionState,
	Room,
	RoomEvent,
	Track,
	type LocalTrackPublication,
	type Participant,
	type RemoteTrack
} from 'livekit-client';
import { api, ApiError } from '#lib/api/client.js';
import { MicGraph } from '#lib/audio/mic.js';
import { prefs } from '#lib/audio/prefs.svelte.js';

export interface Peer {
	identity: string;
	name: string;
	isLocal: boolean;
	micMuted: boolean;
	kind: string;
}

type Phase = 'idle' | 'connecting' | 'connected' | 'reconnecting';

interface RtcToken {
	token: string;
	room: string;
	identity: string;
	voice_quality: 'standard' | 'hd';
}

function peerOf(p: Participant, isLocal: boolean): Peer {
	let kind = 'user';
	try {
		kind = (JSON.parse(p.metadata || '{}') as { kind?: string }).kind ?? 'user';
	} catch {
		/* 元数据不是 JSON 时按普通用户处理 */
	}
	const mic = p.getTrackPublication(Track.Source.Microphone);
	return {
		identity: p.identity,
		name: p.name || p.identity,
		isLocal,
		micMuted: !mic || mic.isMuted,
		kind
	};
}

class VoiceSession {
	phase = $state<Phase>('idle');
	channelId = $state<string | null>(null);
	selfId = $state('');
	peers = $state<Peer[]>([]);
	micMuted = $state(false);
	deafened = $state(false);
	rtt = $state<number | null>(null);
	loss = $state(0);
	error = $state('');

	mic: MicGraph | null = null;
	private room: Room | null = null;
	private pub: LocalTrackPublication | null = null;
	private audioBox: HTMLElement | null = null;
	private statsTimer: ReturnType<typeof setInterval> | undefined;
	private mutedBeforeDeafen = false;
	private joinSeq = 0;

	/** 确保麦克风音频图存在（试音页和进房共用）。 */
	async ensureMic(): Promise<MicGraph> {
		if (!this.mic) {
			this.mic = await MicGraph.create({
				deviceId: prefs.micId || undefined,
				noiseSuppression: prefs.noiseSuppression,
				mode: prefs.mode,
				threshold: prefs.threshold
			});
		}
		return this.mic;
	}

	async join(channelId: string) {
		if (this.channelId === channelId && this.phase !== 'idle') return;
		await this.leave();
		const seq = ++this.joinSeq;
		this.error = '';
		this.phase = 'connecting';
		this.channelId = channelId;
		try {
			const [tok, mic] = await Promise.all([
				api<RtcToken>('POST', `/channels/${channelId}/rtc-token`),
				this.ensureMic()
			]);
			if (seq !== this.joinSeq) return;
			this.selfId = tok.identity;
			const room = new Room({
				adaptiveStream: false,
				dynacast: false,
				disconnectOnPageLeave: true
			});
			this.room = room;
			this.wire(room);
			const proto = location.protocol === 'https:' ? 'wss' : 'ws';
			await room.connect(`${proto}://${location.host}`, tok.token, { autoSubscribe: true });
			if (seq !== this.joinSeq) return;
			this.pub = await room.localParticipant.publishTrack(mic.track, {
				source: Track.Source.Microphone,
				dtx: true,
				red: true,
				audioPreset: { maxBitrate: tok.voice_quality === 'hd' ? 48_000 : 32_000 }
			});
			mic.set({ muted: this.micMuted || this.deafened });
			if (this.micMuted || this.deafened) await this.pub.mute();
			if (prefs.speakerId)
				await room.switchActiveDevice('audiooutput', prefs.speakerId).catch(() => {});
			await room.startAudio();
			this.phase = 'connected';
			this.refresh();
			this.statsTimer = setInterval(() => void this.pollStats(), 2000);
		} catch (e) {
			if (seq !== this.joinSeq) return;
			await this.leave();
			this.error = joinError(e);
		}
	}

	async leave() {
		clearInterval(this.statsTimer);
		const room = this.room;
		this.room = null;
		this.pub = null;
		if (room) await room.disconnect();
		this.audioBox?.replaceChildren();
		this.phase = 'idle';
		this.channelId = null;
		this.peers = [];
		this.rtt = null;
		this.loss = 0;
	}

	async toggleMic() {
		if (this.deafened) {
			await this.toggleDeafen();
			return;
		}
		this.micMuted = !this.micMuted;
		await this.applyMute();
	}

	async toggleDeafen() {
		this.deafened = !this.deafened;
		if (this.deafened) {
			this.mutedBeforeDeafen = this.micMuted;
			this.micMuted = true;
		} else {
			this.micMuted = this.mutedBeforeDeafen;
		}
		this.applyVolumes();
		await this.applyMute();
	}

	/** 按键说话：只在页面获得焦点时有效（网页限制，docs/02 §5.1）。 */
	setPtt(down: boolean) {
		this.mic?.set({ ptt: down });
	}

	async setSpeaker(deviceId: string) {
		await this.room?.switchActiveDevice('audiooutput', deviceId);
	}

	/** rAF 中调用：返回 0..1 的说话电平。 */
	levelOf(identity: string, isLocal: boolean): number {
		if (isLocal) return this.mic && this.mic.open && !this.micMuted ? this.mic.level : 0;
		const p = this.room?.remoteParticipants.get(identity);
		return p ? Math.min(1, p.audioLevel * 2.5) : 0;
	}

	private async applyMute() {
		this.mic?.set({ muted: this.micMuted });
		if (this.pub) {
			if (this.micMuted) await this.pub.mute();
			else await this.pub.unmute();
		}
		this.refresh();
	}

	private applyVolumes() {
		this.room?.remoteParticipants.forEach((p) => p.setVolume(this.deafened ? 0 : 1));
	}

	private wire(room: Room) {
		const refresh = () => this.refresh();
		room
			.on(RoomEvent.ParticipantConnected, refresh)
			.on(RoomEvent.ParticipantDisconnected, refresh)
			.on(RoomEvent.TrackMuted, refresh)
			.on(RoomEvent.TrackUnmuted, refresh)
			.on(RoomEvent.TrackPublished, refresh)
			.on(RoomEvent.TrackUnpublished, refresh)
			.on(RoomEvent.LocalTrackPublished, refresh)
			.on(RoomEvent.ParticipantNameChanged, refresh)
			.on(RoomEvent.TrackSubscribed, (track: RemoteTrack, _pub, participant) => {
				if (track.kind !== Track.Kind.Audio) return;
				const el = track.attach();
				this.box().append(el);
				if (this.deafened) participant.setVolume(0);
				refresh();
			})
			.on(RoomEvent.TrackUnsubscribed, (track: RemoteTrack) => {
				track.detach().forEach((el) => el.remove());
				refresh();
			})
			.on(RoomEvent.Reconnecting, () => (this.phase = 'reconnecting'))
			.on(RoomEvent.Reconnected, () => (this.phase = 'connected'))
			.on(RoomEvent.Disconnected, () => {
				if (this.room === room) void this.leave();
			})
			.on(RoomEvent.ConnectionStateChanged, (s: ConnectionState) => {
				if (s === ConnectionState.Reconnecting || s === ConnectionState.SignalReconnecting)
					this.phase = 'reconnecting';
			});
	}

	private box(): HTMLElement {
		if (!this.audioBox) {
			this.audioBox = document.createElement('div');
			this.audioBox.hidden = true;
			document.body.append(this.audioBox);
		}
		return this.audioBox;
	}

	private refresh() {
		const room = this.room;
		if (!room) return;
		const list = [peerOf(room.localParticipant, true)];
		list[0].micMuted = this.micMuted;
		room.remoteParticipants.forEach((p) => list.push(peerOf(p, false)));
		this.peers = list;
	}

	private async pollStats() {
		const report = await this.pub?.track?.getRTCStatsReport();
		if (!report) return;
		let rtt: number | null = null;
		let loss = 0;
		report.forEach((s: Record<string, unknown>) => {
			if (
				s.type === 'candidate-pair' &&
				s.nominated &&
				typeof s.currentRoundTripTime === 'number'
			) {
				rtt = s.currentRoundTripTime * 1000;
			}
			if (s.type === 'remote-inbound-rtp') {
				if (typeof s.fractionLost === 'number') loss = s.fractionLost * 100;
				if (rtt === null && typeof s.roundTripTime === 'number') rtt = s.roundTripTime * 1000;
			}
		});
		this.rtt = rtt === null ? null : Math.round(rtt);
		this.loss = Math.round(loss * 10) / 10;
	}
}

// 接口错误自带中文提示；livekit-client 的英文错误换成能照着排查的说法
function joinError(e: unknown): string {
	if (e instanceof ApiError) return e.message;
	if (e instanceof DOMException && e.name === 'NotAllowedError') return '浏览器没有允许使用麦克风';
	if (e instanceof Error && /pc connection|ice|transport/i.test(e.message)) {
		return '语音连不上：服务器的 UDP 7881 端口可能没放行';
	}
	return '进不去语音，稍后再试';
}

export const voice = new VoiceSession();
