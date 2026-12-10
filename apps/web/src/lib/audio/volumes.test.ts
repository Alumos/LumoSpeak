import { beforeAll, describe, expect, it, vi } from 'vitest';

let mod: typeof import('./volumes.svelte.js');

beforeAll(async () => {
	const store = new Map<string, string>();
	vi.stubGlobal('localStorage', {
		getItem: (k: string) => store.get(k) ?? null,
		setItem: (k: string, v: string) => void store.set(k, v)
	});
	mod = await import('./volumes.svelte.js');
});

describe('peer volumes', () => {
	it('defaults to 100% and drops entries reset to default', () => {
		expect(mod.volumeOf('u:a')).toMatchObject({ v: 1, muted: false });
		mod.setVolume('u:a', { v: 1.5 });
		expect(mod.volumeOf('u:a').v).toBe(1.5);
		mod.setVolume('u:a', { v: 1 });
		expect(mod.volumes['u:a']).toBeUndefined();
	});

	it('stores pan clamped to -1..1 and forgets it at centre', () => {
		mod.setVolume('u:p', { p: -3 });
		expect(mod.volumeOf('u:p').p).toBe(-1);
		mod.setVolume('u:p', { p: 0 });
		expect(mod.volumes['u:p']).toBeUndefined();
	});

	it('keeps only the 200 most recently changed people', () => {
		for (let i = 0; i < 205; i++) {
			vi.setSystemTime(1_000 + i);
			mod.setVolume(`u:${i}`, { muted: true });
		}
		vi.useRealTimers();
		expect(Object.keys(mod.volumes)).toHaveLength(200);
		expect(mod.volumes['u:0']).toBeUndefined();
		expect(mod.volumes['u:204']?.muted).toBe(true);
	});
});
