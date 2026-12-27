// 个人语音偏好，只存在浏览器 localStorage（docs/01 §6），不上传。

export type SpeakMode = 'vad' | 'open' | 'ptt';
export type DenoiseEngine = 'rnnoise' | 'browser';
export type Denoise = DenoiseEngine | 'off';

export interface VoicePrefs {
	v: number; // 数据版本，见 load()
	micId: string;
	speakerId: string;
	mode: SpeakMode;
	threshold: number; // 0..1
	noiseSuppression: boolean; // 降噪总开关（控制栏按钮）
	denoiseEngine: DenoiseEngine; // RNNoise（压键盘、鼠标声）或浏览器自带
	pttKey: string; // KeyboardEvent.code
	muteKey: string; // 组合键，见 hotkeys.ts；空字符串为未设置
	deafenKey: string;
	sfxVolume: number; // 0..1，音效板音量，只影响自己听到的
	sfxKeys: boolean; // 数字键 1–9 触发前 9 个音效
	duck: boolean; // 有人说话时压低音乐，默认关闭
	replay: boolean; // 30 秒回放缓存，默认关闭
}

const KEY = 'lumo.voice';
const defaults: VoicePrefs = {
	v: 1,
	micId: '',
	speakerId: '',
	mode: 'vad',
	threshold: 0.35,
	noiseSuppression: true,
	denoiseEngine: 'rnnoise',
	pttKey: 'Space',
	muteKey: 'Ctrl+Shift+KeyM',
	deafenKey: 'Ctrl+Shift+KeyD',
	sfxVolume: 0.8,
	sfxKeys: true,
	duck: false,
	replay: false
};

function load(): VoicePrefs {
	try {
		const raw = localStorage.getItem(KEY);
		if (!raw) return { ...defaults };
		const saved = JSON.parse(raw) as Partial<VoicePrefs>;
		// 没有版本号的旧数据：duck 多半是当年的默认值，统一重置为关闭。
		// 下次保存会带上版本号，之后本人再打开就一直保留。
		if (!saved.v) Object.assign(saved, { v: defaults.v, duck: false });
		return { ...defaults, ...saved };
	} catch {
		return { ...defaults };
	}
}

export const prefs = $state<VoicePrefs>(load());

export function denoise(): Denoise {
	return prefs.noiseSuppression ? prefs.denoiseEngine : 'off';
}

export function savePrefs() {
	localStorage.setItem(KEY, JSON.stringify(prefs));
}
