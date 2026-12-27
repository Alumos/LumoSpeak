// 进房流程：真实的 session / mic / context，只替换浏览器接口和 LiveKit。
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

class FakeTrack {
	enabled = true;
	readyState = 'live';
	constructor(readonly kind = 'audio') {}
	stop() {
		this.readyState = 'ended';
	}
	clone() {
		const t = new FakeTrack(this.kind);
		t.enabled = this.enabled;
		return t;
	}
	getSettings() {
		return { deviceId: 'default' };
	}
}
class FakeStream {
	constructor(readonly tracks = [new FakeTrack()]) {}
	getTracks() {
		return this.tracks;
	}
	getAudioTracks() {
		return this.tracks;
	}
}

/** 用户怎么回应授权弹窗：测试里决定何时允许或报错。 */
let asks: { device?: string; allow: () => FakeStream; fail: (name: string) => void }[];
let gate: Record<string, unknown>; // 发给门限 worklet 的最新参数
let loads: string[];
let addModule: (url: string) => Promise<void>;
let ctxs: FakeContext[];
let resumeWorks: boolean;
let permission: string;

class FakeContext {
	state = 'suspended';
	onstatechange: (() => void) | null = null;
	audioWorklet = {
		addModule: (url: string) => {
			loads.push(url);
			return addModule(url);
		}
	};
	constructor() {
		ctxs.push(this);
	}
	go(state: string) {
		if (this.state === state) return;
		this.state = state;
		this.onstatechange?.();
	}
	// 被浏览器拦住时 resume 一直不返回，和 Chromium 一致
	resume() {
		if (!resumeWorks) return new Promise<void>(() => {});
		this.go('running');
		return Promise.resolve();
	}
	suspend() {
		this.go('suspended');
		return Promise.resolve();
	}
	createMediaStreamDestination() {
		return { stream: new FakeStream() };
	}
	createMediaStreamSource() {
		return { connect() {}, disconnect() {} };
	}
}

interface Published {
	track: FakeTrack;
	mutedAtPublish: boolean;
	gateAtPublish: Record<string, unknown>;
}
const TOKEN = 'join-token-value';
const lk = vi.hoisted(() => ({ rooms: [] as unknown[] }));
class FakeRoom {
	published: Published[] = [];
	connected = false;
	canPlaybackAudio = true;
	remoteParticipants = new Map();
	localParticipant = {
		identity: 'u:1',
		attributes: {},
		permissions: { canPublish: true },
		getTrackPublication: () => undefined,
		publishTrack: (t: FakeTrack | FakeLocalTrack) => {
			const local = t instanceof FakeLocalTrack ? t : new FakeLocalTrack(t);
			this.published.push({
				track: local.mediaStreamTrack,
				mutedAtPublish: local.isMuted,
				gateAtPublish: { ...gate }
			});
			return Promise.resolve(local);
		}
	};
	constructor(readonly opts: { webAudioMix: { audioContext: FakeContext } }) {
		lk.rooms.push(this);
	}
	handlers = new Map<string, (...args: unknown[]) => void>();
	on(event: string, fn: (...args: unknown[]) => void) {
		this.handlers.set(event, fn);
		return this;
	}
	connect() {
		this.connected = true;
		return Promise.resolve();
	}
	// livekit-client 断开时会停掉所有已发布的音轨，包括外部传入的
	disconnect() {
		this.connected = false;
		this.published.forEach((p) => p.track.stop());
		return Promise.resolve();
	}
	async startAudio() {
		const c = this.opts.webAudioMix.audioContext;
		if (c.state !== 'running')
			await Promise.race([c.resume(), new Promise((r) => setTimeout(r, 200))]);
		this.canPlaybackAudio = c.state === 'running';
	}
	switchActiveDevice() {
		return Promise.resolve();
	}
}
class FakeLocalTrack {
	isMuted = false;
	constructor(readonly mediaStreamTrack: FakeTrack) {}
	mute() {
		this.isMuted = true;
		this.mediaStreamTrack.enabled = false;
		return Promise.resolve();
	}
	unmute() {
		this.isMuted = false;
		this.mediaStreamTrack.enabled = true;
		return Promise.resolve();
	}
	stop() {
		this.mediaStreamTrack.stop();
	}
}
vi.mock('livekit-client', () => ({
	Room: function (o: never) {
		return new FakeRoom(o);
	},
	LocalAudioTrack: function (t: FakeTrack) {
		return new FakeLocalTrack(t);
	},
	RemoteAudioTrack: class {},
	RoomEvent: new Proxy({}, { get: (_, k) => k, has: () => true }),
	Track: { Source: { Microphone: 'microphone' }, Kind: { Audio: 'audio' } },
	ConnectionState: {},
	DisconnectReason: {},
	ScreenSharePresets: {},
	VideoQuality: {}
}));

