// /ws 客户端：断线指数退避重连；每 25 秒 ping 一次，保证在 CDN 后面也能保活（docs/04 §4）。

/** 同源的 WebSocket 地址前缀（ws:// 或 wss:// 加主机），/ws 和 LiveKit 信令共用。 */
export const wsOrigin = () => `${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}`;

export interface WsMessage {
	t: string;
	d: unknown;
}

export function connectWS(
	onMessage: (m: WsMessage) => void,
	onOpen: (send: (m: WsMessage) => void) => void
) {
	let ws: WebSocket | null = null;
	let closed = false;
	let delay = 1000;
	let ping: ReturnType<typeof setInterval> | undefined;
	let retry: ReturnType<typeof setTimeout> | undefined;

	const send = (m: WsMessage) => {
		if (ws?.readyState === WebSocket.OPEN) ws.send(JSON.stringify(m));
	};

	const open = () => {
		ws = new WebSocket(`${wsOrigin()}/ws`);
		ws.onopen = () => {
			delay = 1000;
			ping = setInterval(() => send({ t: 'ping', d: {} }), 25_000);
			onOpen(send);
		};
		ws.onmessage = (e: MessageEvent<string>) => {
			try {
				onMessage(JSON.parse(e.data) as WsMessage);
			} catch {
				/* 忽略无法解析的消息 */
			}
		};
		ws.onclose = () => {
			clearInterval(ping);
			if (closed) return;
			retry = setTimeout(open, delay);
			delay = Math.min(delay * 2, 10_000);
		};
	};
	open();

	return {
		send,
		close() {
			closed = true;
			clearTimeout(retry);
			clearInterval(ping);
			ws?.close();
		}
	};
}
