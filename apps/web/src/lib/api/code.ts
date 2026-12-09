// 房间口令：6 位，展示为 K7Q-2MX，输入时忽略大小写、空格和横线。

export function normalizeCode(s: string): string {
	return s.replace(/[\s-]/g, '').toUpperCase();
}

export function formatCode(code: string): string {
	return code.length === 6 ? `${code.slice(0, 3)}-${code.slice(3)}` : code;
}

export function roomUrl(code: string): string {
	return `${location.origin}/r/${code}`;
}
