import { api } from '#lib/api/client.js';
import type { Channel, Space, VoiceState } from '#lib/api/types.js';
import { connectWS, type WsMessage } from '#lib/api/ws.js';
import { dispatchChat, type ChatEvent } from '#lib/chat/conversation.svelte.js';
import { voice } from '#lib/rtc/session.svelte.js';
import { toast } from 'svelte-sonner';

const LAST = 'lumo.space';

class Spaces {
	list = $state<Space[]>([]);
	currentId = $state<string | null>(null);
	channels = $state<Channel[]>([]);
	channelsOf = $state<string | null>(null); // channels 属于哪个房间（切换时先变 currentId，后到 channels）

	current = $derived(this.list.find((s) => s.id === this.currentId) ?? null);

	private ws: ReturnType<typeof connectWS> | null = null;

	async start() {
		await this.loadList();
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
		this.channelsOf = null;
		this.currentId = null;
	}

	private async loadList() {
		this.list = await api<Space[]>('GET', '/spaces');
	}

	// 房间被删了就退回第一个
	async refreshList() {
		await this.loadList();
		if (!this.list.some((s) => s.id === this.currentId) && this.list[0]) {
			await this.select(this.list[0].id);
		}
	}

	async refreshChannels() {
		const id = this.currentId;
		if (!id) return;
		const list = await api<Channel[]>('GET', `/spaces/${id}/channels`);
		if (id === this.currentId) {
			this.channels = list;
			this.channelsOf = id;
		}
	}

	async select(id: string) {
		this.currentId = id;
		localStorage.setItem(LAST, id);
		await this.refreshChannels();
		this.ws?.send({ t: 'sub', d: { space_id: id } });
	}

	// 管理员把自己移到另一个语音频道（可能在另一个房间）
	private async moveTo(d: { space_id: string; channel_id: string }) {
		if (d.space_id !== this.currentId) await this.select(d.space_id).catch(() => {});
		const ch = this.channel(d.channel_id);
		toast(`管理员把你移到了「${ch?.name ?? '另一个频道'}」`);
		await voice.join(d.channel_id, d.space_id);
	}

	channel(id: string | null) {
		return this.channels.find((c) => c.id === id) ?? null;
	}

	private onMessage(m: WsMessage) {
		if (m.t === 'msg.new' || m.t === 'msg.del' || m.t === 'reaction') {
			dispatchChat(m as ChatEvent);
			return;
		}
		if (m.t === 'move') {
			void this.moveTo(m.d as { space_id: string; channel_id: string });
			return;
		}
		if (m.t === 'spaces.changed') {
			void this.refreshList().catch(() => {});
			return;
		}
		if (m.t === 'channels.changed') {
			if ((m.d as { space_id: string }).space_id === this.currentId)
				void this.refreshChannels().catch(() => {});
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
