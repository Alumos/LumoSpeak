// 外观偏好：主题、主色、紧凑模式、房间壁纸、毛玻璃强度。只存在浏览器里。
import type { SiteLook } from '#lib/api/types.js';

export type Theme = 'dark' | 'light';

export interface Appearance {
	theme: Theme;
	accent: string;
	compact: boolean;
	/** 房间壁纸 + 毛玻璃；关掉后各层退回实心，省 GPU */
	wallpaper: boolean;
	/** 模糊半径 px；null = 跟随站点默认 */
	blur: number | null;
	/** 玻璃面板不透明度 %；null = 跟随站点默认 */
	opacity: number | null;
}

export const ACCENTS = ['#7f77dd', '#4c8df6', '#2bb3c0', '#d4537e', '#e8743b'];
export const BLUR_RANGE = [0, 40] as const;
export const OPACITY_RANGE = [10, 100] as const;

const KEY = 'lumo.appearance';
const defaults: Appearance = {
	theme: 'dark',
	accent: ACCENTS[0],
	compact: false,
	wallpaper: true,
	blur: null,
	opacity: null
};

const inRange = (n: unknown, [lo, hi]: readonly [number, number]) =>
	typeof n === 'number' && Number.isInteger(n) && n >= lo && n <= hi ? n : null;

function load(): Appearance {
	try {
		const v = {
			...defaults,
			...(JSON.parse(localStorage.getItem(KEY) ?? '{}') as Partial<Appearance>)
		};
		if (!ACCENTS.includes(v.accent)) v.accent = defaults.accent;
		if (v.theme !== 'light') v.theme = 'dark';
		v.blur = inRange(v.blur, BLUR_RANGE);
		v.opacity = inRange(v.opacity, OPACITY_RANGE);
		return v;
	} catch {
		return { ...defaults };
	}
}

export const appearance = $state<Appearance>(load());

/** 站点级外观默认值，来自 /api/session；后台调设置时也临时改它来预览。 */
export const site = $state<SiteLook>({
	wallpaper: true,
	wallpaper_url: '',
	glass_blur: 12,
	glass_opacity: 60
});

export const glassBlur = () => appearance.blur ?? site.glass_blur;
export const glassOpacity = () => appearance.opacity ?? site.glass_opacity;

/** 把外观写到 <html> 上；修改后调用以保存。 */
export function applyAppearance(save = false) {
	const el = document.documentElement;
	el.dataset.theme = appearance.theme;
	el.classList.toggle('compact', appearance.compact);
	el.dataset.wallpaper = appearance.wallpaper ? 'on' : 'off';
	el.style.setProperty('--brand', appearance.accent);
	el.style.setProperty('--look-blur', `${glassBlur()}px`);
	el.style.setProperty('--look-o', String(glassOpacity() / 100));
	if (save) localStorage.setItem(KEY, JSON.stringify(appearance));
}
