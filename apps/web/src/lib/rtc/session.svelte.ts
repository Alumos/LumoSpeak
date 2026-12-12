// 语音会话：全项目唯一直接引用 livekit-client 的地方（AGENTS.md 约定），以后换实现只改这一层。
import {
	ConnectionState,
	DisconnectReason,
	RemoteAudioTrack,
	Room,
	RoomEvent,
	ScreenSharePresets,
	Track,
	VideoQuality,
	type LocalTrackPublication,
	type Participant,
	type RemoteTrack
} from 'livekit-client';
import { api, ApiError } from '#lib/api/client.js';
import { MicGraph } from '#lib/audio/mic.js';
import { denoise, prefs } from '#lib/audio/prefs.svelte.js';
import { setVolume, volumeOf } from '#lib/audio/volumes.svelte.js';
import { Ducker, SpeechMeter } from '#lib/audio/duck.js';
import { audioCtx, sleepAudio, wakeAudio } from '#lib/audio/context.js';

export const DJ_IDENTITY = 'bot:dj';

export interface DjTrack {
	id: string;
	kind: 'lib' | 'url' | 'ncm';
	title: string;
	artist?: string;
	cover?: string;
	by: string;
	dur_ms: number; // 0 = 未知
}

export type DjMode = 'off' | 'all' | 'one';

/** 音乐 Bot 的播放状态，来自 bot:dj 参与者的 attributes（lumo.dj）。 */
export interface DjState {
	present: boolean;
	now: (DjTrack & { pos_ms: number }) | null;
	queue: DjTrack[];
	paused: boolean;
	volume: number;
	mode?: DjMode;
	can_prev?: boolean;
	/** 播放失败之类要提示所有人的消息，按 id 去重 */
	notice?: { id: string; text: string };
	at: number; // 收到这份状态时的 performance.now()，用来推算播放位置
}

function parseDj(raw: string): DjState | null {
	if (!raw) return null;
	try {
		return { ...(JSON.parse(raw) as Omit<DjState, 'at'>), at: performance.now() };
	} catch {
		return null;
	}
}

export interface Peer {
	identity: string;
	name: string;
	isLocal: boolean;
	micMuted: boolean;
	kind: string;
	replay: boolean; // 开着 30 秒回放缓存（向所有人显示）
	screen?: ScreenView; // 正在共享屏幕
}

/** 屏幕共享画面的句柄：组件只拿它挂到 <video> 上，不接触 livekit-client。 */
export interface ScreenView {
	key: string;
	attach: (el: HTMLVideoElement) => () => void;
}

export type ScreenQuality = 'low' | 'medium' | 'high';

/** 接收房间里的音轨（本地麦克风 + 远端），供回放缓存等本地处理使用。 */
export interface AudioTap {
	add(key: string, track: MediaStreamTrack, remote: boolean): void;
	remove(key: string): void;
}

type Phase = 'idle' | 'connecting' | 'connected' | 'reconnecting';

export interface NetStats {
	rtt: number | null; // ms
	loss: number; // %
	jitter: number | null; // ms
	sendKbps: number;
	recvKbps: number;
	transport: string; // UDP / TCP / TURN
}

const emptyNet = (): NetStats => ({
	rtt: null,
	loss: 0,
	jitter: null,
	sendKbps: 0,
	recvKbps: 0,
	transport: ''
});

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
		kind,
		replay: p.attributes.replay === '1'
	};
}

class VoiceSession {
	phase = $state<Phase>('idle');
	channelId = $state<string | null>(null);
	spaceId = $state<string | null>(null); // 常驻频道所在的房间
	selfId = $state('');
	roomName = $state('');
	canSpeak = $state(true);
	canShare = $state(false);
	sharing = $state(false);
	peers = $state<Peer[]>([]);
	micMuted = $state(false);
	deafened = $state(false);
	net = $state<NetStats>(emptyNet());
	rtt = $derived(this.net.rtt);
	loss = $derived(this.net.loss);
	error = $state('');
	dj = $state<DjState | null>(null);

