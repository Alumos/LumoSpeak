import { describe, expect, it } from 'vitest';
import { remaining } from './remaining.js';

describe('remaining', () => {
	const h = 3_600_000;
	it('picks the largest whole unit', () => {
		expect(remaining(24 * h, 0)).toBe('1 天');
		expect(remaining(24 * h - 60_000, 0)).toBe('23 小时');
		expect(remaining(90 * 60_000, 0)).toBe('1 小时');
		expect(remaining(59 * 60_000 + 1, 0)).toBe('1 小时');
		expect(remaining(30_000, 0)).toBe('1 分钟');
		expect(remaining(-5, 0)).toBe('0 分钟');
	});
});
