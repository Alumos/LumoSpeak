import { describe, expect, it } from 'vitest';
import { muxOpus, oggCrc } from './ogg.js';

describe('ogg', () => {
	it('uses the Ogg CRC-32 polynomial', () => {
		// CRC-32/MPEG-2 去掉初值和终值异或后的标准校验值（"123456789"）
		expect(oggCrc(new TextEncoder().encode('123456789'))).toBe(0x89a1897f);
	});

	it('writes header pages and an end-of-stream page with a trimmed granule', () => {
		const pkt = (n: number) => ({ data: new Uint8Array(n).fill(0xfc), samples: 960 });
		const packets = [pkt(300), ...Array.from({ length: 59 }, () => pkt(80))];
		const file = muxOpus(packets, { channels: 1, rate: 48000, preSkip: 312, totalSamples: 57000 });
		const pages: { flags: number; granule: bigint; segs: number }[] = [];
		let o = 0;
		while (o < file.length) {
			const v = new DataView(file.buffer, o);
			expect(String.fromCharCode(...file.subarray(o, o + 4))).toBe('OggS');
			const segs = file[o + 26];
			const lacing = file.subarray(o + 27, o + 27 + segs);
			const len = 27 + segs + lacing.reduce((s, x) => s + x, 0);
			const copy = file.slice(o, o + len);
			copy.fill(0, 22, 26);
			expect(oggCrc(copy)).toBe(v.getUint32(22, true));
			pages.push({ flags: file[o + 5], granule: v.getBigUint64(6, true), segs });
			o += len;
		}
		expect(pages.map((p) => p.flags)).toEqual([2, 0, 0, 4]);
		expect(pages[2].granule).toBe(50n * 960n);
		expect(pages[3].granule).toBe(312n + 57000n);
		expect(pages[2].segs).toBe(2 + 49); // 300 字节的包拆成 255 + 45
		expect(String.fromCharCode(...file.subarray(28, 36))).toBe('OpusHead');
	});
});