	mic: MicGraph | null = null;
	private room: Room | null = null;
	private pub: LocalTrackPublication | null = null;
	private audioBox: HTMLElement | null = null;
	// 远端声音走全页共用的 AudioContext，每路插一个 StereoPannerNode 做左右声像（docs/02 §5.5）
	private panners = new Map<string, { node: StereoPannerNode; identity: string }>();
	private statsTimer: ReturnType<typeof setInterval> | undefined;
	private mutedBeforeDeafen = false;
	private djRaw = '';
	private meter = new SpeechMeter();
	private ducker = new Ducker();
	private duckTimer: ReturnType<typeof setInterval> | undefined;
	private taps = new Set<AudioTap>();

	/** 订阅房间音轨：立即补发已有的，之后有增减时通知；返回取消函数。 */
	tap(t: AudioTap): () => void {
		this.taps.add(t);
		if (this.pub && this.mic) t.add('local', this.mic.track, false);
		this.room?.remoteParticipants.forEach((p) =>
			p.audioTrackPublications.forEach((pub) => {
				const tr = pub.audioTrack;
				if (tr?.sid) t.add(tr.sid, tr.mediaStreamTrack, true);
			})
		);
		return () => this.taps.delete(t);
	}
	private dataHandlers = new Map<string, Set<(msg: unknown) => void>>();

	private peerHandlers = new Map<string, Set<(msg: unknown, from: string) => void>>();

	/** 订阅其他参与者经 data 通道发来的某类消息（回调带发送者身份），返回取消函数。 */
	onPeerData(topic: string, fn: (msg: unknown, from: string) => void): () => void {
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- 回调集合，不参与渲染
		const set = this.peerHandlers.get(topic) ?? new Set();
		set.add(fn);
		this.peerHandlers.set(topic, set);
		return () => set.delete(fn);
	}

	/** 向房间里其他人发送一条 data 消息。lossy 适合飘屏这类丢了也无所谓的消息。 */
	async sendData(topic: string, data: unknown, reliable: boolean) {
		const lp = this.room?.localParticipant;
		if (!lp || this.phase !== 'connected') return;
		await lp.publishData(new TextEncoder().encode(JSON.stringify(data)), { reliable, topic });
	}

	/** 订阅服务器经房间 data 通道发来的某类消息，返回取消函数。 */
	onData(topic: string, fn: (msg: unknown) => void): () => void {
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- 回调集合，不参与渲染
		const set = this.dataHandlers.get(topic) ?? new Set();
		set.add(fn);
		this.dataHandlers.set(topic, set);
		return () => set.delete(fn);
	}
	private joinSeq = 0;
	joinMs = $state<number | null>(null); // 上一次从点击到连上用了多久
	private tokens = new Map<string, { at: number; p: Promise<RtcToken> }>();

	/** 鼠标移到语音频道上时先把令牌取好，点下去少等一次请求。 */
	prefetch(channelId: string) {
		const path = `/channels/${channelId}/rtc-token`;
		if (this.channelId === channelId) return;
		const hit = this.tokens.get(path);
		if (hit && performance.now() - hit.at < 60_000) return;
		const p = api<RtcToken>('POST', path);
		p.catch(() => this.tokens.delete(path));
		this.tokens.set(path, { at: performance.now(), p });
	}

	private token(path: string): Promise<RtcToken> {
		const hit = this.tokens.get(path);
		this.tokens.delete(path);
		if (hit && performance.now() - hit.at < 60_000)
			return hit.p.catch(() => api<RtcToken>('POST', path));
		return api<RtcToken>('POST', path);
	}

	private micP: Promise<MicGraph> | null = null;
	private micHolds = 0;
	private micIdleTimer: ReturnType<typeof setTimeout> | undefined;

