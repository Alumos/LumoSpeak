// 快捷键组合，格式如 "Ctrl+Shift+KeyM"；修饰键顺序固定，便于比较。
const MODS = ['Ctrl', 'Alt', 'Shift', 'Meta'] as const;
const MOD_CODES = /^(Control|Alt|Shift|Meta)(Left|Right)$/;

export function comboOf(e: KeyboardEvent): string | null {
	if (MOD_CODES.test(e.code)) return null; // 只按了修饰键，还没按主键
	const mods = MODS.filter((m) =>
		m === 'Ctrl' ? e.ctrlKey : e[`${m.toLowerCase()}Key` as 'altKey']
	);
	return [...mods, e.code].join('+');
}

export function matches(e: KeyboardEvent, combo: string): boolean {
	return !!combo && comboOf(e) === combo;
}

const NAMES: Record<string, string> = { Space: '空格', Backquote: '`', Escape: 'Esc' };

export function comboLabel(combo: string): string {
	if (!combo) return '未设置';
	return combo
		.split('+')
		.map((k) => NAMES[k] ?? k.replace(/^Key|^Digit/, '').replace(/^Arrow/, ''))
		.join(' + ');
}

/** 正在输入框里打字时不触发快捷键。 */
export function typing(e: KeyboardEvent): boolean {
	return (
		e.target instanceof HTMLElement &&
		(e.target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName))
	);
}
