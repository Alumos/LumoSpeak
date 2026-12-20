import type { AuditEntry } from '#lib/api/types.js';

// 从 UA 里认出浏览器和系统，够区分设备就行
export function device(ua: string): string {
	const b = /Edg\//.test(ua)
		? 'Edge'
		: /Firefox\//.test(ua)
			? 'Firefox'
			: /Chrome\//.test(ua)
				? 'Chrome'
				: /Safari\//.test(ua)
					? 'Safari'
					: '浏览器';
	const os = /iPhone|iPad/.test(ua)
		? 'iOS'
		: /Android/.test(ua)
			? 'Android'
			: /Mac OS X/.test(ua)
				? 'macOS'
				: /Windows/.test(ua)
					? 'Windows'
					: /Linux/.test(ua)
						? 'Linux'
						: '';
	return os ? `${b} · ${os}` : b;
}

export const when = (ms: number) =>
	new Date(ms).toLocaleString('zh-CN', {
		month: 'numeric',
		day: 'numeric',
		hour: '2-digit',
		minute: '2-digit'
	});

/** 字节数换成 B / KB / MB / GB / TB。 */
export function bytes(n = 0): string {
	const u = ['B', 'KB', 'MB', 'GB', 'TB'];
	let i = 0;
	while (n >= 1024 && i < u.length - 1) {
		n /= 1024;
		i++;
	}
	return `${i ? n.toFixed(1) : n} ${u[i]}`;
}

export const roleName: Record<string, string> = { owner: '站长', admin: '管理员', member: '成员' };

const LABELS: Record<string, string> = {
	registration_mode: '注册方式',
	anon_temp_rooms: '匿名开房间',
	guest_default_perms: '访客默认权限',
	message_retention_days: '消息保留天数',
	temp_room_idle_minutes: '临时房间空闲分钟',
	session_ttl_days: '会话有效天数',
	backup_keep: '备份份数',
	sound_limit: '音效上限',
	bot_control: '点歌权限',
	image_retention_days: '图片保留天数',
	media_quota_mb: '图片总量上限',
	image_max_kb: '单张图片上限',
	icp: '备案号',
	temp_channel_hours: '临时频道保留小时',
	wallpaper: '房间背景图',
	wallpaper_url: '背景图接口',
	glass_blur: '毛玻璃模糊',
	glass_opacity: '面板不透明度'
};
const VALUES: Record<string, string> = {
	invite: '邀请制',
	open: '开放',
	closed: '关闭',
	members: '所有成员',
	admins: '仅管理员',
	true: '开',
	false: '关'
};

function show(v: string): string {
	if (v in VALUES) return VALUES[v];
	if (v.startsWith('{')) {
		const p = JSON.parse(v) as { speak?: boolean; chat?: boolean; music?: boolean };
		return (
			[p.speak && '说话', p.chat && '聊天', p.music && '点歌'].filter(Boolean).join('、') || '无'
		);
	}
	return v || '空';
}

// 一条站点设置修改记录的文字
export function settingChange(a: AuditEntry): string {
	return `${LABELS[a.key] ?? a.key}：${show(a.old)} → ${show(a.new)}`;
}

const ACTIONS: Record<string, string> = {
	'space.create': '新建房间',
	'space.rename': '改房间名',
	'space.delete': '删除房间',
	'channel.delete': '删除频道',
	'user.update': '修改用户',
	'user.password': '重设密码',
	'user.delete': '删除用户',
	'code.revoke': '作废访客口令',
	'voice.kick': '移出语音',
	'voice.move': '移动'
};
export const actionName = (a: string) => ACTIONS[a] ?? a;

// 在线时长：1 小时以内按分钟，否则按小时和分钟
export function duration(ms: number): string {
	const min = Math.max(0, Math.floor(ms / 60_000));
	return min < 60 ? `${min} 分钟` : `${Math.floor(min / 60)} 小时 ${min % 60} 分`;
}
