// 音效上传前在浏览器里规范化：解码 → 去首尾静音 → 截到 5 秒 → 24 kHz 单声道 → 峰值归一 → 16 位 WAV。
// 服务端只校验格式，不转码（docs/02 §7）。
export const CLIP_RATE = 24000;
export const CLIP_MAX_SECONDS = 5;
const SILENCE = 0.01;

/** 去掉首尾低于阈值的静音，返回 [start, end) 样本区间。 */
export function trimRange(s: Float32Array, threshold = SILENCE): [number, number] {
	let a = 0;
	let b = s.length;
	while (a < b && Math.abs(s[a]) < threshold) a++;
	while (b > a && Math.abs(s[b - 1]) < threshold) b--;
	return [a, b];
}

/** 把单声道浮点样本编码成 16 位 PCM WAV。 */
export function encodeWav(samples: Float32Array, rate = CLIP_RATE): ArrayBuffer {
	const buf = new ArrayBuffer(44 + samples.length * 2);
	const v = new DataView(buf);
	const str = (off: number, t: string) =>
		[...t].forEach((c, i) => v.setUint8(off + i, c.charCodeAt(0)));
	str(0, 'RIFF');
	v.setUint32(4, 36 + samples.length * 2, true);
	str(8, 'WAVEfmt ');
	v.setUint32(16, 16, true);
	v.setUint16(20, 1, true); // PCM
	v.setUint16(22, 1, true); // 单声道
	v.setUint32(24, rate, true);
	v.setUint32(28, rate * 2, true);
	v.setUint16(32, 2, true);
	v.setUint16(34, 16, true);
	str(36, 'data');
	v.setUint32(40, samples.length * 2, true);
	for (let i = 0; i < samples.length; i++) {
		const x = Math.max(-1, Math.min(1, samples[i]));
		v.setInt16(44 + i * 2, x < 0 ? x * 0x8000 : x * 0x7fff, true);
	}
	return buf;
}

/** 读取用户选的音频文件，转成可以上传的 WAV。 */
export async function prepareClip(file: File): Promise<{ blob: Blob; seconds: number }> {
	const raw = await file.arrayBuffer();
	// 解码用一个临时的离线上下文，不需要用户手势
	const decoded = await new OfflineAudioContext(1, 1, CLIP_RATE).decodeAudioData(raw);
	// 先按原采样率去静音、截长度，再统一重采样和混成单声道
	const mono = new Float32Array(decoded.length);
	for (let c = 0; c < decoded.numberOfChannels; c++) {
		const ch = decoded.getChannelData(c);
		for (let i = 0; i < ch.length; i++) mono[i] += ch[i] / decoded.numberOfChannels;
	}
	const [a, b] = trimRange(mono);
	if (b <= a) throw new Error('这个文件里听不到声音');
	const end = Math.min(b, a + CLIP_MAX_SECONDS * decoded.sampleRate);
	const src = new AudioBuffer({
		length: end - a,
		sampleRate: decoded.sampleRate,
		numberOfChannels: 1
	});
	src.copyToChannel(mono.subarray(a, end), 0);

	const frames = Math.min(Math.ceil(src.duration * CLIP_RATE), CLIP_MAX_SECONDS * CLIP_RATE);
	const off = new OfflineAudioContext(1, frames, CLIP_RATE);
	const node = new AudioBufferSourceNode(off, { buffer: src });
	node.connect(off.destination);
	node.start();
	const out = (await off.startRendering()).getChannelData(0);
	let peak = 0;
	for (const x of out) peak = Math.max(peak, Math.abs(x));
	if (peak > 0) for (let i = 0; i < out.length; i++) out[i] *= 0.9 / peak;
	return {
		blob: new Blob([encodeWav(out)], { type: 'audio/wav' }),
		seconds: out.length / CLIP_RATE
	};
}
