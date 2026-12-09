<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import Row from './Row.svelte';
	import { comboLabel, comboOf } from '#lib/audio/hotkeys.js';
	import { prefs, savePrefs } from '#lib/audio/prefs.svelte.js';

	type Field = 'muteKey' | 'deafenKey' | 'pttKey';
	const rows: { field: Field; label: string; hint?: string }[] = [
		{ field: 'muteKey', label: '闭麦' },
		{ field: 'deafenKey', label: '闭听' },
		{ field: 'pttKey', label: '按键说话', hint: '发言模式为"按键说话"时生效，只用单个键' }
	];

	let capturing = $state<Field | null>(null);

	function onKey(e: KeyboardEvent) {
		if (!capturing) return;
		e.preventDefault();
		e.stopPropagation();
		if (e.code === 'Escape') {
			capturing = null;
			return;
		}
		if (e.code === 'Backspace' && capturing !== 'pttKey') {
			prefs[capturing] = '';
		} else if (capturing === 'pttKey') {
			prefs.pttKey = e.code;
		} else {
			const c = comboOf(e);
			if (!c) return; // 等主键
			prefs[capturing] = c;
		}
		savePrefs();
		capturing = null;
	}
</script>

<svelte:window onkeydowncapture={onKey} />

{#each rows as r (r.field)}
	<Row label={r.label} hint={capturing === r.field ? '按下新的按键，Esc 取消，退格清除' : r.hint}>
		<Button
			variant="outline"
			size="sm"
			class="min-w-28 tabular-nums"
			onclick={() => (capturing = capturing === r.field ? null : r.field)}
		>
			{capturing === r.field ? '…' : comboLabel(prefs[r.field])}
		</Button>
	</Row>
{/each}
<Row label="音效板" hint="数字键 1–9 触发前 9 个音效">
	<Switch
		checked={prefs.sfxKeys}
		onCheckedChange={(v: boolean) => {
			prefs.sfxKeys = v;
			savePrefs();
		}}
	/>
</Row>