	/** 确保麦克风音频图存在（试音页和进房共用）。并发调用共用同一次创建，不会开两路麦克风。 */
	async ensureMic(): Promise<MicGraph> {
		if (this.mic) return this.mic;
		this.micP ??= MicGraph.create({
			deviceId: prefs.micId || undefined,
			denoise: denoise(),
			mode: prefs.mode,
			threshold: prefs.threshold
		}).then(
			(m) => {
				this.mic = m;
				this.micP = null;
				this.releaseMicSoon(); // 创建期间所有人都放手了
				return m;
			},
			(e: unknown) => {
				this.micP = null;
				throw e;
			}
		);
		return this.micP;
	}

	/**
	 * 试音页这类界面在显示期间持有麦克风，返回放手函数。
	 * 没人持有、也不在语音里时释放麦克风并停掉音频线程（系统的麦克风指示灯随之熄灭）。
	 */
	holdMic(): () => void {
		this.micHolds++;
		clearTimeout(this.micIdleTimer);
		let held = true;
		return () => {
			if (!held) return;
			held = false;
			this.micHolds--;
			this.releaseMicSoon();
		};
	}

	/** 稍等一下再判断：离开语音后试音页马上会重新持有，避免关了又开。 */
	private releaseMicSoon() {
		clearTimeout(this.micIdleTimer);
		this.micIdleTimer = setTimeout(() => {
			if (this.micHolds > 0 || this.target || this.phase !== 'idle' || !this.mic) return;
			const m = this.mic;
			this.mic = null;
			m.close();
			sleepAudio();
		}, 1000);
	}

	/** 进入常驻语音频道。 */
	join(channelId: string, spaceId: string | null = null) {
		return this.connect(channelId, `/channels/${channelId}/rtc-token`, spaceId);
	}

	/**
	 * 进入一个房间。key 标识当前所在位置（频道 ID 或 code:<口令>），
	 * tokenPath 是签发 LiveKit 令牌的接口（成员、凭口令的成员、访客各不相同）。
	 */
	async connect(key: string, tokenPath: string, spaceId: string | null = null, retry = 0) {
		if (!retry && this.channelId === key && this.phase !== 'idle') return;
		const t0 = performance.now();
		void this.leave(); // 旧房间在后台断开，不等它
		const seq = ++this.joinSeq;
		this.target = { key, tokenPath, spaceId };
		this.error = '';
		this.phase = retry ? 'reconnecting' : 'connecting';
		this.channelId = key;
		this.spaceId = spaceId;
		this.reportStats = !tokenPath.startsWith('/guest');
		this.polls = 0;
		try {
			const [tok, mic] = await Promise.all([this.token(tokenPath), this.ensureMic()]);
			if (seq !== this.joinSeq) return;
			this.selfId = tok.identity;
			this.roomName = tok.room;
			void wakeAudio();
			const room = new Room({
				webAudioMix: { audioContext: audioCtx() }, // 用 GainNode 播放远端声音，单人音量才能超过 100%
				adaptiveStream: false,
				dynacast: true, // 没人看的屏幕共享清晰度层不发，省上行
				disconnectOnPageLeave: true
			});
			this.room = room;
			this.wire(room);
			const proto = location.protocol === 'https:' ? 'wss' : 'ws';
			await room.connect(`${proto}://${location.host}`, tok.token, { autoSubscribe: true });
			if (seq !== this.joinSeq) return;
			this.canSpeak = room.localParticipant.permissions?.canPublish !== false;
			mic.set({ muted: this.micMuted || this.deafened || !this.canSpeak });
			// 发布麦克风、切扬声器、开始播放互不依赖，一起做
			await Promise.all([
				this.canSpeak &&
					room.localParticipant
						.publishTrack(mic.track, {
							source: Track.Source.Microphone,
							dtx: true,
							red: true,
							audioPreset: { maxBitrate: tok.voice_quality === 'hd' ? 48_000 : 32_000 }
						})
						.then(async (pub) => {
							if (seq !== this.joinSeq) return;
							this.pub = pub;
							if (this.micMuted || this.deafened) await pub.mute();
							this.taps.forEach((t) => t.add('local', mic.track, false));
						}),
				prefs.speakerId && room.switchActiveDevice('audiooutput', prefs.speakerId).catch(() => {}),
				room.startAudio()
			]);
			if (seq !== this.joinSeq) return;
			this.joinMs = Math.round(performance.now() - t0);
			this.phase = 'connected';
			this.refresh();
			this.statsTimer = setInterval(() => void this.pollStats(), 2000);
		} catch (e) {
			if (seq !== this.joinSeq) return;
			// 重进时网络还没恢复就接着等；接口明确拒绝（频道删了、没权限）才放弃
			const refused = e instanceof ApiError && e.status >= 400 && e.status < 500;
			if (retry && !refused) {
				this.rejoinLater(retry + 1);
				return;
			}
			await this.leave();
			this.error = joinError(e);
		}
	}

