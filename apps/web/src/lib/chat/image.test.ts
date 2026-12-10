import { describe, expect, it } from 'vitest';
import { fit } from './image.js';

describe('fit', () => {
	it('keeps small images and scales the long edge to 1600', () => {
		expect(fit(800, 600)).toEqual([800, 600]);
		expect(fit(4000, 3000)).toEqual([1600, 1200]);
		expect(fit(1000, 5000)).toEqual([320, 1600]);
		expect(fit(10000, 1)).toEqual([1600, 1]);
	});
});