const rooms = () => lk.rooms as FakeRoom[];
const tick = (ms = 0) => vi.advanceTimersByTimeAsync(ms);
let voice: (typeof import('./session.svelte.js'))['voice'];
let prefs: (typeof import('#lib/audio/prefs.svelte.js'))['prefs'];

beforeEach(async () => {
	vi.useFakeTimers();
	vi.resetModules();
	asks = [];
	gate = {};
	loads = [];
	ctxs = [];
	lk.rooms.length = 0;
	resumeWorks = true;
	permission = 'prompt';
	addModule = () => Promise.resolve();
	vi.stubGlobal('AudioContext', FakeContext);
	vi.stubGlobal('MediaStream', FakeStream);
	vi.stubGlobal(
		'AudioWorkletNode',
		class {
			port = { postMessage: (m: object) => Object.assign(gate, m), onmessage: null };
			connect() {}
			disconnect() {}
		}
	);
	vi.stubGlobal('addEventListener', () => {});
	vi.stubGlobal('removeEventListener', () => {});
	vi.stubGlobal('location', { protocol: 'https:', host: 'lumo.test' });
	vi.stubGlobal('localStorage', { getItem: () => null, setItem() {} });
	vi.stubGlobal('navigator', {
		permissions: { query: () => Promise.resolve({ state: permission }) },
		mediaDevices: {
			getUserMedia: (c: { audio: { deviceId?: { exact: string } } }) =>
				new Promise((resolve, reject) =>
					asks.push({
						device: c.audio.deviceId?.exact,
						allow: () => {
							const s = new FakeStream();
							permission = 'granted';
							resolve(s);
							return s;
						},
						fail: (name) => reject(new DOMException('', name))
					})
				)
		}
	});
	vi.stubGlobal('fetch', (url: string) =>
		Promise.resolve(
			url.startsWith('/api/')
				? Response.json({ token: TOKEN, room: 'r', identity: 'u:1', voice_quality: 'hd' })
				: new Response(new ArrayBuffer(8))
		)
	);
	vi.spyOn(console, 'info').mockImplementation(() => {});
	({ voice } = await import('./session.svelte.js'));
	({ prefs } = await import('#lib/audio/prefs.svelte.js'));
	prefs.noiseSuppression = false;
});
afterEach(async () => {
	await voice.leave();
	vi.useRealTimers();
	vi.restoreAllMocks();
	vi.unstubAllGlobals();
});

describe.each([
	['member', () => voice.join('c1', 's1')],
	['guest', () => voice.connect('code:K7Q2MX', '/guest/rtc-token')]
])('joining as a %s', (_who, join) => {
	it('publishes the microphone when it is allowed right away', async () => {
		void join();
		await tick();
		asks[0].allow();
		await tick();
		expect(voice.phase).toBe('connected');
		expect(rooms()[0].published).toHaveLength(1);
		expect(voice.micState).toBe('ready');
		expect(voice.micOn).toBe(true);
		expect(voice.peers[0].micMuted).toBe(false);
	});

	it('gets in and only listens while the prompt is ignored, then publishes once allowed', async () => {
		void join();
		await tick(20_000);
		expect(voice.phase).toBe('connected');
		expect(voice.askMic).toBe(true);
		expect(voice.micOn).toBe(false);
		expect(voice.peers[0].micMuted).toBe(true);
		expect(rooms()[0].published).toHaveLength(0);
		asks[0].allow();
		await tick();
		expect(rooms()[0].published).toHaveLength(1);
		expect(voice.askMic).toBe(false);
		expect(voice.peers[0].micMuted).toBe(false);
	});

	it.each([
		['NotAllowedError', 'denied'],
		['NotFoundError', 'missing'],
		['NotReadableError', 'busy']
	])('stays in the room on %s and can retry', async (name, state) => {
		void join();
		await tick();
		asks[0].fail(name);
		await tick();
		expect(voice.phase).toBe('connected');
		expect(voice.error).toBe('');
		expect(voice.micState).toBe(state);
		expect(voice.peers[0].micMuted).toBe(true);
		void voice.retryMic();
		await tick();
		asks[1].allow();
		await tick();
		expect(rooms()[0].published).toHaveLength(1);
		expect(voice.micState).toBe('ready');
	});
});

