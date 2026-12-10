// 每个人的本地音量（0–2，即 0–200%）、本地静音和左右位置，只影响自己听到的，存 localStorage。
const KEY = 'lumo.volumes';
const MAX = 200; // 只记最近调整过的 200 个人，避免无限增长

export interface PeerVolume {
	v: number;
	muted: boolean;
	p?: number; // 声像：-1 最左，0 居中，1 最右
	t: number; // 最后修改时间，用于淘汰
}

function load(): Record<string, PeerVolume> {
	try {
		return JSON.parse(localStorage.getItem(KEY) ?? '{}') as Record<string, PeerVolume>;
	} catch {
		return {};
	}
}

export const volumes = $state<Record<string, PeerVolume>>(load());

export function volumeOf(identity: string): PeerVolume {
	return volumes[identity] ?? { v: 1, muted: false, t: 0 };
}

export function setVolume(identity: string, patch: Partial<Pick<PeerVolume, 'v' | 'muted' | 'p'>>) {
	const next = { ...volumeOf(identity), ...patch, t: Date.now() };
	if (next.p !== undefined) next.p = Math.max(-1, Math.min(1, next.p));
	if (!next.p) delete next.p;
	if (next.v === 1 && !next.muted && !next.p) delete volumes[identity];
	else volumes[identity] = next;
	const ids = Object.keys(volumes);
	if (ids.length > MAX) {
		ids.sort((a, b) => volumes[a].t - volumes[b].t);
		for (const id of ids.slice(0, ids.length - MAX)) delete volumes[id];
	}
	localStorage.setItem(KEY, JSON.stringify(volumes));
}
