import { describe, expect, it } from 'vitest';
import { formatCode, normalizeCode } from './code.js';

describe('room code', () => {
	it('normalizes user input', () => {
		expect(normalizeCode(' k7q-2mx ')).toBe('K7Q2MX');
	});
	it('formats for display', () => {
		expect(formatCode('K7Q2MX')).toBe('K7Q-2MX');
		expect(formatCode('ABCDEFGH')).toBe('ABCDEFGH');
	});
});