it('falls back to the default device when the saved one is gone', async () => {
	prefs.micId = 'unplugged';
	void voice.join('c1');
	await tick();
	asks[0].fail('OverconstrainedError');
	await tick();
	asks[1].allow();
	await tick();
	expect(rooms()[0].published).toHaveLength(1);
});

it('stops the audio thread after leaving a room it only listened to', async () => {
	void voice.join('c1');
	await tick();
	asks[0].fail('NotFoundError');
	await tick();
	expect(ctxs[0].state).toBe('running');
	await voice.leave();
	await tick(2000);
	expect(ctxs[0].state).toBe('suspended');
});

it('plays music for a listener whose old prefs were just reset, and keeps their microphone settings', async () => {
	const saved = { micId: 'usb', mode: 'ptt', threshold: 0.6, noiseSuppression: false, duck: true };
	vi.stubGlobal('localStorage', {
		getItem: (k: string) => (k === 'lumo.voice' ? JSON.stringify(saved) : null),
		setItem() {}
	});
	class Node {
		gain = { value: 1 };
		pan = { setTargetAtTime() {} };
		connect() {}
		disconnect() {}
	}
	for (const n of ['GainNode', 'DelayNode', 'StereoPannerNode']) vi.stubGlobal(n, Node);
	vi.stubGlobal('document', {
		createElement: () => ({ append() {}, replaceChildren() {} }),
		body: { append() {} }
	});
	vi.resetModules();
	({ voice } = await import('./session.svelte.js'));
	({ prefs } = await import('#lib/audio/prefs.svelte.js'));
	const { RemoteAudioTrack } = await import('livekit-client');

	void voice.join('c1');
	await tick();
	asks[0].fail('NotAllowedError');
	await tick();
	const [room] = rooms();
	const dj = {
		present: true,
		now: { id: 'q1', pos_ms: 5000 },
		queue: [],
		paused: false,
		volume: 0.5
	};
	const bot = {
		identity: 'bot:dj',
		attributes: { 'lumo.dj': JSON.stringify(dj) },
		getTrackPublication: () => undefined,
		setVolume: vi.fn()
	};
	const track = Object.assign(Object.create(RemoteAudioTrack.prototype) as object, {
		kind: 'audio',
		sid: 'music',
		setWebAudioPlugins: vi.fn(),
		attach: () => ({}),
		detach: () => []
	});
	room.remoteParticipants.set(bot.identity, bot);
	room.handlers.get('TrackSubscribed')!(track, {}, bot);
	await tick();
	expect(voice.micProblem).toBe('denied');
	expect(voice.dj?.now?.pos_ms).toBe(5000);
	expect(bot.setVolume).toHaveBeenLastCalledWith(0.5, undefined);
	expect(track.setWebAudioPlugins.mock.calls[0][0]).toHaveLength(3); // 延迟、闪避增益、声像
	expect(gate.enabled).toBe(false); // 压低音乐已重置为关闭
	prefs.duck = true;
	voice.syncDuck();
	expect(gate.enabled).toBe(true);

	void voice.retryMic();
	await tick();
	asks[1].allow();
	await tick();
	expect(asks.map((a) => a.device)).toEqual(['usb', 'usb']);
	expect(room.published[0].gateAtPublish).toMatchObject({ mode: 'ptt', threshold: 0.6 });
	expect(voice.dj?.now?.pos_ms).toBe(5000);
});

