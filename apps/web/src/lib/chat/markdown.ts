// 轻量 Markdown：先整体转义 HTML，再识别 `代码`、**粗体**、链接和 @提及。
// 输出只含我们自己生成的标签，可以安全地用 {@html}。

const esc = (s: string) =>
	s.replace(
		/[&<>"']/g,
		(c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!
	);

// @名字 后面不能紧跟字母数字，避免 @Kiwi 命中 @Kiwis
const mentionRe = (name: string, flags: string) =>
	new RegExp(`(^|\\s)@${name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}(?![\\p{L}\\p{N}_])`, flags);

export function render(body: string, myName = ''): string {
	// 代码片段先抽出来，里面的内容不再做其他替换
	const codes: string[] = [];
	let s = esc(body).replace(/`([^`\n]+)`/g, (_, c: string) => {
		codes.push(c);
		return `${codes.length - 1}`;
	});
	s = s.replace(/\*\*([^*\n]+)\*\*/g, '<strong>$1</strong>');
	s = s.replace(
		/\bhttps?:\/\/[^\s<]+[^\s<.,;:!?)'"]/g,
		(u) => `<a href="${u}" target="_blank" rel="noopener noreferrer nofollow">${u}</a>`
	);
	// 先按原样匹配我的名字（名字里可能有空格），再处理一般的 @词
	if (myName) s = s.replace(mentionRe(esc(myName), 'giu'), (_, pre: string) => `${pre}`);
	s = s.replace(
		/(^|\s)@([\p{L}\p{N}_]{1,32})/gu,
		(_, pre: string, name: string) => `${pre}<span class="mention">@${name}</span>`
	);
	s = s.replace(//g, `<span class="mention mention-me">@${esc(myName)}</span>`);
	s = s.replace(/(\d+)/g, (_, i: string) => `<code>${codes[Number(i)]}</code>`);
	return s.replace(/\n/g, '<br>');
}

/** 消息里是否 @ 了我。 */
export function mentions(body: string, myName: string): boolean {
	return !!myName && mentionRe(myName, 'iu').test(body);
}
