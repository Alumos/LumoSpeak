// 房间图标和头像：居中裁成正方形，缩到 256 像素，压到 256 KB 以内（服务器同样校验）。
export const ICON_EDGE = 256;
const MAX_BYTES = 256 * 1024;

// 返回源图里居中正方形的 [x, y, 边长]
export function squareCrop(w: number, h: number): [number, number, number] {
	const side = Math.min(w, h);
	return [Math.floor((w - side) / 2), Math.floor((h - side) / 2), side];
}

export async function prepareIcon(file: Blob): Promise<Blob> {
	const bmp = await createImageBitmap(file).catch(() => {
		throw new Error('读不出这张图片');
	});
	try {
		const [x, y, side] = squareCrop(bmp.width, bmp.height);
		const edge = Math.min(ICON_EDGE, side);
		const c = document.createElement('canvas');
		c.width = c.height = edge;
		const g = c.getContext('2d')!;
		g.fillStyle = '#fff';
		g.fillRect(0, 0, edge, edge);
		g.drawImage(bmp, x, y, side, side, 0, 0, edge, edge);
		for (const type of ['image/webp', 'image/jpeg']) {
			for (const q of [0.9, 0.75, 0.6]) {
				const b = await new Promise<Blob | null>((r) => c.toBlob(r, type, q));
				if (b && b.type === type && b.size <= MAX_BYTES) return b;
			}
		}
	} finally {
		bmp.close();
	}
	throw new Error('图片太大了，压不下来');
}

// 弹出系统文件选择框，选中后返回文件；取消返回 null
export function pickImage(): Promise<File | null> {
	return new Promise((done) => {
		const input = document.createElement('input');
		input.type = 'file';
		input.accept = 'image/*';
		input.onchange = () => done(input.files?.[0] ?? null);
		input.oncancel = () => done(null);
		input.click();
	});
}
