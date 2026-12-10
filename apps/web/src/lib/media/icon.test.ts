import { describe, expect, it } from 'vitest';
import { squareCrop } from './icon.js';

describe('squareCrop', () => {
	it('centers the square on the longer side', () => {
		expect(squareCrop(400, 200)).toEqual([100, 0, 200]);
		expect(squareCrop(120, 300)).toEqual([0, 90, 120]);
		expect(squareCrop(64, 64)).toEqual([0, 0, 64]);
	});
});
