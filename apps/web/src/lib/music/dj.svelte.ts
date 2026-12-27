// 点歌与播放控制（docs/02 §8）。状态由 Bot 写在 LiveKit attributes 里（voice.dj），这里只发指令。
import { api } from '#lib/api/client.js';
import { session } from '#lib/stores/session.svelte.js';
import { voice, type DjState } from '#lib/rtc/session.svelte.js';
import type { Lyrics } from './lyrics.js';

export interface LibItem {
	id: string;
	title: string;
}

/** 网易云搜索结果；tag 是 VIP / 付费 / 无版权（多半播不了） */
export interface NcmSong {
	id: string;
	title: string;
	artist: string;
	album?: string;
	cover?: string;
	dur_ms: number;
	tag?: string;
}

export type Source = 'lib' | 'ncm';

class Music {
	/** 服务器部署了 Bot */
	available = $state(false);
	/** 自己能点歌和控制播放 */
	control = $state(false);
	/** 音乐面板是否打开（控制条按钮和迷你播放条共用） */
	open = $state(false);
	/** 点歌面板上次用的音源 */
	source = $state<Source>('ncm');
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
		this.open = false;
		this.available = this.control = false;
	}

	search(q: string) {
		return api<LibItem[]>('GET', `${this.base()}/library?q=${encodeURIComponent(q)}`);
	}

	searchNetease(q: string) {
		return api<NcmSong[]>('GET', `${this.base()}/netease?q=${encodeURIComponent(q)}`);
	}

	/** 当前曲目的歌词，不需要点歌权限 */
	lyrics() {
		return api<Lyrics>('GET', `${this.base()}/lyrics`);
	}

	/** 发一条指令；返回里的 note 是给点歌人看的说明（比如歌单跳过了几首）。 */
	cmd(action: string, extra: Record<string, unknown> = {}) {
		return api<{ note?: string }>('POST', this.base(), { action, ...extra });
	}
}

export const music = new Music();

/** 当前播放位置（毫秒），按收到状态的本地时刻往后推；暂停和取歌期间停住。 */
export function position(dj: DjState, now: number): number {
	if (!dj.now) return 0;
	const p = dj.now.pos_ms + (dj.paused || dj.loading ? 0 : now - dj.at);
	return dj.now.dur_ms ? Math.min(p, dj.now.dur_ms) : p;
}

export function clock(ms: number): string {
	const s = Math.max(0, Math.floor(ms / 1000));
	return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}

export const isURL = (s: string) => /^https?:\/\//i.test(s.trim());

/** 网易云的歌曲/歌单链接、163cn.tv 短链，或 App 分享文案里带着这些链接 */
export const isNetease = (s: string) =>
	/https?:\/\/([a-z0-9-]+\.)*music\.163\.com\/|https?:\/\/163cn\.(tv|link)\//i.test(s);

/** 网易云图床按尺寸取缩略图（2 倍像素） */
export function thumb(url: string | undefined, px: number): string | undefined {
	if (!url) return undefined;
	return /\.music\.126\.net\//.test(url) ? `${url}?param=${px * 2}y${px * 2}` : url;
}

const modes = ['off', 'all', 'one'] as const;
/** 循环模式按 关 → 列表 → 单曲 轮换 */
export const nextMode = (m: DjState['mode'] = 'off') =>
	modes[(modes.indexOf(m) + 1) % modes.length];
