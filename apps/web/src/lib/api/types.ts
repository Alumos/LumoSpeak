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
	image_max_kb?: number;
	icp?: string;
	look?: SiteLook;
}

/** 站点级外观默认值：背景图来源和毛玻璃强度 */
export interface SiteLook {
	wallpaper: boolean;
	/** 空 = 默认接口 */
	wallpaper_url: string;
	/** px */
	glass_blur: number;
	/** % */
	glass_opacity: number;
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
	created_by?: string;
	creator_name?: string;
	expires_at?: number; // 毫秒；没有 = 永久
	can_manage?: boolean;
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

export interface SiteSettings {
	registration_mode: 'invite' | 'open' | 'closed';
	guest_default_perms: { speak: boolean; chat: boolean; music: boolean };
	bot_control: 'members' | 'admins';
	image_retention_days: number;
	media_quota_mb: number;
	image_max_kb: number;
	icp: string;
	temp_channel_hours: number;
	wallpaper: boolean;
	wallpaper_url: string;
	glass_blur: number;
	glass_opacity: number;
	message_retention_days: number;
	temp_room_idle_minutes: number;
	session_ttl_days: number;
	backup_keep: number;
	sound_limit: number;
}

export interface Storage {
	settings: SiteSettings;
	usage: {
		messages: { count: number; bytes?: number };
		sessions: { count: number };
		guests: { count: number };
		join_codes: { count: number };
		invites: { count: number };
		users: { count: number };
		sounds: { count: number; bytes?: number };
		images: { count: number; bytes?: number };
		backups: { count: number; bytes: number; latest: number };
	};
	db_bytes: number;
	data_bytes: number;
	disk_free: number;
	disk_total: number;
}

export interface CleanupPreview {
	messages: number;
	message_bytes: number;
	sessions: number;
	backups: number;
	backup_bytes: number;
	images: number;
	image_bytes: number;
	confirm_token?: string;
}

export interface AuditEntry {
	id: string;
	key: string;
	old: string;
	new: string;
	by: string;
	changed_at: number;
}

export interface AdminVoice {
	space_id: string;
	space_name: string;
	channel_id: string;
	channel_name: string;
}

export interface AdminUser {
	id: string;
	username: string;
	display_name: string;
	avatar_url: string;
	site_role: User['site_role'];
	created_at: number;
	disabled_at?: number;
	last_seen_at?: number;
	voice?: AdminVoice;
}

export interface AdminUserDetail extends AdminUser {
	sessions: { id: string; ua: string; ip: string; created_at: number; last_seen_at: number }[];
	channels: {
		id: string;
		kind: Channel['kind'];
		name: string;
		space_id: string;
		space_name: string;
		created_at: number;
		expires_at?: number;
	}[];
}

export interface AdminCode {
	code: string;
	title: string;
	kind: 'temp' | 'channel';
	channel_id?: string;
	channel_name?: string;
	space_name?: string;
	creator_name: string;
	needs_password: boolean;
	max_guests: number;
	guests: number;
	created_at: number;
	expires_at: number;
}

export interface AdminLogEntry {
	id: string;
	at: number;
	actor: string;
	action: string;
	target: string;
	detail?: string;
}

export interface AdminOnline {
	identity: string;
	name: string;
	avatar: string;
	kind: Member['kind'];
	since: number;
	room: string;
	space_id?: string;
	space_name?: string;
	channel_id?: string;
	channel_name?: string;
	stats?: {
		rtt: number | null;
		loss: number;
		jitter: number | null;
		transport: string;
		ip: string;
		ua: string;
		at: number;
	};
}
