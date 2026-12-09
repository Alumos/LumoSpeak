// 外观偏好：主题、主色、紧凑模式。只存在浏览器里。
export type Theme = 'dark' | 'light';

export interface Appearance {
	theme: Theme;
	accent: string;
	compact: boolean;
}

export const ACCENTS = ['#7f77dd', '#4c8df6', '#2bb3c0', '#d4537e', '#e8743b'];

const KEY = 'lumo.appearance';
const defaults: Appearance = { theme: 'dark', accent: ACCENTS[0], compact: false };

function load(): Appearance {
	try {
		const v = {
			...defaults,
			...(JSON.parse(localStorage.getItem(KEY) ?? '{}') as Partial<Appearance>)
		};
		if (!ACCENTS.includes(v.accent)) v.accent = defaults.accent;
		if (v.theme !== 'light') v.theme = 'dark';
		return v;
	} catch {
		return { ...defaults };
	}
}

export const appearance = $state<Appearance>(load());

/** 把外观写到 <html> 上；修改后调用以保存。 */
export function applyAppearance(save = false) {
	const el = document.documentElement;
	el.dataset.theme = appearance.theme;
	el.classList.toggle('compact', appearance.compact);
	el.style.setProperty('--brand', appearance.accent);
	if (save) localStorage.setItem(KEY, JSON.stringify(appearance));
}
