import { afterEach, describe, expect, it, vi } from 'vitest';

const KEY = 'lumo.voice';

/** 模拟一个浏览器：open() 相当于刷新或重开网页，localStorage 保留。 */
function browser(raw?: string) {
	const store = new Map<string, string>(raw === undefined ? [] : [[KEY, raw]]);
	vi.stubGlobal('localStorage', {
		getItem: (k: string) => store.get(k) ?? null,
		setItem: (k: string, v: string) => void store.set(k, v)
	});
	return async () => {
		vi.resetModules();
		return import('./prefs.svelte.js');
	};
}
afterEach(() => vi.unstubAllGlobals());

// 旧版本存下的整份偏好（没有版本号）
const old = { micId: 'mic-1', mode: 'ptt', threshold: 0.6, pttKey: 'KeyV', replay: true };

describe('voice prefs', () => {
	it('leaves ducking off without saved data', async () => {
		expect((await browser()()).prefs.duck).toBe(false);
	});

	it.each([true, false, undefined])(
		'resets ducking in old data (%s) and keeps everything else',
		async (duck) => {
			const { prefs } = await browser(JSON.stringify({ ...old, duck }))();
			expect(prefs).toMatchObject({ ...old, duck: false });
		}
	);

	it('resets only once: turning it back on survives reloads', async () => {
		const open = browser(JSON.stringify({ ...old, duck: true }));
		expect((await open()).prefs.duck).toBe(false);
		const page = await open(); // 没改过设置就刷新，仍是关闭
		expect(page.prefs.duck).toBe(false);
		page.prefs.duck = true;
		page.savePrefs();
		for (let i = 0; i < 2; i++) {
			const again = await open();
			expect(again.prefs).toMatchObject({ ...old, duck: true });
			again.savePrefs(); // 之后改别的设置也不影响
		}
	});

	it('keeps the choice of new users', async () => {
		const open = browser();
		const page = await open();
		page.prefs.duck = true;
		page.savePrefs();
		expect((await open()).prefs.duck).toBe(true);
	});

	it.each(['', '{"duck":tr', 'null', '5', '"x"', '[]'])(
		'falls back to defaults on broken data: %s',
		async (raw) => {
			const { prefs } = await browser(raw)();
			expect(prefs).toMatchObject({ duck: false, mode: 'vad', threshold: 0.35 });
		}
	);
});
