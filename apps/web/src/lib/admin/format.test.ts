import { describe, expect, it } from 'vitest';
import { actionName, bytes, device, duration, settingChange } from './format.js';

describe('admin format', () => {
	it('formats bytes', () => {
		expect(bytes(512)).toBe('512 B');
		expect(bytes(1536)).toBe('1.5 KB');
		expect(bytes(3 * 2 ** 30)).toBe('3.0 GB');
	});
	it('names devices', () => {
		const mac =
			'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36';
		expect(device(mac)).toBe('Chrome · macOS');
		expect(device('curl/8')).toBe('浏览器');
	});
	it('describes setting changes', () => {
		const base = { id: '1', by: 'lumo', changed_at: 0 };
		expect(settingChange({ ...base, key: 'registration_mode', old: 'invite', new: 'open' })).toBe(
			'注册方式：邀请制 → 开放'
		);
		expect(
			settingChange({
				...base,
				key: 'guest_default_perms',
				old: '{"speak":true,"chat":true}',
				new: '{"speak":false,"chat":false}'
			})
		).toBe('访客默认权限：说话、聊天 → 无');
		expect(settingChange({ ...base, key: 'icp', old: '', new: 'x' })).toBe('备案号：空 → x');
	});
	it('falls back to the raw action', () => {
		expect(actionName('user.update')).toBe('修改用户');
		expect(actionName('x.y')).toBe('x.y');
	});
	it('formats durations', () => {
		expect(duration(30_000)).toBe('0 分钟');
		expect(duration(59 * 60_000)).toBe('59 分钟');
		expect(duration(125 * 60_000)).toBe('2 小时 5 分');
	});
});
