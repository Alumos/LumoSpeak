// 点歌与播放控制（docs/02 §8）。状态由 Bot 写在 LiveKit attributes 里（voice.dj），这里只发指令。
import { api } from '#lib/api/client.js';
import { session } from '#lib/stores/session.svelte.js';
import { voice, type DjState } from '#lib/rtc/session.svelte.js';

export interface LibItem {
	id: string;
	title: string;
}

class Music {
	/** 服务器部署了 Bot */
	available = $state(false);
	/** 自己能点歌和控制播放 */
	control = $state(false);
	private probed = '';

	// 访客的 Cookie 只发往 /api/guest，走单独的路径
	private base() {
		return session.user ? `/rooms/${voice.roomName}/bot` : '/guest/bot';
	}

	/** 进房后查一次：有没有 Bot、自己有没有权限。 */
	async probe(room: string) {
		if (!room || this.probed === room) return;
		this.probed = room;
		try {
			const s = await api<{ control: boolean }>('GET', this.base());
			this.available = true;
			this.control = s.control;
		} catch {
			this.available = this.control = false;
		}
	}

	reset() {
		this.probed = '';
		this.available = this.control = false;
	}

	search(q: string) {
		return api<LibItem[]>('GET', `${this.base()}/library?q=${encodeURIComponent(q)}`);
	}

	cmd(action: string, extra: Record<string, unknown> = {}) {
		return api('POST', this.base(), { action, ...extra });
	}
}

export const music = new Music();

/** 当前播放位置（毫秒），按收到状态的本地时刻往后推。 */
export function position(dj: DjState, now: number): number {
	if (!dj.now) return 0;
	const p = dj.now.pos_ms + (dj.paused ? 0 : now - dj.at);
	return dj.now.dur_ms ? Math.min(p, dj.now.dur_ms) : p;
}

export function clock(ms: number): string {
	const s = Math.max(0, Math.floor(ms / 1000));
	return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}

export const isURL = (s: string) => /^https?:\/\//i.test(s.trim());
