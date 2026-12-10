import { describe, expect, it } from 'vitest';
import { summarize } from './echo.js';

describe('summarize', () => {
	it('takes the median and range', () => {
		expect(summarize([120, 80, 100], 1)).toEqual({ median: 100, min: 80, max: 120, lost: 1 });
		expect(summarize([80, 100, 120, 140], 0).median).toBe(110);
	});
});
