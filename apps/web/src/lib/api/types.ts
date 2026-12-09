export interface User {
	id: string;
	username: string;
	display_name: string;
	avatar_url: string;
	site_role: 'owner' | 'admin' | 'member';
}

export interface SessionInfo {
	kind: 'anon' | 'user';
	user?: User;
	csrf: string;
	setup_required: boolean;
}
