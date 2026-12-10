// 与 lumo-server 通信的唯一入口：同源请求、自动携带 CSRF 头、统一错误格式。

export class ApiError extends Error {
	constructor(
		readonly status: number,
		readonly code: string,
		message: string
	) {
		super(message);
	}
}

interface ErrorBody {
	error?: { code?: string; message?: string };
}

let csrf = '';

export function setCsrf(token: string) {
	csrf = token;
}

export async function api<T>(method: string, path: string, body?: unknown): Promise<T> {
	const headers: Record<string, string> = {};
	// multipart 由浏览器自己写 Content-Type 和分隔符；Blob（图片）原样发送
	const form = body instanceof FormData || body instanceof Blob;
	if (body instanceof Blob) headers['Content-Type'] = body.type || 'application/octet-stream';
	else if (body !== undefined && !form) headers['Content-Type'] = 'application/json';
	if (method !== 'GET' && method !== 'HEAD') headers['X-Lumo-CSRF'] = csrf;

	let res: Response;
	try {
		res = await fetch(`/api${path}`, {
			method,
			headers,
			body: body === undefined ? undefined : form ? body : JSON.stringify(body),
			credentials: 'same-origin'
		});
	} catch {
		throw new ApiError(0, 'network', '连不上服务器，检查网络后再试');
	}
	if (res.status === 204) return undefined as T;
	const data: unknown = await res.json().catch(() => null);
	if (!res.ok) {
		const e = (data as ErrorBody | null)?.error;
		throw new ApiError(res.status, e?.code ?? 'unknown', e?.message ?? '出了点问题，稍后再试');
	}
	return data as T;
}