	private target: { key: string; tokenPath: string; spaceId: string | null } | null = null;
	private rejoinTimer: ReturnType<typeof setTimeout> | undefined;

	/**
	 * 不是自己点的断开（Edge 睡眠标签页冻结时 livekit-client 会主动断开、网络断了重连失败）：
	 * 复位后按 1、2、4…15 秒退避重进原来的房间。页面冻结期间计时器不走，解冻后马上补上。
	 */
	private rejoinLater(attempt: number) {
		const t = this.target;
		if (!t) return;
		void this.reset();
		this.target = t;
		this.channelId = t.key; // 界面保持在原频道，显示"重连中"
		this.spaceId = t.spaceId;
		this.phase = 'reconnecting';
		const seq = ++this.joinSeq; // 还在进行中的旧 connect 看到序号变了会自己退出
		const go = () => {
			removeEventListener('online', go);
			clearTimeout(this.rejoinTimer);
			if (seq === this.joinSeq && this.target === t)
				void this.connect(t.key, t.tokenPath, t.spaceId, attempt);
		};
		this.rejoinTimer = setTimeout(go, Math.min(1000 * 2 ** (attempt - 1), 15_000));
		addEventListener('online', go, { once: true });
	}

	/** 用户主动离开：不再自动重进。 */
	async leave() {
		this.target = null;
		clearTimeout(this.rejoinTimer);
		this.releaseMicSoon();
		await this.reset();
	}

