import { describe, expect, it } from 'vitest';
import { encodeWav, trimRange } from './wav.js';

describe('wav', () => {
	it('trims leading and trailing silence', () => {
		expect(trimRange(new Float32Array([0, 0.001, 0.5, -0.2, 0.002, 0]))).toEqual([2, 4]);
		const [a, b] = trimRange(new Float32Array([0, 0]));
		expect(b - a).toBe(0); // 全是静音：空区间
	});

	it('writes a 24 kHz mono 16-bit header the server accepts', () => {
		const v = new DataView(encodeWav(new Float32Array([0, 1, -1, 2])));
		const tag = (o: number) => String.fromCharCode(...new Uint8Array(v.buffer, o, 4));
		expect([tag(0), tag(8), tag(12), tag(36)]).toEqual(['RIFF', 'WAVE', 'fmt ', 'data']);
		expect([
			v.getUint16(20, true),
			v.getUint16(22, true),
			v.getUint32(24, true),
			v.getUint16(34, true)
		]).toEqual([1, 1, 24000, 16]);
		expect(v.getUint32(40, true)).toBe(8);
		expect([v.getInt16(46, true), v.getInt16(48, true), v.getInt16(50, true)]).toEqual([
			32767, -32768, 32767
		]);
	});
});
