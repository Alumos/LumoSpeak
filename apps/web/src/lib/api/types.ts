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
	registration: 'invite' | 'open' | 'closed';
}

export interface Space {
	id: string;
	name: string;
	icon: string;
	role: 'admin' | 'member';
}

export interface Member {
	identity: string;
	name: string;
	avatar: string;
	kind: 'user' | 'guest' | 'bot';
}

export interface Channel {
	id: string;
	kind: 'text' | 'voice';
	name: string;
	position: number;
	group_name: string;
	user_limit: number;
	voice_quality: 'standard' | 'hd';
	room?: string;
	participants?: Member[];
}

export interface VoiceState {
	room: string;
	space_id: string;
	channel_id: string;
	participants: Member[];
}

export interface Invite {
	code: string;
	max_uses: number | null;
	used_count: number;
	expires_at: number | null;
}

export interface JoinInfo {
	code: string;
	title: string;
	kind: 'temp' | 'channel';
	needs_password: boolean;
	member_count: number;
	expires_at: number;
	can_manage: boolean;
}

export interface JoinCode {
	code: string;
	title: string;
	kind: 'temp' | 'channel';
	needs_password: boolean;
	max_guests: number;
	expires_at: number;
}

export interface GuestInfo {
	id: string;
	nickname: string;
	code: string;
	title: string;
	perms: { speak: boolean; chat: boolean; screen: boolean; music: boolean };
}
