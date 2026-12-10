// 最小的 Ogg/Opus 封装（RFC 7845）：把 WebCodecs 编出的 Opus 包写成浏览器和播放器都能打开的 .ogg。
const CRC = (() => {
	const t = new Uint32Array(256);
	for (let i = 0; i < 256; i++) {
		let r = i << 24;
		for (let k = 0; k < 8; k++) r = r & 0x80000000 ? (r << 1) ^ 0x04c11db7 : r << 1;
		t[i] = r >>> 0;
	}
	return t;
})();

export function oggCrc(b: Uint8Array): number {
	let c = 0;
	for (const x of b) c = ((c << 8) ^ CRC[((c >>> 24) ^ x) & 0xff]) >>> 0;
	return c;
}

const SERIAL = 0x4c756d6f; // "Lumo"

function page(packets: Uint8Array[], granule: bigint, seq: number, flags: number): Uint8Array {
	const lacing: number[] = [];
	for (const p of packets) {
		let n = p.length;
		while (n >= 255) {
			lacing.push(255);
			n -= 255;
		}
		lacing.push(n);
	}
	const body = packets.reduce((s, p) => s + p.length, 0);
	const out = new Uint8Array(27 + lacing.length + body);
	const v = new DataView(out.buffer);
	out.set([0x4f, 0x67, 0x67, 0x53]); // OggS
	out[5] = flags;
	v.setBigUint64(6, granule, true);
	v.setUint32(14, SERIAL, true);
	v.setUint32(18, seq, true);
	out[26] = lacing.length;
	out.set(lacing, 27);
	let o = 27 + lacing.length;
	for (const p of packets) {
		out.set(p, o);
		o += p.length;
	}
	v.setUint32(22, oggCrc(out), true);
	return out;
}

function opusHead(channels: number, preSkip: number, rate: number): Uint8Array {
	const b = new Uint8Array(19);
	const v = new DataView(b.buffer);
	b.set(new TextEncoder().encode('OpusHead'));
	b[8] = 1;
	b[9] = channels;
	v.setUint16(10, preSkip, true);
	v.setUint32(12, rate, true);
	return b;
}

function opusTags(): Uint8Array {
	const vendor = new TextEncoder().encode('LumoSpeak');
	const b = new Uint8Array(8 + 4 + vendor.length + 4);
	const v = new DataView(b.buffer);
	b.set(new TextEncoder().encode('OpusTags'));
	v.setUint32(8, vendor.length, true);
	b.set(vendor, 12);
	return b;
}

export interface OpusPacket {
	data: Uint8Array;
	samples: number; // 48 kHz 下的采样数，通常 960（20 ms）
}

/** 把 Opus 包写成 Ogg 文件。totalSamples 是原始音频长度，用来裁掉最后一帧的填充。 */
export function muxOpus(
	packets: OpusPacket[],
	opts: { channels: number; rate: number; preSkip: number; totalSamples: number }
): Uint8Array {
	const pages: Uint8Array[] = [
		page([opusHead(opts.channels, opts.preSkip, opts.rate)], 0n, 0, 0x02),
		page([opusTags()], 0n, 1, 0)
	];
	let granule = 0;
	let seq = 2;
	const end = opts.preSkip + opts.totalSamples;
	for (let i = 0; i < packets.length; i += 50) {
		const group = packets.slice(i, i + 50); // 每页约 1 秒，段表不超过 255 项
		for (const p of group) granule += p.samples;
		const last = i + 50 >= packets.length;
		pages.push(
			page(
				group.map((p) => p.data),
				BigInt(last ? Math.min(granule, end) : granule),
				seq++,
				last ? 0x04 : 0
			)
		);
	}
	const out = new Uint8Array(pages.reduce((s, p) => s + p.length, 0));
	let o = 0;
	for (const p of pages) {
		out.set(p, o);
		o += p.length;
	}
	return out;
}
