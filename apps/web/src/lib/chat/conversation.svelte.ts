// 一个聊天会话（文字频道或语音房间）的消息列表。实时事件来自 /ws（频道）或 LiveKit data（房间）。
import { api } from '#lib/api/client.js';
import { voice } from '#lib/rtc/session.svelte.js';
import { mentions } from './markdown.js';

export interface Message {
	id: string;
	channel_id?: string;
	room?: string;
	author_id: string;
	author_name: string;
	body: string;
	reply_to?: string;
	created_at: number;
	reactions: Record<string, string[]>;
	images?: ChatImage[];
}

export interface ChatImage {
	id: string;
	url: string;
	w: number;
	h: number;
}

export type ChatSource =
	{ kind: 'channel'; id: string } | { kind: 'room'; room: string; guest: boolean };

export interface ChatEvent {
	t: string;
	d: Record<string, unknown>;
}

export const EMOJIS = ['👍', '😂', '🔥', '❤️', '😮', '👀'];

/** 当前身份，用于判断哪些消息算未读、哪些 @ 了我。由页面设置。 */
export const chatSelf: { id: string; name: string; onMention?: (m: Message) => void } = {
	id: '',
	name: ''
};

export class Conversation {
	messages = $state<Message[]>([]);
	loaded = $state(false);
	hasMore = $state(true);
	unread = $state(0);
	open = false; // 面板是否在显示（决定是否计未读）

	constructor(public source: ChatSource) {}

	private get base(): string {
		const s = this.source;
		if (s.kind === 'channel') return `/channels/${s.id}/messages`;
		return s.guest ? '/guest/messages' : `/rooms/${s.room}/messages`;
	}

	private reactPath(id: string): string {
		return this.source.kind === 'room' && this.source.guest
			? `/guest/messages/${id}/reactions`
			: `/messages/${id}/reactions`;
	}

	/** 拉取最新一页（每次打开面板都刷新，补上断线期间错过的消息）。 */
	async load() {
		const page = await api<Message[]>('GET', this.base);
		this.messages = page;
		this.hasMore = page.length >= 50;
		this.loaded = true;
	}

	async more() {
		const first = this.messages[0];
		if (!first || !this.hasMore) return;
		const page = await api<Message[]>('GET', `${this.base}?before=${first.id}`);
		this.hasMore = page.length >= 50;
		this.messages = [...page, ...this.messages];
	}

	/** 上传一张已压缩的图片，返回 ID；发消息时再挂上。 */
	upload(blob: Blob) {
		const s = this.source;
		const path =
			s.kind === 'channel'
				? `/channels/${s.id}/images`
				: s.guest
					? '/guest/images'
					: `/rooms/${s.room}/images`;
		return api<ChatImage>('POST', path, blob);
	}

	async send(body: string, images: string[] = []) {
		const m = await api<Message>('POST', this.base, { body, images });
		this.add(m);
	}

	async react(id: string, emoji: string, on: boolean) {
		await api('POST', this.reactPath(id), { emoji, on });
	}

	async remove(id: string) {
		await api('DELETE', `/messages/${id}`);
	}

	apply(ev: ChatEvent) {
		const d = ev.d;
		if (ev.t === 'msg.new') {
			const m = d as unknown as Message;
			if (!this.add(m) || this.open || m.author_id === chatSelf.id) return;
			this.unread++;
			if (mentions(m.body, chatSelf.name)) chatSelf.onMention?.(m);
		} else if (ev.t === 'msg.del') {
			this.messages = this.messages.filter((m) => m.id !== d.id);
		} else if (ev.t === 'reaction') {
			const m = this.messages.find((x) => x.id === d.message_id);
			if (!m) return;
			const emoji = d.emoji as string;
			const who = d.author_id as string;
			const list = (m.reactions[emoji] ?? []).filter((x) => x !== who);
			if (d.on) list.push(who);
			if (list.length) m.reactions[emoji] = list;
			else delete m.reactions[emoji];
		}
	}

	/** 按 id 去重追加（自己发的消息会经 POST 响应和推送各到一次）。 */
	private add(m: Message): boolean {
		if (this.messages.some((x) => x.id === m.id)) return false;
		this.messages = [...this.messages, { ...m, reactions: m.reactions ?? {} }];
		return true;
	}
}

// eslint-disable-next-line svelte/prefer-svelte-reactivity -- 只是缓存，响应式在 Conversation 内部
const registry = new Map<string, Conversation>();

const keyOf = (s: ChatSource) => (s.kind === 'channel' ? `c:${s.id}` : `r:${s.room}`);

export function conversation(source: ChatSource): Conversation {
	const k = keyOf(source);
	let c = registry.get(k);
	if (!c) {
		c = new Conversation(source);
		registry.set(k, c);
	} else if (
		source.kind === 'room' &&
		c.source.kind === 'room' &&
		c.source.guest !== source.guest
	) {
		c.source = source; // 访客注册成成员后，改走成员接口
	}
	return c;
}

/** 把实时事件分发给对应会话。文字频道的新消息会建会话，用来显示未读。 */
export function dispatchChat(ev: ChatEvent) {
	const d = ev.d;
	if (typeof d.channel_id === 'string' && d.channel_id) {
		if (ev.t === 'msg.new') conversation({ kind: 'channel', id: d.channel_id }).apply(ev);
		else registry.get(`c:${d.channel_id}`)?.apply(ev);
		return;
	}
	if (typeof d.room === 'string') registry.get(`r:${d.room}`)?.apply(ev);
}

/** 当前语音房间的聊天会话。 */
export function roomConversation(guest: boolean): Conversation | null {
	return voice.roomName ? conversation({ kind: 'room', room: voice.roomName, guest }) : null;
}

/** 离开房间后丢掉房间会话，下次进来重新计数。 */
export function forgetRooms() {
	for (const k of registry.keys()) if (k.startsWith('r:')) registry.delete(k);
}

// 房间消息由服务器经 LiveKit data 推送（topic=chat）
voice.onData('chat', (msg) => dispatchChat(msg as ChatEvent));
