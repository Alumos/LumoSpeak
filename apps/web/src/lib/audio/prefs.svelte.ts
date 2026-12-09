// 个人语音偏好，只存在浏览器 localStorage（docs/01 §6），不上传。

export type SpeakMode = 'vad' | 'open' | 'ptt';

export interface VoicePrefs {
	micId: string;
	speakerId: string;
	mode: SpeakMode;
	threshold: number; // 0..1
	noiseSuppression: boolean;
	pttKey: string; // KeyboardEvent.code
}

const KEY = 'lumo.voice';
const defaults: VoicePrefs = {
	micId: '',
	speakerId: '',
	mode: 'vad',
	threshold: 0.35,
	noiseSuppression: true,
	pttKey: 'Space'
};

function load(): VoicePrefs {
	try {
		const raw = localStorage.getItem(KEY);
		return raw ? { ...defaults, ...(JSON.parse(raw) as Partial<VoicePrefs>) } : { ...defaults };
	} catch {
		return { ...defaults };
	}
}

export const prefs = $state<VoicePrefs>(load());

export function savePrefs() {
	localStorage.setItem(KEY, JSON.stringify(prefs));
}
