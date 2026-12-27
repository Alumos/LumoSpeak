// 歌词（docs/02 §8）：Bot 已经解析好时间轴和翻译，这里只算当前行。

export interface LyricLine {
	t: number; // 毫秒
	text: string;
	tr?: string;
}

/** 当前曲目的歌词；lines 为空表示没有歌词。id 是队列条目 ID。 */
export interface Lyrics {
	id: string;
	/** 有时间轴；没有时只能整页看，不高亮也不跟随 */
	synced: boolean;
	lines: LyricLine[];
}

/** 播放到 ms 时的当前行（最后一个 t ≤ ms 的行），第一行之前为 -1。lines 按时间排好序。 */
export function lineAt(lines: readonly LyricLine[], ms: number): number {
	let lo = 0;
	let hi = lines.length;
	while (lo < hi) {
		const mid = (lo + hi) >> 1;
		if (lines[mid].t <= ms) lo = mid + 1;
		else hi = mid;
	}
	return lo - 1;
}
