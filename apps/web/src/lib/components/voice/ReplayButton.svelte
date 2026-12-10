<script lang="ts">
	import { Download, History } from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import * as Popover from '#lib/components/ui/popover/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { api } from '#lib/api/client.js';
	import { prefs, savePrefs } from '#lib/audio/prefs.svelte.js';
	import { replay } from '#lib/audio/replay.svelte.js';
	import { voice } from '#lib/rtc/session.svelte.js';
	import { session } from '#lib/stores/session.svelte.js';

	const connected = $derived(voice.phase === 'connected');

	// 在房间里且开关打开时缓存，同时让服务器给自己挂上标记；离开或关闭时停止
	$effect(() => {
		const on = connected && prefs.replay;
		if (on) {
			void replay.start().catch(() => toast.error('回放缓存启动失败'));
		} else if (voice.phase === 'idle' || !prefs.replay) {
			replay.stop();
		}
		if (connected) {
			const path = session.user ? `/rooms/${voice.roomName}/replay` : '/guest/replay';
			void api('POST', path, { on: prefs.replay }).catch(() => {});
		}
	});
	$effect(() => replay.setDeafened(voice.deafened));

	function toggle(v: boolean) {
		prefs.replay = v;
		savePrefs();
	}
</script>

<Popover.Root>
	<Popover.Trigger
		class="grid size-10 place-items-center rounded-icon text-text-2 transition-colors hover:bg-bg-3 hover:text-text-1 max-[639px]:hidden [&_svg]:size-5 {replay.active
			? 'text-danger hover:text-danger'
			: ''}"
		aria-label="30 秒回放"
	>
		<History />
	</Popover.Trigger>
	<Popover.Content class="w-64 p-3" side="top">
		<label class="flex items-center justify-between text-[13px]">
			缓存最近 30 秒
			<Switch checked={prefs.replay} onCheckedChange={toggle} />
		</label>
		<p class="mt-1 text-[12px] text-text-3">开启后其他人会看到你名字旁的红点</p>
		<Button
			class="mt-3 w-full"
			size="sm"
			disabled={!replay.active || replay.saving}
			onclick={() => void replay.save().catch(() => toast.error('保存失败'))}
		>
			<Download />{replay.saving ? '保存中…' : '保存刚才 30 秒'}
		</Button>
	</Popover.Content>
</Popover.Root>
