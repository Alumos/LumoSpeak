import { api } from '#lib/api/client.js';
import type { Channel, Space, VoiceState } from '#lib/api/types.js';
import { connectWS, type WsMessage } from '#lib/api/ws.js';
import { dispatchChat, type ChatEvent } from '#lib/chat/conversation.svelte.js';

const LAST = 'lumo.space';

class Spaces {
	list = $state<Space[]>([]);
	currentId = $state<string | null>(null);
	channels = $state<Channel[]>([]);

	current = $derived(this.list.find((s) => s.id === this.currentId) ?? null);

	private ws: ReturnType<typeof connectWS> | null = null;

	async start() {
		this.list = await api<Space[]>('GET', '/spaces');
		const last = localStorage.getItem(LAST);
		const pick = this.list.find((s) => s.id === last) ?? this.list[0];
		if (pick) await this.select(pick.id);
		this.ws ??= connectWS(
			(m) => this.onMessage(m),
			(send) => this.currentId && send({ t: 'sub', d: { space_id: this.currentId } })
		);
	}

	stop() {
		this.ws?.close();
		this.ws = null;
		this.list = [];
		this.channels = [];
		this.currentId = null;
	}

	async select(id: string) {
		this.currentId = id;
		localStorage.setItem(LAST, id);
		this.channels = await api<Channel[]>('GET', `/spaces/${id}/channels`);
		this.ws?.send({ t: 'sub', d: { space_id: id } });
	}

	channel(id: string | null) {
		return this.channels.find((c) => c.id === id) ?? null;
	}

	private onMessage(m: WsMessage) {
		if (m.t === 'msg.new' || m.t === 'msg.del' || m.t === 'reaction') {
			dispatchChat(m as ChatEvent);
			return;
		}
		if (m.t !== 'voice.state') return;
		const vs = m.d as VoiceState;
		if (vs.space_id !== this.currentId) return;
		const ch = this.channels.find((c) => c.id === vs.channel_id);
		if (ch) ch.participants = vs.participants;
	}
}

export const spaces = new Spaces();
