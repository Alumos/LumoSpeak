// 全页共用一个 AudioContext：麦克风处理、远端播放、音乐闪避检测、音效板、回放缓存都挂在这里。
// 每个 AudioContext 都有自己的实时音频线程和一路系统输出流，分开建会让空闲开销翻几倍。
// 永不 close；不用时 suspend，音频线程就停了。

let ctx: AudioContext | null = null;
let asleep = false; // sleepAudio 主动停的，不要自动唤醒
const modules = new Map<string, Promise<void>>();

export function audioCtx(): AudioContext {
	if (!ctx) {
		ctx = new AudioContext({ latencyHint: 'interactive', sampleRate: 48000 });
		// 页面还没交互过时浏览器的自动播放策略会让它停在 suspended，等第一次点击或按键再启动
		const kick = () => {
			if (!asleep && ctx?.state !== 'running') void ctx?.resume().catch(() => {});
		};
		addEventListener('pointerdown', kick, true);
		addEventListener('keydown', kick, true);
	}
	return ctx;
}

/** 当前状态，诊断用；还没创建时不会顺便创建。 */
export const audioState = () => ctx?.state ?? 'none';

const LOAD_MS = 8000;

function within<T>(p: Promise<T>): Promise<T> {
	let timer: ReturnType<typeof setTimeout>;
	const late = new Promise<never>((_, reject) => {
		timer = setTimeout(() => reject(new DOMException('worklet', 'TimeoutError')), LOAD_MS);
	});
	return Promise.race([p, late]).finally(() => clearTimeout(timer));
}

/**
 * 首次访问没有缓存，文件可能卡住或失败：超时后重试一次。
 * 同一个地址会并进还卡着的那次请求，所以重试换个地址；两次里先好的算数。
 */
function loadModule(url: string): Promise<void> {
	const add = (u: string) => audioCtx().audioWorklet.addModule(u);
	const first = add(url);
	return within(first).catch(() => {
		const again = url.startsWith('data:') ? url : `${url}${url.includes('?') ? '&' : '?'}retry`;
		return within(Promise.any([first, add(again)]));
	});
}

/** 加载 AudioWorklet 模块，同一个地址只加载一次。 */
export function addWorklet(url: string): Promise<void> {
	let p = modules.get(url);
	if (!p) {
		p = loadModule(url);
		p.catch(() => modules.delete(url));
		modules.set(url, p);
	}
	return p;
}

export async function wakeAudio() {
	asleep = false;
	if (ctx && ctx.state !== 'running') await ctx.resume().catch(() => {});
}

/** 没有麦克风也不在语音里时调用：停掉音频线程。 */
export function sleepAudio() {
	asleep = true;
	if (ctx?.state === 'running') void ctx.suspend().catch(() => {});
}
