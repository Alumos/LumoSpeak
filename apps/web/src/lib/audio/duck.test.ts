import { describe, expect, it } from 'vitest';
import { DUCK_LEVEL, Ducker } from './duck.js';

describe('Ducker', () => {
	it('ducks within 200 ms of speech and restores after the hold', () => {
		const d = new Ducker();
		let t = 0;
		d.step(t, false);
		while (t < 160) d.step((t += 40), true);
		expect(d.factor).toBe(DUCK_LEVEL);
		// 说话停在 t=160；800 ms 内保持压低
		while (t < 160 + 760) d.step((t += 40), false);
		expect(d.factor).toBe(DUCK_LEVEL);
		while (t < 160 + 800 + 440) d.step((t += 40), false);
		expect(d.factor).toBe(1);
	});

	it('keeps ducked while speech continues', () => {
		const d = new Ducker();
		for (let t = 0; t < 3000; t += 40) d.step(t, t % 400 < 200);
		expect(d.factor).toBe(DUCK_LEVEL);
	});
});