	/** 立即复位状态，最后才等旧房间断开，所以切频道时可以不等它。 */
	private async reset() {
		clearInterval(this.statsTimer);
		clearInterval(this.duckTimer);
		this.duckTimer = undefined;
		this.meter.close();
		this.ducker.reset();
		this.djRaw = '';
		this.dj = null;
		const room = this.room;
		this.room = null;
		this.pub = null;
		this.sharing = false;
		this.screenViews.clear();
		this.panners.clear();
		this.audioBox?.replaceChildren();
		this.phase = 'idle';
		this.channelId = null;
		this.spaceId = null;
		this.peers = [];
		this.roomName = '';
		this.net = emptyNet();
		this.lastBytes = null;
		if (room) await room.disconnect();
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

	/** 开始或停止共享屏幕（浏览器支持时带上标签页或系统声音）。取消选择窗口不算错误。 */
	async toggleShare() {
		const lp = this.room?.localParticipant;
		if (!lp || this.phase !== 'connected') return;
		const on = !lp.isScreenShareEnabled;
		try {
			await lp.setScreenShareEnabled(
				on,
				{
					audio: true,
					systemAudio: 'include',
					selfBrowserSurface: 'exclude',
					surfaceSwitching: 'include',
					contentHint: 'detail'
				},
				{
					simulcast: true,
					screenShareSimulcastLayers: [ScreenSharePresets.h360fps15, ScreenSharePresets.h720fps15]
				}
			);
		} catch (e) {
			if (e instanceof DOMException && e.name === 'NotAllowedError') return;
			throw e;
		} finally {
			this.sharing = lp.isScreenShareEnabled;
			this.refresh();
		}
	}

	/** 观看某人的屏幕时选择清晰度层级（发布端用 simulcast 发三层）。 */
	setScreenQuality(identity: string, q: ScreenQuality) {
		const pub = this.room?.remoteParticipants
			.get(identity)
			?.getTrackPublication(Track.Source.ScreenShare);
		pub?.setVideoQuality(
			q === 'high' ? VideoQuality.HIGH : q === 'medium' ? VideoQuality.MEDIUM : VideoQuality.LOW
		);
	}

	/** 把某人移出当前房间（访客任何成员都能踢，成员只有管理员能踢）。 */
	async kick(identity: string) {
		await api('POST', `/rooms/${this.roomName}/kick`, { identity });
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

	/** 调整某人在本地的音量（0–2）或本地静音，只影响自己听到的。 */
	setPeerVolume(identity: string, patch: { v?: number; muted?: boolean; p?: number }) {
		setVolume(identity, patch);
		this.applyVolumes();
	}

	private applyVolumes() {
		for (const { node, identity } of this.panners.values())
			node.pan.setTargetAtTime(volumeOf(identity).p ?? 0, 0, 0.05);
		this.room?.remoteParticipants.forEach((p) => {
			const pv = volumeOf(p.identity);
			let v = this.deafened || pv.muted ? 0 : pv.v;
			// Bot：个人音量 × 共享音量 × 闪避系数
			if (p.identity === DJ_IDENTITY) v *= (this.dj?.volume ?? 1) * this.ducker.factor;
			p.setVolume(v);
			p.setVolume(v, Track.Source.ScreenShareAudio);
		});
	}

	/** Bot 在房间里时每 40 ms 检测一次有没有人说话。 */
	private syncDuck() {
		const on = !!this.dj?.present;
		if (on && !this.duckTimer) {
			this.duckTimer = setInterval(() => {
				const before = this.ducker.factor;
				const speaking =
					prefs.duck && !this.deafened && this.meter.speaking((who) => volumeOf(who).muted);
				if (this.ducker.step(performance.now(), speaking) !== before) this.applyVolumes();
			}, 40);
		} else if (!on && this.duckTimer) {
			clearInterval(this.duckTimer);
			this.duckTimer = undefined;
			this.ducker.reset();
		}
	}

	private wire(room: Room) {
		const refresh = () => this.refresh();
		const mine = () => this.room === room; // 切频道时旧房间在后台断开，它的事件不能改新连接的状态
		room
			.on(RoomEvent.ParticipantConnected, refresh)
			.on(RoomEvent.ParticipantDisconnected, refresh)
			.on(RoomEvent.TrackMuted, refresh)
			.on(RoomEvent.TrackUnmuted, refresh)
			.on(RoomEvent.TrackPublished, refresh)
			.on(RoomEvent.TrackUnpublished, refresh)
			.on(RoomEvent.LocalTrackPublished, refresh)
			.on(RoomEvent.LocalTrackUnpublished, () => {
				// 用户在浏览器自带的"停止共享"上点了停止
				if (!mine()) return;
				this.sharing = room.localParticipant.isScreenShareEnabled;
				refresh();
			})
			.on(RoomEvent.ParticipantPermissionsChanged, refresh)
			.on(RoomEvent.ParticipantNameChanged, refresh)
			.on(RoomEvent.TrackSubscribed, (track: RemoteTrack, _pub, participant) => {
				if (track.kind !== Track.Kind.Audio) {
					refresh();
					return;
				}
				if (track.sid && track instanceof RemoteAudioTrack) {
					const node = new StereoPannerNode(audioCtx(), {
						pan: volumeOf(participant.identity).p ?? 0
					});
					track.setWebAudioPlugins([node]);
					this.panners.set(track.sid, { node, identity: participant.identity });
				}
				const el = track.attach();
				this.box().append(el);
				// 共享屏幕的声音不算说话，不参与电平和音乐闪避
				const speech = track.source !== Track.Source.ScreenShareAudio;
				if (speech && !participant.identity.startsWith('bot:') && track.sid)
					this.meter.add(track.sid, participant.identity, track.mediaStreamTrack);
				if (track.sid) this.taps.forEach((t) => t.add(track.sid!, track.mediaStreamTrack, true));
				this.applyVolumes();
				refresh();
			})
			.on(RoomEvent.TrackUnsubscribed, (track: RemoteTrack) => {
				track.detach().forEach((el) => el.remove());
				if (track.sid) {
					this.panners.get(track.sid)?.node.disconnect();
					this.panners.delete(track.sid);
					this.meter.remove(track.sid);
					this.taps.forEach((t) => t.remove(track.sid!));
				}
				refresh();
			})
			.on(RoomEvent.Reconnecting, () => mine() && (this.phase = 'reconnecting'))
			.on(RoomEvent.Reconnected, () => mine() && (this.phase = 'connected'))
			.on(RoomEvent.ParticipantMetadataChanged, refresh)
			.on(RoomEvent.ParticipantAttributesChanged, refresh)
			.on(
				RoomEvent.DataReceived,
				(payload: Uint8Array, participant?: Participant, _kind?: unknown, topic?: string) => {
					// 服务器发的（participant 为空，如聊天）和参与者发的（如表情、音效）分开分发，
					// 参与者无法冒充服务器
					if (!topic) return;
					let msg: unknown;
					try {
						msg = JSON.parse(new TextDecoder().decode(payload)) as unknown;
					} catch {
						return;
					}
					if (participant)
						this.peerHandlers.get(topic)?.forEach((fn) => fn(msg, participant.identity));
					else this.dataHandlers.get(topic)?.forEach((fn) => fn(msg));
				}
			)
			.on(RoomEvent.Disconnected, (reason?: DisconnectReason) => {
				// 自己 leave() 时已先把 this.room 置空，走到这里的都不是用户主动离开
				if (this.room !== room) return;
				if (reason === DisconnectReason.PARTICIPANT_REMOVED) this.error = '你被移出了房间';
				else if (
					reason === DisconnectReason.ROOM_DELETED ||
					reason === DisconnectReason.ROOM_CLOSED
				)
					this.error = '房间已经关闭';
				else if (reason === DisconnectReason.DUPLICATE_IDENTITY)
					this.error = '你在别的页面进了同一个房间';
				else return this.rejoinLater(1);
				void this.leave();
			})
			.on(RoomEvent.ConnectionStateChanged, (s: ConnectionState) => {
				if (!mine()) return;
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
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- 刷新内的临时集合
		const seen = new Set<string>();
		const all = [room.localParticipant, ...room.remoteParticipants.values()];
		all.forEach((p, i) => {
			const v = this.screenOf(p);
			if (v) {
				list[i].screen = v;
				seen.add(v.key);
			}
		});
		for (const k of this.screenViews.keys()) if (!seen.has(k)) this.screenViews.delete(k);
		const perms = room.localParticipant.permissions;
		const srcs = perms?.canPublishSources ?? [];
		// TrackSource.SCREEN_SHARE = 3；列表为空表示不限来源
		this.canShare = perms?.canPublish !== false && (srcs.length === 0 || srcs.includes(3));
		this.peers = list;
		const raw = room.remoteParticipants.get(DJ_IDENTITY)?.attributes['lumo.dj'] ?? '';
		if (raw !== this.djRaw) {
			this.djRaw = raw;
			this.dj = parseDj(raw);
			this.applyVolumes();
			this.syncDuck();
		}
	}

	// 按轨道缓存句柄，保证同一路画面每次刷新拿到的是同一个对象，<video> 不会重新挂载
	private screenViews = new Map<string, ScreenView>();

	private screenOf(p: Participant): ScreenView | undefined {
		const pub = p.getTrackPublication(Track.Source.ScreenShare);
		const t = pub?.videoTrack;
		if (!t || pub.isMuted) return undefined;
		const key = `${p.identity}/${t.sid ?? pub.trackSid}`;
		let v = this.screenViews.get(key);
		if (!v) {
			v = {
				key,
				attach: (el) => {
					t.attach(el);
					return () => void t.detach(el);
				}
			};
			this.screenViews.set(key, v);
		}
		return v;
	}

	private lastBytes: { at: number; sent: number; recv: number } | null = null;
	private polls = 0;
	private reportStats = false; // 成员连接才上报，访客没有账号

	private async pollStats() {
		const room = this.room;
		const report = await this.pub?.track?.getRTCStatsReport();
		let rtt: number | null = null;
		let loss = 0;
		let jitter: number | null = null;
		let sent = 0;
		let transport = '';
		const cands: Record<string, Record<string, unknown>> = {};
		let pairLocal = '';
		report?.forEach((s: Record<string, unknown>) => {
			if (s.type === 'local-candidate') cands[s.id as string] = s;
			if (s.type === 'candidate-pair' && s.nominated && s.state === 'succeeded') {
				if (typeof s.currentRoundTripTime === 'number') rtt = s.currentRoundTripTime * 1000;
				pairLocal = s.localCandidateId as string;
			}
			if (s.type === 'remote-inbound-rtp') {
				if (typeof s.fractionLost === 'number') loss = s.fractionLost * 100;
				if (typeof s.jitter === 'number') jitter = s.jitter * 1000;
				if (rtt === null && typeof s.roundTripTime === 'number') rtt = s.roundTripTime * 1000;
			}
			if (s.type === 'outbound-rtp' && typeof s.bytesSent === 'number') sent += s.bytesSent;
		});
		const local = cands[pairLocal];
		if (local) {
			transport =
				local.candidateType === 'relay'
					? 'TURN'
					: (typeof local.protocol === 'string' ? local.protocol : 'udp').toUpperCase();
		}
		// 下行：把所有订阅的音轨收到的字节加起来
		let recv = 0;
		if (room) {
			const tracks = [...room.remoteParticipants.values()].flatMap((p) =>
				[...p.audioTrackPublications.values()].map((t) => t.audioTrack).filter((t) => !!t)
			);
			const reports = await Promise.all(tracks.map((t) => t.getRTCStatsReport()));
			for (const r of reports) {
				r?.forEach((s: Record<string, unknown>) => {
					if (s.type === 'inbound-rtp' && typeof s.bytesReceived === 'number')
						recv += s.bytesReceived;
				});
			}
		}
		if (this.room !== room) return;
		const now = performance.now();
		const prev = this.lastBytes;
		this.lastBytes = { at: now, sent, recv };
		const secs = prev ? (now - prev.at) / 1000 : 0;
		const kbps = (d: number) => (secs > 0 && d >= 0 ? Math.round((d * 8) / 1000 / secs) : 0);
		this.net = {
			rtt: rtt === null ? null : Math.round(rtt),
			loss: Math.round(loss * 10) / 10,
			jitter: jitter === null ? null : Math.round(jitter),
			sendKbps: prev ? kbps(sent - prev.sent) : 0,
			recvKbps: prev ? kbps(recv - prev.recv) : 0,
			transport
		};
		// 每 10 秒报给服务器一次，管理后台用来显示延迟和连接方式
		if (this.reportStats && ++this.polls % 5 === 0 && this.phase === 'connected') {
			const { rtt: r, loss: l, jitter: j, transport: tr } = this.net;
			void api('POST', '/rtc/stats', { rtt: r, loss: l, jitter: j, transport: tr }).catch(() => {});
		}
	}
}

// 接口错误自带中文提示；livekit-client 的英文错误换成能照着排查的说法
function joinError(e: unknown): string {
	if (e instanceof ApiError) return e.message;
	if (e instanceof DOMException && e.name === 'NotAllowedError') return '浏览器没有允许使用麦克风';
	if (e instanceof Error && /pc connection|ice|transport/i.test(e.message)) {
		return '语音连不上：UDP 7881 不通。检查服务器安全组，或关掉限制 WebRTC 的浏览器插件、代理后再试';
	}
	return '进不去语音，稍后再试';
}

export const voice = new VoiceSession();
