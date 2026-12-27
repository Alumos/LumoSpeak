import { afterEach, describe, expect, it, vi } from 'vitest';

async function load(saved?: object) {
	vi.resetModules();
	vi.stubGlobal('localStorage', {
		getItem: () => (saved ? JSON.stringify(saved) : null),
		setItem: () => {}
	});
	return (await import('./prefs.svelte.js')).prefs;
}
afterEach(() => vi.unstubAllGlobals());

describe('voice prefs', () => {
	it('leaves ducking off by default, also when older prefs lack the key', async () => {
		expect((await load()).duck).toBe(false);
		expect((await load({ mode: 'ptt' })).duck).toBe(false);
	});

	it('keeps a saved ducking choice', async () => {
		expect((await load({ duck: true })).duck).toBe(true);
		expect((await load({ duck: false })).duck).toBe(false);
	});
});
