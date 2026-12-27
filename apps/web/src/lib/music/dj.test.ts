import { describe, expect, it, vi } from 'vitest';

vi.mock('#lib/rtc/session.svelte.js', () => ({ voice: { roomName: 'ch_x' } }));
vi.mock('#lib/stores/session.svelte.js', () => ({ session: { user: null } }));

const { clock, isNetease, isURL, nextMode, position, thumb } = await import('./dj.svelte.js');

const base = { present: true, queue: [], volume: 0.6, at: 1000 };
const now = { id: 'a', kind: 'lib' as const, title: 't', by: 'k', dur_ms: 5000, pos_ms: 1000 };

describe('dj helpers', () => {
	it('advances position while playing and clamps to duration', () => {
		expect(position({ ...base, paused: false, now }, 1500)).toBe(1500);
		expect(position({ ...base, paused: true, now }, 9000)).toBe(1000);
		expect(position({ ...base, paused: false, loading: true, now }, 9000)).toBe(1000);
		expect(position({ ...base, paused: false, now }, 99000)).toBe(5000);
		expect(position({ ...base, paused: false, now: { ...now, dur_ms: 0 } }, 99000)).toBe(99000);
		expect(position({ ...base, paused: false, now: null }, 5)).toBe(0);
	});

	it('formats clock and detects URLs', () => {
		expect(clock(0)).toBe('0:00');
		expect(clock(65_400)).toBe('1:05');
		expect(isURL(' https://a.b/c.mp3')).toBe(true);
		expect(isURL('周杰伦')).toBe(false);
	});

	it('recognises NetEase links and share text', () => {
		expect(isNetease('https://music.163.com/#/song?id=186016')).toBe(true);
		expect(isNetease('https://y.music.163.com/m/playlist?id=1')).toBe(true);
		expect(isNetease('分享单曲 https://163cn.tv/zZ9xQ3k (来自@网易云音乐)')).toBe(true);
		expect(isNetease('https://music.163.com.evil.com/song?id=1')).toBe(false);
		expect(isNetease('https://example.com/a.mp3')).toBe(false);
		expect(isNetease('周杰伦 晴天')).toBe(false);
	});

	it('builds thumbnails and cycles repeat modes', () => {
		expect(thumb('https://p1.music.126.net/x.jpg', 36)).toBe(
			'https://p1.music.126.net/x.jpg?param=72y72'
		);
		expect(thumb('https://example.com/x.jpg', 36)).toBe('https://example.com/x.jpg');
		expect(thumb(undefined, 36)).toBeUndefined();
		expect(nextMode('off')).toBe('all');
		expect(nextMode('all')).toBe('one');
		expect(nextMode('one')).toBe('off');
		expect(nextMode(undefined)).toBe('all');
	});
});
