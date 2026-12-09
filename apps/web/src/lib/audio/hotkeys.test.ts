import { describe, expect, it } from 'vitest';
import { comboLabel, comboOf } from './hotkeys.js';

const ev = (
	code: string,
	mods: Partial<Record<'ctrlKey' | 'altKey' | 'shiftKey' | 'metaKey', boolean>> = {}
) =>
	({
		code,
		ctrlKey: false,
		altKey: false,
		shiftKey: false,
		metaKey: false,
		...mods
	}) as KeyboardEvent;

describe('hotkeys', () => {
	it('orders modifiers and ignores bare modifiers', () => {
		expect(comboOf(ev('KeyM', { shiftKey: true, ctrlKey: true }))).toBe('Ctrl+Shift+KeyM');
		expect(comboOf(ev('ShiftLeft', { shiftKey: true }))).toBeNull();
		expect(comboOf(ev('Space'))).toBe('Space');
	});
	it('labels combos for people', () => {
		expect(comboLabel('Ctrl+Shift+KeyM')).toBe('Ctrl + Shift + M');
		expect(comboLabel('Space')).toBe('空格');
		expect(comboLabel('')).toBe('未设置');
	});
});
