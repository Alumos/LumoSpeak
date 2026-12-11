// 外观偏好：主题、主色、紧凑模式、房间壁纸。只存在浏览器里。
export type Theme = 'dark' | 'light';

export interface Appearance {
	theme: Theme;
	accent: string;
	compact: boolean;
	/** 房间壁纸 + 毛玻璃；关掉后各层退回实心，省 GPU */
	wallpaper: boolean;
}

export const ACCENTS = ['#7f77dd', '#4c8df6', '#2bb3c0', '#d4537e', '#e8743b'];

const KEY = 'lumo.appearance';
const defaults: Appearance = { theme: 'dark', accent: ACCENTS[0], compact: false, wallpaper: true };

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
	el.dataset.wallpaper = appearance.wallpaper ? 'on' : 'off';
	el.style.setProperty('--brand', appearance.accent);
	if (save) localStorage.setItem(KEY, JSON.stringify(appearance));
}
