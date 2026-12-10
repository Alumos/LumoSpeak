// 临时频道剩余时间：按天、小时、分钟取整，向下取整到最大的单位
export function remaining(expiresAt: number, now: number): string {
	const min = Math.max(0, Math.ceil((expiresAt - now) / 60_000));
	if (min >= 1440) return `${Math.floor(min / 1440)} 天`;
	if (min >= 60) return `${Math.floor(min / 60)} 小时`;
	return `${min} 分钟`;
}
