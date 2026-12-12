import { api, setCsrf } from '#lib/api/client.js';
import type { SessionInfo, User } from '#lib/api/types.js';
import { applyAppearance, site } from '#lib/stores/appearance.svelte.js';

class Session {
	ready = $state(false);
	user = $state<User | null>(null);
	setupRequired = $state(false);
	registration = $state<SessionInfo['registration']>('invite');
	imageMaxKB = $state(300);
	icp = $state('');

	async refresh() {
		const s = await api<SessionInfo>('GET', '/session');
		setCsrf(s.csrf);
		this.user = s.user ?? null;
		this.setupRequired = s.setup_required;
		this.registration = s.registration;
		this.imageMaxKB = s.image_max_kb ?? 300;
		this.icp = s.icp ?? '';
		if (s.look) {
			Object.assign(site, s.look);
			applyAppearance();
		}
		this.ready = true;
	}

	async setup(input: { token: string; username: string; display_name: string; password: string }) {
		await api('POST', '/setup', input);
		await this.refresh();
	}

	async login(input: { username: string; password: string }) {
		await api('POST', '/auth/login', input);
		await this.refresh();
	}

	async register(input: {
		username: string;
		display_name: string;
		password: string;
		invite: string;
	}) {
		await api('POST', '/auth/register', input);
		await this.refresh();
	}

	async logout() {
		await api('POST', '/auth/logout');
		await this.refresh();
	}
}

export const session = new Session();

/** 根据会话状态决定当前路径应该去哪里；返回 null 表示留在原地。 */
export type AppRoute = '/' | '/login' | '/setup' | '/register';

export function routeFor(
	path: string,
	s: { user: User | null; setupRequired: boolean }
): AppRoute | null {
	if (s.setupRequired) return path === '/setup' ? null : '/setup';
	if (path.startsWith('/r/')) return null; // 房间链接：成员和访客都能打开
	if (!s.user) return path === '/login' || path === '/register' ? null : '/login';
	if (path.startsWith('/admin') && s.user.site_role === 'member') return '/';
	return path === '/setup' || path === '/login' || path === '/register' ? '/' : null;
}
