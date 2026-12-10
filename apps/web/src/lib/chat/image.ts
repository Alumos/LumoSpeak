// 聊天图片上传前在浏览器里压缩（docs/02 §10）：长边 ≤ 1600，优先 WebP，不支持时用 JPEG，
// 逐步降低画质、必要时再缩小，直到不超过站点设置的单张上限。
export const MAX_EDGE = 1600;

export function fit(w: number, h: number, max = MAX_EDGE): [number, number] {
	const k = Math.min(1, max / Math.max(w, h));
	return [Math.max(1, Math.round(w * k)), Math.max(1, Math.round(h * k))];
}

let webp: boolean | undefined;
function canWebp(): boolean {
	if (webp === undefined) {
		const c = document.createElement('canvas');
		c.width = c.height = 1;
		webp = c.toDataURL('image/webp').startsWith('data:image/webp');
	}
	return webp;
}

const toBlob = (c: HTMLCanvasElement, type: string, q: number) =>
	new Promise<Blob | null>((r) => c.toBlob(r, type, q));

export async function prepareImage(file: Blob, maxKB: number): Promise<Blob> {
	const bmp = await createImageBitmap(file).catch(() => {
		throw new Error('读不出这张图片');
	});
	const type = canWebp() ? 'image/webp' : 'image/jpeg';
	let [w, h] = fit(bmp.width, bmp.height);
	try {
		for (let shrink = 0; shrink < 4; shrink++) {
			const c = document.createElement('canvas');
			c.width = w;
			c.height = h;
			const g = c.getContext('2d')!;
			if (type === 'image/jpeg') {
				g.fillStyle = '#fff'; // JPEG 没有透明通道
				g.fillRect(0, 0, w, h);
			}
			g.drawImage(bmp, 0, 0, w, h);
			for (const q of [0.85, 0.72, 0.6, 0.45]) {
				const b = await toBlob(c, type, q);
				if (b && b.size <= maxKB * 1024) return b;
			}
			[w, h] = fit(w, h, Math.round(Math.max(w, h) * 0.75));
		}
	} finally {
		bmp.close();
	}
	throw new Error('图片太大了，压不下来');
}
