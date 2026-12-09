<script lang="ts">
	import { matches, typing } from '#lib/audio/hotkeys.js';
	import { prefs } from '#lib/audio/prefs.svelte.js';
	import { voice } from '#lib/rtc/session.svelte.js';

	// 全局快捷键：按键说话、闭麦、闭听。输入框里打字时不触发。
	function down(e: KeyboardEvent) {
		if (typing(e) || e.repeat) return;
		if (prefs.mode === 'ptt' && e.code === prefs.pttKey) {
			e.preventDefault();
			voice.setPtt(true);
			return;
		}
		if (voice.phase === 'idle') return;
		if (matches(e, prefs.muteKey)) {
			e.preventDefault();
			void voice.toggleMic();
		} else if (matches(e, prefs.deafenKey)) {
			e.preventDefault();
			void voice.toggleDeafen();
		}
	}

	function up(e: KeyboardEvent) {
		if (prefs.mode === 'ptt' && e.code === prefs.pttKey) voice.setPtt(false);
	}
</script>

<svelte:window onkeydown={down} onkeyup={up} onblur={() => voice.setPtt(false)} />