describe('leaving while the prompt is open', () => {
	it('never publishes and lets go of the microphone', async () => {
		void voice.join('c1');
		await tick();
		await voice.leave();
		const stream = asks[0].allow();
		await tick(2000);
		expect(rooms().flatMap((r) => r.published)).toHaveLength(0);
		expect(stream.tracks[0].readyState).toBe('ended');
		expect(voice.phase).toBe('idle');
	});

	it('does not come back when left before the token arrives', async () => {
		const release = voice.holdMic();
		void voice.ensureMic();
		await tick();
		asks[0].allow();
		await tick();
		void voice.join('c1');
		void voice.leave();
		await tick(2000);
		release();
		expect(rooms()).toHaveLength(0);
		expect(voice.phase).toBe('idle');
	});

	it('publishes only to the new channel after switching', async () => {
		void voice.join('c1');
		await tick();
		void voice.join('c2');
		await tick();
		asks[0].allow();
		await tick();
		expect(asks).toHaveLength(1);
		expect(rooms().map((r) => r.published.length)).toEqual([0, 1]);
	});
});

it('publishes a live track again after switching channels', async () => {
	void voice.join('c1');
	await tick();
	asks[0].allow();
	await tick();
	void voice.join('c2');
	await tick();
	expect(rooms()[0].published[0].track.readyState).toBe('ended');
	expect(rooms()[1].published[0].track.readyState).toBe('live');
});

describe('state set while waiting', () => {
	it.each(['toggleMic', 'toggleDeafen'] as const)('%s applies before publishing', async (fn) => {
		void voice.join('c1');
		await tick();
		await voice[fn]();
		asks[0].allow();
		await tick();
		const [p] = rooms()[0].published;
		expect(p.mutedAtPublish).toBe(true);
		expect(p.gateAtPublish.muted).toBe(true);
		expect(p.track.enabled).toBe(false);
		expect(voice.peers[0].micMuted).toBe(true);
	});

	it('push-to-talk chosen while waiting applies before publishing', async () => {
		prefs.mode = 'open';
		void voice.join('c1');
		await tick();
		prefs.mode = 'ptt';
		asks[0].allow();
		await tick();
		expect(rooms()[0].published[0].gateAtPublish.mode).toBe('ptt');
	});
});

it('offers a click when the browser blocks playback, and clears it afterwards', async () => {
	resumeWorks = false;
	void voice.join('c1');
	await tick(3000);
	expect(voice.phase).toBe('connected');
	expect(voice.audioBlocked).toBe(true);
	resumeWorks = true;
	await voice.playAudio();
	expect(voice.audioBlocked).toBe(false);
	expect(ctxs[0].state).toBe('running');
});

describe('worklet loading', () => {
	it('retries once under a new address when the first load hangs', async () => {
		addModule = (url) => (url.includes('retry') ? Promise.resolve() : new Promise(() => {}));
		void voice.join('c1');
		await tick(8000);
		expect(loads).toHaveLength(2);
		asks[0].allow();
		await tick();
		expect(rooms()[0].published).toHaveLength(1);
	});

	it('gives up after the retry but keeps listening', async () => {
		addModule = () => new Promise(() => {});
		void voice.join('c1');
		await tick(16_000);
		expect(loads).toHaveLength(2);
		expect(voice.phase).toBe('connected');
		expect(voice.micState).toBe('failed');
	});
});

it('logs stages locally without the token, room or channel', async () => {
	void voice.join('channel-id');
	await tick();
	asks[0].fail('NotAllowedError');
	await tick();
	const out = JSON.stringify(vi.mocked(console.info).mock.calls);
	for (const s of ['token', 'signal', 'mic', 'NotAllowedError', 'prompt']) expect(out).toContain(s);
	for (const s of [TOKEN, 'channel-id', 'lumo.test', 'u:1']) expect(out).not.toContain(s);
});
