import { describe, expect, it, vi } from 'vitest';

vi.mock('#lib/rtc/session.svelte.js', () => ({ voice: { roomName: 'ch_x' } }));
vi.mock('#lib/stores/session.svelte.js', () => ({ session: { user: null } }));

const { clock, isURL, position } = await import('./dj.svelte.js');

const base = { present: true, queue: [], volume: 0.6, at: 1000 };
const now = { id: 'a', kind: 'lib' as const, title: 't', by: 'k', dur_ms: 5000, pos_ms: 1000 };

describe('dj helpers', () => {
	it('advances position while playing and clamps to duration', () => {
		expect(position({ ...base, paused: false, now }, 1500)).toBe(1500);
		expect(position({ ...base, paused: true, now }, 9000)).toBe(1000);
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
});
