import { describe, expect, it } from 'vitest';
import { lineAt } from './lyrics.js';

const lines = [1000, 2500, 2500, 4000].map((t) => ({ t, text: `${t}` }));

describe('lineAt', () => {
	it('returns the last line that has started', () => {
		expect(lineAt(lines, 0)).toBe(-1);
		expect(lineAt(lines, 999)).toBe(-1);
		expect(lineAt(lines, 1000)).toBe(0);
		expect(lineAt(lines, 2499)).toBe(0);
		expect(lineAt(lines, 2500)).toBe(2); // 同一时刻的两行取后一行
		expect(lineAt(lines, 99_000)).toBe(3);
	});

	it('handles songs without lyrics', () => {
		expect(lineAt([], 5000)).toBe(-1);
	});
});
